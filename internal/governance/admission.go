package governance

import (
	"fmt"
	"time"

	"synthgov/internal/privacy"
)

// Decision 是一次训练准入请求的裁决结果。
type Decision struct {
	BatchID   string    `json:"batchId"`
	Purpose   string    `json:"purpose"`
	Recipient string    `json:"recipient"`
	Allowed   bool      `json:"allowed"`
	DecidedAt time.Time `json:"decidedAt"`
	Reasons   []string  `json:"reasons"`
}

// AdmissionRequest 描述一次让批次进入训练的请求。
type AdmissionRequest struct {
	BatchID   string
	Purpose   string
	Recipient string
}

// Evaluate 执行准入裁决，规则依次为：
//  1. 批次被隔离清单命中则直接拒绝；
//  2. 隐私检查报告缺失或未通过则拒绝；
//  3. 无批准记录则拒绝并要求走审批；
//  4. 批准的用途或接收方与请求不一致则拒绝，要求重新审批，
//     同一批次不得借用旧批准进入另一次训练。
func Evaluate(
	req AdmissionRequest,
	registry *Registry,
	ledger *Ledger,
	reports map[string]privacy.Report,
	now time.Time,
) Decision {
	d := Decision{
		BatchID:   req.BatchID,
		Purpose:   req.Purpose,
		Recipient: req.Recipient,
		DecidedAt: now.UTC(),
	}
	if ledger.IsBatchQuarantined(req.BatchID) {
		d.Reasons = append(d.Reasons, "批次已在隔离清单中，其派生内容追溯自被清除的真实样本")
		return d
	}
	rep, ok := reports[req.BatchID]
	if !ok {
		d.Reasons = append(d.Reasons, "缺少隐私检查报告，无法准入")
		return d
	}
	if !rep.Passed {
		d.Reasons = append(d.Reasons, fmt.Sprintf("隐私检查未通过：%d 项发现需要处置", len(rep.Findings)))
		return d
	}
	approval := registry.Lookup(req.BatchID, now)
	if approval == nil {
		d.Reasons = append(d.Reasons, "该批次没有有效批准，需先完成用途与接收方审批")
		return d
	}
	if approval.Purpose != req.Purpose || approval.Recipient != req.Recipient {
		d.Reasons = append(d.Reasons, fmt.Sprintf(
			"请求用途/接收方(%s/%s)与批准用途/接收方(%s/%s)不一致，必须重新审批，不得借用旧批准进入新训练",
			req.Purpose, req.Recipient, approval.Purpose, approval.Recipient))
		return d
	}
	d.Allowed = true
	d.Reasons = append(d.Reasons, "批次、批准用途与接收方三者绑定一致，且隐私检查通过、未被隔离")
	return d
}
