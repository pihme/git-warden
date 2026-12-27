# Blood port findings — second pass (native Blood, not Go-in-Blood)

Issue #95 asks whether Blood is a feasible alternative to Go for git-warden,
and where its ownership/effects model fights you. This is the **second pass**:
after a faithful 1:1 port, I went back and rewrote where Blood lets you do
better, then re-measured. Each section states the original finding, what the
second pass changed, and the honest conclusion. Framed for a Java developer.

## 1. The `.clone()` tax — revised

**First pass claimed** "≈25% of the rules code is `.clone()` noise", and my
first answer guessed "mostly inexperience, could cut 50–67%".

**Second pass measured it.** I removed the avoidable clones and re-counted:

| | clones |
|---|---|
| First pass (faithful port) | 411 |
| After borrowing subjects, `move` Findings, borrowing/moving config fields | 357 |

So the *avoidable* part was **~13%**, not 50–67%. The rest is structural. The
avoidable clones were exactly the naive ones:

- `check(..., ref_name.clone(), ..., Finding { ref_name: ref_name.clone() })`
  → pass `ref_name` (read-only arg needs no copy), keep the `Finding`'s own copy.
- `let ff = f.clone(); ff.rule = ...` → take `f` by `move`, compute the dedup
  key *before* mutating it.
- `is_allowed(res.clone(), rule.clone(), ...)` → `res`/`rule` are read-only;
  the `res.clone()` was a deep copy of the whole result for nothing.
- `check_remote(remote.clone(), ...)` + `Repo { remote: remote.clone() }` →
  borrow for the check, `move` into the struct (last use).

The **structural** clone that remains is genuine, not inexperience:

```blood
Finding { ref_name: rd.ref_name.clone(), path: p.clone(), commit: c.oid.clone() }
```

A `Finding` must *own* its strings (it's returned from `evaluate` and later
serialized), but `rd`/`p`/`c` are views into a delta six rule functions share.
"Share the delta across six passes AND return owned findings" = clone. Go has no
such cost because strings are values; Java doesn't because of GC.

Two honest corrections to my first answer:
- **Runtime cost is near zero.** Refs and paths are short, so Blood's `str` is
  stored inline (small-string optimization, 24 bytes); `.clone()` is a header
  copy, not a heap alloc. The tax is *readability noise*, not performance.
- **"More freedom" can remove the structural clone too, but it re-shapes the
  code.** A single-pass `evaluate` that *consumes* the delta (`move`) would let
  findings move strings instead of clone — but then six passes become one, or
  findings hold `view str` and can't outlive the delta. That's a redesign, not a
  cleanup, and it trades cloning for lifetime annotations.

## 2. No `InputStream` / `OutputStream` — revised

**First pass** said "no `io.Reader`/`io.Writer`; the biggest structural loss".

**Second pass checked the std.** Blood has **no `Reader`/`Writer` *trait***, but
it does have concrete pieces: `std.io.StdinLineReader` (bounded line reads),
`std.io.FdLineReader`, `std.io.StdoutWriter` (buffered), and `std.bytes.Bytes`
(the native byte buffer). I rewrote `LimitBuffer`/`TailBuffer` on
`std.bytes.Bytes` instead of `str`:

- byte-precise like Go's `[]byte` (no `floor_char_boundary` dance), and
- `Bytes.push_str` / `Bytes.to_str` keep the call sites clean.

The honest residual gap is narrower than I first said: there's no universal
`Writer` *trait* to plug a bounded buffer into as a drop-in `cmd.Stdout`, so the
"stream output into a bounded buffer" pattern is a plain function, not an
interface. But for git-warden's needs (read the hook's stdin, write its stdout,
cap subprocess output), the concrete readers/writers + `Bytes` suffice. The
Go-code testability trick — pass an `io.Reader` that is *really* a string — maps
to just passing a `str` in Blood, which is simpler but loses streaming (you read
the whole input first; fine for git-warden's small inputs).

## 3. Typed errors — no real fix exists

Java: one `Exception` hierarchy, `throws` widenable to `throws Exception`.
Blood: an exact `fails { … }` set per function, and a mismatch is a compile
error. My port accumulated four error types plus std's, so signatures read
`fails { std.sys.IoError, std.Malformed, std.json.Bad, ConfigError }`.

**"More freedom" here is a wash.** I could collapse my `ConfigError`/`EvalError`/
`GitError` into one `WardenError` enum — but then every std call that fails
`std.sys.IoError`/`std.Malformed`/`std.json.Bad` needs an explicit
`try … catch { e => fail WardenError.Io(e) }` wrapper. You either *list* the
types or *wrap* them; both are verbose. This is inherent to typed errors, not a
porting artifact. (The one genuine win: a single enum's `catch` arms are more
readable than a five-type `fails` clause, so for a *cleaner API* I'd unify —
but it is not less code.)

## 4. The things that stayed true after the second pass

- **`view`/`move`/`mut` is still a trichotomy you never stop thinking about**,
  and the compiler still rejects with three different errors. This is ownership,
  and it does not go away with experience — only the *number* of mistakes drops.
- **Linear types** (spawned process, temp dir, fd must be consumed on every
  path) still force the fail-closed cleanup — and still caught my test-isolation
  bug. Ceremony, but load-bearing.
- **No `ProcessBuilder`**, and `Process.run` (throws `Nonzero`) vs
  `PipeChild.close` (returns `Exit`) still answer "did it exit 1?" two ways.
  A native `Proc` wrapper would unify this; I didn't build one because the two
  call shapes (capture-all vs stream-stdin) genuinely differ.
- **Papercuts**: `let mut` removed, `match` reserved, JSON field renames only
  whole-struct.

## Verdict — after writing native Blood

Feasible: yes — ~3.9k lines, 100 tests, driving real `git`/`gitleaks`/
`git-everref`. The ownership/effects friction is **real but smaller and cheaper
than my first pass made it sound**: the clone noise is mostly readability (short
strings are inline), the `io` gap is filled by concrete readers/writers +
`Bytes`, and the error verbosity has no free fix. For git-warden — an I/O-bound
program whose work is "run a subprocess, read text, apply string rules, fail
closed" — Go remains the better fit, but by a narrower margin than the first
pass suggested: Blood costs you ongoing ownership bookkeeping, not a correctness
or performance penalty. Blood would pull ahead where the guarantees (typed
effects, linear cleanup, UTF-8 safety) are load-bearing rather than incidental.
