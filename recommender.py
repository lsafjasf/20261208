#!/usr/bin/env python3
"""自适应练习推荐引擎。

规则（与数据文件一一对应）：
- 错题历史只说明过去薄弱，不直接决定下一题（policy.wrong_history_in_scoring=false）。
- 知识点与先修关系用于挑选候选；先修未达标时改推先修桥梁题。
- 每个候选都标注 Go 1.24 标准库依据与资料换版依据。
- 学生锁定的计划（plan.json locked=true）只读，不随模型改变。
- 学生完成练习后用 feedback 子命令把成绩写回 mastery.json / attempts.json，
  推荐始终使用 JSON 中的最新掌握度而非旧错题。
- 资料换版后按当前修订重新筛选候选，并在 basis / revision_basis 中标注依据。
- 练习候选先在本地 mock 数据（mock/）上测试，再跑正式数据（data/）。
"""
import argparse
import json
import os
import sys
from datetime import datetime, timedelta, timezone

LOCAL_TZ = timezone(timedelta(hours=8))


def load_json(path):
    with open(path, encoding="utf-8") as fh:
        return json.load(fh)


def dump_json(path, obj):
    text = json.dumps(obj, ensure_ascii=False, indent=2)
    text = text.replace("<", "\\u003c").replace(">", "\\u003e").replace("&", "\\u0026")
    with open(path, "w", encoding="utf-8") as fh:
        fh.write(text + "\n")


def num(value):
    rounded = round(value, 4)
    if isinstance(rounded, float) and rounded.is_integer():
        return int(rounded)
    return rounded


def fmt_delta(delta):
    return "+0" if delta == 0 else f"{delta:+.2f}"


def default_now():
    return datetime.now(LOCAL_TZ).isoformat(timespec="seconds")


