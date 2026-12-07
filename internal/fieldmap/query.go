package fieldmap

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Record is one local mock data row keyed by physical field name.
type Record struct {
	Table         string            `json:"table"`
	SchemaVersion string            `json:"schemaVersion"`
	Values        map[string]string `json:"values"`
}

// Contribution explains how one qualified field contributed to a metric.
type Contribution struct {
	MappingID      string  `json:"mappingId,omitempty"`
	Ref            Ref     `json:"ref"`
	Rows           int     `json:"rows"`
	Sum            float64 `json:"sum,omitempty"`
	DistinctValues int     `json:"distinctValues,omitempty"`
}

// MappingGate describes whether one required mapping can enable a query.
type MappingGate struct {
	MappingID string   `json:"mappingId"`
	Status    string   `json:"status"`
	Ready     bool     `json:"ready"`
	Problems  []string `json:"problems,omitempty"`
}

// MetricResult is the gated query result and its complete denominator route.
type MetricResult struct {
	MetricID                 string         `json:"metricId"`
	MetricName               string         `json:"metricName"`
	Status                   string         `json:"status"`
	Allowed                  bool           `json:"allowed"`
	BlockReason              string         `json:"blockReason,omitempty"`
	Gates                    []MappingGate  `json:"gates"`
	MissingMappingIDs        []string       `json:"missingMappingIds"`
	NumeratorTotal           float64        `json:"numeratorTotal"`
	DenominatorTotal         int            `json:"denominatorTotal"`
	Value                    *float64       `json:"value,omitempty"`
	Unit                     string         `json:"unit,omitempty"`
	Grain                    string         `json:"grain,omitempty"`
	NumeratorContributions   []Contribution `json:"numeratorContributions"`
	DenominatorContributions []Contribution `json:"denominatorContributions"`
	DenominatorDestination   string         `json:"denominatorDestination"`
}

// RawFieldSummary is the naive interpretation of one physical field ID.
type RawFieldSummary struct {
	Ref            Ref     `json:"ref"`
	Rows           int     `json:"rows"`
	Numeric        bool    `json:"numeric"`
	NumericSum     float64 `json:"numericSum,omitempty"`
	DistinctValues int     `json:"distinctValues"`
}

// StalePair shows one semantic metric split across old and new field IDs.
type StalePair struct {
	CanonicalMeaning string          `json:"canonicalMeaning"`
	Unit             string          `json:"unit"`
	Grain            string          `json:"grain"`
	Source           RawFieldSummary `json:"source"`
	Target           RawFieldSummary `json:"target"`
	Warning          string          `json:"warning"`
}

type resolvedRef struct {
	MappingID string
	Ref       Ref
}

// RefreshRoutes recomputes route enabled flags from persisted mapping gates.
func (l *Ledger) RefreshRoutes() {
	for i := range l.Routes {
		required := append(append([]string{}, l.Routes[i].NumeratorMappingIDs...), l.Routes[i].DenominatorMappingIDs...)
		enabled := true
		for _, id := range required {
			mapping, ok := l.MappingByID(id)
			if !ok || !mappingGateReady(mapping) {
				enabled = false
				break
			}
		}
		l.Routes[i].Enabled = enabled
	}
}

// RunQuery evaluates a metric and appends the allow/block decision to the ledger.
func RunQuery(ledger *Ledger, records []Record, metricID string, now time.Time) (*MetricResult, error) {
	ledger.RefreshRoutes()
	result, err := EvaluateQuery(ledger, records, metricID)
	allowed := err == nil
	reason := ""
	missing := []string{}
	if result != nil {
		reason = result.BlockReason
		missing = append(missing, result.MissingMappingIDs...)
	}
	if err != nil && !errors.Is(err, ErrQueryDisabled) {
		allowed = false
		reason = err.Error()
	}
	ledger.AddQueryAudit(QueryAudit{
		MetricID: metricID,
		Allowed:  allowed,
		Reason:   reason,
		Missing:  missing,
	}, now)
	return result, err
}

