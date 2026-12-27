# Blood port findings — strengths *and* friction

Issue #95 asks whether Blood is a feasible alternative to Go for git-warden, and
specifically whether its effects/ownership model pays off or just fights you.
This records what the port actually hit, with real examples from `src/`.

## The friction (where Blood fights you)

1. **The `.clone()` tax is the dominant cost.** `str` and every struct holding
   one are *affine* (moved, not copied). Reading a field off a borrowed struct
   and storing it means `.clone()` — `rd.ref_name.clone()`, `fc.path.clone()`,
   `c.oid.clone()` — everywhere. Roughly a quarter of `src/rules.blood` is
   `.clone()` noise that Go's value `string` gets for free. `for (k, v) in
   map.entries()` yields *views*, so even `map.insert(k, v)` needs
   `k.clone(), v.clone()`.

2. **`view` / `move` / `mut` is a trichotomy you never stop thinking about.**
   Every parameter is a read borrow, an exclusive borrow, or a move, and the
   compiler enforces it with three different rejections (`moved_read_param`,
   `view_escapes`, `convention_mismatch`). A `for` loop variable is a view, so
   you cannot move out of it — you clone, or restructure to a `move` param.

3. **Typed errors are verbose to combine.** Go has one `error`. Blood has a
   `fails { ... }` set per function, and calling a function that can fail
   `std.Malformed` from one that only declares `ConfigError` is a compile error
   you fix by widening the set or `try/catch`-converting. Signatures balloon:
   `fails { std.sys.IoError, std.Malformed, std.json.Bad, ConfigError }`.

4. **No `io.Reader`/`io.Writer`.** The Go code is built on them (the hook's
   stdin/stdout, `LimitBuffer`/`TailBuffer`, notify's stdout). Blood has no such
   universal interface, so streaming/bounded output became `str` returns, and
   the buffers lost their `Write` shape. This is the biggest *structural* loss.

5. **No `exec.Cmd`.** Go's one idiom (`CommandContext`, `cmd.Env`, `WaitDelay`,
   `errors.As(&ExitError)`) becomes `std.sys.command` + `std.sys.arg` +
   `std.sys.in_dir` + `std.sys.timeout` + `Process.run` + a `catch { Nonzero }`
   + a `match Exit.Code`. And it's *inconsistent*: `Process.run` fails `Nonzero`
   on exit≠0, but `PipeChild.close` returns `Exit` in a struct.

6. **Linear types add ceremony to error paths.** `PipeChild`/`TempDir`/`Fd`
   must be consumed on *every* exit, including `?`. `run_input` needed the
   `try { write?; .None } catch { e => .Some(e) }` pattern plus an explicit
   `abort(move child)` so a failed write didn't leak the pipe. This is also a
   *strength* (fail-closed cleanup is forced), but it is real code.

7. **Papercuts from a language still churning.** `let mut` was removed (`let` is
   mutable by default); integer/char literals need type context
   (`let hard: (i64,i64,i64,i64) = …`); `match` is a keyword so the rule's
   match-list field is `match_pats`; `std.json` has no per-field rename (only
   whole-struct `rename_all`), so parsing gitleaks's PascalCase `RuleID` forced
   PascalCase field names that break the snake_case idiom.

## Where it genuinely paid off

- **Typed effects** (`needs { std.sys.Process }`, `needs { std.sys.Fs }`) made
  the subprocess/filesystem capability explicit in every signature — auditable
  at a glance, no implicit I/O.
- **Linear types caught a real bug class** — my git-based tests used fixed
  `/tmp` paths; the compiler's TempDir linearity forced me to clean up, and a
  re-run exposed the idempotency bug the first time it mattered.
- **`str` is always valid UTF-8**, so the Go `CONTENT-BINARY` "not valid UTF-8"
  branch is provably unreachable — a whole class of check deleted by the type.
- **`?`/`catch`/`fail` is concise once the error set is right**, and the
  `fail`-closed invariants (leak a pipe, forget a lock) are enforced, not
  conventions.

## Verdict

For git-warden specifically — a program that is mostly **string munging +
subprocess orchestration + fail-closed I/O** — the ownership/effects model is a
roughly **even trade**: the guarantees it buys (typed effects, forced cleanup,
UTF-8 safety) are nice but not load-bearing here, while the `.clone()` tax, the
`view`/`move` bookkeeping, the verbose error sets, and the missing `io.Writer`
cost real time and readability. Blood would shine on code that is *lower-level
or unsafe-adjacent* (raw pointers, concurrency, resources) or where refinement
types and effect isolation are the whole point. For a guard whose hardest
problem is "run `git`, parse its output, fail closed", Go's value semantics and
single `error` type are the better fit — but Blood is *feasible*, as this
3.5k-line, 99-test port demonstrates.