class Engine:
    def __init__(self, data_dir):
        self.dir = data_dir.rstrip("/")
        self.course = load_json(f"{self.dir}/course.json")
        self.policy = load_json(f"{self.dir}/policy.json")
        self.kps = load_json(f"{self.dir}/knowledge.json")["kps"]
        self.exercises = load_json(f"{self.dir}/exercises.json")["exercises"]
        self.mastery = load_json(f"{self.dir}/mastery.json")["mastery"]
        self.plan = load_json(f"{self.dir}/plan.json")
        revisions = load_json(f"{self.dir}/revisions.json")
        self.revisions = revisions["revisions"]
        self.cur_rev_id = revisions["current_revision_id"]
        self.cur_rev = self.revisions[self.cur_rev_id]
        self.attempts = load_json(f"{self.dir}/attempts.json")["attempts"]

        self.ex_by_id = {ex["id"]: ex for ex in self.exercises}
        self.changes_by_kp = {}
        for change in self.cur_rev["changes"].values():
            self.changes_by_kp.setdefault(change["kp_id"], []).append(change)
        threshold = self.policy["correct_threshold"]
        self.wrong = sorted(
            (a for a in self.attempts if a["score"] < threshold),
            key=lambda a: a["at"],
        )
        self.wrong_by_kp = {}
        for attempt in self.wrong:
            self.wrong_by_kp.setdefault(attempt["kp_id"], []).append(attempt)

    # ---------- 基础查询 ----------
    def mastery_record(self, kp_id):
        return self.mastery.get(kp_id, {"value": 0})

    def mastery_value(self, kp_id):
        return self.mastery_record(kp_id).get("value", 0)

    def prereq_status(self, kp_id):
        required = self.policy["prereq_threshold"]
        status = []
        for pid in self.kps[kp_id].get("prereqs", []):
            status.append({
                "kp_id": pid,
                "name": self.kps[pid]["name"],
                "mastery": num(self.mastery_value(pid)),
                "required": num(required),
                "met": self.mastery_value(pid) >= required,
            })
        return status

    def current_active_exercises(self, kp_id):
        return [
            ex for ex in self.exercises
            if ex["kp_id"] == kp_id
            and ex["status"] == "active"
            and ex["revision_id"] == self.cur_rev_id
        ]

    def revision_basis(self, kp_id):
        changes = self.changes_by_kp.get(kp_id, [])
        basis = {
            "revision_id": self.cur_rev_id,
            "version": self.cur_rev["version"],
            "title": self.cur_rev["title"],
            "basis": self.cur_rev["basis"],
            "change_ids": [c["id"] for c in changes],
        }
        if changes:
            basis["change_refs"] = [
                {
                    "file": f"{self.dir}/revisions.json",
                    "record": f"revisions[{self.cur_rev_id}].changes[{c['id']}]",
                    "note": c["note"],
                }
                for c in changes
            ]
        return basis

    def change_basis_refs(self, kp_id):
        refs = []
        for change in self.changes_by_kp.get(kp_id, []):
            refs.append({
                "file": f"{self.dir}/revisions.json",
                "record": f"revisions[{self.cur_rev_id}].changes[{change['id']}]",
                "note": change["note"],
            })
        for change in self.changes_by_kp.get(kp_id, []):
            for ref in change.get("source_refs", []):
                refs.append({
                    "file": ref["file"],
                    "record": ref["record"],
                    "note": f"{change['id']}: {change['note']}",
                })
        return refs

    # ---------- 理由文案 ----------
    def stdlib_reason(self, kp_id):
        spec = self.kps[kp_id]["stdlib"]
        if self.course.get("stdlib_reason_style") == "package":
            body = f"{spec['std_lib']} 包；{spec['explanation'].rstrip('。')}"
        else:
            body = f"{spec['std_lib']}。{spec['explanation']}"
        return f"Go 1.24 标准库依据：{body}；换版复核见 {spec['doc_ref']}。"

    def mastery_reason(self, kp_id, need):
        rec = self.mastery_record(kp_id)
        target = self.policy["mastery_target"]
        delta = fmt_delta(rec.get("delta", 0))
        if rec.get("last_exercise_id"):
            feedback = (
                f"最近反馈 {rec['last_exercise_id']} 在 {rec['updated_at']} "
                f"得分 {rec['last_score']:.2f}，掌握度变化 Δ={delta}"
            )
        else:
            feedback = f"暂无当前版本反馈记录，掌握度变化 Δ={delta}"
        return (
            f"最新掌握度 {rec.get('value', 0):.2f}；{feedback}，低于锁定目标 "
            f"{target:.2f}，需求缺口系数 {need:.2f}；排序以 JSON 中最新掌握度为准，而非旧错题。"
        )

    def wrong_history_reason(self, kp_id):
        records = self.wrong_by_kp.get(kp_id, [])
        if not records:
            return (
                "错题历史：该知识点没有低分记录，且错题历史不进入候选评分"
                "（policy.wrong_history_in_scoring=false）。"
            )
        example = records[0]["exercise_id"]
        return (
            f"错题历史：该知识点共有 {len(records)} 条历史低分记录（如 {example}），"
            "只说明过去薄弱；本候选不按错题数加权（policy.wrong_history_in_scoring=false），"
            "是否推荐由最新掌握度与先修状态决定。"
        )

    # ---------- 候选构建 ----------
    def build_candidate(self, ex, kp_id, order, role):
        kp = self.kps[kp_id]
        pol = self.policy
        mastery = self.mastery_value(kp_id)
        target = pol["mastery_target"]
        need = round((target - mastery) / target, 4)
        if role == "plan-item":
            plan_priority = round(1 - pol["plan_order_decay"] * (order - 1), 4)
        else:
            plan_priority = pol["bridge_priority"]
        readiness = 1
        fit = round(max(0.0, min(1.0, 1 - 0.5 * abs(ex["difficulty"] - (1 + 2 * mastery)))), 4)
        score = round(
            pol["weight_need"] * need
            + pol["weight_readiness"] * readiness
            + pol["weight_plan"] * plan_priority
            + pol["weight_difficulty"] * fit,
            4,
        )
        breakdown = {
            "difficulty_fit": num(fit),
            "need": num(need),
            "plan_priority": num(plan_priority),
            "readiness": num(readiness),
            "weighted_difficulty": num(pol["weight_difficulty"] * fit),
            "weighted_need": num(pol["weight_need"] * need),
            "weighted_plan": num(pol["weight_plan"] * plan_priority),
            "weighted_readiness": num(pol["weight_readiness"] * readiness),
        }

        reasons = [self.mastery_reason(kp_id, need)]
        if role == "plan-item":
            for prereq in self.prereq_status(kp_id):
                reasons.append(
                    f"先修关系：{prereq['name']}（{prereq['kp_id']}）最新掌握度 "
                    f"{prereq['mastery']:.2f} ≥ 先修阈值 {pol['prereq_threshold']:.2f}，闸门通过。"
                )
            reasons.append(
                f"计划归属：本题对应学生锁定计划 {self.plan['plan_id']} 第 {order} 项"
                f"《{kp['name']}》；计划 locked=true，推荐只读其条目与顺序。"
            )
        else:
            reasons.append(
                f"先修关系：锁定计划第 {order} 项《{kp['name']}》（{kp_id}）的先修知识点 "
                f"{kp['name']} 最新掌握度 {mastery:.2f} < 先修阈值 {pol['prereq_threshold']:.2f}，"
                "按知识点-先修图先推荐该先修点的当前版本题目；计划条目本身未被模型改动。"
            )
            reasons.append(
                f"计划归属：本题服务于锁定计划 {self.plan['plan_id']} 第 {order} 项"
                f"《{kp['name']}》的先修补齐，不新增、不重排计划条目。"
            )
        reasons.append(self.wrong_history_reason(kp_id))
        reasons.append(self.stdlib_reason(kp_id))
        changes = self.changes_by_kp.get(kp_id, [])
        if changes:
            change_ids = ", ".join(c["id"] for c in changes)
            reasons.append(
                f"换版依据：题目属于当前修订 {self.cur_rev_id}（{self.cur_rev['version']}），"
                f"相关变更 {change_ids} 已回溯到标准库源码；旧版本题目被排除后重新筛选。"
            )
        reasons.append(
            f"难度适配：题目难度 {ex['difficulty']}（1-3）相对当前掌握度的适配度 "
            f"{fit:.2f}，计入 {pol['weight_difficulty']:.2f} 权重。"
        )

        plan_order = order if role == "plan-item" else 0
        basis = [
            {"file": f"{self.dir}/exercises.json", "record": f"exercises[{ex['id']}]"},
            {"file": f"{self.dir}/knowledge.json", "record": f"kps[{kp_id}].prereqs"},
            {
                "file": f"{self.dir}/mastery.json",
                "record": f"mastery.{kp_id}",
                "note": "最新掌握度，由反馈更新；错题历史不参与打分",
            },
            {
                "file": f"{self.dir}/plan.json",
                "record": f"items[order={plan_order}].kp_id",
                "note": "学生锁定计划，只读",
            },
            {
                "file": f"{self.dir}/revisions.json",
                "record": f"revisions[{self.cur_rev_id}]",
                "note": "当前评估修订",
            },
        ]
        basis.extend(self.change_basis_refs(kp_id))

        prereq_status = self.prereq_status(kp_id) if role == "plan-item" else None
        if role == "plan-item" and not prereq_status:
            prereq_status = None
        return {
            "exercise_id": ex["id"],
            "exercise": ex,
            "kp_id": kp_id,
            "kp_name": kp["name"],
            "target_plan_id": self.plan["plan_id"],
            "serves_plan_order": order,
            "serves_plan_kp_id": kp_id,
            "role": role,
            "score": num(score),
            "score_breakdown": breakdown,
            "reasons": reasons,
            "basis": basis,
            "revision_basis": self.revision_basis(kp_id),
            "stdlib_basis": kp["stdlib"],
            "mastery_at_kp": self.mastery_record(kp_id),
            "prereq_status": prereq_status,
        }

    def deferred_entry(self, ex, kp_id, order, unmet):
        basis = [
            {"file": f"{self.dir}/exercises.json", "record": f"exercises[{ex['id']}]"},
            {"file": f"{self.dir}/knowledge.json", "record": f"kps[{kp_id}].prereqs"},
            {
                "file": f"{self.dir}/mastery.json",
                "record": f"mastery.{kp_id}",
                "note": "最新掌握度，由反馈更新",
            },
            {"file": f"{self.dir}/plan.json", "record": f"items[order={order}].kp_id"},
            {"file": f"{self.dir}/revisions.json", "record": f"revisions[{self.cur_rev_id}]"},
        ]
        for prereq in unmet:
            basis.append({
                "file": f"{self.dir}/mastery.json",
                "record": f"mastery.{prereq['kp_id']}",
                "note": "先修未达标",
            })
        return {
            "exercise_id": ex["id"],
            "kp_id": kp_id,
            "kp_name": self.kps[kp_id]["name"],
            "serves_plan_order": order,
            "unmet_prereqs": unmet,
            "reason": "prereq-not-ready",
            "revision_basis": self.revision_basis(kp_id),
            "basis": basis,
        }

    def excluded_entry(self, ex):
        kp_id = ex["kp_id"]
        old_rev = self.revisions[ex["revision_id"]]
        if ex["status"] == "retired":
            reason = "exercise-retired"
            detail = f"题目 {ex['id']} 在题库中标记为 retired，不再作为练习候选。"
        else:
            reason = "stale-material-version"
            detail = (
                f"题目属于旧材料版本 {old_rev['version']}（{ex['revision_id']}），"
                f"当前评估版本为 {self.cur_rev['version']}（{self.cur_rev_id}）；"
                "换版后候选重新筛选，旧题不直接决定下一题。"
            )
        basis = [
            {"file": f"{self.dir}/exercises.json", "record": f"exercises[{ex['id']}]"},
            {"file": f"{self.dir}/knowledge.json", "record": f"kps[{kp_id}]"},
            {"file": f"{self.dir}/revisions.json", "record": f"revisions[{self.cur_rev_id}]"},
        ]
        basis.extend(self.change_basis_refs(kp_id))
        return {
            "exercise_id": ex["id"],
            "kp_id": kp_id,
            "revision_id": ex["revision_id"],
            "material_version": old_rev["version"],
            "reason": reason,
            "reason_detail": detail,
            "revision_basis": self.revision_basis(kp_id),
            "basis": basis,
        }

    def wrong_history_audit_entry(self, attempt):
        kp_id = attempt["kp_id"]
        ex = self.ex_by_id[attempt["exercise_id"]]
        changes = self.changes_by_kp.get(kp_id, [])
        change_ids = ", ".join(c["id"] for c in changes)
        target = self.policy["mastery_target"]
        mastery = self.mastery_value(kp_id)
        if ex["status"] == "retired":
            disposition = "filtered-retired"
            if change_ids:
                detail = (
                    f"该错题对应题目 {attempt['exercise_id']} 已停用（retired），"
                    f"换版依据见 {change_ids}，不进入候选。"
                )
            else:
                detail = f"该错题对应题目 {attempt['exercise_id']} 已停用（retired），不进入候选。"
        elif attempt["revision_id"] != self.cur_rev_id:
            disposition = "filtered-stale-revision"
            old_rev = self.revisions[attempt["revision_id"]]
            basis_str = change_ids if change_ids else "当前修订无针对该知识点的 CHG-* 变更"
            detail = (
                f"该错题属于旧材料版本 {old_rev['version']}（{attempt['revision_id']}），"
                f"当前评估版本 {self.cur_rev['version']} 已换版；旧错题不能直接决定下一题，"
                f"候选按新版重新筛选（依据 {basis_str}）。"
            )
        elif mastery < target:
            disposition = "current-kp-recommended-variant"
            detail = (
                f"该知识点最新掌握度 {mastery:.2f} 仍低于目标 {target:.2f}；"
                "引擎改荐同知识点的当前版本练习，而不是重推这条错题记录。"
            )
        else:
            disposition = "current-kp-mastery-satisfied"
            detail = (
                f"该知识点最新掌握度 {mastery:.2f} 已达到目标 {target:.2f}；"
                "这条错题只说明过去薄弱，不再据此推荐。"
            )
        return {
            "attempt_id": attempt["attempt_id"],
            "at": attempt["at"],
            "exercise_id": attempt["exercise_id"],
            "kp_id": kp_id,
            "revision_id": attempt["revision_id"],
            "score": attempt["score"],
            "disposition": disposition,
            "detail": detail,
            "revision_basis": self.revision_basis(kp_id),
        }

    # ---------- 主流程 ----------
    def recommend(self, now):
        target = self.policy["mastery_target"]
        cand_specs = []
        deferred = []
        kp_status = []
        for item in self.plan["items"]:
            order, kp_id = item["order"], item["kp_id"]
            kp = self.kps[kp_id]
            mastery = self.mastery_value(kp_id)
            prereqs = self.prereq_status(kp_id)
            unmet = [p for p in prereqs if not p["met"]]
            if mastery >= target:
                decision = "mastery-satisfied"
            elif unmet:
                decision = "prereq-blocked"
            else:
                decision = "ready"
            candidate_ids = []
            if decision == "ready":
                for ex in self.current_active_exercises(kp_id):
                    cand_specs.append((ex, kp_id, order, "plan-item"))
                    candidate_ids.append(ex["id"])
            elif decision == "prereq-blocked":
                for ex in self.current_active_exercises(kp_id):
                    deferred.append(self.deferred_entry(ex, kp_id, order, unmet))
                for prereq in unmet:
                    pid = prereq["kp_id"]
                    if self.mastery_value(pid) >= target:
                        continue
                    for ex in self.current_active_exercises(pid):
                        cand_specs.append((ex, pid, order, "prereq-bridge"))
                        candidate_ids.append(ex["id"])
            entry = {
                "order": order,
                "kp_id": kp_id,
                "kp_name": kp["name"],
                "std_lib": kp["stdlib"]["std_lib"],
                "go_version": kp["stdlib"]["go_version"],
                "mastery": num(mastery),
                "target": num(target),
                "decision": decision,
                "prereq_status": prereqs,
                "candidate_ids": candidate_ids,
            }
            if decision == "prereq-blocked":
                entry["bridge_kp_ids"] = [p["kp_id"] for p in unmet]
            kp_status.append(entry)

        candidates = [self.build_candidate(*spec) for spec in cand_specs]
        candidates.sort(key=lambda c: (-c["score"], c["exercise_id"]))
        for rank, cand in enumerate(candidates, 1):
            ranked = {"rank": rank}
            ranked.update(cand)
            candidates[rank - 1] = ranked

        chosen_ids = {c["exercise_id"] for c in candidates}
        deferred_ids = {d["exercise_id"] for d in deferred}
        plan_kp_ids = {i["kp_id"] for i in self.plan["items"]}
        excluded = []
        not_selected = []
        for ex in self.exercises:
            if ex["status"] == "retired" or ex["revision_id"] != self.cur_rev_id:
                excluded.append(self.excluded_entry(ex))
                continue
            if ex["id"] in chosen_ids or ex["id"] in deferred_ids:
                continue
            kp_id = ex["kp_id"]
            mastery = self.mastery_value(kp_id)
            if kp_id in plan_kp_ids and mastery >= target:
                reason = "mastery-satisfied"
                detail = (
                    f"该知识点最新掌握度 {mastery:.2f} 已达到目标 {target:.2f}，"
                    "按最新掌握度不再推荐新练习（历史错题不计分）。"
                )
            else:
                reason = "not-in-plan-frontier"
                detail = "该知识点不在当前锁定计划的待办前沿，或其先修已满足、无需作为桥梁候选。"
            not_selected.append({
                "exercise_id": ex["id"],
                "kp_id": kp_id,
                "reason": reason,
                "detail": detail,
            })

        audit = [self.wrong_history_audit_entry(a) for a in self.wrong]
        summary = {
            "candidate_count": len(candidates),
            "excluded_count": len(excluded),
            "deferred_count": len(deferred),
            "not_selected_count": len(not_selected),
            "wrong_record_count": len(audit),
            "ready_plan_kp": sum(1 for k in kp_status if k["decision"] == "ready"),
            "blocked_plan_kp": sum(1 for k in kp_status if k["decision"] == "prereq-blocked"),
            "satisfied_plan_kp": sum(1 for k in kp_status if k["decision"] == "mastery-satisfied"),
        }
        return {
            "generated_at": now,
            "student_id": self.course["student_id"],
            "course_id": self.course["course_id"],
            "evaluated_revision": {
                "id": self.cur_rev_id,
                "version": self.cur_rev["version"],
                "title": self.cur_rev["title"],
            },
            "revision_source": "current-file",
            "policy": self.policy,
            "locked_plan": {
                "student_id": self.plan["student_id"],
                "plan_id": self.plan["plan_id"],
                "locked": self.plan["locked"],
                "locked_at": self.plan["locked_at"],
                "item_count": len(self.plan["items"]),
                "item_kp_ids": [i["kp_id"] for i in self.plan["items"]],
            },
            "candidates": candidates,
            "excluded": excluded,
            "deferred": deferred,
            "not_selected": not_selected,
            "kp_status": kp_status,
            "wrong_history_audit": audit,
            "summary": summary,
        }


