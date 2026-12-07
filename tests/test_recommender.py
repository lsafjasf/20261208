#!/usr/bin/env python3
"""回归测试：mock 与正式数据的推荐结果应与 artifacts/ 快照一致。"""
import json
import os
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def run(data_dir, snapshot, now):
    with tempfile.NamedTemporaryFile(suffix=".json", delete=False) as tmp:
        out = tmp.name
    subprocess.run(
        [sys.executable, "recommender.py", "recommend",
         "--data-dir", data_dir, "--output", out, "--now", now],
        cwd=ROOT, check=True, capture_output=True,
    )
    with open(out, encoding="utf-8") as fh:
        got = json.load(fh)
    with open(os.path.join(ROOT, snapshot), encoding="utf-8") as fh:
        want = json.load(fh)
    os.unlink(out)
    assert got == want, f"{data_dir} 输出与 {snapshot} 不一致"
    print(f"OK {data_dir} == {snapshot}")


def main():
    run("mock", "artifacts/mock-candidates.json", "2026-12-08T02:35:00+08:00")
    run("data", "artifacts/recommendations.json", "2026-12-08T02:30:00+08:00")


if __name__ == "__main__":
    main()
