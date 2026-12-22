#!/usr/bin/env bash
set -euo pipefail

# Compiles warden_core and git_warden_rattle into a native x86-64 Linux binary
# using /workspace/rattle-bin/rattle and runs the native self-test + CLI smoke tests.

RATTLE="${RATTLE:-/workspace/rattle-bin/rattle}"
STAGE5="${STAGE5:-/workspace/rattle/rattle/build/stage5}"
REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
OUT_DIR="${OUT_DIR:-/tmp/git-warden-rattle-build}"
mkdir -p "$OUT_DIR"

LIBS="core,os,access,heap,global,alloc,std"

echo "[1/5] Compiling warden_core (.rti, .rtc, .bodies, .object)"
"$RATTLE" interface --library-crates "$LIBS" \
  --crate-name warden_core \
  --output "$OUT_DIR/warden_core.rti" \
  --codegen-output "$OUT_DIR/warden_core.rtc" \
  --interface "$STAGE5/core.interface" \
  --codegen-interface "$STAGE5/core.codegen-interface" \
  "$REPO_ROOT/rattle/warden_core/src/lib.rt"

"$RATTLE" bodies --library-crates "$LIBS" \
  --crate-name warden_core \
  --output "$OUT_DIR/warden_core.bodies" \
  --interface "$STAGE5/core.interface" \
  --codegen-interface "$STAGE5/core.codegen-interface" \
  "$REPO_ROOT/rattle/warden_core/src/lib.rt"

"$RATTLE" object --library-crates "$LIBS" \
  --crate-name warden_core \
  --output "$OUT_DIR/warden_core.object" \
  "$OUT_DIR/warden_core.bodies" \
  "$STAGE5/core.bodies"

echo "[2/5] Compiling git_warden_rattle (.bodies, .object)"
"$RATTLE" bodies --library-crates "$LIBS" \
  --crate-name git_warden_rattle \
  --output "$OUT_DIR/git_warden_rattle.bodies" \
  --interface "$STAGE5/core.interface" \
  --codegen-interface "$STAGE5/core.codegen-interface" \
  --interface "$STAGE5/std.interface" \
  --codegen-interface "$STAGE5/std.codegen-interface" \
  --interface "$OUT_DIR/warden_core.rti" \
  --codegen-interface "$OUT_DIR/warden_core.rtc" \
  "$REPO_ROOT/rattle/git_warden_rattle/src/main.rt"

"$RATTLE" object --library-crates "$LIBS" \
  --crate-name git_warden_rattle \
  --output "$OUT_DIR/git_warden_rattle.object" \
  "$OUT_DIR/git_warden_rattle.bodies" \
  "$STAGE5/core.bodies" "$STAGE5/os.bodies" "$STAGE5/access.bodies" \
  "$STAGE5/heap.bodies" "$STAGE5/global.bodies" "$STAGE5/alloc.bodies" \
  "$STAGE5/std.bodies" "$OUT_DIR/warden_core.bodies"

echo "[3/5] Linking native x86-64 Linux executable"
"$RATTLE" link --unproved --library-crates "$LIBS" \
  --crate-name git_warden_rattle \
  --output "$OUT_DIR/git-warden-rattle" \
  "$STAGE5/core.object" "$STAGE5/os.object" "$STAGE5/access.object" \
  "$STAGE5/heap.object" "$STAGE5/global.object" "$STAGE5/alloc.object" \
  "$STAGE5/std.object" "$OUT_DIR/warden_core.object" "$OUT_DIR/git_warden_rattle.object"

echo "[4/5] Running native self-test suite"
"$OUT_DIR/git-warden-rattle" self-test

echo "[5/5] Running CLI smoke tests"
# Green fast-forward push
printf '1111111111111111111111111111111111111111 2222222222222222222222222222222222222222 refs/heads/main\n' \
  | "$OUT_DIR/git-warden-rattle" parse-updates | grep -q '^verdict=green$'
# Red branch deletion (must reject and hide rule name)
! printf '1111111111111111111111111111111111111111 0000000000000000000000000000000000000000 refs/heads/main\n' \
  | "$OUT_DIR/git-warden-rattle" parse-updates > "$OUT_DIR/red.out"
grep -q '^verdict=red$' "$OUT_DIR/red.out"
! grep -q 'REF-DELETE' "$OUT_DIR/red.out"
# Yellow new tag (must reject and explain rule)
! printf '0000000000000000000000000000000000000000 1111111111111111111111111111111111111111 refs/tags/v1.0.0\n' \
  | "$OUT_DIR/git-warden-rattle" parse-updates > "$OUT_DIR/yellow.out"
grep -q '^verdict=yellow$' "$OUT_DIR/yellow.out"
grep -q 'REF-TAG-NEW' "$OUT_DIR/yellow.out"
# Content scan: Trojan Source RLO (U+202E = E2 80 AE) -> red without rule name
! printf 'let ok = "\xe2\x80\xae";\n' | "$OUT_DIR/git-warden-rattle" scan-content > "$OUT_DIR/rlo.out"
grep -q '^verdict=red$' "$OUT_DIR/rlo.out"
# Backup check: valid config
"$OUT_DIR/git-warden-rattle" backup-check git-warden "git version 2.47.3" "v1.2.0" "1.0.0" 384 0 | grep -q '^status=ok$'
# Backup check: dev build refused against release want
! "$OUT_DIR/git-warden-rattle" backup-check git-warden "git version 2.47.3" "dev" "1.0.0" 384 0 | grep -q '^status=ok$'

echo "ALL BUILD, SELF-TEST, AND CLI SMOKE TESTS PASSED!"
