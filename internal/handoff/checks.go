package handoff

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type docState struct {
	docID      string
	findings   []Finding
	materials  []Material
	gaps       []Gap
	pending    bool
	pendingWhy string
}

func newDocState(docID string, repl DocumentReplacement) docState {
	state := docState{
		docID:     docID,
		findings:  []Finding{},
		materials: append([]Material{}, repl.Materials...),
		gaps:      append([]Gap{}, repl.Gaps...),
	}
	if state.materials == nil {
		state.materials = []Material{}
	}
	if state.gaps == nil {
		state.gaps = []Gap{}
	}
	return state
}

func evaluateItem(item *ScopeItem, receipt Receipt, hasReceipt, duplicate bool,
	docs map[string]*ScopeItem, replacements map[string]DocumentReplacement,
	resolver AttachmentResolver, receiver string, now time.Time, window int) ItemReport {
	report := ItemReport{
		ID:          item.ID,
		Kind:        item.Kind,
		Title:       item.Title,
		Findings:    []Finding{},
		Materials:   []Material{},
		Gaps:        []Gap{},
		Attachments: []AttachmentCheck{},
	}
	report.Signed = hasReceipt && receipt.Confirmed

	if !hasReceipt {
		report.Findings = append(report.Findings, blocker(
			CodeReceiptMissing,
			fmt.Sprintf("事项 %q 没有签收回执，交接继续阻塞", item.ID),
		))
	} else {
		if !receipt.Confirmed {
			report.Findings = append(report.Findings, blocker(
				CodeReceiptUnconfirmed,
				fmt.Sprintf("事项 %q 尚未确认，交接继续阻塞", item.ID),
			))
		}
		if receipt.SignedBy == "" || receipt.SignedAt == "" {
			report.Findings = append(report.Findings, warning(
				CodeReceiptIncomplete,
				fmt.Sprintf("事项 %q 的签收回执缺少签收人或签收时间", item.ID),
			))
		}
	}
	if duplicate {
		report.Findings = append(report.Findings, blocker(
			CodeReceiptDuplicate,
			fmt.Sprintf("事项 %q 存在重复签收回执，无法确定有效版本", item.ID),
		))
	}

	var pendingReasons []string
	var materials []Material
	var gaps []Gap
	absorb := func(state docState) {
		report.Findings = append(report.Findings, state.findings...)
		materials = append(materials, state.materials...)
		gaps = append(gaps, state.gaps...)
		if state.pending {
			pendingReasons = append(pendingReasons, state.pendingWhy)
		}
	}

	switch item.Kind {
	case KindTask:
		if !item.Access.allows(receiver) {
			report.Findings = append(report.Findings, blocker(
				CodePermissionDenied,
				fmt.Sprintf("接收方 %q 没有任务 %q 的读取权限", receiver, item.ID),
			))
		}
		for _, docID := range mergeStrings(nil, item.Documents...) {
			doc, ok := docs[docID]
			if !ok {
				report.Findings = append(report.Findings, blocker(
					CodeDocumentNotInScope,
					fmt.Sprintf("任务 %q 引用了交接范围之外的文档 %q", item.ID, docID),
				))
				continue
			}
			repl, hasRepl := replacements[docID]
			absorb(assessDocument(doc, repl, hasRepl, receiver, now, window))
			if hasReceipt {
				version, pinned := receipt.DocumentVersions[docID]
				if !pinned {
					report.Findings = append(report.Findings, warning(
						CodeVersionUnpinned,
						fmt.Sprintf("任务 %q 的签收未固定文档 %q 的版本", item.ID, docID),
					))
				} else if version != doc.Version {
					report.Findings = append(report.Findings, blocker(
						CodeVersionStale,
						fmt.Sprintf("任务 %q 签收的文档 %q 版本为 %q，当前版本为 %q", item.ID, docID, version, doc.Version),
					))
				}
			}
		}
		if hasReceipt {
			var extra []string
			for docID := range receipt.DocumentVersions {
				if !slices.Contains(item.Documents, docID) {
					extra = append(extra, docID)
				}
			}
			slices.Sort(extra)
			for _, docID := range extra {
				report.Findings = append(report.Findings, warning(
					CodeReceiptScopeMismatch,
					fmt.Sprintf("任务 %q 的签收固定了任务范围之外的文档 %q 版本", item.ID, docID),
				))
			}
		}
	case KindDocument:
		repl, hasRepl := replacements[item.ID]
		absorb(assessDocument(item, repl, hasRepl, receiver, now, window))
		if hasReceipt {
			switch {
			case receipt.SignedVersion == "":
				report.Findings = append(report.Findings, blocker(
					CodeVersionUnverified,
					fmt.Sprintf("文档 %q 的签收未固定版本", item.ID),
				))
			case item.Version == "":
				// version_missing is already reported by assessDocument.
			case receipt.SignedVersion != item.Version:
				report.Findings = append(report.Findings, blocker(
					CodeVersionStale,
					fmt.Sprintf("文档 %q 签收版本为 %q，当前版本为 %q", item.ID, receipt.SignedVersion, item.Version),
				))
			}
		}
	}

	report.Materials = dedupeMaterials(materials)
	report.Gaps = dedupeGaps(gaps)
	report.Attachments = checkAttachments(item.Attachments, resolver, &report.Findings)
	report.PendingReason = strings.Join(pendingReasons, "；")

	switch {
	case hasEscalation(report.Findings):
		report.Status = StatusEscalated
	case hasBlocker(report.Findings):
		report.Status = StatusBlocked
	case len(pendingReasons) > 0:
		report.Status = StatusPendingSupplement
	default:
		report.Status = StatusReady
	}
	report.Complete = report.Status == StatusReady && !hasWarning(report.Findings)
	return report
}

