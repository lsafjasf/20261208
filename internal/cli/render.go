package cli

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"archiveentity/internal/archive"
	"archiveentity/internal/candidates"
	"archiveentity/internal/model"
)

type EntitySummary struct {
	ID          string         `json:"id"`
	Label       string         `json:"label"`
	Kind        string         `json:"kind"`
	Status      string         `json:"status"`
	Origin      string         `json:"origin"`
	RecordCount int            `json:"recordCount"`
	Span        model.TimeSpan `json:"span"`
	Names       []string       `json:"names"`
	SourceIDs   []string       `json:"sourceIds"`
	ParentIDs   []string       `json:"parentIds,omitempty"`
}

type VerifyResult struct {
	OK             bool   `json:"ok"`
	Fingerprint    string `json:"fingerprint"`
	Revisions      int    `json:"revisions"`
	AccessEvents   int    `json:"accessEvents"`
	Records        int    `json:"records"`
	Entities       int    `json:"entities"`
	ActiveEntities int    `json:"activeEntities"`
}

func summarize(st *model.State, e model.Entity) (EntitySummary, error) {
	records, err := st.RecordsForEntity(e.ID)
	if err != nil {
		return EntitySummary{}, err
	}
	span := model.AggregateSpan(records)
	s := EntitySummary{
		ID: e.ID, Label: e.Label, Kind: e.Kind, Status: string(e.Status), Origin: e.Origin,
		RecordCount: len(e.RecordIDs),
		ParentIDs:   append([]string{}, e.ParentIDs...),
		Span:        span,
	}
	names, sources := map[string]bool{}, map[string]bool{}
	for _, r := range records {
		names[r.Name] = true
		sources[r.SourceID] = true
	}
	for n := range names {
		s.Names = append(s.Names, n)
	}
	for sid := range sources {
		s.SourceIDs = append(s.SourceIDs, sid)
	}
	sort.Strings(s.Names)
	sort.Strings(s.SourceIDs)
	return s, nil
}

func printImportResult(w io.Writer, r archive.ImportResult) {
	if r.AlreadyKnown {
		fmt.Fprintf(w, "batch %s already replayed; no records added\n", r.BatchID)
		return
	}
	fmt.Fprintf(w, "batch %s: +%d sources, +%d records, +%d independent entities, skipped=%d (revision %s)\n",
		r.BatchID, r.AddedSources, r.AddedRecords, r.AddedEntities, r.Skipped, r.RevisionID)
}

func printRecords(w io.Writer, records []model.Record) {
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "TIME\tKIND\tORIGINAL NAME\tCONTEXT\tSOURCE\tRECORD")
	for _, r := range records {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Time.RangeLabel(), r.Kind, r.Name, r.Context, r.SourceID, r.ID)
	}
	tw.Flush()
}

func printEntitySummaries(w io.Writer, rows []EntitySummary) {
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ENTITY\tSTATUS\tKIND\tLABEL\tSPAN\tRECORDS\tORIGINAL NAMES")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\t%s\n",
			r.ID, r.Status, r.Kind, r.Label, r.Span.RangeLabel(), r.RecordCount, strings.Join(r.Names, " / "))
	}
	tw.Flush()
}

func printEntityView(w io.Writer, v model.EntityView) {
	e := v.Entity
	fmt.Fprintf(w, "ENTITY %s  [%s]\n", e.ID, e.Status)
	fmt.Fprintf(w, "  label:   %s\n", e.Label)
	fmt.Fprintf(w, "  kind:    %s   origin: %s   span: %s\n", e.Kind, e.Origin, v.Span.RangeLabel())
	if len(e.ParentIDs) > 0 {
		fmt.Fprintf(w, "  parents: %s\n", strings.Join(e.ParentIDs, ", "))
	}
	if e.MergedInto != "" {
		fmt.Fprintf(w, "  merged into: %s\n", e.MergedInto)
	}
	if len(e.SplitInto) > 0 {
		fmt.Fprintf(w, "  split into: %s\n", strings.Join(e.SplitInto, ", "))
	}
	if len(e.Basis) > 0 {
		fmt.Fprintln(w, "  basis:")
		for _, b := range e.Basis {
			fmt.Fprintf(w, "    - %s\n", b)
		}
	}
	if len(e.Citations) > 0 {
		fmt.Fprintf(w, "  citations: %s\n", strings.Join(e.Citations, ", "))
	}
	fmt.Fprintf(w, "  members (%d):\n", len(v.Members))
	for _, m := range v.Members {
		trace := m.Source.Citation
		if !m.Traceable {
			trace = "UNTRACEABLE - hint only"
		}
		fmt.Fprintf(w, "    [%s] %s | %s | %s | %s\n",
			m.Time.RangeLabel(), m.Name, m.Context, m.SourceID, trace)
	}
	if len(v.Timeline) > 0 {
		fmt.Fprintln(w, "  timeline:")
		for _, t := range v.Timeline {
			fmt.Fprintf(w, "    %s  %s  (%s, %s)\n", t.Time.RangeLabel(), t.Name, t.Context, t.RecordID)
		}
	}
}

