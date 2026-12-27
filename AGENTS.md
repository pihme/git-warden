# AGENTS.md

This file is for the coding agent working in this repo. Read it at the start of a session.

## What this repo is

**Git Warden** puts guard posts between AI agents and their Git remote. This monorepo holds both guard posts: the **Push Guard** (`cmd/push-guard`): agents push to it, it checks every push with deterministic rules and forwards only green pushes to the real remote; and the **Backup Guard** (`cmd/backup-guard`): on a timer it runs git-everref to keep an append-only backup of every branch and tag. `SPEC.md` is the one authoritative document: design, decisions, risks R1–R22 and coverage. Reference, the same structure for both guards: `docs/push-guard.md` (Push Guard configuration and operation), `docs/push-guard-rules.md` (rule reasoning), `docs/push-guard-spec.md` (Push Guard requirements), `docs/backup-guard.md` (Backup Guard configuration and operation), `docs/backup-guard-spec.md` (Backup Guard requirements). User docs: `README.md`.

License: **PolyForm Noncommercial 1.0.0** (`LICENSE`). Source-available, not OSI Open Source. Do not relicense to Apache/MIT/GPL.

## How to work here

- Reference environment: `nix/reference-env` is Go. `nix/git-tools` adds git and OpenSSH. `nix/scanners` adds the pinned gitleaks and git-everref and includes the other two: `nix develop ./nix/scanners -c go test ./...`. The root `flake.nix` is the package users install. sshd's privilege-separation account is a host user (`id sshd`), not a package in the shell. The root `flake.lock` and each `flake.lock` under `nix/` are committed. Dependabot bumps `nix/reference-env/flake.lock` as `fix(deps):` and the root, `nix/git-tools` and `nix/scanners` locks together as `chore(deps):` (see `.github/dependabot.yml`). `nix/reference-env/flake.lock` is a release input: CI builds the release binaries inside `nix/reference-env` with its Go toolchain, so it is a release path and its bump cuts a patch release. Nix (capitalized) is the Nix package manager, not the German word "nix" ("nothing"): in repos with this reference environment, install and use Nix on the machine for local builds and tests. Downloading the environment's derivations into `/nix/store` via `nix develop` is expected and wanted for these local builds and tests. `-c` takes a single executable, so use `bash -c '...'` for shell syntax.
Go 1.24 (`go.mod`), one runtime dependency (`gopkg.in/yaml.v3`) and one test-only dependency (`pgregory.net/rapid`, behind `//go:build fuzz`). At runtime: `git` 2.42+, `gitleaks` 8.x (Push Guard, if `CONTENT-SECRET` is enabled, the default) and `git-everref` v1.0.0 (Backup Guard). Both external programs are prerequisites on the host; nothing in Git Warden downloads them at runtime (`scripts/install-everref.sh` is an optional, pinned installer).

- `cmd/push-guard/`: the binary (subcommands `serve`, `pre-receive`, `approve`, `reset-streak`, `check-config`, `replay`, `version`) and the end-to-end tests.
- `internal/config/`: three config layers and merge; `defaults.yaml` holds the built-in rule defaults (embedded).
- `internal/gitx/`: git subprocess wrapper with timeouts, env passthrough and per-remote credentials.
- `internal/rules/`: the decision core: delta normalisation, all deterministic rules, verdict. No platform knowledge.
- `internal/journal/`: append-only `push.jsonl` and the queries on it (approvals, streak, rate).
- `internal/pushguard/`: pre-receive hook, forwarding, pending bundles, notify, human commands, serve, replay.
- `cmd/backup-guard/`: the Backup Guard binary (subcommands `run`, `check-config`, `version`).
- `internal/backupguard/`: Backup Guard configuration, preflight, bridge and backup setup, branch selection, everref runner, `backup.jsonl`, notify.
- `internal/testutil/`: helpers for tests with real temporary Git repos.
- `examples/warden/`: example Push Guard configuration for this repository (placeholder credential paths; `REF-NAMESPACE` denies `refs/heads/main`); `examples/backup/`: example Backup Guard configuration for this repository, and systemd units.
- `scripts/install-everref.sh`: optional installer for the pinned git-everref release (SHA-256 checked).
- `Dockerfile` (+ `.dockerignore`): one image with both binaries and git, gitleaks 8.30.1 and git-everref v1.0.0, pinned and SHA-256 checked at build time. `flake.nix` (+ `flake.lock`): package (both binaries, runs `go test ./...`) and dev shell with the same pinned gitleaks and git-everref. Keep the gitleaks and everref pins equal in CI, the Dockerfile, `flake.nix`, `nix/scanners/flake.nix` and `scripts/install-everref.sh`.
- `docs/`: configuration and operation of each guard (`push-guard.md`, `backup-guard.md`, same structure), settings both guards share (`configuration.md`), credential rights (`credentials.md`), install (`install.md`), Backup Guard requirements (`backup-guard-spec.md`), Push Guard requirements (`push-guard-spec.md`), Push Guard rule reasoning; `docs/agents/` holds the agent working docs.
- There are exactly two guard posts.