func assessDocument(doc *ScopeItem, repl DocumentReplacement, hasRepl bool,
	receiver string, now time.Time, window int) docState {
	state := newDocState(doc.ID, repl)

	if !doc.Access.allows(receiver) {
		state.findings = append(state.findings, blocker(
			CodePermissionDenied,
			fmt.Sprintf("接收方 %q 没有文档 %q 的读取权限", receiver, doc.ID),
		))
	}
	if doc.Version == "" {
		state.findings = append(state.findings, blocker(
			CodeVersionMissing,
			fmt.Sprintf("文档 %q 缺少当前版本，无法核对签收", doc.ID),
		))
	}

	if doc.Lifecycle == nil {
		state.findings = append(state.findings, blocker(
			CodeLifecycleMissing,
			fmt.Sprintf("文档 %q 缺少生命周期信息", doc.ID),
		))
		return state
	}

	lifecycleState := strings.ToLower(strings.TrimSpace(doc.Lifecycle.State))
	hasSunset := doc.Lifecycle.SunsetDate != ""
	var sunset time.Time
	var days int
	validSunset := false

	switch lifecycleState {
	case "active", "deprecated", "sunsetting", "retired":
	default:
		state.findings = append(state.findings, blocker(
			CodeLifecycleState,
			fmt.Sprintf("文档 %q 的生命周期状态 %q 无效", doc.ID, doc.Lifecycle.State),
		))
	}
	if lifecycleState == "retired" {
		state.findings = append(state.findings, blocker(
			CodeLifecycleRetired,
			fmt.Sprintf("文档 %q 已下线，不能继续作为交接依据", doc.ID),
		))
	}
	if lifecycleState == "deprecated" || lifecycleState == "sunsetting" {
		if !hasSunset {
			state.findings = append(state.findings, blocker(
				CodeLifecycleDateMissing,
				fmt.Sprintf("文档 %q 已进入下线流程但缺少下线日期", doc.ID),
			))
		}
	}
	if hasSunset {
		parsed, err := parseDay(doc.Lifecycle.SunsetDate)
		if err != nil {
			state.findings = append(state.findings, blocker(
				CodeLifecycleDateInvalid,
				fmt.Sprintf("文档 %q 的下线日期 %q 无效，应为 YYYY-MM-DD", doc.ID, doc.Lifecycle.SunsetDate),
			))
		} else {
			sunset = parsed
			days = daysBetween(now, sunset)
			validSunset = true
			if days < 0 {
				state.findings = append(state.findings, blocker(
					CodeLifecycleExpired,
					fmt.Sprintf("文档 %q 已于 %s 下线，交接材料已失效", doc.ID, sunset.Format("2006-01-02")),
				))
			}
		}
	}

	needsReplacement := lifecycleState != "active" || hasSunset
	if needsReplacement {
		assessReplacement(&state, hasRepl, validSunset, days, window)
	}
	return state
}

