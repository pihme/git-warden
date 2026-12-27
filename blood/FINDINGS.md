# Blood port findings — the friction, in Java terms

Issue #95 asks whether Blood is a feasible alternative to Go for git-warden, and
specifically whether its ownership/effects model pays off or just fights you.
This explains the friction for a **Java** developer — each point says what it
is, shows a real line from this port, and gives the Java equivalent.

The one-line framing up front: **Blood is much closer to Rust than to Java.**
It drops the garbage collector and the single `Exception` hierarchy, and in
exchange makes you declare, for every value and every parameter, who owns it
and how it's used. That trade is real but, for this program, roughly break-even.

---

## 1. No garbage collection — you track ownership by hand (the `.clone()` tax)

Java: `String s = ...; a(s); b(s);` — you never think about who owns `s`.

Blood: passing a value **moves** it; the caller can't use it afterward. If two
places need it, you clone explicitly. Reading a field off a borrowed struct and
storing it is also a clone. So the logic files are littered with `.clone()`:

```blood
// this one finding — in Java it's just `new Finding(rd.ref, p)`
check(mut acc, cfg, "PATH-RED", p.clone(), matched,
      Finding { ref_name: rd.ref_name.clone(), path: p.clone(), message: msg })
```

Roughly a quarter of `src/rules.blood` is `.clone()` noise that Go's value
`string` (and Java's `String`) get for free.

## 2. Every parameter is annotated: borrow, mutate, or take away

Java: a method just takes an `Object o`; the caller decides nothing.

Blood: each parameter is declared read-only (`x: T`), mutable (`mut x: T`), or
"consumes it" (`move x: T`). The compiler rejects misuse with three different
errors — `moved_read_param` ("you tried to take a value you only borrowed"),
`view_escapes` ("a read-only handle outlives what it points at"), and
`convention_mismatch` ("this argument is a view but the callee takes it by
move"). And iterating a collection gives you **read-only** handles, so you
can't hand an element off without cloning it or restyling the loop as a move.

```blood
for (k, v) in rr.limits.entries() {        // k, v are read-only views
    out.limits.insert(k.clone(), v.clone())  // so you must clone to store them
}
```

In Java this loop is `for (var e : map.entrySet()) out.put(e.getKey(), e.getValue())`.

## 3. Checked exceptions, but every error type is explicit and enforced

Java: `void m() throws IOException, SQLException` — and you can always widen to
`throws Exception`.

Blood: every function declares the exact set of error types it can fail with
(`fails { ... }`). Calling a function that can fail `Malformed` from one that
only declares `IoError` is a **compile error** — you either widen the `fails`
clause or catch-and-convert. Signatures balloon:

```blood
pub fn secret_scan(...) -> Vec<Leak> needs { std.sys.Process, std.sys.Fs }
    fails { std.sys.IoError, std.Malformed, std.json.Bad, ConfigError }
```

Where Java has one `Exception`, Blood has a different error enum per package
(`GitError`, `ConfigError`, `std.json.Bad`, …), and you must thread the exact
union through every caller.

## 4. No `InputStream` / `OutputStream`

Java: pipe a subprocess's output into a `ByteArrayOutputStream`, or implement
`OutputStream` to keep only the last N bytes.

Blood has no universal "thing you write bytes to" interface. The Go code is
built on `io.Reader`/`io.Writer` (the hook's stdin/stdout, the bounded buffers
that cap output at 1 MiB, notify's stdout). Porting those, I had to model
"capture the output" as **"return the whole `String`"** instead of streaming
into a bounded buffer. That's the biggest *structural* loss — the bounded-output
buffers (`LimitBuffer`/`TailBuffer`) lost their streaming shape and became plain
functions.

## 5. No `ProcessBuilder` — and the process API is awkwardly split

Java: `new ProcessBuilder("git", "status").start()`, read the streams,
`waitFor()` returns the exit code.

Blood: `std.sys.command()` + `std.sys.arg()` + `std.sys.in_dir()` +
`std.sys.timeout()` + `std.sys.Process.run()`. Worse, "did the program exit
non-zero?" is answered **two different ways** depending on which call you used:
`Process.run` throws a `Nonzero` exception on exit ≠ 0, but the streaming
variant (`PipeChild.close`) returns the exit code inside a struct. So I wrote:

```blood
try { std.sys.Process.run(cmd)?  /* exit 0 path */ }
catch {
    std.sys.Nonzero { output } => (output.stdout, output.stderr, exit_code(output.status))
    _ => ?
}
```

## 6. "Must close" resources are compiler-enforced — even on error paths

Java: `try (var p = processBuilder.start()) { ... }` auto-closes on any exit.

Blood's equivalent ("linear types"): a spawned process, a temp dir, or a file
handle **must** be consumed/closed on *every* path, including early returns.
The `?` operator (Blood's version of "throw up the stack") would otherwise
"leak" the resource, and the compiler refuses. So my stdin-to-git function
needed an explicit "if the write failed, kill the child, *then* return the
error" dance:

```blood
let werr = try { child.write_all(payload)?; .None } catch { e => .Some(e) }
if werr.is_some() { child.abort() ; fail e }
```

It's safer (fail-closed cleanup is *forced* — this caught my test-isolation bug,
where git tests used a fixed temp dir and leaked state), but it's more ceremony
than try-with-resources.

## 7. Papercuts / language churn

`let mut` was removed (all `let`s are now mutable); integer/char literals
sometimes need an explicit type; `match` is a reserved word (so the rule's
match-list field is `match_pats`, not `match`); the JSON library can't rename
individual fields — only whole-struct casing — so parsing gitleaks's PascalCase
`RuleID` forced me to name my field `RuleID`, breaking the snake_case idiom.

---

## The verdict for a Java developer

Blood is feasible — this is ~3.9k lines of Blood and 99 passing tests, including
driving the real `git`, `gitleaks`, and `git-everref` binaries. But it is a Rust-
shaped language, not a Java-shaped one: you spend real, constant effort on
`.clone()` calls, borrow/mutate/consume decisions, and explicit error-type
unions — effort the GC and the single `Exception` hierarchy previously absorbed.

For git-warden specifically — a program whose job is "run a subprocess, read
its text, apply string rules, fail closed" — the trade is roughly **even**.
The guarantees Blood buys (the compiler proves you closed the process and
declared the filesystem access) are nice but not load-bearing here, while the
ownership ceremony is a genuine tax. Blood would pull ahead on code that is
lower-level or unsafe-adjacent, or where proving effects and bounds *is* the
point. For this guard, Go remains the better fit — but a Blood rewrite is
doable, and this port proves it.