Invariants that must not break:

- **Fail closed.** Any error, timeout or missing input (scanner, remote, object) rejects the push with `internal error, try again later`. Never forward on doubt. `serve` runs the preflight (configuration, repos, an enabled rule, git 2.42+, gitleaks 8.x where `CONTENT-SECRET` is on) and refuses to start on any problem; the hook repeats its per-repo part on every push. The Backup Guard fails its run (exit 1, warning) when git-everref is missing or any step fails; it never reports a backup that didn't happen.
- **Red stays silent.** A red rejection says only `rejected: waiting for a human (push <id>)`; no rule IDs, paths or reasons reach the agent. Yellow names rule, ref, path, line and why.
- **Forward exactly the checked SHAs**, never `--force`; `--force-with-lease` only for refs whose `REF-NON-FF` / `REF-TAG-MOVE` / `REF-DELETE` was explicitly allowed or whose SHA a human approved.
- **The remote's state is read fresh** for every push; the agent's old-oid is never trusted.
- **Nothing in the pushed repo configures the guard** (scanner config, exceptions, attributes). Configuration lives on the wall only.
- **Credentials stay file references:** never in YAML, logs, journal, command lines or agent output.
- Patterns are anchored (`^(?:…)$`); lists are appended across layers, removed only by exact `*_remove`.
- **No runtime downloads.** gitleaks and git-everref are found on `PATH` or at the configured path, never fetched, updated or built by a guard. Pinned provisioning (CI, the Dockerfile, the flake, the install script) is the only place they are downloaded.
- **The Backup Guard never removes a protection or writes to the backup itself;** only everref writes there, and only creates and fast-forwards. It never passes `--trigger` or `--schedule` to everref.

Tests cover the config merge, every rule against real temporary repos, the journal queries, and end to end: a bare remote, the guard repo with the compiled binary as hook. The suite creates that repo in-process (`EnsureRepo`, then `Sync`) and drives the hook with a file-path push; that is how the tests reach the hook, not a supported agent path. One test pushes over HTTP through `serve` and fetches again after the remote moves without going through the guard, including the new file, a moved tag, the default branch and a following push. The secret-scan tests skip without `gitleaks` on `PATH`; CI installs a pinned, checksum-verified gitleaks and sets `GITLEAKS_REQUIRED=1`, which turns that skip into a failure. `TestLiveRemote` pushes to a real HTTPS remote and only runs in CI's `live` job (or with `WARDEN_LIVE_REMOTE` and `WARDEN_LIVE_TOKEN_FILE` set); it must only ever touch its own `testrun-*` branch. `TestSSHRemote` starts a throwaway `sshd` as the current user on a free local port and uses it as the upstream remote the guard forwards to; CI sets `SSH_REQUIRED=1`. The Backup Guard tests use a stand-in everref script, and its end-to-end tests run the real `git-everref` against a local remote; they skip without it, and CI installs it with `scripts/install-everref.sh` and sets `EVERREF_REQUIRED=1`.

- Tests: `go test ./...` must pass before anything lands on `main`. Tests stay offline: no real accounts, tokens or live services, except the env-gated `TestLiveRemote`.
- CI records statement coverage (`-coverprofile`, no fail threshold) and uploads `coverage.out` as a workflow artifact.
- Release paths (only commits touching them can cut a release) are listed in `.github/release.json`.

## Shared rules

### Commits and changes