// EvaluateQuery resolves a metric only when every required mapping is confirmed
// and still satisfies the meaning/unit/grain gate.
func EvaluateQuery(ledger *Ledger, records []Record, metricID string) (*MetricResult, error) {
	route, ok := ledger.RouteByID(metricID)
	if !ok {
		return nil, fmt.Errorf("metric route %q not found", metricID)
	}
	result := &MetricResult{
		MetricID:                 route.MetricID,
		MetricName:               route.MetricName,
		Status:                   "blocked",
		Allowed:                  false,
		Gates:                    []MappingGate{},
		MissingMappingIDs:        []string{},
		NumeratorContributions:   []Contribution{},
		DenominatorContributions: []Contribution{},
		DenominatorDestination:   fmt.Sprintf("ledger:/metricRoutes/%s/denominatorMappingIds", route.MetricID),
	}

	required := append(append([]string{}, route.NumeratorMappingIDs...), route.DenominatorMappingIDs...)
	for _, mappingID := range required {
		mapping, found := ledger.MappingByID(mappingID)
		gate := MappingGate{MappingID: mappingID, Status: string(MappingPending), Ready: false, Problems: []string{}}
		if !found {
			gate.Problems = append(gate.Problems, "mapping not persisted")
			result.Gates = append(result.Gates, gate)
			result.MissingMappingIDs = append(result.MissingMappingIDs, mappingID)
			continue
		}
		gate.Status = string(mapping.Status)
		if problems := mappingGateProblems(mapping); len(problems) > 0 {
			gate.Problems = problems
			result.Gates = append(result.Gates, gate)
			result.MissingMappingIDs = append(result.MissingMappingIDs, mappingID)
			continue
		}
		gate.Ready = true
		result.Gates = append(result.Gates, gate)
	}

	if len(result.MissingMappingIDs) > 0 {
		result.BlockReason = "all numerator and denominator mappings require human confirmation with matching meaning, unit, and grain"
		return result, ErrQueryDisabled
	}

	numeratorRefs, err := resolveRouteRefs(ledger, route.NumeratorMappingIDs)
	if err != nil {
		return nil, err
	}
	denominatorRefs, err := resolveRouteRefs(ledger, route.DenominatorMappingIDs)
	if err != nil {
		return nil, err
	}
	result.NumeratorContributions = aggregateRefs(records, numeratorRefs, true)
	result.DenominatorContributions = aggregateRefs(records, denominatorRefs, false)
	for _, contribution := range result.NumeratorContributions {
		result.NumeratorTotal += contribution.Sum
	}
	for _, contribution := range result.DenominatorContributions {
		result.DenominatorTotal += contribution.DistinctValues
	}
	result.NumeratorTotal = round2(result.NumeratorTotal)
	result.Status = "enabled"
	result.Allowed = true
	result.Unit = route.Unit
	result.Grain = route.Grain
	if result.DenominatorTotal > 0 {
		value := round2(result.NumeratorTotal / float64(result.DenominatorTotal))
		result.Value = &value
	}
	return result, nil
}

func mappingGateReady(mapping Mapping) bool {
	return len(mappingGateProblems(mapping)) == 0
}

func mappingGateProblems(mapping Mapping) []string {
	var problems []string
	if mapping.Status != MappingConfirmed {
		problems = append(problems, "mapping status is "+string(mapping.Status))
	}
	if mapping.Review == nil {
		problems = append(problems, "human review is missing")
		return problems
	}
	reviewed := Dimensions{Meaning: mapping.Review.Meaning, Unit: mapping.Review.Unit, Grain: mapping.Review.Grain}
	if differences := reviewed.Differences(mapping.SourceDimensions); len(differences) > 0 {
		problems = append(problems, "review does not match source: "+joinErrors(differences))
	}
	if differences := reviewed.Differences(mapping.TargetDimensions); len(differences) > 0 {
		problems = append(problems, "review does not match target: "+joinErrors(differences))
	}
	if differences := mapping.SourceDimensions.Differences(mapping.TargetDimensions); len(differences) > 0 {
		problems = append(problems, "source and target dimensions differ: "+joinErrors(differences))
	}
	return problems
}

func resolveRouteRefs(ledger *Ledger, mappingIDs []string) ([]resolvedRef, error) {
	var refs []resolvedRef
	seen := make(map[string]struct{})
	for _, mappingID := range mappingIDs {
		mapping, ok := ledger.MappingByID(mappingID)
		if !ok {
			return nil, fmt.Errorf("route references missing mapping %q", mappingID)
		}
		for _, ref := range []Ref{mapping.Source, mapping.Target} {
			if _, exists := seen[ref.Key()]; exists {
				continue
			}
			seen[ref.Key()] = struct{}{}
			refs = append(refs, resolvedRef{MappingID: mappingID, Ref: ref})
		}
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Ref.Display() < refs[j].Ref.Display() })
	return refs, nil
}

