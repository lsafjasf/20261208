#!/usr/bin/env bash
# 确定性回放 uid4-0056 的标准处置剧情（固定 -now，便于与 artifacts/ 转录逐字节比对）。
# 用法: replay-scenario.sh <groupdep 二进制> <输出目录>
# 输出目录下会生成 data/（JSON 台账）、artifacts/（按步骤命名的转录）、cap/（每步 stdout/stderr/退出码）。
set -u
BIN="$1"
OUT="$2"
NOW="2026-12-08T02:20:04+08:00"
mkdir -p "$OUT/cap" "$OUT/artifacts" "$OUT/data"
cd "$OUT" || exit 2

run() { # name, then command args (路径均相对 OUT)
  local name="$1"; shift
  "$BIN" "$@" >"cap/$name.out" 2>"cap/$name.err"
  echo $? >"cap/$name.exit"
}

run 01-seed          seed        -dir data -now "$NOW"
run 02-impact        impact      -dir data -now "$NOW" -student m-zhao -out artifacts/impact.json
cp cap/02-impact.out artifacts/impact-stdout.txt
run 03-withdraw      withdraw    -dir data -now "$NOW" -student m-zhao
cp cap/03-withdraw.out artifacts/withdraw.txt
run 04-verify-seed   verify      -dir data -now "$NOW"
cp cap/04-verify-seed.out artifacts/verify-seed.txt
run 05-keep          resolve     -dir data -now "$NOW" keep DI-T-01-OWN DI-T-02-DEP-T-01 DI-T-03-DEP-T-02 DI-N-03-REF-N-02 DI-N-03-REF-T-02 DI-N-03-ACL
cp cap/05-keep.out artifacts/resolve-keep.txt
run 06-archive       resolve     -dir data -now "$NOW" archive DI-N-01-OWN
cp cap/06-archive.out artifacts/resolve-archive.txt
run 07-transfer-t02  resolve     -dir data -now "$NOW" transfer DI-T-02-OWN -to m-li -key demo-t02-to-li
cp cap/07-transfer-t02.out artifacts/transfer-t02-first.txt
run 08-transfer-t02-dup resolve -dir data -now "$NOW" transfer DI-T-02-OWN -to m-li -key demo-t02-to-li
cp cap/08-transfer-t02-dup.out artifacts/transfer-t02-duplicate.txt
run 09-check-li-view check       -dir data -now "$NOW" view task:T-02 -as m-li
cp cap/09-check-li-view.out artifacts/check-li-view.txt
run 10-deny-li-complete check    -dir data -now "$NOW" complete task:T-02 -as m-li
cp cap/10-deny-li-complete.err artifacts/deny-li-complete.txt
run 11-transfer-n02  resolve     -dir data -now "$NOW" transfer DI-N-02-OWN -to m-chen
cp cap/11-transfer-n02.out artifacts/transfer-n02.txt
run 12-check-chen-view check     -dir data -now "$NOW" view note:N-02 -as m-chen
cp cap/12-check-chen-view.out artifacts/check-chen-view.txt
run 13-deny-chen-edit check      -dir data -now "$NOW" edit note:N-02 -as m-chen
cp cap/13-deny-chen-edit.err artifacts/deny-chen-edit.txt
run 14-verify-pending verify     -dir data -now "$NOW" -out artifacts/verify-pending.json
cp cap/14-verify-pending.out artifacts/verify-pending.txt
run 15-destinations-pending destinations -dir data -now "$NOW"
cp cap/15-destinations-pending.out artifacts/destinations.txt
run 16-confirm-wrong confirm     -dir data -now "$NOW" -transfer TR-9a4b09e3 -as m-chen
cp cap/16-confirm-wrong.err artifacts/confirm-wrong-receiver.txt
run 17-confirm-n02   confirm     -dir data -now "$NOW" -transfer TR-be965fe8 -as m-chen
cp cap/17-confirm-n02.out artifacts/confirm-n02.txt
run 18-confirm-t02   confirm     -dir data -now "$NOW" -transfer TR-9a4b09e3 -as m-li
cp cap/18-confirm-t02.out artifacts/confirm-t02.txt
run 19-confirm-t02-dup confirm   -dir data -now "$NOW" -transfer TR-9a4b09e3 -as m-li
cp cap/19-confirm-t02-dup.out artifacts/confirm-t02-dup.txt
run 20-transfers      transfers   -dir data -now "$NOW"
cp cap/20-transfers.out artifacts/transfers.txt
run 21-notifications notifications -dir data -now "$NOW"
cp cap/21-notifications.out artifacts/notifications.txt
run 22-verify-done    verify      -dir data -now "$NOW" -out artifacts/verify-remediated.json
cp cap/22-verify-done.out artifacts/verify-remediated.txt
run 23-verify-json    verify      -dir data -now "$NOW" -out data/verify.json
echo "REPLAY_DONE $OUT"
