---
type: Decision
title: "Blood rewrite is feasible, not clearly better"
description: "Experiment #95 concluded: a Blood rewrite is feasible but a roughly even trade for this I/O-bound guard."
tags: [experiment, blood, language]
generated: { by: agent/cli, at: "2026-12-27T13:05:03Z" }
status: stable
stale_after: 2027-06-25
---

Two Blood implementations live on the `experiment/blood` branch (never merged to `main`): `blood-ported/` (a faithful Go→Blood port) and `blood-native/` (written from the specs by 12 parallel agents, 147 tests). The verdict is in each folder's `FINDINGS.md`: Blood's effects/ownership cost real ceremony (the clone tax, view/move/mut bookkeeping, verbose error sets, no `io.Reader`/`io.Writer`), and its learnability is genuinely good (`blood guide` in-toolchain plus fast `blood check`/`blood test`), but for a program whose job is "run a subprocess, read text, apply string rules, fail closed", Go remains the better fit by a narrow margin. Issue #95 is closed.
