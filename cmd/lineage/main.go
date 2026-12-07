package main

import (
	"flag"
	"fmt"
	"os"

	"joinlineage/internal/track"
)

func main() {
	out := flag.String("out", "artifacts/lineage_tracking.json", "JSON tracking output path")
	flag.Parse()

	ds := track.MockDataset()
	result, err := track.RunPipeline(ds, func() track.TimeSource { return track.SystemClock{} })
	if err != nil {
		fmt.Fprintf(os.Stderr, "pipeline failed: %v\n", err)
		os.Exit(1)
	}

	if err := track.WriteJSON(*out, result); err != nil {
		fmt.Fprintf(os.Stderr, "write json failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("initial join complete=%v rows=%d\n", result.InitialJoin.Complete, len(result.InitialJoin.Rows))
	fmt.Printf("rejoin    complete=%v rows=%d parent_total=%d inflated=%d\n",
		result.Rejoin.Complete, len(result.Rejoin.Rows),
		result.RejoinSummary.ParentAmountTotal,
		result.RejoinSummary.InflatedParentAmountOnDupRows)
	fmt.Printf("rollback  changes=%d final complete=%v\n",
		len(result.Rollbacks), result.FinalJoin.Complete)
	fmt.Printf("tracking JSON saved to %s\n", *out)
}
