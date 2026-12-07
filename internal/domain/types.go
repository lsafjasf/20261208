package domain

import "time"

// MetricStatus 是指标的覆盖状态。未满足覆盖条件的指标一律停留在待补状态。
type MetricStatus string

const (
	MetricPending MetricStatus = "pending" // 待补：缺口未关闭
	MetricCovered MetricStatus = "covered" // 已覆盖：至少一条有效证据且所有主张有据
)

// GapStatus 描述覆盖缺口是否关闭。负责人确认前缺口不会关闭。
type GapStatus string

const (
	GapOpen   GapStatus = "open"
	GapClosed GapStatus = "closed"
)

// EvidenceKind 区分证据引用指向具体章节还是附件。
type EvidenceKind string

const (
	EvidenceSection    EvidenceKind = "section"
	EvidenceAttachment EvidenceKind = "attachment"
)

// Clause 是申请书中的条款，条款与章节、附件证据通过指标建立映射。
type Clause struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	MetricIDs   []string `json:"metricIds"`
	Description string   `json:"description,omitempty"`
}

// Metric 是需要被证据覆盖的指标。
type Metric struct {
	ID       string `json:"id"`
	ClauseID string `json:"clauseId"`
	Name     string `json:"name"`
	// Owner 是负责确认缺口能否关闭的负责人。
	Owner string `json:"owner"`
}

// Claim 是申请书中的一项主张。摘要中的表述不能单独作为证据，
// 必须落到具体章节或附件版本上才算有据。
type Claim struct {
	ID       string `json:"id"`
	MetricID string `json:"metricId"`
	Text     string `json:"text"`
	// InSummary 标记该主张目前只出现在摘要里。
	InSummary bool `json:"inSummary,omitempty"`
}

// Section 是申请书的具体章节。
type Section struct {
	ID       string `json:"id"`
	Number   string `json:"number"`
	Title    string `json:"title"`
	MetricID string `json:"metricId,omitempty"`
}

// Attachment 是附件条目，其内容按版本替换。
type Attachment struct {
	ID       string              `json:"id"`
	Name     string              `json:"name"`
	Versions []AttachmentVersion `json:"versions"`
}

// AttachmentVersion 是附件的一个版本。版本替换后旧版本 superseded=true。
type AttachmentVersion struct {
	Version    string    `json:"version"`
	SHA256     string    `json:"sha256,omitempty"`
	UploadedAt time.Time `json:"uploadedAt"`
	Superseded bool      `json:"superseded"`
}

// Current 返回附件当前（未被替换）版本；没有则返回 false。
func (a Attachment) Current() (AttachmentVersion, bool) {
	for _, version := range a.Versions {
		if !version.Superseded {
			return version, true
		}
	}
	return AttachmentVersion{}, false
}

// EvidenceRef 把一处证据（章节或附件版本）与指标、主张建立映射。
// 同一指标由多处证据支撑时，每个引用分别记录各自的章节/附件关系。
type EvidenceRef struct {
	ID       string       `json:"id"`
	MetricID string       `json:"metricId"`
	ClaimID  string       `json:"claimId,omitempty"`
	Kind     EvidenceKind `json:"kind"`

	// Kind=section 时使用。
	SectionID string `json:"sectionId,omitempty"`

	// Kind=attachment 时使用，必须精确到附件版本。
	AttachmentID string `json:"attachmentId,omitempty"`
	Version      string `json:"version,omitempty"`

	// SectionRelation 分别说明该处证据与指标/章节的关系。
	SectionRelation string `json:"sectionRelation"`
}

// IsActive 判断证据引用是否仍然计入覆盖。
func (r EvidenceRef) IsActive(registry *Registry) bool {
	switch r.Kind {
	case EvidenceSection:
		_, ok := registry.Section(r.SectionID)
		return ok
	case EvidenceAttachment:
		attachment, ok := registry.Attachment(r.AttachmentID)
		if !ok {
			return false
		}
		current, ok := attachment.Current()
		return ok && current.Version == r.Version
	default:
		return false
	}
}

// SignOff 是负责人对缺口的签核记录，按 JSON 文件保留每次签核依据。
type SignOff struct {
	ID        string    `json:"id"`
	MetricID  string    `json:"metricId"`
	Owner     string    `json:"owner"`
	Decision  string    `json:"decision"` // approved / rejected
	Reason    string    `json:"reason"`
	BasisRefs []string  `json:"basisRefs"` // 签核所依据的证据引用 ID
	CreatedAt time.Time `json:"createdAt"`
	Confirmed bool      `json:"confirmed"`
}

// Registry 汇总一个数据目录下的全部台账数据。
type Registry struct {
	Clauses     []Clause      `json:"clauses"`
	Metrics     []Metric      `json:"metrics"`
	Claims      []Claim       `json:"claims"`
	Sections    []Section     `json:"sections"`
	Attachments []Attachment  `json:"attachments"`
	Evidence    []EvidenceRef `json:"evidence"`
	SignOffs    []SignOff     `json:"signOffs"`
}
