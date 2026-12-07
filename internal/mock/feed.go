package mock

import (
	"fmt"
	"time"

	"loadforecast/internal/domain"
)

// BuildObservations 在 [start, start+hours) 内逐小时生成实际观测，
// 实际值由基线叠加当前生效的负荷冲击得到。
func BuildObservations(
	start time.Time,
	hours int,
	shocks []LoadShock,
) []domain.Observation {
	out := make([]domain.Observation, 0, hours)
	for i := 0; i < hours; i++ {
		at := start.Add(time.Duration(i) * time.Hour)
		active := ""
		for _, sh := range shocks {
			if sh.Affects(at) {
				active = sh.ID
				break
			}
		}
		out = append(out, domain.Observation{
			ID:       fmt.Sprintf("obs-%02d", i+1),
			At:       at,
			ActualMW: ActualAt(at, shocks),
			ShockID:  active,
		})
	}
	return out
}
