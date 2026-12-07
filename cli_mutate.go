package coursecover

import (
	"fmt"
	"io"
	"strings"
	"time"
)

func cmdMock(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	sub := "candidates"
	if len(pf.positional) > 0 {
		sub = pf.positional[0]
	}
	if sub != "candidates" {
		return 2, fmt.Errorf("mock 仅支持 candidates 子命令（本地确定性产出活动候选）")
	}
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	now := time.Now()
	candidates := GenerateCandidates(store.Dataset(), now)
	store.Candidates = candidates

	out := pf.get("out", "")
	if out != "" {
		doc := struct {
			GeneratedBy string      `json:"generated_by"`
			GeneratedAt string      `json:"generated_at"`
			Candidates  []Candidate `json:"candidates"`
		}{GeneratedBy: "coursecover mock (local, deterministic)", GeneratedAt: now.UTC().Format(time.RFC3339), Candidates: candidates}
		if err := WriteJSONFile(out, doc); err != nil {
			return 1, err
		}
		fmt.Fprintf(stdout, "本地 mock 生成 %d 个活动候选 → %s\n", len(candidates), out)
	} else {
		if err := store.SaveCandidates(now.UTC().Format(time.RFC3339)); err != nil {
			return 1, err
		}
		fmt.Fprintf(stdout, "本地 mock 生成 %d 个活动候选 → %s/activity-candidates.json\n", len(candidates), store.Dir)
	}
	for _, c := range candidates {
		fmt.Fprintf(stdout, "  - %s → %s 《%s》（证据模板 %d 条）\n", c.ID, c.ObjectiveKey().String(), c.Title, len(c.SuggestedEvidence))
	}
	fmt.Fprintln(stdout, "候选只是建议；经 `revise adopt` 采纳或 `revise retarget` 修正后才进入覆盖矩阵。")
	return 0, nil
}

func cmdExempt(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	if len(pf.positional) == 0 || pf.positional[0] != "add" {
		return 2, fmt.Errorf("用法: coursecover exempt add -dir data -objective OBJ-02 -teacher 教师 -reason 说明")
	}
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	objectiveID := pf.get("objective", "")
	teacher := pf.get("teacher", "")
	reason := pf.get("reason", "")
	if objectiveID == "" || teacher == "" || reason == "" {
		return 2, fmt.Errorf("exempt add 必须提供 -objective、-teacher、-reason")
	}
	obj, ok := store.Dataset().ObjectiveByID(objectiveID)
	if !ok {
		return 1, fmt.Errorf("目标标识 %q 不在当前 objectives.json 中", objectiveID)
	}
	version := pf.get("version", obj.Version)
	if version != obj.Version {
		return 1, fmt.Errorf("目标 %s 当前版本为 %s；豁免版本参数应为 %s", objectiveID, obj.Version, obj.Version)
	}
	expires := pf.get("expires", "")
	if expires != "" {
		if _, err := time.Parse("2006-01-02", expires); err != nil {
			if _, err2 := time.Parse(time.RFC3339, expires); err2 != nil {
				return 1, fmt.Errorf("-expires 需为 YYYY-MM-DD 或 RFC3339: %w", err)
			}
		}
	}
	e := Exemption{
		ID:               store.NextExemptionID(),
		ObjectiveID:      objectiveID,
		ObjectiveVersion: version,
		IssueKind:        pf.get("issue-kind", ""),
		Teacher:          teacher,
		Reason:           reason,
		BasisRef:         pf.get("basis", ""),
		CreatedAt:        time.Now().Format(time.RFC3339),
		ExpiresAt:        expires,
	}
	if err := store.AddExemption(e); err != nil {
		return 1, err
	}
	fmt.Fprintf(stdout, "已登记教师豁免 %s（%s@%s，教师 %s）→ %s/exemptions.json\n",
		e.ID, objectiveID, version, teacher, store.Dir)
	fmt.Fprintln(stdout, "注意：豁免只影响门禁认定，missing/conflict 原始缺口仍会在 matrix/issues 中列示。")
	return 0, nil
}

func cmdRevise(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	if len(pf.positional) == 0 {
		return 2, fmt.Errorf("用法: coursecover revise <retarget|retire|adopt> ...")
	}
	switch pf.positional[0] {
	case "retarget":
		return reviseRetarget(pf, stdout)
	case "retire":
		return reviseRetire(pf, stdout)
	case "adopt":
		return reviseAdopt(pf, stdout)
	default:
		return 2, fmt.Errorf("未知 revise 子命令 %q（可选 retarget|retire|adopt）", pf.positional[0])
	}
}

