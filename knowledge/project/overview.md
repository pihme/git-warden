---
type: Overview
title: git-warden
description: Two guard posts that check and forward/backup agent Git pushes with deterministic rules.
tags: [core, architecture]
generated: { by: agent/cli, at: "2026-12-27T13:02:42Z" }
status: stable
---

Git Warden puts guard posts between AI agents and their Git remote: the **Push Guard** (checks every push with deterministic rules, forwards only green ones) and the **Backup Guard** (runs git-everref to keep an append-only backup of every branch/tag). Key invariants: fail closed (never forward on doubt), red stays silent, forward exactly the checked SHAs, no runtime downloads, no AI in any guard post.
