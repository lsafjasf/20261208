#!/usr/bin/env bash
# 练习候选先在本地 mock 中测试，通过后再跑正式数据。
set -euo pipefail
cd "$(dirname "$0")"

echo "== 1/2 本地 mock 测试 =="
python3 recommender.py recommend --data-dir mock --output artifacts/mock-candidates.json "$@"

echo "== 2/2 正式数据推荐 =="
python3 recommender.py recommend --data-dir data --output artifacts/recommendations.json "$@"
