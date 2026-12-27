# blood-native — ticket graph

A **native** Blood implementation of git-warden's specs, written from the
requirements, not the Go code. The faithful Go→Blood port lives in
`blood-ported/` and is the *reference for Blood idioms only*, not the structure
to copy.

Specs (the requirements to satisfy):
- `docs/push-guard-spec.md` — `REQ-PG-001` … `REQ-PG-054`
- `docs/backup-guard-spec.md` — `REQ-BG-001` … `REQ-BG-118`
- `SPEC.md` — design/decisions/risks

Toolchain: Blood 0.0.25 (`blood` on PATH, `BLOOD_STD_STORE` set), deps
`pkg/regex` + `pkg/yaml`. `blood check` / `blood test` run from `blood-native/`.

## Interface contract (the types every ticket composes against)

Namespace `warden`. All tickets share one package; **each ticket writes only its
own file(s)** listed below. The foundational types are owned by T1; later
tickets import them by bare name (no `import` in Blood — same namespace).

```blood
// color.blood (T1)
pub enum Color { Red, Yellow, Green }   // derive Copy, Eq, Show
pub fn worse(a: Color, b: Color) -> bool   // red > yellow > green

// types.blood (T1)
pub enum Kind { Create, Delete, FF, NonFF, TagMove, Noop }
pub struct Update { ref_name, old_oid, new_oid: str, kind: Kind }
pub struct Commit { oid: str, parents: Vec<str>, author, committer: i64, signed: bool, message: str }
pub struct Line { no: i64, text: str }
pub struct FileChange { status, path, old_path, old_mode, new_mode: str, added, deleted: i64, binary: bool, new_size: i64, lines: Vec<Line>, old_lines: i64, old_lines_ok: bool }
pub struct RefDelta { ref_name, old_oid, new_oid, old_commit, new_commit, base: str, kind: Kind, files: Vec<FileChange>, commits: Vec<Commit>, hosts_read: bool, hosts_in_tree: Map<str,bool>, lookback_read: bool, signed_history: bool, new_bytes: i64 }
pub struct Delta { refs: Vec<RefDelta>, commits: Vec<Commit>, remote: Map<str,str>, default_branch: str, now: i64, parent_committer: Map<str,i64> }
pub struct Finding { rule, ref_name, path, commit, message: str, color: Color, line: i64 }

// rule.blood (T1)
pub struct Rule { id, color: Color, enabled: bool, match_pats/allow/deny: Vec<regex.Matcher>, and the limit fields: max_refs, min_base64, min_hex, lookback, max_age, max_skew, max_files, max_lines, max_bytes, max_file_bytes, max_commits, max_deleted_files, max_deleted_share, min_lines, max_pushes, max_yellow, window (all i64) }
pub fn compile_pattern(p: str) -> regex.Matcher fails { regex.Refused }   // whole-input via .matches
pub fn fires(r: Rule, subject: str, triggered: bool) -> bool
pub fn allowed(r: Rule, subject: str) -> bool
pub fn matches(r: Rule, subject: str) -> bool

// config.blood (T3)
pub struct Config { pages_branch: str, rules: Map<str, Rule> }
pub fn rule(cfg: Config, id: str) -> Rule   // disabled default for unknown id
pub fn load_merged(wall: str, repo: str, repo_name: str) -> Config fails { ... }

// gitx.blood (T2)
pub const ZeroOID: str
pub struct Git { dir: str, bin: str, timeout_ns: u64 }
pub struct GitError { args, stderr: str, exit_code: i64 }
pub fn run(g: Git, args: [str]) -> str needs { std.sys.Process } fails { GitError, std.sys.IoError }
pub fn line / lines / run_input   // stdin via spawn_stdin
pub fn is_zero(oid: str) -> bool
pub fn split_lines(s: str) -> Vec<str>

// error (T1) — one shared error type
pub struct WardenError { message: str }   // fail-closed errors
```

Later tickets define their own functions on top of these. **Names must match
exactly** so the files compose. If a later ticket needs a type/field not listed,
add it to the owner file and note it in the commit message.

## Tickets and dependencies

Frontier = ready to run now (deps done).

| # | File(s) | Reqs | Depends on | Frontier after |
|---|---|---|---|---|
| T1 | `color.blood`, `types.blood`, `rule.blood` | PG-001,002,038–043 | — | T3,T8,T9 |
| T2 | `gitx.blood` | PG-045,053; BG-005–007 | — | T8 |
| T3 | `config.blood` | PG-038–047 | T1 | T4–T7,T10 |
| T4 | `ref_rules.blood`,`path_rules.blood`,`mode_rules.blood` | PG-006–018 | T1,T3 | T10 |
| T5 | `content_rules.blood` | PG-021–027 | T1,T3 | T10 |
| T6 | `meta_rules.blood`,`size_rules.blood` | PG-028–035 | T1,T3 | T10 |
| T7 | `secret.blood` | PG-019,020 | T1,T2,T3 | T10 |
| T8 | `delta.blood` | PG-044,045 | T1,T2 | T10 |
| T9 | `journal.blood` | PG-036,037,048 | T1 | T10 |
| T10 | `pushguard.blood` | PG-001–005,049–054 | T1–T9 | — |
| T11 | `backup_config.blood` | BG-001–037,105–108 | T1,T3 | T12 |
| T12 | `backup_run.blood` | BG-043–082 | T1,T2,T3,T11 | — |

Each ticket also writes `src/<file>_test.blood` with `test "..."` blocks that
prove its requirements (use `std.r#test.TempDir` for any real-git tests).
