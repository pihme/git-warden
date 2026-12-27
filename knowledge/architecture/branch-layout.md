---
type: Reference
title: Branch layout
description: main is the source of truth; experiment/blood is the Blood experiment.
generated: { by: agent/cli, at: "2026-12-27T13:05:03Z" }
status: stable
---

`main` is the source of truth and must stay untouched by the experiment. `experiment/blood` carries the Blood rewrite (`blood-ported/` and `blood-native/`). Do not merge `experiment/blood` into `main`.
