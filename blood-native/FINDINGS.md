# blood-native — findings

A fresh Blood implementation of git-warden's specs, written from
`docs/push-guard-spec.md` (REQ-PG-001…054) and `docs/backup-guard-spec.md`
(REQ-BG-001…118) by **12 parallel sub-agents** (one ticket each, sharing one
package), not by copying the Go code. The faithful Go→Blood port is
`blood-ported/`; this is the *native* take.

## Result

- **2,869 lines** of Blood (16 source files), **1,935 lines** of tests (14
  test files), **147 tests**, all green.
- End-to-end against real binaries: `git` (normalize/ref-kind), `gitleaks
  8.30.1` (CONTENT-SECRET), `git-everref v1.0.0` (backup run).
- `blood check` ≈ 10 ms; `blood test` (147 tests) ≈ a few seconds.

Coverage: the whole decision core (REF/PATH/MODE/CONTENT/META/SIZE +
CONTENT-SECRET rules), config loading, the git subprocess wrapper, journal
queries + RATE rules, delta normalization, pushguard decisions
(evaluate/verdict/admit/forward_args/parse_updates), and backup config + run.
Not covered (same as `blood-ported`): the HTTP `serve` layer, the hook's
`main()` glue, journal file I/O, the numeric limits REQ-PG-049…054, notify
command *running*, and the `cmd/` binaries.

## The claim under test: "fast build feedback is ideal for agents"

This is the finding the run was meant to check. Two data points:

1. **Me, porting `blood-ported` (~4k lines)**: iterated by trial-and-error.
   `blood check`/`blood test` are fast (sub-second to seconds) and the errors
   are precise — exact `file:line:col` plus an actionable hint ("pass `move`,
   or `.clone()`", "write the type annotation", "add `?` or handle with
   `catch`"). That made each mistake cheap to fix.

2. **Twelve fresh-context sub-agents** (this run), each handed a ticket, a
   curated `CONTEXT.md` (the ~10 Blood syntax/ownership facts that bite), and
   `blood-ported/` as a syntax reference. **12/12 tickets landed compiling, all
   147 tests pass.**

So the claim is **partly true, and over-stated**:

- **True:** fast, precise feedback genuinely helps agents, because agents work
  by trial-and-error and cheap iterations let them converge. Every sub-agent
  used `blood check`/`blood test` to drive their loop.
- **Over-stated:** fast feedback does not *teach* the language — but that is
  not a gap, because **the docs ship with the toolchain**: `blood guide` has 16
  topics (`language`, `ownership`, `effects`, `std`, `bytes`, `traps`, …), each
  reachable by `blood guide <topic>`. The ownership model *is* discoverable —
  just not from an error message. An agent can self-serve it: `blood guide
  ownership` then iterate with `blood check`. My `CONTEXT.md` was a **distilled
  shortcut** (the ~10 facts that bite, plus `blood-ported/` as working example
  code), not a requirement — the sub-agents *could* have run `blood guide`
  themselves; I pre-digested it so they wouldn't have to. So the honest
  picture is that Blood's learnability is genuinely good — in-toolchain docs
  **and** fast precise feedback **and** actionable error hints — and my first
  pass under-credited that. The one caveat that survives: the docs being
  present is not the same as the model being easy. `ownership` is a dense wall
  of rules (borrows, `move`/`mut`, the clone ladder, linear cleanup); an agent
  still has to internalise it, and no feedback speed removes that. The tooling
  is a real strength; the *model* is the hard part, and that is a language
  property, not a tooling gap.
- **The real frictions were coordination, not feedback speed:**
  1. **Shared package breaks isolation.** Each sub-agent ran `blood test` on
     the whole package, so another ticket's half-written file made their run
     "refuse". Two sub-agents worked around it (one copied to an isolated dir,
     one ignored a transient cross-file failure). Fast *per-file* feedback
     would help far more than fast *package* feedback.
  2. **Interface drift.** I wrote `EvalError` in a shared `error.blood`; the
     normalize ticket read `TICKETS.md` and defined `WardenError`. Two
     identical error types, fixed in one rename at integration. The contract
     has to be *exact* — fast feedback can't catch a semantic disagreement.

**Verdict:** fast build feedback is *necessary but not sufficient* for agent
productivity. It is a genuine advantage over slow toolchains, but "fast
feedback = ideal for agents" mistakes cheap *iterations* for easy *semantics*.
The binding constraints are the language's ownership/effect model (which needs
study — but the study material is in-toolchain via `blood guide`, so this is a
fair cost, not a gap) and the workflow's isolation (per-file checks, not one
shared package), in that order.

## Native vs. ported — what "write native Blood" changed

The sub-agents were told to satisfy the requirements, not mirror the Go shapes,
and the result is visibly different from `blood-ported`:

- **Flat rule functions.** Instead of one `rules.go` with an `eval`/`Acc`
  accumulator and a shared `check` helper, the rules are six independent
  `fn …_rules(cfg, d) -> Vec<Finding>` in their own files, and `evaluate`
  concatenates + dedups + sorts. Less plumbing, no accumulator threading.
- **One error type.** The port had `ConfigError`/`EvalError`/`GitError` plus
  std's; native collapsed the decision-core failures to a single `EvalError`
  (the typed-error verbosity finding was real — but one type reads better than
  four).
- **Dropped Go-only fields.** `Update.agent_old` (never trusted anyway,
  REQ-PG-045), `FileChange.old_blob`/`new_blob` (the size rule reads the
  already-computed `new_size`/`old_lines` instead of the raw oids).
- **`allowed` recomputed at forward time.** Instead of the rules recording an
  "allowed" map that `forward_args` consults, `forward_args` calls
  `allowed(rule(cfg, …), ref)` directly — the exemption check lives where it is
  used.

The interesting bit: the clone-reduction lessons from the second pass were
already baked in here (subjects borrowed, findings built by `move`, no
whole-struct clones), so the native version did **not** regress on the friction
the port hit — but it did not invent a new solution to it either. Ownership is
still ownership.

## Net

`blood-ported` answered "can it be ported faithfully, and at what cost";
`blood-native` answers "can it be written directly from the specs, and does that
change the cost". Both are feasible — 147 green tests, real binaries driven.
The honest differences: native Blood is less plumbing and fewer error types,
but the same ownership bookkeeping; and the thing that actually determines
whether an *agent* can build in Blood is curated context + isolated feedback,
not how fast `blood check` is.
