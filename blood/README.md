# Blood rewrite of git-warden (experiment)

Issue #95 — an experiment to rewrite git-warden (Push Guard and Backup Guard)
in [Blood](https://github.com/anomalyco/blood), on the `experiment/blood`
branch. `main` stays untouched.

## Toolchain

- Blood `0.0.25` (linux-x86_64 release), plus `clang-16`/`lld-16` for native
  codegen (`BLOOD_CC`, `BLOOD_STD_STORE` set in the machine's `zz-dev-tools.sh`).
- Dependencies: `pkg/regex` and `pkg/yaml` (`.Blood`, locked in `package.lock`).

Run `blood check` / `blood test` from this directory.

## Ported so far

All in the `warden` namespace under `src/`, with `blood test` green (42 tests):

- `color.blood` — `Color` (red/yellow/green), `worse`/rank.
- `types.blood` — `Kind`, `Update`, `Commit`, `Line`, `FileChange`, `RefDelta`,
  `Delta`, `Finding`, `Result`, `verdict`, `short`.
- `rule.blood` — `Rule` and `fires`/`allowed`/`matches` over `regex.Matcher`s
  (whole-input matching mirrors Go's `^(?:…)` anchoring).
- `rules.blood` — `evaluate` and the rule steps: `ref_rules`, `path_rules`,
  `mode_rules`, `content_rules`, `meta_rules`, `size_rules` (plus
  `mass_delete_share`), fail-closed errors and finding dedup.
- `config.blood` / `config_load.blood` — `Config`, the three-layer YAML loader
  (`pkg/yaml`), the merge (scalars override, `match`/`allow`/`deny` append with
  `*_remove`, inline limits, layer restrictions, unknown-rule/key checks), rule
  compile with the limit declaration table and range checks, embedded
  `defaults.yaml`.
- `duration.blood` — Go `time.Duration` parsing (`60s`, `24h`, `1h30m`).
- `remote.blood` — remote classification + credential rules.
- `gitx.blood` — `ZeroOID`/`is_zero`, `EmptyTree`, `split_lines`, `shell_quote`,
  the `Git` struct with `run`/`line`/`lines`/`run_input` (stdin) over
  `std.sys.Process` (`needs { std.sys.Process }`, timeout, exit-code →
  `GitError`), `parse_git_version` and `check_git_version`.
- `delta.blood` — `parse_commit`, `ident_time`, `remote_oids`, `rev_input`,
  `old_line_count`, `hunk_start`, `diff_header_path`, `parse_raw`,
  `parse_numstat`, `peel`, `is_ancestor`, `merge_base`, `ref_kind`,
  `batch_check`, `batch_commits`, `diff_files`, `added_lines`, and `normalize`
  (the full delta construction, tested end-to-end against a real repo).
- `journal.blood` — `Entry`/`RefSHA`/`Update` types, the pure queries
  (`streak_active`, `yellow_count`, `push_count`, `last_push`, `open_approval`,
  `approval_lease`, `find_rejected`, `ambiguous_rejected_prefix`), and
  `entry_to_json`/`entry_from_json` (`std.json`).
- `pushguard.blood` — `rate`, `streak`, `admit`, `approval_sentence`,
  `forward_args` (never `--force`, `--force-with-lease` only for
  forwarded/allowed non-ff/tag-move/delete), and `remote_message`.
- `hook.blood` — `parse_updates`, the agent-facing message constants,
  `short_sha`, `missing_objects`.
- `bundle.blood` — `bundle_refs`, `abs_under`, `write_bundle` (red pushes stored
  as `git bundle`s).
- `human.blood` — `approve_entry`, `is_hex_sha`, `normalize_ref` (the human
  approval decision).
- `backupguard.blood` — `Defaults`/`Repo`, `valid_version`, `excluded`, and
  the pure YAML parsing of `defaults.yaml`/`backup.yaml`.
- `everref.blood` — `parse_everref_version`, `major_version`, `last_lines`,
  `truncate`, `tail_text`. `notify.blood` — `quote_commits` and the
  `Untrusted` types.
- `secret.blood` — `CONTENT-SECRET`: `run_program` (generic subprocess),
  `parse_leaks`, `secret_scan`, `secret_findings` — tested against real
  gitleaks 8.30.1.
- `backup_run.blood` — `want_branches`, `parse_protected`, `count_event`; the
  everref runner is tested against real git-everref v1.0.0.
- `limit.blood` — `LimitBuffer`/`TailBuffer`. `preflight.blood` —
  `check_rules`/`describe_gitleaks`. `gitx_remote.blood` — `parse_ls_remote`,
  `ssh_command`, `https_credential_helper`.

The full decision pipeline is wired end-to-end: `config` → `normalize` (real
git) → `evaluate` (incl. `CONTENT-SECRET`) → journal queries →
`rate`/`streak` → `admit` → `forward_args`, plus the Backup Guard's branch
selection and everref run.

## Not yet ported

- The `CONTENT-PAGES-SCRIPT` host lookups.
- `gitx.Remote` `ListRefs`/`FetchObjects` subprocess calls (the credential
  helpers and `parse_ls_remote` are ported).
- `internal/journal` `Append`/`Read` `flock` (read-modify-write instead).
- `internal/pushguard` `hook.Run` orchestration glue, `serve` (HTTP), `replay`,
  and `notify` command *running*.
- `internal/backupguard` `ensureBridge`/`preflight` orchestration.
- The two `cmd/` binaries.

## Findings

The full strengths-vs-friction writeup is in [`FINDINGS.md`](FINDINGS.md).
Highlights:

- `pkg/regex`'s `Matcher.matches` is a whole-input test, so git-warden's
  anchored patterns port 1:1; the built-in `defaults.yaml` patterns (including
  `(?i)`) all compile and match.
- `str` is always valid UTF-8, so the Go `CONTENT-BINARY` "not valid UTF-8"
  branch is unreachable here.
- The effect system models subprocess/filesystem capability directly
  (`needs { std.sys.Process }`, `needs { std.sys.Fs }`), and linear types force
  fail-closed cleanup.
- The cost is the `.clone()` tax, `view`/`move`/`mut` bookkeeping, verbose
  `fails { … }` sets, and the missing `io.Reader`/`io.Writer`/`exec.Cmd`
  idioms. Verdict: feasible, roughly an even trade for this I/O-bound program.
- Deviations: time is unix seconds (`i64`) rather than `time.Time`, and the
  journal JSON is not byte-compatible with Go's.
