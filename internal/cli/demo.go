package cli

import (
	"context"
	"errors"
	"fmt"

	"nlqlineage/internal/ledger"
	"nlqlineage/internal/model"
	"nlqlineage/internal/pipeline"
)

// RunDemo 执行完整剧本：mock 回放、口径对照、冲突拦截、人工选择发布、
// 再次发布、回退到具体版本，并重开账本验证哈希链与状态投影。
func RunDemo(ctx context.Context, dataDir, requestPath string) error {
	var req model.Request
	if err := ledger.ReadJSON(requestPath, &req); err != nil {
		return fmt.Errorf("读取请求 fixture 失败: %w", err)
	}

	svc, err := pipeline.OpenService(dataDir)
	if err != nil {
		return err
	}

	header("1. 接入请求并对候选逐一本地 mock 回放 + 口径对照")
	ingest, err := svc.Ingest(req)
	if err != nil {
		return err
	}
	printIngest(ingest)

	header("2. 人工选择冲突候选，必须被拦截且不得发布")
	blocked, err := svc.Decide(pipeline.DecisionInput{
		LineageID:         ingest.LineageID,
		ChosenCandidateID: "q-net-vs-gross",
		ChosenReason:      "尝试同时展示毛额与净额",
		DecidedBy:         "analyst.li",
	})
	var blockedErr *pipeline.ErrBlocked
	if !errors.As(err, &blockedErr) {
		return fmt.Errorf("预期冲突拦截，实际 err=%v", err)
	}
	printBlocked(blocked.Blocked)

	header("3. 人工选择口径一致候选并发布整组关联结果（查询/表格/图/摘要）")
	first, err := svc.Decide(pipeline.DecisionInput{
		LineageID:         ingest.LineageID,
		ChosenCandidateID: "q-net",
		ChosenReason:      "表格与图统一净收入口径，数值可对照",
		RejectedReasons: map[string]string{
			"q-net-vs-gross": "图用毛额、表格用净额，存在系统性数值冲突，不能发布",
		},
		DecidedBy: "analyst.li",
	})
	if err != nil {
		return err
	}
	printBundle("首次发布", first.Bundle)

	header("4. 再次发布同口径修订版本，形成第二个版本坐标")
	second, err := svc.Decide(pipeline.DecisionInput{
		LineageID:         ingest.LineageID,
		ChosenCandidateID: "q-net",
		ChosenReason:      "修订摘要措辞后重新发布",
		RejectedReasons: map[string]string{
			"q-net-vs-gross": "冲突候选仍不可用，继续保留人工否决原因",
		},
		DecidedBy: "analyst.li",
	})
	if err != nil {
		return err
	}
	printBundle("二次发布", second.Bundle)

	header("5. 依据版本坐标回退到具体版本，撤回其后的整组关联结果")
	target := first.Bundle.Coord.Version
	record, err := svc.Rollback(ingest.LineageID, target,
		fmt.Sprintf("复核发现 v%d 摘要措辞需回退，撤销到 v%d", second.Bundle.Coord.Version, target))
	if err != nil {
		return err
	}
	printRollback(record)

	header("6. 重开账本（模拟进程重启），验证哈希链与状态投影可重建")
	reopened, err := pipeline.OpenService(dataDir)
	if err != nil {
		return err
	}
	state, err := reopened.Lineage(ingest.LineageID)
	if err != nil {
		return err
	}
	printReopened(state, target)

	_ = ctx
	return nil
}
