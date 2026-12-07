#!/usr/bin/env bash
# Reproduce the course-objective coverage scenario end to end:
#   revised objectives (v2) vs stale activity/assessment identifiers,
#   strict id@version matching -> missing/extra/conflict, evidence gate,
#   shared-activity impact preview, local mock candidates, and the
#   teacher-exemption + revision-basis remediation loop.
set -euo pipefail

cd "$(dirname "$0")/.."

CC=(go run ./cmd/coursecover)
ART=artifacts
mkdir -p "$ART"

echo "==> [1/8] strict coverage matrix on the seeded (stale-identifier) data"
"${CC[@]}" matrix -dir data -out "$ART/coverage-matrix.json" > "$ART/matrix-stdout.txt"
sed -n '1,12p' "$ART/matrix-stdout.txt"

echo
echo "==> [2/8] legacy id-only matrix pins the false-completeness view (5/5)"
"${CC[@]}" matrix -dir data -mode id-only -out "$ART/coverage-matrix-naive.json" >/dev/null
python3 - <<'PY'
import json
r = json.load(open("artifacts/coverage-matrix-naive.json"))
covered = sum(1 for o in r["objectives"] if o["raw_status"] == "covered")
print(f"id-only matrix: {covered}/{len(r['objectives'])} objectives look covered (this is the false completeness)")
PY

echo
echo "==> [3/8] side-by-side matcher comparison"
"${CC[@]}" compare -dir data -out "$ART/comparison.json" | grep -E '^(✗|虚假完整)' || true

echo
echo "==> [4/8] shared-activity impact: ACT-07 references OBJ-04@v2 + OBJ-05@v1"
"${CC[@]}" impact -dir data -activity ACT-07 -from OBJ-05@v1 -to OBJ-05@v2 \
  -out "$ART/impact-act07.json" > "$ART/impact-stdout.txt"
sed -n '1,22p' "$ART/impact-stdout.txt"

echo
echo "==> [5/8] local deterministic mock produces activity candidates"
"${CC[@]}" mock candidates -dir data

echo
echo "==> [6/8] seed verify must be BLOCKED (exit 1): gaps/evidence/orphans remain"
set +e
"${CC[@]}" verify -dir data > "$ART/verify-seed.txt" 2>&1
seed_code=$?
set -e
echo "seed verify exit code = $seed_code (expected 1)"
test "$seed_code" -eq 1
grep -q "VERIFY_RESULT=BLOCKED" "$ART/verify-seed.txt"

echo
echo "==> [7/8] remediation loop on an isolated copy (seed data stays untouched)"
DEMO_DIR="$(mktemp -d)"
trap 'rm -rf "$DEMO_DIR"' EXIT
cp -r data "$DEMO_DIR/data"
DD="$DEMO_DIR/data"
"${CC[@]}" exempt add -dir "$DD" -objective OBJ-03 -teacher 陈默 \
  -reason "ACT-04 证据 2026-12 补录；ACT-03 旧版实验停开，缺口与冲突保留列示。" -basis REV-2026-03
"${CC[@]}" revise retarget -dir "$DD" -activity ACT-07 -from OBJ-05@v1 -to OBJ-05@v2 \
  -teacher 王衡 -basis "教研室复核：ACT-07 已覆盖 OBJ-05@v2 要求，共享的 OBJ-04@v2 与 ASM-07 证据一并复核无误。"
"${CC[@]}" revise retire -dir "$DD" -activity ACT-06 -teacher 周敏 \
  -basis "REV-2026-01 中 OBJ-06 已并入 OBJ-05，ACT-06 由 ACT-07 承接，退役留痕。"
"${CC[@]}" matrix -dir "$DD" -out "$ART/coverage-matrix-remediated.json" >/dev/null
set +e
"${CC[@]}" verify -dir "$DD" > "$ART/verify-remediated.txt" 2>&1
fixed_code=$?
set -e
echo "remediated verify exit code = $fixed_code (expected 0)"
test "$fixed_code" -eq 0
grep -q "VERIFY_RESULT=PASS" "$ART/verify-remediated.txt"
grep -q '"missing": 2' "$ART/coverage-matrix-remediated.json"
grep -q '"conflicts": 2' "$ART/coverage-matrix-remediated.json"
echo "raw gaps/conflicts are still present in the remediated report (exemptions never erase them)."

echo
echo "==> [8/8] Go test suite"
go test ./...

echo
echo "Demo complete. Artifacts under artifacts/:"
ls -1 "$ART"