func reviseRetarget(pf parsedFlags, stdout io.Writer) (int, error) {
	activityID := pf.get("activity", "")
	fromStr := pf.get("from", "")
	toStr := pf.get("to", "")
	basis := pf.get("basis", "")
	if activityID == "" || fromStr == "" || toStr == "" || basis == "" {
		return 2, fmt.Errorf("revise retarget 需要 -activity、-from ID@VER、-to ID@VER、-basis 修订依据")
	}
	from, to := ParseKey(fromStr), ParseKey(toStr)
	if from.ID == "" || from.Version == "" || to.ID == "" || to.Version == "" {
		return 2, fmt.Errorf("-from/-to 必须是 ID@VERSION 形式，如 OBJ-05@v1")
	}
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	if _, err := store.RetargetRef(activityID, from, to); err != nil {
		return 1, err
	}
	now := time.Now()
	rev := RevisionBasis{
		ID:      store.NextRevisionID(),
		Date:    now.Format("2006-01-02"),
		Type:    "retarget",
		Teacher: pf.get("teacher", ""),
		Summary: fmt.Sprintf("修正活动 %s 的目标引用 %s → %s，与当前目标逐项匹配；修改时已联动检查该活动共同引用的其他目标与评估证据。",
			activityID, from.String(), to.String()),
		Basis: basis,
		Changes: []RevisionChange{{
			Kind: "retarget", ActivityID: activityID, From: from.String(), To: to.String(),
		}},
	}
	if err := store.AddRevision(rev); err != nil {
		return 1, err
	}
	fmt.Fprintf(stdout, "已改指 %s: %s → %s（activities.json）\n", activityID, from.String(), to.String())
	fmt.Fprintf(stdout, "已追加课程修订依据 %s → %s/revisions.json\n", rev.ID, store.Dir)
	if impact, err := Impact(store.Dataset(), time.Now(), activityID, nil); err == nil {
		if impact.Shared {
			states := make([]string, 0, len(impact.RefImpacts))
			for _, ri := range impact.RefImpacts {
				states = append(states, ri.Ref.String()+"="+impactStateLabel(ri.State))
			}
			fmt.Fprintf(stdout, "联动检查：该活动被 %d 个目标共同引用（%s），修改一处已同时复核其他目标。\n",
				impact.ReferenceCount, strings.Join(states, "；"))
			if impact.HasEvidence {
				fmt.Fprintf(stdout, "共享评估证据：%s 共 %d 条，对所有逐项匹配的共同目标同时有效。\n",
					strings.Join(impact.AssessmentIDs, ", "), impact.EvidenceCount)
			} else {
				fmt.Fprintln(stdout, "联动警告：该活动没有评估证据，标识修正后覆盖仍不可自动通过（needs-evidence）。")
			}
		}
	}
	fmt.Fprintln(stdout, "请重新运行 `coursecover matrix -dir <dir>` 复核其他共同目标与证据。")
	return 0, nil
}

func reviseRetire(pf parsedFlags, stdout io.Writer) (int, error) {
	activityID := pf.get("activity", "")
	basis := pf.get("basis", "")
	if activityID == "" || basis == "" {
		return 2, fmt.Errorf("revise retire 需要 -activity 与 -basis 修订依据")
	}
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	if _, err := store.Retire(activityID); err != nil {
		return 1, err
	}
	now := time.Now()
	rev := RevisionBasis{
		ID:      store.NextRevisionID(),
		Date:    now.Format("2006-01-02"),
		Type:    "retire",
		Teacher: pf.get("teacher", ""),
		Summary: fmt.Sprintf("退役活动 %s：其沿用的旧标识已失效或被其他活动承接；退役后引用不再计入活跃差异，记录保留可审计。", activityID),
		Basis:   basis,
		Changes: []RevisionChange{{Kind: "retire", ActivityID: activityID}},
	}
	if err := store.AddRevision(rev); err != nil {
		return 1, err
	}
	fmt.Fprintf(stdout, "已退役活动 %s（activities.json），修订依据 %s → revisions.json\n", activityID, rev.ID)
	return 0, nil
}

func reviseAdopt(pf parsedFlags, stdout io.Writer) (int, error) {
	candidateID := pf.get("candidate", "")
	basis := pf.get("basis", "")
	if candidateID == "" || basis == "" {
		return 2, fmt.Errorf("revise adopt 需要 -candidate CAND-ID 与 -basis 修订依据")
	}
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	var cand Candidate
	found := false
	for _, c := range store.Candidates {
		if c.ID == candidateID {
			cand, found = c, true
			break
		}
	}
	if !found {
		return 1, fmt.Errorf("候选 %q 不存在；请先运行 `coursecover mock candidates -dir %s`", candidateID, store.Dir)
	}
	activity, err := store.AdoptCandidate(cand)
	if err != nil {
		return 1, err
	}
	now := time.Now()
	rev := RevisionBasis{
		ID:      store.NextRevisionID(),
		Date:    now.Format("2006-01-02"),
		Type:    "candidate-adoption",
		Teacher: pf.get("teacher", ""),
		Summary: fmt.Sprintf("采纳本地 mock 候选 %s 为正式活动 %s，对齐当前目标 %s；候选证据模板不构成真实证据，仍须完成评估留痕。",
			cand.ID, activity.ID, cand.ObjectiveKey().String()),
		Basis: basis,
		Changes: []RevisionChange{{
			Kind: "candidate-adoption", ActivityID: activity.ID, CandidateID: cand.ID,
			To: cand.ObjectiveKey().String(),
		}},
	}
	if err := store.AddRevision(rev); err != nil {
		return 1, err
	}
	fmt.Fprintf(stdout, "已采纳候选 %s → 新活动 %s（对齐 %s，activities.json）\n", cand.ID, activity.ID, cand.ObjectiveKey().String())
	fmt.Fprintf(stdout, "已追加课程修订依据 %s → revisions.json\n", rev.ID)
	fmt.Fprintln(stdout, "提醒：新活动尚无评估证据，矩阵状态为 needs-evidence，不能自动通过。")
	return 0, nil
}

func cmdVerify(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	report := BuildReport(store.Dataset(), time.Now(), ModeStrict)
	if out := pf.get("out", ""); out != "" {
		if err := WriteJSONFile(out, report); err != nil {
			return 1, err
		}
	}
	fmt.Fprint(stdout, RenderMatrixText(report))
	if report.Gate.OK {
		fmt.Fprintln(stdout, "VERIFY_RESULT=PASS")
		return 0, nil
	}
	fmt.Fprintln(stdout, "VERIFY_RESULT=BLOCKED")
	return 1, nil
}
