package mock

import (
	"fmt"
	"time"
)

// ShockKind 描述负荷冲击来源类别。
type ShockKind string

const (
	// WeatherShock 天气突变，例如寒潮或热浪。
	WeatherShock ShockKind = "weather"
	// ScheduleShock 排班调整改变生产/用电节奏。
	ScheduleShock ShockKind = "schedule"
	// MaintenanceShock 检修计划压减负荷。
	MaintenanceShock ShockKind = "maintenance"
)

// LoadShock 是 mock 提供的一次负荷冲击事件。
type LoadShock struct {
	ID      string    `json:"id"`
	Kind    ShockKind `json:"kind"`
	StartAt time.Time `json:"startAt"`
	EndAt   time.Time `json:"endAt"`
	// DeltaMW 为该冲击在作用窗口内的负荷增量（可为负）。
	DeltaMW float64 `json:"deltaMw"`
	// NoiseMW 是叠加到观测上的随机扰动幅度。
	NoiseMW float64 `json:"noiseMw"`
	Summary string  `json:"summary"`
}

// Affects 判断冲击是否覆盖给定时刻。
func (sh LoadShock) Affects(at time.Time) bool {
	return !at.Before(sh.StartAt) && at.Before(sh.EndAt)
}

// Source 是本地 mock 冲击源，确定性输出、不依赖外部服务。
type Source struct {
	base time.Time
}

// NewSource 以 base 为时间原点创建 mock 冲击源。
func NewSource(base time.Time) *Source {
	return &Source{base: base}
}

// DefaultShocks 构造三类典型冲击，窗口按小时排列、互不重叠。
func (s *Source) DefaultShocks() []LoadShock {
	hour := func(n int) time.Time { return s.base.Add(time.Duration(n) * time.Hour) }
	return []LoadShock{
		{
			ID:      "shock-weather-1",
			Kind:    WeatherShock,
			StartAt: hour(1),
			EndAt:   hour(4),
			DeltaMW: 120,
			NoiseMW: 8,
			Summary: "寒潮来袭，采暖负荷抬升",
		},
		{
			ID:      "shock-schedule-1",
			Kind:    ScheduleShock,
			StartAt: hour(4),
			EndAt:   hour(7),
			DeltaMW: 60,
			NoiseMW: 5,
			Summary: "夜班并入早班，排班调整抬升负荷",
		},
		{
			ID:      "shock-maintenance-1",
			Kind:    MaintenanceShock,
			StartAt: hour(7),
			EndAt:   hour(10),
			DeltaMW: -90,
			NoiseMW: 6,
			Summary: "2 号机组检修，负荷压减",
		},
	}
}

// ShockByID 按 ID 查找冲击。
func (s *Source) ShockByID(id string) (LoadShock, bool) {
	for _, sh := range s.DefaultShocks() {
		if sh.ID == id {
			return sh, true
		}
	}
	return LoadShock{}, false
}

// Describe 返回冲击的人类可读说明，用于继承关系注释。
func (sh LoadShock) Describe() string {
	return fmt.Sprintf("%s 冲击 %s（%+.0fMW，%s）", sh.Kind, sh.ID, sh.DeltaMW, sh.Summary)
}
