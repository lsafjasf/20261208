package pipeline

import (
	"time"

	"nlqlineage/internal/model"
)

// publishedContent 是 bundle_published 事件的稳定负载，不含版本坐标，
// 这样内容哈希不会因坐标填充而产生循环依赖。
type publishedContent struct {
	LineageID   string             `json:"lineage_id"`
	RequestID   string             `json:"request_id"`
	Candidate   model.Candidate    `json:"candidate"`
	Replay      model.ReplayResult `json:"replay"`
	Selection   model.Selection    `json:"selection"`
	PublishedAt time.Time          `json:"published_at"`
}
