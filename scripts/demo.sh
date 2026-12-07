#!/usr/bin/env bash
# Reproducible demo of the cross-source join row-count auditor.
# Uses only the Go 1.24 standard library (module declares go 1.24).
set -u

ROOT="${1:-$(dirname "$0")/../demo}"
BIN="$(dirname "$0")/../.cache/joinaudit"

mkdir -p "$(dirname "$BIN")"
go build -o "$BIN" "$(dirname "$0")/.."

echo "== 1. generate local mock (duplicate + empty keys injected) =="
"$BIN" init --root "$ROOT"

echo
echo "== 2. key profiles =="
"$BIN" profile --root "$ROOT" --source left_orders
"$BIN" profile --root "$ROOT" --source right_customers

echo
echo "== 3. baseline left join as analyst -> PROCEED =="
"$BIN" run --root "$ROOT" --left left_orders --right right_customers --role analyst

echo
echo "== 4. traceability verification of mapping samples =="
"$BIN" verify --root "$ROOT" --join left_orders__right_customers__left

echo
echo "== 5. tighten multiplier cap to 1.10 -> HELD, downstream paused (exit 3) =="
set +e
"$BIN" run --root "$ROOT" --left left_orders --right right_customers \
  --role analyst --cap 1.10
held_code=$?
set -e
echo "guard exit code: $held_code"

echo
echo "== 6. record manual approval: accepted multiplier + rationale + reviewer =="
"$BIN" approve --root "$ROOT" \
  --join left_orders__right_customers__left \
  --multiplier 1.20 \
  --reason "finance reconciled Beta/Cyan 2x2 fanout; duplicated rows intentionally billed" \
  --reviewer "risk:m.chen"

echo
echo "== 7. rerun with the same cap -> RELEASED_WITH_APPROVAL =="
"$BIN" run --root "$ROOT" --left left_orders --right right_customers \
  --role analyst --cap 1.10

echo
echo "== 8. guest role shows field-level redaction on both sources =="
"$BIN" run --root "$ROOT" --left left_orders --right right_customers --role guest
grep -m2 'REDACTED' "$ROOT/out/released/left_orders__right_customers__left/joined_rows.json"

echo
echo "== 9. inner join profile (unmatched and empty rows excluded) =="
"$BIN" run --root "$ROOT" --left left_orders --right right_customers \
  --role analyst --mode inner
