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

The full decision pipeline is wired end-to-end: `config` → `normalize` (real
git) → `evaluate` → journal queries → `rate`/`streak` → `admit` →
`forward_args`.

## Not yet ported

- `internal/rules/secret.go` (`CONTENT-SECRET`, the gitleaks subprocess) and
  the `CONTENT-PAGES-SCRIPT` host lookups.
- `gitx.RunBounded`/`LimitBuffer`/`TailBuffer` (bounded output) and the
  `gitx.Remote` credential helpers.
- `internal/journal` `Append`/`Read` file I/O and `flock`.
- `internal/pushguard` `hook.Run` orchestration, `serve`, `human`, `replay`,
  `preflight`, `bundle`, and `notify` command running.
- `internal/backupguard` `preflight`, `bridge`, `run`.
- The two `cmd/` binaries.

## Findings so far

- Blood has no regex in `std`, but `pkg/regex`'s `Matcher.matches` is a
  whole-input test, so git-warden's anchored patterns port 1:1 with no
  `^(?:…)$` wrapper; the built-in `defaults.yaml` patterns (including `(?i)`)
  all compile and match correctly.
- `str` is always valid UTF-8, so the Go `CONTENT-BINARY` "not valid UTF-8"
  branch is unreachable here — a type-system verification benefit.
- The effect system models the subprocess capability directly: the git wrapper
  declares `needs { std.sys.Process }`, and config loading will need
  `std.sys.Fs`.
- Deviations, all documented in code: time is unix seconds (`i64`) rather than
  `time.Time`/`time.Duration` (so finding messages print raw seconds), and the
  journal's JSON encoding of colors/times is not yet byte-compatible with the
  Go journal.
