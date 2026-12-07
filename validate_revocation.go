package decisionchain

func checkRevocations(ds *Dataset, idx *Index, collector *issueCollector) {
	for _, check := range buildRevocationChecks(ds, idx) {
		collector.issues = append(collector.issues, check.Issues...)
	}
}

func buildRevocationChecks(ds *Dataset, idx *Index) []RevocationCheck {
	checks := make([]RevocationCheck, 0, len(ds.Revocations))
	for _, revocation := range ds.Revocations {
		check := RevocationCheck{
			RevocationID: revocation.ID,
			DecisionID:   revocation.DecisionID,
			Impact:       AnalyzeRevocation(idx, revocation),
			Declared: RevocationImpact{
				RevocationID:            revocation.ID,
				RootDecisionID:          revocation.DecisionID,
				ReplacedBy:              revocation.ReplacedBy,
				AffectedDecisionIDs:     UniqueStrings(revocation.AffectedDecisionIDs),
				BasisLostDecisionIDs:    UniqueStrings(revocation.BasisLostDecisionIDs),
				StoppedActionIDs:        UniqueStrings(revocation.StoppedActionIDs),
				ReviewActionIDs:         UniqueStrings(revocation.ReviewActionIDs),
				StaleCompletedActionIDs: UniqueStrings(revocation.StaleCompletedActionIDs),
				ActionDispositions:      []ActionDisposition{},
				OriginalChainPreserved:  true,
			},
			Issues: []Issue{},
		}
		root := idx.Decisions[revocation.DecisionID]
		if root == nil {
			check.Issues = append(check.Issues, Issue{Code: "revocation_root_missing", Severity: "error", Message: "撤销记录 " + revocation.ID + " 的决定 " + revocation.DecisionID + " 不存在"})
		} else {
			if root.RevocationID != revocation.ID {
				check.Issues = append(check.Issues, Issue{Code: "revocation_link_mismatch", Severity: "error", Message: "决定 " + root.ID + " 的 revocationId=" + root.RevocationID + " 与撤销记录 " + revocation.ID + " 不一致"})
			}
			if root.Status != "revoked" {
				check.Issues = append(check.Issues, Issue{Code: "revoked_status_missing", Severity: "error", Message: "被撤销决定 " + root.ID + " 的状态应为 revoked，实际为 " + root.Status})
			}
			if root.RevokedAt != revocation.RevokedAt {
				check.Issues = append(check.Issues, Issue{Code: "revocation_time_mismatch", Severity: "error", Message: "决定 " + root.ID + " 与撤销记录的 revokedAt 不一致"})
			}
		}
		if revocation.ReplacedBy != "" {
			replacement := idx.Decisions[revocation.ReplacedBy]
			if replacement == nil {
				check.Issues = append(check.Issues, Issue{Code: "replacement_missing", Severity: "error", Message: "撤销记录 " + revocation.ID + " 指定的替代决定 " + revocation.ReplacedBy + " 不存在"})
			} else if replacement.Status != "active" {
				check.Issues = append(check.Issues, Issue{Code: "replacement_not_active", Severity: "error", Message: "替代决定 " + replacement.ID + " 状态为 " + replacement.Status + "，不能作为当前有效替代链"})
			}
			foundReplacementEdge := false
			for _, link := range idx.LinksFrom("decision", revocation.ReplacedBy, "decision_replaces_decision") {
				if link.ToType == "decision" && link.ToID == revocation.DecisionID {
					foundReplacementEdge = true
				}
			}
			if !foundReplacementEdge {
				check.Issues = append(check.Issues, Issue{Code: "replacement_link_missing", Severity: "error", Message: "缺少 " + revocation.ReplacedBy + " -> " + revocation.DecisionID + " 的 decision_replaces_decision JSON 连接；撤销必须保留原链和替代链"})
			}
		}
		for _, evidenceID := range revocation.BasisEvidenceIDs {
			if _, ok := idx.Evidence[evidenceID]; !ok {
				check.Issues = append(check.Issues, Issue{Code: "missing_evidence", Severity: "error", Message: "撤销 " + revocation.ID + " 的批准依据证据 " + evidenceID + " 不存在"})
			}
		}
		checkDeclaredIDs(&check, idx, revocation.AffectedDecisionIDs, "affectedDecisionIds")
		checkDeclaredIDs(&check, idx, revocation.BasisLostDecisionIDs, "basisLostDecisionIds")
		checkDeclaredActionIDs(&check, idx, revocation.StoppedActionIDs, "stoppedActionIds")
		checkDeclaredActionIDs(&check, idx, revocation.ReviewActionIDs, "reviewActionIds")
		checkDeclaredActionIDs(&check, idx, revocation.StaleCompletedActionIDs, "staleCompletedActionIds")
		compareRevocationList(&check, "affectedDecisionIds", check.Impact.AffectedDecisionIDs, check.Declared.AffectedDecisionIDs)
		compareRevocationList(&check, "basisLostDecisionIds", check.Impact.BasisLostDecisionIDs, check.Declared.BasisLostDecisionIDs)
		compareRevocationList(&check, "stoppedActionIds", check.Impact.StoppedActionIDs, check.Declared.StoppedActionIDs)
		compareRevocationList(&check, "reviewActionIds", check.Impact.ReviewActionIDs, check.Declared.ReviewActionIDs)
		compareRevocationList(&check, "staleCompletedActionIds", check.Impact.StaleCompletedActionIDs, check.Declared.StaleCompletedActionIDs)
		check.OK = true
		for _, issue := range check.Issues {
			if issue.Severity == "error" {
				check.OK = false
				break
			}
		}
		checks = append(checks, check)
	}
	return checks
}

func checkDeclaredIDs(check *RevocationCheck, idx *Index, ids []string, field string) {
	for _, id := range ids {
		if _, ok := idx.Decisions[id]; !ok {
			check.Issues = append(check.Issues, Issue{Code: "revocation_list_missing", Severity: "error", Message: "撤销 " + check.RevocationID + " 的 " + field + " 包含不存在的决定 " + id})
		}
	}
}

func checkDeclaredActionIDs(check *RevocationCheck, idx *Index, ids []string, field string) {
	for _, id := range ids {
		if _, ok := idx.Actions[id]; !ok {
			check.Issues = append(check.Issues, Issue{Code: "revocation_list_missing", Severity: "error", Message: "撤销 " + check.RevocationID + " 的 " + field + " 包含不存在的行动 " + id})
		}
	}
}

func compareRevocationList(check *RevocationCheck, field string, computed, declared []string) {
	if sameStringSet(computed, declared) {
		return
	}
	check.Issues = append(check.Issues, Issue{
		Code:     "revocation_impact_mismatch",
		Severity: "error",
		Message:  "撤销 " + check.RevocationID + " 的 " + field + " 沿依赖图重算为 " + formatStringList(computed) + "，JSON 记录为 " + formatStringList(declared),
	})
}

func formatStringList(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	result := "["
	for i, value := range values {
		if i > 0 {
			result += ", "
		}
		result += value
	}
	return result + "]"
}
