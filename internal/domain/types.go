package domain

import (
	"fmt"
	"time"
)

// Point 是预测曲线上的一个时刻点，单位 MW。
type Point struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

// Interval 表示人工调整前后都必须保留的负荷区间，单位 MW。
type Interval struct {
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
}

// Valid 校验区间下界不大于上界且不为负数。
func (in Interval) Valid() bool {
	return in.Lower >= 0 && in.Lower <= in.Upper
}

// String 便于日志与继承说明使用。
func (in Interval) String() string {
	return fmt.Sprintf("[%.2f, %.2f]", in.Lower, in.Upper)
}

// VersionSource 标识一个预测版本的来源。
type VersionSource string

const (
	// SourceBaseline 基线版本：由 mock 历史曲线生成。
	SourceBaseline VersionSource = "baseline"
	// SourceObservation 观测更新版本：新观测驱动的未锁定曲线重算。
	SourceObservation VersionSource = "observation"
	// SourceApproval 审批锁定版本：人工调整区间后锁定。
	SourceApproval VersionSource = "approval"
	// SourceRevocation 撤销审批版本：撤销后留下的新锁定版本。
	SourceRevocation VersionSource = "revocation"
)

// ForecastVersion 是一条不可变的预测版本记录。
type ForecastVersion struct {
	Version       int64         `json:"version"`
	CurveID       string        `json:"curveId"`
	Source        VersionSource `json:"source"`
	Interval      Interval      `json:"interval"`
	Points        []Point       `json:"points"`
	Locked        bool          `json:"locked"`
	ParentVersion int64         `json:"parentVersion"`
	LineageNote   string        `json:"lineageNote"`
	ShockIDs      []string      `json:"shockIds"`
	CreatedAt     time.Time     `json:"createdAt"`
}

// Observation 是来自现场的新实际负荷观测。
type Observation struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	ActualMW  float64   `json:"actualMw"`
	ShockID   string    `json:"shockId"`
	CreatedAt time.Time `json:"createdAt"`
}

// ApprovalRecord 记录一次人工审批（含撤销留痕），单独写入 JSON 文件。
type ApprovalRecord struct {
	ID              string    `json:"id"`
	CurveID         string    `json:"curveId"`
	ApprovedVersion int64     `json:"approvedVersion"`
	BeforeInterval  Interval  `json:"beforeInterval"`
	AfterInterval   Interval  `json:"afterInterval"`
	Reason          string    `json:"reason"`
	Approver        string    `json:"approver"`
	Revoked         bool      `json:"revoked"`
	RevokeVersion   int64     `json:"revokeVersion"`
	RevokeNote      string    `json:"revokeNote"`
	CreatedAt       time.Time `json:"createdAt"`
	RevokedAt       time.Time `json:"revokedAt,omitempty"`
}

// LineageEntry 是预测继承关系的独立留痕条目。
type LineageEntry struct {
	ChildVersion  int64         `json:"childVersion"`
	ParentVersion int64         `json:"parentVersion"`
	CurveID       string        `json:"curveId"`
	Source        VersionSource `json:"source"`
	Note          string        `json:"note"`
	At            time.Time     `json:"at"`
}

// CurveState 描述一条曲线当前的最新版本与锁定状态。
type CurveState struct {
	CurveID       string `json:"curveId"`
	LatestVersion int64  `json:"latestVersion"`
	Locked        bool   `json:"locked"`
}
