# Experiment: Rewriting `git-warden` in Rattle (#93)

This branch (`experiment/rattle`) explores rewriting `git-warden` (currently ~6,650 LOC of Go across Push Guard and Backup Guard) in [Rattle](https://github.com/anthropics/rattle), a Rust-like dependently-typed language with AnTT contracts and a self-hosted x86-64 Linux compiler.

> **Branching status:** All work lives exclusively on `experiment/rattle`. `main`, `AGENTS.md`, `docs/agents/*`, and `.github/workflows/*` are untouched.

---

## 1. Rattle Capabilities & Hard Constraints

Verified against `/workspace/rattle` and `/workspace/rattle-bin/rattle` (SHA-256 `f33002fbf311d44a0c1d4df229dbcbed5bdb06e401a992fb12f615fdc35747e0`):

### What works well
- **Native x86-64 Linux binaries:** Compiles and links `warden_core` + `git_warden_rattle` into a standalone x86-64 Linux ELF executable in under 1 second against prebuilt `std` artifacts (`stage5`).
- **Real machine-checked formal verification:** `rattle contracts`, `rattle theorem`, and `rattle typing` verify `#[total]` functions (termination, panic-freedom, overflow-freedom, memory safety, and functional `requires`/`ensures` postconditions written in AnTT).
- **Strong counterexamples:** When a security invariant is violated (tested by mutating `decide_verdict` to return `Green` on error), `rattle theorem` rejects the build and prints an exact counterexample (`known.if.value = Rattle.warden_core.types.Green`).
- **Rich core/std subset:** `std::fs`, `std::io`, `std::net` (TCP/UDP sockets), `std::env`, `std::collections`, `std::sync`, `std::thread`, `std::path`.

### Hard blockers for a 100% standalone Rattle rewrite of `git-warden`
1. **Cannot spawn subprocesses:** Documented in `rattle/docs/GUIDE.md` (§ *What is missing*): `std::process` only provides `exit`, `abort`, `id`, and `ExitCode`. There is no `Command`, and `std::os::linux` does not expose `fork`/`clone`/`execve`/`wait4`/`pipe`. Both guards fundamentally orchestrate external binaries:
   - Push Guard: `git` (`rev-list`, `diff-tree`, `cat-file`, `ls-remote`, `push --force-with-lease`, `http-backend`, `bundle`), `gitleaks`, `notify.command`.
   - Backup Guard: `git`, `git-everref`, `notify.command`.
2. **No package manager or third-party ecosystem:** No YAML parser (`defaults.yaml` / `warden.yaml`), no regex engine (`PATH-RED` / `PATH-YELLOW` patterns), no JSON serializer/deserializer (JSONL journals), and no HTTP/CGI server (`push-guard serve`).
3. **FFI breaks end-to-end verification:** Calling C/Rust foreign functions takes their contract as an axiom and no theorem covers the resulting executable; foreign code calling into Rattle requires `proved = False`.
4. **Platform & maturity limits:** Rattle targets `x86_64-linux` only (no glibc, no macOS/ARM64/Windows) and explicitly warns it is an unaudited research preview not intended for production deployment.

---

## 2. What Was Built on `experiment/rattle`

Following Rattle's design strengths, the security-critical deterministic decision core of both **Push Guard** and **Backup Guard** was rewritten in Rattle and split into two crates:

### Crate 1: `rattle/warden_core` (Formally Verified, `core`-only)
25 `#[total]` functions across 5 modules, verified end-to-end with AnTT specs (`specs/Lib.antt`) and proofs (`proofs/Lib.antt`, `proofs/Invariants.antt`):

| Module | Verified Security Properties |
| --- | --- |
| `src/verdict.rt` | `Color` lattice (`Green < Yellow < Red`), `combine_color` monotonicity & Red absorption, fail-closed `decide_verdict` (`REQ-PG-004`), `may_forward` (only Green), `may_disclose_rule_to_agent` (Red never leaks rule names, `REQ-PG-001`), `should_notify_human` (Yellow never alerts human, `REQ-PG-002`), `select_forward_mode` (plain `--force` unrepresentable; moved lease rejects, `REQ-PG-003`). |
| `src/ref_rules.rt` | `evaluate_ref_action` (`REF-DELETE`, `REF-NON-FF`, `REF-TAG-MOVE`, `REF-TAG-NEW`, `REF-NAMESPACE`), `check_ref_count` (`REF-COUNT`), `is_hex_byte`, `is_all_hex`, `is_valid_oid`, `is_zero_oid`, `starts_with_bytes` (with explicit `Invariants.antt` termination measure), `is_allowed_ref_namespace`, `classify_prefix_matches` (`REQ-PG-005` ambiguity). |
| `src/content_rules.rt` | `evaluate_mode_change` (`MODE-EXEC`, `MODE-SYMLINK`, `MODE-SUBMODULE`), `is_invisible_codepoint` & `check_invisible_char` (BiDi / Trojan Source / zero-width / tags, allowing leading UTF-8 BOM at line 1 offset 0, `REQ-PG-021`), `contains_nul_byte` (`REQ-PG-022`), `is_base64_byte`, `check_blob_runs` (`REQ-PG-023`). |
| `src/limits_rules.rt` | `check_size_limit` (`SIZE-LIMIT`), `check_size_large` (`SIZE-LARGE`), `check_mass_delete_file` (`SIZE-MASS-DELETE` with overflow-free `u64` precondition), `check_rate_limit` (`RATE-LIMIT`), `check_yellow_streak` (`RATE-YELLOW-STREAK`), `check_commit_timestamps` (`META-BACKDATED` / `META-FUTURE` with overflow-free bounds). |
| `src/backup_rules.rt` | `is_git_version_supported` (`>= 2.42`), `is_everref_version_compatible` (major-version match + fail-closed `dev` refusal), `classify_everref_exit` (only exit 0 is `BackupOk`), `backup_should_notify`, `is_credential_mode_too_open` (`mode & 0o077 != 0`), `is_safe_repo_name` (rejects empty, leading `.`, `/`, `\\`, control bytes). |

### Crate 2: `rattle/git_warden_rattle` (Native x86-64 Linux CLI + Self-Test Suite)
Depends on `std` + `warden_core`. Compiles to a native ELF executable (`/tmp/git-warden-rattle-build/git-warden-rattle`) with four subcommands:
- `self-test`: 45 native assertions covering Push Guard (`REQ-PG-001`..`037`) and Backup Guard rules.
- `parse-updates`: Parses Git `pre-receive` stdin lines (`<old> <new> <ref>`), enforces `REF-*` & `REF-COUNT`, fail-closed verdict, and red-message masking.
- `scan-content`: Scans stdin bytes for `CONTENT-BINARY`, `CONTENT-SCANNER-ALLOW`, `CONTENT-INVISIBLE` (UTF-8 BiDi/tag/zero-width), and `CONTENT-BLOB`.
- `backup-check`: Evaluates Backup Guard repo name, `git version`, `git-everref` version compatibility, credential permissions, and exit-code classification.

---

## 3. How to Verify, Build, and Test

```bash
# 1. Formally verify warden_core (contracts + theorem + typing, zero axioms):
./rattle/scripts/verify.sh

# 2. Compile warden_core + git_warden_rattle to native x86-64 Linux binary and run all 45 self-tests + CLI smoke tests:
./rattle/scripts/build-and-test.sh
```

---

## 4. Feasibility Matrix: Full `git-warden` vs. Rattle

| Component | Pure Verified Rattle? | Notes |
| --- | --- | --- |
| Verdict lattice, fail-closed admission, red-masking, lease selection | **Yes (done & proved)** | Ideal fit for Rattle; high-value invariants proved with minimal boilerplate. |
| Ref/OID/namespace, mode, invisible-char, blob, size, rate, timestamp rules | **Yes (done & proved)** | Overflow-freedom and panic-freedom checked automatically. |
| Backup Guard version, exit-code, permission, and repo-name safety | **Yes (done & proved)** | Clean `#[total]` contracts. |
| `PATH-RED` / `PATH-YELLOW` regex matching | **Not yet** | No regex library in Rattle stdlib; would need a custom matcher or FFI. |
| YAML config & JSONL journal parsing | **Not yet** | No YAML/JSON crates; would need hand-written parsers. |
| Spawning `git`, `gitleaks`, `git-everref`, `notify.command` | **Blocked** | Rattle `std::process` cannot spawn subprocesses (`fork`/`execve` absent). |
| HTTP server / `git-http-backend` CGI (`push-guard serve`) | **Blocked** | Requires HTTP server + CGI subprocess execution. |

---

## 5. Ergonomics & Recommendation

- **Ergonomics:** Writing Rattle code feels very close to Rust, and proving pure decision logic is surprisingly ergonomic: `for &b in slice` loops verify automatically, while `while` loops only need a 3-line termination measure in `proofs/Invariants.antt`. Arithmetic overflow checks (`+`, `*`) forced explicit safe bounds on `check_mass_delete_file` and `check_commit_timestamps`, which is a genuine safety win.
- **Recommendation:** A full drop-in replacement of Go `git-warden` in pure Rattle is **not feasible today** due to the lack of subprocess execution (`std::process::Command`) and Rattle's research-preview status (plus Linux x86-64 only). If Peter wants to take this experiment further, the practical architecture would be a **hybrid boundary**: keep the Go (or Rust) host shell for `git`/`gitleaks`/`everref`/HTTP/YAML orchestration, and optionally invoke a verified Rattle decision binary over stdin/stdout (avoiding unverified FFI) for the security-critical verdict/rule core — or keep this branch as a completed feasibility study.
