package evidencepack

import (
	"errors"
	"fmt"
)

// ErrMissing is returned by a Source for a kind that the current data set
// cannot provide. The builder turns it into a gap instead of failing.
var ErrMissing = errors.New("evidence missing")

// Source supplies evidence for one data version. Each method returns one
// artifact for a kind, or ErrMissing when that evidence is unavailable.
type Source interface {
	DataVersion() string
	Query() (Artifact, error)
	Chart() (Artifact, error)
	Sample() (Artifact, error)
	ModelVersion() (Artifact, error)
}

// MockSource is an in-memory, local Source used to simulate missing items.
// Every kind named in Missing behaves as if the data set had no evidence.
type MockSource struct {
	Version string
	Missing map[Kind]bool
}

// NewMockSource builds a mock for dataVersion; missing lists absent kinds.
func NewMockSource(dataVersion string, missing ...Kind) *MockSource {
	m := &MockSource{Version: dataVersion, Missing: map[Kind]bool{}}
	for _, k := range missing {
		if k.Valid() {
			m.Missing[k] = true
		}
	}
	return m
}

// DataVersion identifies the underlying data snapshot.
func (m *MockSource) DataVersion() string { return m.Version }

func (m *MockSource) artifact(k Kind, title string, body string) (Artifact, error) {
	if m.Missing[k] {
		return Artifact{}, fmt.Errorf("%w: 本地 mock 未提供%s", ErrMissing, k.Name())
	}
	return Artifact{
		Kind:    k,
		ID:      fmt.Sprintf("%s-%s", m.Version, k),
		Title:   title,
		Content: []byte(body),
		Metadata: map[string]string{
			"data_version": m.Version,
			"source":       "local-mock",
		},
	}, nil
}

// Query returns the query evidence or a missing error.
func (m *MockSource) Query() (Artifact, error) {
	body := "SELECT segment, count(*) AS users FROM events GROUP BY segment ORDER BY users DESC;"
	return m.artifact(KindQuery, "用户分群统计查询", body)
}

// Chart returns the chart evidence or a missing error.
func (m *MockSource) Chart() (Artifact, error) {
	body := "chart: bar(segment -> users), rendered_from=用户分群统计查询"
	return m.artifact(KindChart, "用户分群柱状图", body)
}

// Sample returns the sample evidence or a missing error.
func (m *MockSource) Sample() (Artifact, error) {
	body := "sample: 1000 rows drawn from events, seed=20261208"
	return m.artifact(KindSample, "事件抽样数据(1000 行)", body)
}

// ModelVersion returns the model version evidence or a missing error.
func (m *MockSource) ModelVersion() (Artifact, error) {
	body := "model: churn-rf v7.2.1, trained_on=" + m.Version
	return m.artifact(KindModelVersion, "流失预测模型 v7.2.1", body)
}
