// Package render renders series, estimate candidates and metric evaluations as
// aligned plain-text tables using only the standard library. Original values
// and candidate values are always shown as separate columns so the reader can
// tell observation apart from estimation at a glance.
package render

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"blockimpute/impute"
	"blockimpute/review"
	"blockimpute/series"
)

func newTable(w io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
}

// PatternTable prints the detected block-missingness pattern.
func PatternTable(w io.Writer, report series.PatternReport) {
	tw := newTable(w)
	fmt.Fprintln(tw, "block\tstart\tend\tlength\tpositions")
	for _, b := range report.Blocks {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%v\n",
			b.ID, b.Start.Format("15:04"), b.End.Format("15:04"), b.Length, b.Positions)
	}
	tw.Flush()
	fmt.Fprintf(w, "samples=%d observed=%d missing=%d blocks=%d\n\n",
		report.TotalSamples, report.ObservedCount, report.MissingCount, report.BlockCount)
}

// EstimateTable renders one version's estimate rows. Each version gets its own
// table: v1 and v2 estimates are never mixed into one table.
func EstimateTable(w io.Writer, versionID, method, methodVer string, estimates []impute.Estimate) {
	fmt.Fprintf(w, "Estimate table %s (%s %s, %d rows)\n", versionID, method, methodVer, len(estimates))
	tw := newTable(w)
	fmt.Fprintln(tw, "estimate_id\tposition\ttimestamp\toriginal\tcandidate\tmethod\tversion\tstatus")
	for _, e := range estimates {
		original := "MISSING"
		if e.Original != nil {
			original = fmt.Sprintf("%.2f", *e.Original)
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%.2f\t%s\t%s\t%s\n",
			e.ID, e.Position, e.Timestamp.Format("15:04"),
			original, e.Candidate, e.Method, e.MethodVer, e.Status)
	}
	tw.Flush()
	fmt.Fprintln(w)
}

// SeriesTable prints the filled series with provenance and the filling
// estimate reference, so estimated values stay distinguishable forever.
func SeriesTable(w io.Writer, points []series.Point) {
	tw := newTable(w)
	fmt.Fprintln(tw, "position\ttimestamp\tvalue\tprovenance\testimate_id")
	for i, p := range points {
		ref := "-"
		if p.EstimateID != "" {
			ref = p.EstimateID
		}
		fmt.Fprintf(tw, "%d\t%s\t%.2f\t%s\t%s\n",
			i, p.Timestamp.Format("15:04"), p.Value, strings.ToUpper(string(p.Provenance)), ref)
	}
	tw.Flush()
	fmt.Fprintln(w)
}

// MetricTable prints before/after metric re-evaluation side by side.
func MetricTable(w io.Writer, before, after review.MetricSnapshot) {
	tw := newTable(w)
	fmt.Fprintln(tw, "metric\tmean_before\tmean_after\tobserved_before\tobserved_after\testimated_before\testimated_after")
	fmt.Fprintf(tw, "%s\t%.4f\t%.4f\t%d\t%d\t%d\t%d\n",
		before.Label, before.Mean, after.Mean,
		before.ObservedCount, after.ObservedCount,
		before.EstimatedCount, after.EstimatedCount)
	tw.Flush()
	fmt.Fprintln(w)
}