func assessReplacement(state *docState, hasRepl bool, validSunset bool, days, window int) {
	if !hasRepl || len(state.materials) == 0 {
		state.findings = append(state.findings, blocker(
			CodeReplacementMissing,
			fmt.Sprintf("文档 %q 需要替代材料，但尚未提供替代方案", state.docID),
		))
		return
	}

	pending := false
	var pendingIDs []string
	for _, material := range state.materials {
		if !material.Ready() {
			pending = true
			pendingIDs = append(pendingIDs, material.ID)
		}
	}
	for _, gap := range state.gaps {
		if !gap.Open() {
			continue
		}
		if gap.Blocking {
			state.findings = append(state.findings, blocker(
				CodeReplacementGap,
				fmt.Sprintf("文档 %q 存在阻塞性缺口 %q：%s", state.docID, gap.ID, gap.Description),
			))
			continue
		}
		pending = true
		pendingIDs = append(pendingIDs, gap.ID)
		state.findings = append(state.findings, warning(
			CodeReplacementGapOpen,
			fmt.Sprintf("文档 %q 存在未关闭缺口 %q，保留待补", state.docID, gap.ID),
		))
	}

	if !pending {
		return
	}
	state.pending = true
	state.pendingWhy = fmt.Sprintf("文档 %q 替代材料待补：%s", state.docID, strings.Join(pendingIDs, ", "))
	if validSunset && days >= 0 && days <= window {
		state.findings = append(state.findings, Finding{
			Code:     CodeReplacementEscalated,
			Severity: SeverityBlocker,
			Escalate: true,
			Message: fmt.Sprintf(
				"文档 %q 距下线仅 %d 天，替代材料仍未就绪，待补状态升级为阻塞",
				state.docID, days,
			),
		})
	}
}

func checkAttachments(ids []string, resolver AttachmentResolver, findings *[]Finding) []AttachmentCheck {
	checks := make([]AttachmentCheck, 0, len(ids))
	if resolver == nil {
		return checks
	}
	for _, id := range mergeStrings(nil, ids...) {
		attachment, present := resolver.Lookup(id)
		checks = append(checks, AttachmentCheck{ID: id, Present: present, Ref: attachment.Ref})
		if !present {
			*findings = append(*findings, warning(
				CodeAttachmentMissing,
				fmt.Sprintf("本地 mock 附件库中没有附件 %q，已触发警示", id),
			))
		}
	}
	return checks
}

func dedupeMaterials(in []Material) []Material {
	seen := make(map[string]struct{}, len(in))
	out := make([]Material, 0, len(in))
	for _, material := range in {
		key := material.ID
		if key == "" {
			key = material.Title + "|" + material.Ref
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, material)
	}
	return out
}

func dedupeGaps(in []Gap) []Gap {
	seen := make(map[string]struct{}, len(in))
	out := make([]Gap, 0, len(in))
	for _, gap := range in {
		key := gap.ID
		if key == "" {
			key = gap.Description
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, gap)
	}
	return out
}