def apply_feedback(data_dir, exercise_id, score, at):
    """学生完成练习后，把成绩写回 mastery.json 与 attempts.json。"""
    engine = Engine(data_dir)
    if exercise_id not in engine.ex_by_id:
        raise SystemExit(f"未知练习：{exercise_id}")
    ex = engine.ex_by_id[exercise_id]
    kp_id = ex["kp_id"]
    lr = engine.policy["feedback_learning_rate"]

    mastery_path = f"{engine.dir}/mastery.json"
    mastery_doc = load_json(mastery_path)
    rec = mastery_doc["mastery"].setdefault(kp_id, {"value": 0})
    old = rec.get("value", 0)
    delta = round(lr * (score - old), 4)
    rec["value"] = num(old + delta)
    rec["last_score"] = score
    rec["last_exercise_id"] = exercise_id
    rec["updated_at"] = at
    rec["delta"] = num(delta)
    dump_json(mastery_path, mastery_doc)

    attempts_path = f"{engine.dir}/attempts.json"
    attempts_doc = load_json(attempts_path)
    attempt_id = f"ATT-FB-{len(attempts_doc['attempts']) + 1:03d}"
    attempts_doc["attempts"].append({
        "attempt_id": attempt_id,
        "at": at,
        "exercise_id": exercise_id,
        "kp_id": kp_id,
        "revision_id": ex["revision_id"],
        "score": score,
    })
    dump_json(attempts_path, attempts_doc)
    print(
        f"反馈已写入：{kp_id} 掌握度 {old} -> {rec['value']}（Δ={fmt_delta(delta)}），"
        f"新作答记录 {attempt_id}；计划 {engine.plan['plan_id']} 保持不变。"
    )


