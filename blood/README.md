# Blood rewrite of git-warden (experiment)

Issue #95 — an experiment to rewrite git-warden (Push Guard and Backup Guard)
in [Blood](https://github.com/anomalyco/blood), on the `experiment/blood`
branch. `main` stays untouched.

## Toolchain

- Blood `0.0.25` (linux-x86_64 release), plus `clang-16`/`lld-16` for native
  codegen (`BLOOD_CC`, `BLOOD_STD_STORE` set in the machine's `zz-dev-tools.sh`).
- Dependency: `pkg/regex` (`.Blood`, locked in `package.lock`).

Run `blood check` / `blood test` from this directory.

## What is ported so far

The Push Guard decision core — the deterministic rule engine that reads a
normalised push delta and emits findings:

- `src/color.blood` — `Color` (red/yellow/green), `worse`/rank.
- `src/types.blood` — `Kind`, `Commit`, `Line`, `FileChange`, `RefDelta`,
  `Delta`, `Finding`, `Result`, `verdict`, `short`.
- `src/rule.blood` — `Rule` and `fires`/`allowed`/`matches` over compiled
  `regex.Matcher`s (whole-input matching mirrors Go's `^(?:…)` anchoring).
- `src/config.blood` — `Config` (rules map + pages branch).
- `src/rules.blood` — `evaluate` and the rule steps: `ref_rules`, `path_rules`,
  `mode_rules`, `content_rules`, `meta_rules`, `size_rules` (plus
  `mass_delete_share`), with fail-closed errors and finding dedup.

## Not yet ported

- `CONTENT-SECRET` (gitleaks subprocess) and `CONTENT-PAGES-SCRIPT` (regex
  captures + host-in-tree lookups).
- `internal/config` YAML loading and the three-layer merge.
- `internal/gitx` (git subprocess wrapper), `internal/rules/delta.go`
  (Normalize: the git reads that produce a `Delta`), `internal/journal`,
  `internal/pushguard`, `internal/backupguard`, and the two `cmd/` binaries.

## Findings so far

- Blood has no regex in `std`, but `pkg/regex` is a pure-Blood engine whose
  `Matcher.matches` is a whole-input test, so the anchored rule patterns port
  1:1 (no `^(?:…)$` wrapper needed).
- `str` is always valid UTF-8, so the Go `CONTENT-BINARY` "not valid UTF-8"
  branch is unreachable here — a type-system verification benefit.
- Time is represented as unix seconds (`i64`) instead of `time.Duration`;
  finding messages print raw seconds rather than Go's `24h0m0s` format.
