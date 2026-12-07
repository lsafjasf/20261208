package evidencepack

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// fetched pairs a kind with the source call outcome.
type fetched struct {
	kind     Kind
	artifact Artifact
	err      error
}

// fetchAll asks the source for every required kind in a fixed order.
func fetchAll(src Source) []fetched {
	callers := []struct {
		kind Kind
		call func() (Artifact, error)
	}{
		{KindQuery, src.Query},
		{KindChart, src.Chart},
		{KindSample, src.Sample},
		{KindModelVersion, src.ModelVersion},
	}
	out := make([]fetched, 0, len(callers))
	for _, c := range callers {
		art, err := c.call()
		out = append(out, fetched{kind: c.kind, artifact: art, err: err})
	}
	return out
}

// buildID is deterministic: it covers the data version and the content of
// every present artifact. Timestamps are deliberately excluded, so rebuilding
// the same data yields the same ID, while updated data yields a new package.
func buildID(version string, artifacts []Artifact) (string, error) {
	type part struct {
		Kind    Kind   `json:"kind"`
		ID      string `json:"id"`
		Content string `json:"content_sha256"`
	}
	parts := make([]part, 0, len(artifacts))
	for _, art := range artifacts {
		parts = append(parts, part{
			Kind:    art.Kind,
			ID:      art.ID,
			Content: hashBytes(art.Content),
		})
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Kind < parts[j].Kind })
	payload := struct {
		DataVersion string `json:"data_version"`
		Parts       []part `json:"parts"`
	}{DataVersion: version, Parts: parts}
	sum, err := canonicalHash(payload)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pkg-%s-%s", version, sum[:12]), nil
}

// Build assembles a package manifest in memory from a source. It never fails
// on missing evidence; gaps and check results capture the shortfall instead.
func Build(src Source, now time.Time) (*Package, error) {
	if src == nil {
		return nil, errors.New("nil source")
	}
	rows := fetchAll(src)

	pkg := &Package{
		DataVersion: src.DataVersion(),
		CreatedAt:   now.UTC(),
		Artifacts:   []Artifact{},
		Checks:      []CheckResult{},
		Gaps:        []GapItem{},
		QueryRepro:  []QueryRepro{},
		Files:       map[string]string{},
	}

	for _, row := range rows {
		result := CheckResult{Kind: row.kind, Name: row.kind.Name()}
		if errors.Is(row.err, ErrMissing) {
			result.Present = false
			result.Detail = row.err.Error()
			pkg.Gaps = append(pkg.Gaps, GapItem{
				Kind:   row.kind,
				Name:   row.kind.Name(),
				Reason: row.err.Error(),
			})
		} else if row.err != nil {
			return nil, fmt.Errorf("收集%s失败: %w", row.kind.Name(), row.err)
		} else {
			result.Present = true
			result.ID = row.artifact.ID
			pkg.Artifacts = append(pkg.Artifacts, row.artifact)
			if row.kind == KindQuery {
				pkg.QueryRepro = append(pkg.QueryRepro, BuildQueryRepro(row.artifact, now))
			}
		}
		pkg.Checks = append(pkg.Checks, result)
	}

	pkg.Complete = len(pkg.Gaps) == 0
	id, err := buildID(pkg.DataVersion, pkg.Artifacts)
	if err != nil {
		return nil, err
	}
	pkg.ID = id
	return pkg, nil
}