def main(argv=None):
    parser = argparse.ArgumentParser(description="自适应练习推荐引擎")
    sub = parser.add_subparsers(dest="command", required=True)

    rec = sub.add_parser("recommend", help="生成练习候选（先 mock 后正式数据）")
    rec.add_argument("--data-dir", required=True, help="数据目录，如 mock 或 data")
    rec.add_argument("--output", required=True, help="输出 JSON 路径")
    rec.add_argument("--now", default=None, help="覆盖生成时间戳（默认当前时间）")

    fb = sub.add_parser("feedback", help="学生完成练习后回写成绩，更新最新掌握度")
    fb.add_argument("--data-dir", required=True)
    fb.add_argument("--exercise", required=True)
    fb.add_argument("--score", required=True, type=float)
    fb.add_argument("--at", default=None, help="作答时间（默认当前时间）")

    args = parser.parse_args(argv)
    if args.command == "recommend":
        engine = Engine(args.data_dir)
        result = engine.recommend(args.now or default_now())
        dump_json(args.output, result)
        print(f"已生成 {args.output}：候选 {result['summary']['candidate_count']}，"
              f"排除 {result['summary']['excluded_count']}，"
              f"暂缓 {result['summary']['deferred_count']}。")
    else:
        apply_feedback(args.data_dir, args.exercise, args.score, args.at or default_now())


if __name__ == "__main__":
    main()
