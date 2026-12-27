# blood-native — implementer context

Read `TICKETS.md` for your ticket, its requirements, and the exact type/function
contract. Work in `/tmp/opencode/worktrees/git-warden-95-blood/blood-native`.
Run `blood check` and `blood test` from that directory.

## Blood syntax facts (learned the hard way in the first port)

- No `let mut`: `let` is already mutable. No `+` on `str`: use `"${a}${b}"` or
  `s.push(t)`.
- `str` is affine (moved, not copied): to keep a value while passing it, write
  `.clone()`. A `for x in xs` loop variable is a **view** — clone it to own.
- Params: `x: T` read borrow, `mut x: T` exclusive borrow, `move x: T` owns.
- `Map.new<K, V>()` needs type args when not inferable. `for (k, v) in m.entries()`
  gives views.
- Errors: `fn f() -> T fails { E }`; `?` propagates; `try { … } catch { E{..} => … }`;
  `fail E { … }`. `catch { _ => ? }` passes other errors on.
- `match` is a keyword — never name a field `match` (use `match_pats`).
- Integer/char literals need type context (`let n: i64 = 0`, `let b: u8 = 'x'`).
- Subprocess: `std.sys.command(bin)` + `std.sys.arg(mut c, a)` + `std.sys.in_dir` +
  `std.sys.timeout` + `std.sys.Process.run(c)`, which fails `std.sys.Nonzero` on
  exit≠0. `needs { std.sys.Process }` / `needs { std.sys.Fs }`.
- Tests: `test "name" { … }` with `assert`, `?` inside a test fails it, and for
  real git use `provide { std.sys.Host } { … }` + `std.r#test.TempDir.with_prefix("x")`
  + `defer std.r#test.TempDir.close(move td)?`.
- Whole-input regex: `regex.Matcher.compile(p, regex.CompileOptions {})?` then
  `.matches(s)` (already anchored; no `^(?:…)$` wrapper).

`blood-ported/src/` is the faithful first port — use it to look up Blood syntax
and ownership patterns, **not to copy its Go-faithful structure**. You are
writing native Blood from the requirements in the spec.

## The key decision: write native Blood

The requirements describe *behaviour*, not code shape. Prefer whatever Blood
shape is cleanest: a single pass over the delta where that reads best, a
`Map<str, …>` where Go used a struct, one `WardenError` for fail-closed errors.
You may deviate from `blood-ported`'s structure freely — only the
type/function contract in `TICKETS.md` is fixed (so tickets compose).
