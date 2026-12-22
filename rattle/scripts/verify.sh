#!/usr/bin/env bash
set -euo pipefail

# Formally verifies rattle/warden_core using /workspace/rattle-bin/rattle:
#   1. Checks Rattle logic (cached in CACHE_DIR/checked-logic)
#   2. Checks core.contracts (cached in CACHE_DIR/core.contracts)
#   3. Runs warden_core: interface, codegen-interface, contracts, theorem, typing

RATTLE="${RATTLE:-/workspace/rattle-bin/rattle}"
RATTLE_REPO="${RATTLE_REPO:-/workspace/rattle/rattle}"
STAGE5="${STAGE5:-$RATTLE_REPO/build/stage5}"
CACHE_DIR="${CACHE_DIR:-/tmp/rattle-proof-cache}"
REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
CORE_CRATE="$REPO_ROOT/rattle/warden_core"
OUT_DIR="${OUT_DIR:-/tmp/git-warden-rattle-verify}"

mkdir -p "$CACHE_DIR" "$OUT_DIR"

# Build --logic arguments from logic.hashes (creating logic & core.contracts if missing)
if [ ! -f "$CACHE_DIR/logic.hashes" ] || [ ! -d "$CACHE_DIR/checked-logic" ]; then
  echo "error: logic cache missing at $CACHE_DIR; run rattle logic first" >&2
  exit 1
fi
if [ ! -f "$CACHE_DIR/core.contracts" ]; then
  echo "error: core.contracts cache missing at $CACHE_DIR; run core contracts first" >&2
  exit 1
fi

LOGIC_ARGS=()
while read -r name _hash; do
  case "$name" in
    std) dir="../antt/lib" ;;
    native) dir="../antt/lib/native" ;;
    collections) dir="../antt/port/collections" ;;
    seplogic) dir="../antt/port/seplogic" ;;
    reals) dir="../antt/lib/reals" ;;
    text) dir="../antt/lib/native-text" ;;
    RattleIntegers) dir="logic/semantics/integers" ;;
    RattleTrees) dir="logic/semantics/trees" ;;
    RattleIeee) dir="logic/semantics/ieee" ;;
    RattleLanguage) dir="logic/semantics/language" ;;
    RattleTypeCheck) dir="logic/guarantees/typecheck" ;;
    RattleMemory) dir="logic/semantics/memory" ;;
    RattleDenotation) dir="logic/semantics/denotation" ;;
    RattleMachine) dir="logic/semantics/machine" ;;
    RattleGuarantees) dir="logic/guarantees" ;;
    RattleLinuxInputs) dir="logic/linux/inputs" ;;
    RattleAssembly) dir="logic/assembly" ;;
    RattleRoutines) dir="logic/routines" ;;
    RattleCallTable) dir="build/call-table" ;;
    RattleLinux) dir="logic/linux/calls" ;;
    RattleAssertions) dir="logic/assertions" ;;
    RattleTriples) dir="logic/triples" ;;
    RattleOwnership) dir="logic/ownership" ;;
    RattleSpecs) dir="logic/specs" ;;
    RattleLinuxSignatures) dir="logic/linux/signatures" ;;
    RattleDescriptions) dir="logic/descriptions" ;;
    RattleGenerated) dir="logic/generated" ;;
    RattleSep) dir="logic/sep" ;;
    RattleTypes) dir="logic/types" ;;
    RattleContracts) dir="logic/contracts" ;;
    RattleStatements) dir="logic/statements" ;;
    RattleCoroutines) dir="logic/coroutines" ;;
    RattleTyping) dir="logic/typing" ;;
    RattleFutures) dir="logic/futures" ;;
    RattleGlue) dir="logic/glue" ;;
    RattleFloats) dir="logic/floats" ;;
    RattleForeign) dir="logic/foreign" ;;
    RattleSwapping) dir="logic/swapping" ;;
    RattleChecker) dir="logic/checker" ;;
    RattleLinuxDescriptors) dir="logic/linux/descriptors" ;;
    RattleReordering) dir="logic/reordering" ;;
    *) echo "unknown logic library: $name" >&2; exit 1 ;;
  esac
  LOGIC_ARGS+=(--logic "$name=$RATTLE_REPO/$dir/src")
done < "$CACHE_DIR/logic.hashes"

echo "[1/5] warden_core.rti + codegen-interface"
"$RATTLE" interface --crate-name warden_core --library-crates core   --output "$OUT_DIR/warden_core.rti"   --codegen-output "$OUT_DIR/warden_core.rtc"   --interface "$STAGE5/core.interface"   --codegen-interface "$STAGE5/core.codegen-interface"   "$CORE_CRATE/src/lib.rt"

echo "[2/5] warden_core contracts"
rm -rf "$OUT_DIR/warden_core.contracts.cache"
"$RATTLE" contracts --crate-name warden_core --library-crates core   --output "$OUT_DIR/warden_core.contracts"   --threads 4   --checked-logic "$CACHE_DIR/checked-logic"   --logic-hashes "$CACHE_DIR/logic.hashes"   "${LOGIC_ARGS[@]}"   --interface "$STAGE5/core.interface"   --codegen-interface "$STAGE5/core.codegen-interface"   --contracts "$CACHE_DIR/core.contracts"   --antt "Lib.antt=$CORE_CRATE/specs/Lib.antt"   --untracked "$CORE_CRATE/src/lib.rt"

echo "[3/5] warden_core theorem (proving all contracts & totality)"
rm -rf "$OUT_DIR/warden_core.theorem.cache"
"$RATTLE" theorem --crate-name warden_core   --output "$OUT_DIR/warden_core.theorem"   --threads 4   --checked-logic "$CACHE_DIR/checked-logic"   --logic-hashes "$CACHE_DIR/logic.hashes"   "${LOGIC_ARGS[@]}"   --interface "$STAGE5/core.interface"   --codegen-interface "$STAGE5/core.codegen-interface"   --contracts "$CACHE_DIR/core.contracts"   --contracts "$OUT_DIR/warden_core.contracts"   --antt "Lib.antt=$CORE_CRATE/proofs/Lib.antt" --antt "Invariants.antt=$CORE_CRATE/proofs/Invariants.antt"   --untracked "$CORE_CRATE/src/lib.rt"

echo "[4/5] warden_core typing (MIR typecheck & static init)"
rm -rf "$OUT_DIR/warden_core.typing.cache"
"$RATTLE" typing --crate-name warden_core   --output "$OUT_DIR/warden_core.typing"   --threads 4   --checked-logic "$CACHE_DIR/checked-logic"   --logic-hashes "$CACHE_DIR/logic.hashes"   "${LOGIC_ARGS[@]}"   --contracts "$CACHE_DIR/core.contracts"   "$OUT_DIR/warden_core.theorem"

echo "[5/5] PASS: warden_core formally verified (contracts + theorem + typing)!"
