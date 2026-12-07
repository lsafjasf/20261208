package domain

import "time"

// CongestionLevel 是本地 mock 构造的拥堵等级。
type CongestionLevel string

const (
	CongestionFree    CongestionLevel = "free"
	CongestionLight   CongestionLevel = "light"
	CongestionHeavy   CongestionLevel = "heavy"
	CongestionBlocked CongestionLevel = "blocked"
)

// Edge 是路网中的一条有向边，拥堵情况由本地 mock 构造。
type Edge struct {
	ID         string          `json:"id"`
	From       string          `json:"from"`
	To         string          `json:"to"`
	BaseWeight float64         `json:"baseWeight"`
	Congestion CongestionLevel `json:"congestion"`
	Source     string          `json:"source"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// EffectiveWeight 拥堵放大后的实际通行代价；blocked 边不可通行。
func (e Edge) EffectiveWeight() (float64, bool) {
	if e.Congestion == CongestionBlocked {
		return 0, false
	}
	multiplier := 1.0
	switch e.Congestion {
	case CongestionLight:
		multiplier = 1.5
	case CongestionHeavy:
		multiplier = 3.0
	}
	return e.BaseWeight * multiplier, true
}

// Resource 是应急资源（避难场所/物资点等）。
type Resource struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Location          string    `json:"location"`
	Capacity          int       `json:"capacity"`
	CapacityConfirmed bool      `json:"capacityConfirmed"`
	UpdatedAt         time.Time `json:"updatedAt"`
	Source            string    `json:"source"`
}

// RouteStep 是路线上的一条边。
type RouteStep struct {
	EdgeID     string          `json:"edgeId"`
	From       string          `json:"from"`
	To         string          `json:"to"`
	Congestion CongestionLevel `json:"congestion"`
	Weight     float64         `json:"weight"`
	Source     string          `json:"source"`
}

// Route 是一次寻路结果，edgeIds 用于后续监测路线是否变化。
type Route struct {
	EdgeIDs   []string    `json:"edgeIds"`
	Steps     []RouteStep `json:"steps"`
	TotalCost float64     `json:"totalCost"`
}

// FilterVerdict 记录单个资源在一次筛选中的结论，地点、容量、更新时间各自带源。
type FilterVerdict struct {
	ResourceID          string        `json:"resourceId"`
	Eligible            bool          `json:"eligible"`
	CapacityUnconfirmed bool          `json:"capacityUnconfirmed"`
	Reasons             []string      `json:"reasons,omitempty"`
	Checks              []CheckResult `json:"checks"`
}

// CheckResult 是一个筛选维度的判定，Source 展示该项数据来自哪里。
type CheckResult struct {
	Dimension string    `json:"dimension"`
	Passed    bool      `json:"passed"`
	Detail    string    `json:"detail"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const (
	KindRecommend = "recommend"
	KindInvalid   = "invalidate"
	KindConfirm   = "confirm"
)

const (
	StatusActive    = "active"
	StatusInvalid   = "invalid"
	StatusConfirmed = "confirmed"
)

// PlanVersion 是进入 JSON 文件的一条不可变版本记录。
type PlanVersion struct {
	Seq         int64           `json:"seq"`
	PlanID      string          `json:"planId"`
	PlanVersion int             `json:"planVersion"`
	Kind        string          `json:"kind"`
	Status      string          `json:"status"`
	Origin      string          `json:"origin"`
	Destination string          `json:"destination"`
	ResourceID  string          `json:"resourceId,omitempty"`
	Route       *Route          `json:"route,omitempty"`
	Optimal     bool            `json:"optimal"`
	Reason      string          `json:"reason,omitempty"`
	Verdicts    []FilterVerdict `json:"verdicts,omitempty"`
	Source      string          `json:"source"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// PlanState 是版本流回放后某个方案的当前状态。
type PlanState struct {
	PlanID      string
	PlanVersion int
	Status      string
	Latest      PlanVersion
}

// IsActive 方案是否仍然有效（人工确认的方案同样要继续被监测）。
func (s PlanState) IsActive() bool {
	return s.Status == StatusActive || s.Status == StatusConfirmed
}