type contributionAccumulator struct {
	contribution Contribution
	values       map[string]struct{}
}

func aggregateRefs(records []Record, refs []resolvedRef, numeric bool) []Contribution {
	accumulators := make(map[string]*contributionAccumulator)
	var order []string
	for _, item := range refs {
		key := item.Ref.Key()
		if _, exists := accumulators[key]; exists {
			continue
		}
		accumulators[key] = &contributionAccumulator{
			contribution: Contribution{MappingID: item.MappingID, Ref: item.Ref},
			values:       make(map[string]struct{}),
		}
		order = append(order, key)
	}

	for _, record := range records {
		for _, item := range refs {
			if record.Table != item.Ref.Table || record.SchemaVersion != item.Ref.SchemaVersion {
				continue
			}
			raw, ok := record.Values[item.Ref.Name]
			if !ok || raw == "" {
				continue
			}
			accumulator := accumulators[item.Ref.Key()]
			accumulator.contribution.Rows++
			accumulator.values[raw] = struct{}{}
			if numeric {
				value, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					continue
				}
				accumulator.contribution.Sum += value
			}
		}
	}

	contributions := make([]Contribution, 0, len(order))
	for _, key := range order {
		accumulator := accumulators[key]
		accumulator.contribution.DistinctValues = len(accumulator.values)
		if numeric {
			accumulator.contribution.Sum = round2(accumulator.contribution.Sum)
		}
		contributions = append(contributions, accumulator.contribution)
	}
	sort.Slice(contributions, func(i, j int) bool {
		return contributions[i].Ref.Display() < contributions[j].Ref.Display()
	})
	return contributions
}

// SummarizeRawFields groups mock rows by every physical field ID. The result
// intentionally does not apply semantic mappings.
func SummarizeRawFields(records []Record) []RawFieldSummary {
	type accumulator struct {
		summary RawFieldSummary
		values  map[string]struct{}
	}
	byKey := make(map[string]*accumulator)
	for _, record := range records {
		for name, raw := range record.Values {
			ref := Ref{Table: record.Table, SchemaVersion: record.SchemaVersion, Name: name}
			key := ref.Key()
			acc, ok := byKey[key]
			if !ok {
				acc = &accumulator{summary: RawFieldSummary{Ref: ref}, values: make(map[string]struct{})}
				byKey[key] = acc
			}
			acc.summary.Rows++
			acc.values[raw] = struct{}{}
			if value, err := strconv.ParseFloat(raw, 64); err == nil {
				acc.summary.Numeric = true
				acc.summary.NumericSum += value
			}
		}
	}
	result := make([]RawFieldSummary, 0, len(byKey))
	for _, acc := range byKey {
		acc.summary.DistinctValues = len(acc.values)
		if acc.summary.Numeric {
			acc.summary.NumericSum = round2(acc.summary.NumericSum)
		}
		result = append(result, acc.summary)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Ref.Display() < result[j].Ref.Display() })
	return result
}

// BuildStalePairs identifies semantic aliases whose two physical field IDs are
// both present in raw samples but have not yet been unified by a query route.
func BuildStalePairs(ledger *Ledger, records []Record) []StalePair {
	raw := make(map[string]RawFieldSummary)
	for _, summary := range SummarizeRawFields(records) {
		raw[summary.Ref.Key()] = summary
	}
	matcher := ledger.Matcher()
	var pairs []StalePair
	for _, candidate := range ledger.Candidates {
		if candidate.Kind != CandidateSemanticAlias || !candidate.DimensionMatch {
			continue
		}
		sourceSummary, sourceOK := raw[candidate.Source.Key()]
		targetSummary, targetOK := raw[candidate.Target.Key()]
		if !sourceOK || !targetOK {
			continue
		}
		sourceField, _ := matcher.Field(candidate.Source)
		pairs = append(pairs, StalePair{
			CanonicalMeaning: sourceField.Meaning,
			Unit:             sourceField.Unit,
			Grain:            sourceField.Grain,
			Source:           sourceSummary,
			Target:           targetSummary,
			Warning:          "旧查询按物理字段标识拆成两个指标；确认映射前不会合并",
		})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].CanonicalMeaning < pairs[j].CanonicalMeaning })
	return pairs
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func joinErrors(values []string) string {
	return strings.Join(values, "; ")
}
