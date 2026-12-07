package coverchain

func (e *engine) buildMetrics() {
	m := &e.metrics
	m.ItemCount = len(e.project.Items)
	m.LinkCount = len(e.project.Links)
	m.FindingCount = len(e.allFindings)
	m.IssueCounts = make(map[string]int)
	for _, finding := range e.allFindings {
		m.IssueCounts[finding.Code]++
		switch finding.Code {
		case "broken_link":
			m.BrokenLinkCount++
		case "conflict_cycle", "conflict_duplicate_link", "conflict_reversed_link":
			m.ConflictCount++
		}
	}

	m.OrphanItemCount = len(e.orphanItemSet)
	m.OrphanComponentCount = len(e.orphanComponents)

	m.ExemptionTotal = len(e.exemptionReports)
	withdrawnTargets := e.withdrawalTargetSet()
	for _, exemption := range e.exemptionReports {
		if exemption.Valid {
			m.ExemptionValid++
			if withdrawnTargets[exemption.TargetID] {
				m.ExemptionCredited++
			}
		} else {
			m.ExemptionInvalid++
		}
	}

	m.RootCount = len(e.rootReports)
	m.StateCounts = make(map[string]int)
	coveredRoots := 0
	exemptedRoots := 0
	for _, root := range e.rootReports {
		m.StateCounts[root.CoverageState]++
		switch root.CoverageState {
		case "covered":
			coveredRoots++
		case "withdrawn_exempted":
			exemptedRoots++
		}
	}
	m.CoveredRootCount = coveredRoots
	m.ExemptedRootCount = exemptedRoots

	ownerOfItem := make(map[string]string)
	for rootID, closure := range e.closures {
		for itemID := range closure {
			ownerOfItem[itemID] = rootID
		}
	}

	rawCompleted := 0
	effectiveCompleted := 0
	staleCompleted := 0
	for _, itemID := range e.itemOrder {
		item := e.items[itemID]
		if stageRank[item.Stage] < stageRank[StageDesign] || !DoneStatuses[item.Status] {
			continue
		}
		rawCompleted++
		if e.orphanItemSet[itemID] {
			continue
		}
		owner := ownerOfItem[itemID]
		if owner == "" {
			continue
		}
		if withdrawnTargets[owner] {
			staleCompleted++
		} else {
			effectiveCompleted++
		}
	}
	m.RawCompletedDownstreamItems = rawCompleted
	m.EffectiveTraceableCompletedItems = effectiveCompleted
	m.StaleCompletedUnderWithdrawal = staleCompleted

	for _, chain := range e.chains {
		switch chain.Disposition {
		case "paused_unfinished":
			m.PausedUnfinishedChainCount++
		case "stale_fully_completed":
			m.StaleFullyCompletedChainCount++
		}
	}

	if m.RootCount > 0 {
		m.CoveragePercent = roundOne(float64(coveredRoots) * 100 / float64(m.RootCount))
		m.AdjustedCoveragePercent = roundOne(float64(coveredRoots+exemptedRoots) * 100 / float64(m.RootCount))
	}
}

func nonNilFindings(values []Finding) []Finding {
	if values == nil {
		return []Finding{}
	}
	return values
}

func (e *engine) assemble(generatedAt string) *Bundle {
	findings := nonNilFindings(e.allFindings)
	chains := e.chains
	if chains == nil {
		chains = []ChainReport{}
	}
	exemptions := e.exemptionReports
	if exemptions == nil {
		exemptions = []ExemptionReport{}
	}
	roots := e.rootReports
	if roots == nil {
		roots = []RootReport{}
	}
	orphanComponents := e.orphanComponents
	if orphanComponents == nil {
		orphanComponents = [][]string{}
	}
	withdrawals := e.project.Withdrawals
	if withdrawals == nil {
		withdrawals = []Withdrawal{}
	}
	metrics := e.metrics

	return &Bundle{
		LinkChecks: LinkChecksDoc{
			Schema:      Schema,
			GeneratedAt: generatedAt,
			Summary:     metrics,
			Findings:    findings,
		},
		WithdrawalChains: WithdrawalChainsDoc{
			Schema:      Schema,
			GeneratedAt: generatedAt,
			Withdrawals: withdrawals,
			Chains:      chains,
		},
		Exemptions: ExemptionsDoc{
			Schema:      Schema,
			GeneratedAt: generatedAt,
			Exemptions:  exemptions,
		},
		Coverage: CoverageReport{
			Schema:           Schema,
			GeneratedAt:      generatedAt,
			ProjectSource:    e.project.DataDir,
			Findings:         findings,
			OrphanComponents: orphanComponents,
			RootReports:      roots,
			Withdrawals:      withdrawals,
			WithdrawalChains: chains,
			Exemptions:       exemptions,
			Metrics:          metrics,
		},
		Metrics:  metrics,
		Findings: findings,
	}
}