func printCandidates(w io.Writer, cs []candidates.Candidate) {
	fmt.Fprintln(w, "HINT-ONLY: candidates never merge entities. Verify sources/context/time, then merge manually.")
	if len(cs) == 0 {
		fmt.Fprintln(w, "no same-name candidates among active entities")
		return
	}
	for _, c := range cs {
		fmt.Fprintf(w, "\n[%s] %s  key=%s\n", assessmentLabel(c.Assessment), c.Kind, c.Key)
		fmt.Fprintf(w, "  entities: %s\n", strings.Join(c.EntityIDs, " <> "))
		fmt.Fprintf(w, "  names:    %s\n", strings.Join(c.OriginalNames, " / "))
		for _, r := range c.Reasons {
			fmt.Fprintf(w, "  - %s\n", r)
		}
	}
}

func assessmentLabel(s string) string {
	switch s {
	case "strong_hint":
		return "strong hint"
	case "moderate_hint":
		return "moderate hint"
	case "temporal_proximity_hint":
		return "temporal proximity"
	case "temporal_gap_hint":
		return "temporal gap"
	case "likely_distinct":
		return "likely distinct"
	case "context_conflict":
		return "context conflict"
	case "untraceable_hint":
		return "untraceable"
	default:
		return "name only"
	}
}

func parseLimit(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func revisionTouches(r model.Revision, entity string) bool {
	for _, id := range append(append([]string{}, r.InputIDs...), r.OutputIDs...) {
		if id == entity {
			return true
		}
	}
	return false
}

func printRevisions(w io.Writer, revs []model.Revision) {
	if len(revs) == 0 {
		fmt.Fprintln(w, "no revisions")
		return
	}
	for _, r := range revs {
		fmt.Fprintf(w, "#%d %s  %s  %s  hash=%s\n", r.Seq, r.At, r.Actor, r.Action, shortHash(r.Hash))
		fmt.Fprintf(w, "   input:  %s\n", joinOrDash(r.InputIDs))
		fmt.Fprintf(w, "   output: %s\n", joinOrDash(r.OutputIDs))
		if len(r.Basis) > 0 {
			fmt.Fprintf(w, "   basis:  %s\n", strings.Join(r.Basis, " | "))
		}
		if len(r.Citations) > 0 {
			fmt.Fprintf(w, "   cites:  %s\n", strings.Join(r.Citations, ", "))
		}
	}
}

func printAccess(w io.Writer, events []model.AccessEvent) {
	if len(events) == 0 {
		fmt.Fprintln(w, "no access events")
		return
	}
	for _, e := range events {
		fmt.Fprintf(w, "#%d %s  %s  %s  subject=%s  hash=%s\n",
			e.Seq, e.At, e.Actor, e.Action, dash(e.Subject), shortHash(e.Hash))
		fmt.Fprintf(w, "   detail: %s\n", detailString(e.Detail))
	}
}

func joinOrDash(ss []string) string {
	if len(ss) == 0 {
		return "-"
	}
	return strings.Join(ss, ",")
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func detailString(m map[string]string) string {
	if len(m) == 0 {
		return "-"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		if m[k] != "" {
			out = append(out, k+"="+m[k])
		}
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, ";")
}

func shortHash(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	if s == "" {
		return "-"
	}
	return s
}
