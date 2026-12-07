package coverchain

// Finding 是一条检查发现。可选字段按出现场景省略，字段顺序与输出 JSON 保持一致。
type Finding struct {
	Code        string   `json:"code"`
	Severity    string   `json:"severity"`
	Message     string   `json:"message"`
	ChainID     string   `json:"chainId,omitempty"`
	ItemIDs     []string `json:"itemIds,omitempty"`
	LinkIDs     []string `json:"linkIds,omitempty"`
	ExemptionID string   `json:"exemptionId,omitempty"`
}

// PathReport 是一个需求根下的一条完整追溯路径。
type PathReport struct {
	PathID        string   `json:"pathId"`
	NodeIDs       []string `json:"nodeIds"`
	LinkIDs       []string `json:"linkIds"`
	BrokenLinkIDs []string `json:"brokenLinkIds,omitempty"`
	Verified      bool     `json:"verified"`
	OpenNodeIDs   []string `json:"openNodeIds,omitempty"`
}

// RootReport 是一个需求根的覆盖结论。
type RootReport struct {
	RootID            string       `json:"rootId"`
	Title             string       `json:"title"`
	Status            string       `json:"status"`
	Approximate       bool         `json:"approximate"`
	CoverageState     string       `json:"coverageState"`
	Paths             []PathReport `json:"paths"`
	IssueCodes        []string     `json:"issueCodes"`
	WithdrawalID      string       `json:"withdrawalId,omitempty"`
	Disposition       string       `json:"disposition,omitempty"`
	ExemptionIDs      []string     `json:"exemptionIds"`
	BrokenLinkIDs     []string     `json:"brokenLinkIds,omitempty"`
	StaleCompletedIDs []string     `json:"staleCompletedIds,omitempty"`
	PausedIDs         []string     `json:"pausedIds,omitempty"`
}

// ChainNode 是撤回链路上的一个节点，附带原始状态与生效状态。
type ChainNode struct {
	ID             string `json:"id"`
	Stage          Stage  `json:"stage"`
	Title          string `json:"title"`
	RawStatus      string `json:"rawStatus"`
	EffectiveState string `json:"effectiveState"`
}

// ChainReport 是撤回父需求后枚举出来的一条子链路。
type ChainReport struct {
	ChainID          string      `json:"chainId"`
	WithdrawalID     string      `json:"withdrawalId"`
	RootID           string      `json:"rootId"`
	SubRequirementID string      `json:"subRequirementId"`
	Path             []string    `json:"path"`
	Nodes            []ChainNode `json:"nodes"`
	LinkIDs          []string    `json:"linkIds"`
	UnfinishedIDs    []string    `json:"unfinishedIds"`
	Disposition      string      `json:"disposition"`
}

// ExemptionReport 是带校验结论的人工豁免。
type ExemptionReport struct {
	ID                     string          `json:"id"`
	TargetID               string          `json:"targetId"`
	Kind                   string          `json:"kind"`
	Approver               string          `json:"approver"`
	Reason                 string          `json:"reason"`
	RemainingCoverageBasis string          `json:"remainingCoverageBasis"`
	EvidenceIDs            []string        `json:"evidenceIds"`
	CreatedAt              string          `json:"createdAt"`
	Valid                  bool            `json:"valid"`
	ValidationIssues       []Finding       `json:"validationIssues,omitempty"`
	EvidenceHealthy        map[string]bool `json:"evidenceHealthy"`
}

// Metrics 是覆盖口径的汇总数字。
type Metrics struct {
	ItemCount                        int            `json:"itemCount"`
	LinkCount                        int            `json:"linkCount"`
	FindingCount                     int            `json:"findingCount"`
	IssueCounts                      map[string]int `json:"issueCounts"`
	OrphanItemCount                  int            `json:"orphanItemCount"`
	OrphanComponentCount             int            `json:"orphanComponentCount"`
	BrokenLinkCount                  int            `json:"brokenLinkCount"`
	ConflictCount                    int            `json:"conflictCount"`
	ExemptionTotal                   int            `json:"exemptionTotal"`
	ExemptionValid                   int            `json:"exemptionValid"`
	ExemptionCredited                int            `json:"exemptionCredited"`
	ExemptionInvalid                 int            `json:"exemptionInvalid"`
	RootCount                        int            `json:"rootCount"`
	StateCounts                      map[string]int `json:"stateCounts"`
	RawCompletedDownstreamItems      int            `json:"rawCompletedDownstreamItems"`
	EffectiveTraceableCompletedItems int            `json:"effectiveTraceableCompletedItems"`
	StaleCompletedUnderWithdrawal    int            `json:"staleCompletedUnderWithdrawal"`
	PausedUnfinishedChainCount       int            `json:"pausedUnfinishedChainCount"`
	StaleFullyCompletedChainCount    int            `json:"staleFullyCompletedChainCount"`
	CoveredRootCount                 int            `json:"coveredRootCount"`
	ExemptedRootCount                int            `json:"exemptedRootCount"`
	CoveragePercent                  float64        `json:"coveragePercent"`
	AdjustedCoveragePercent          float64        `json:"adjustedCoveragePercent"`
}

// LinkChecksDoc 对应 artifacts/link_checks.json。
type LinkChecksDoc struct {
	Schema      string    `json:"schema"`
	GeneratedAt string    `json:"generatedAt"`
	Summary     Metrics   `json:"summary"`
	Findings    []Finding `json:"findings"`
}

// WithdrawalChainsDoc 对应 artifacts/withdrawal_chains.json。
type WithdrawalChainsDoc struct {
	Schema      string        `json:"schema"`
	GeneratedAt string        `json:"generatedAt"`
	Withdrawals []Withdrawal  `json:"withdrawals"`
	Chains      []ChainReport `json:"chains"`
}

// ExemptionsDoc 对应 artifacts/exemptions.json。
type ExemptionsDoc struct {
	Schema      string            `json:"schema"`
	GeneratedAt string            `json:"generatedAt"`
	Exemptions  []ExemptionReport `json:"exemptions"`
}

// CoverageReport 对应 artifacts/coverage_report.json，是汇总主报告。
type CoverageReport struct {
	Schema           string            `json:"schema"`
	GeneratedAt      string            `json:"generatedAt"`
	ProjectSource    string            `json:"projectSource"`
	Findings         []Finding         `json:"findings"`
	OrphanComponents [][]string        `json:"orphanComponents"`
	RootReports      []RootReport      `json:"rootReports"`
	Withdrawals      []Withdrawal      `json:"withdrawals"`
	WithdrawalChains []ChainReport     `json:"withdrawalChains"`
	Exemptions       []ExemptionReport `json:"exemptions"`
	Metrics          Metrics           `json:"metrics"`
}

// Bundle 是一次分析产出的四份文档。
type Bundle struct {
	LinkChecks       LinkChecksDoc
	WithdrawalChains WithdrawalChainsDoc
	Exemptions       ExemptionsDoc
	Coverage         CoverageReport
	Metrics          Metrics
	Findings         []Finding
}