- [Conventional Commits](https://www.conventionalcommits.org/) for every commit: `feat:`, `fix:`, `perf:`, `docs:`, `test:`, `refactor:`, `chore:`, `ci:`, `build:`, optional scope, `!` for breaking changes.
- **Trivial changes go straight to `main`:** typos, small docs fixes, obvious small bugs, housekeeping. Keep commits small and focused; pull before you commit, CI pushes release commits to `main`.
- **Non-trivial findings become GitHub issues** (with the matching issue form): bugs you do not fix right away, design questions, anything that needs a decision. Do not hide them in a commit.
- **Never force-push** or rewrite pushed history; do not delete tags.
- **No comments, reviews, label changes, closes or merges on other people's issues and PRs** unless the maintainer asked for it in the session. Exception: Dependabot PRs (see below). Opening issues for your own findings and closing them with your own commits (`Closes #n`) is fine.
- **Never write the skip-CI token** (the word `skip` and `ci` in square brackets, or any of its variants) in a commit message, not even quoted or explained: GitHub then skips CI for that push and no release is cut. Only `release.py` puts it in its own release commits.

### Verify before claiming

- Run the command and cite its actual output; do not infer a result from reading code. For a bug fix, check that the test fails without the fix. State explicitly what could not be verified instead of implying it passed.
- After any push, run `git rev-list --count origin/<branch>..HEAD` and report the branch as pushed only when it prints `0`.
- Before `git reset --hard` or `git rebase`, record `git rev-parse HEAD`, so committed work is not lost.

### Versions and releases

- SemVer, **one umbrella version for all of Git Warden**: tag `vX.Y.Z`, one GitHub Release that carries every binary (`push-guard` and `backup-guard`). No per-binary tags.
- `feat:` bumps minor, `fix:`/`perf:` patch, `feat!:`/`fix!:` or a `BREAKING CHANGE:` footer major. **Before 1.0.0 a breaking change bumps the minor version** (0.3.x to 0.4.0, never to 1.0.0). Reaching 1.0.0 is a deliberate decision by the maintainer, not a side effect.
- `docs:`, `test:`, `refactor:`, `chore:`, `ci:`, `build:` never bump. A commit only counts when it touches a release path.
- **Release 1.0** (or any chosen version): an empty commit with the footer `Release-As: 1.0.0`, e.g. `git commit --allow-empty -m "chore: release 1.0" -m "Release-As: 1.0.0"`. It releases by itself, regardless of type or paths; upwards only (at or below the current version it is ignored with a warning); several footers: the highest wins. Only use it when the maintainer decided the version.
- After CI passes on a push to `main`, `.github/scripts/release.py` computes the version, updates the version file if there is one (commit `chore(release): …` by github-actions), creates the GitHub Release with notes and attaches the build. **Never tag, bump versions or create releases by hand.**

### Dependabot

- Commit prefixes (set in `.github/dependabot.yml`): runtime dependencies, shipped Docker base images and the Nix locks that are release inputs `fix(deps):` (patch release), dev dependencies `chore(deps-dev):`, GitHub Actions `ci(deps):`, images that are not shipped (examples, tests) and other Nix locks `chore(deps):`.
- **Never turn a dependency update into `feat!:`** or reword its title. A major dependency update is still `fix(deps)` / `chore(deps-dev)`. If it forces a breaking change on users (for example a new minimum runtime), that is a separate, deliberate commit after the maintainer decides.
- A `gomod` update changes `go.sum`, which needs a new `vendorHash` in `flake.nix`; the `nix` CI job fails and prints the value. Pushing that one-line `vendorHash` fix to the Dependabot branch is the one quick fix allowed by the quick-fix rule in `docs/agents/team.md`. If CI is still red after it, do not try the next fix silently: report it to the coordination role first (not the owner) or open a PR with the root-cause fix.
- Never merge a Dependabot PR on green CI alone. Dependabot PRs arrive with `ready-for-maintainer` (set by `.github/dependabot.yml`); Maintainer reviews the content and sets `ready-for-qa`; QA merges (squash, keep the Dependabot title). Decisions go to the owner with `ready-for-human`.
- No Dependabot PRs are handed on during a release. Release PRs from 1.0.0 on are merged only by the owner. Details: `docs/agents/team.md`.

### Secrets

- Never commit, print, log or paste tokens, API keys, credentials, `.env` files, session files or real service responses: not in code, tests, fixtures, issues, PRs or commit messages. Use synthetic fixtures.
- Security problems are reported privately (`SECURITY.md`). Do not discuss an unfixed vulnerability in a public issue.

### Contributions

- Outside pull requests are not accepted (see `CONTRIBUTING.md`); issues are.
- `CONTRIBUTING.md` holds **only content for outside people**: license, how to report, how to build and test. Internal working rules (this file) never go there.

### Website

- Site: <https://pihme.github.io/git-warden/>, generated onto the `gh-pages` branch from outside this repo. Do not edit `gh-pages` by hand and never merge it into `main`.
- The repo description is the site tagline; change them together. Writing style rules for the site live with the site generator, not in this repo.

## Do not invent

- **No AI anywhere.** No AI judge, reviewer or LLM call in any guard post; decisions are deterministic rules. No third guard post (no PR or merge check).
- **No own Backup Guard backup format.** Recording, the ref layout and restore are git-everref's (pinned); `backup-guard` only prepares and drives it. Gaps go upstream as issues/PRs (only when the maintainer asks for it), not into a parallel implementation here.
- **No platform API in the Push Guard or the core.** Plain Git only; no GitHub/GitLab clients, no rules for protected branches (the remote's job).
- **No author/committer identity rules**; agent identity comes from the push credential.
- **No signature verification on the wall** (`META-UNSIGNED` checks presence only).
- **No `refs/warden/pending`**: red pushes are stored as bundles (quarantine objects vanish, refs can't be written there).
- **No registry or network checks** during a push (R17, slopsquatting, comes later as its own rule source), and no trufflehog for now.
- **No database:** the Push Guard has `push.jsonl` plus Git, the Backup Guard `backup.jsonl` plus the backup repos.
- **No approvals through GitHub issues or the agent's channel**; humans act on the wall host.
- Don't rename the binaries to `git-warden` (the name is taken on npm, PyPI and crates.io).

## Agent skills

### Issue tracker

GitHub issues in `pihme/git-warden`, via `gh`. See `docs/agents/issue-tracker.md`.

### Triage labels

Labels: `needs-triage`, `needs-info`, `needs-input`, `ready-for-maintainer`, `ready-for-development`, `ready-for-qa`, `ready-for-human`, `wontfix`, plus `bug` / `enhancement`. `ready-for-maintainer` is for Maintainer (website, docs fixes, smaller changes), `ready-for-development` is for Developer (larger feature and code work), and `ready-for-qa` is for QA. Team roles, labels, handover, merging and release mode: `docs/agents/team.md` (same in every repo; change it in presets first). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: design and decisions in `SPEC.md`, optional root `GLOSSARY.md`. See `docs/agents/domain.md`.

<!-- BEGIN OKF AGENT MEMORY -->
---

## 🧠 Persistent Project Memory (OKF v0.3)

> Powered by [OKF Agent Memory](https://github.com/okf-memory/okf-agent-memory) — Open Knowledge Format (OKF) v0.3 persistent project memory for AI agents.

### 1. Behavioral Invariants & Constraints (RFC 2119)
- MUST execute `okf_search(query=keywords, limit=3)` before proposing architecture, new dependencies, or substantial code changes.
- NEVER scan `knowledge/` via `list_dir`, `grep_search`, `find`, or raw file readers.
- NEVER forge human verification (`verified:` is human-only; declare `generated: { by: "<actor>", at: "<iso-time>" }`).
- PREFER native `okf_*` MCP tools OVER CLI fallback commands.

### 2. Guard Clauses & Scope Governance
- ON edit(@path/):
    IF first_visit(@path/) => okf_search(for_path=@path/)
    IF governance == "hold" => STOP("Subsystem frozen by governance. Request explicit human confirmation.")
    IF governance == "constraint" => MUST adhere to all listed invariants
    IF governance == "context" => proceed with awareness
- ON user_query(architecture | requirements | conventions | domain_facts):
    okf_search(query=keywords, limit=3) => evaluate summary description
    IF relevant => okf_show(concept_id) ONLY on demand
    IF updating_existing_concept => PREFER okf_update OVER okf_create

### 3. Completion Pipeline (Sequential Assertion Gates)
1. IF arch_decisions_made => MUST okf_create(architecture/*, type="decision", title=..., desc=...)
2. IF requirements_discovered => MUST okf_update(concept_id)
3. IF concepts_mutated => MUST sync(knowledge/log.md, knowledge/index.md)
4. ASSERT(okf_validate(strict=true, drift=true) == {errors: 0, warnings: 0}, ELSE=fix_before_exit)
<!-- END OKF AGENT MEMORY -->
