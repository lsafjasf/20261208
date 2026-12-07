package main

import (
	"flag"
	"fmt"
	"log"

	"dstdayledger/internal/model"
	"dstdayledger/internal/replay"
)

func main() {
	outDir := flag.String("out", "output", "directory for original coordinates, revisions, probes, and summary versions")
	flag.Parse()

	result, err := replay.Run(*outDir)
	if err != nil {
		log.Fatalf("dstdayledger: %v", err)
	}

	fmt.Println("DST day-boundary ledger replay complete")
	fmt.Printf("output directory: %s\n", result.OutDir)
	fmt.Printf("original coordinates: %d\n", result.Original.CoordinateCount)
	fmt.Printf("revision sequence records: %d\n", result.Revisions.SequenceCount)
	printSummary("v1 regional mock", result.SummaryV1)
	printSummary("v2 Asia/Shanghai switch", result.SummaryV2)
	printSummary("v3 revised regional mock", result.SummaryV3)

	fmt.Println("\nJSON artifacts:")
	for _, path := range result.Files {
		fmt.Printf("  - %s\n", path)
	}
}

func printSummary(label string, summary *model.SummaryVersion) {
	fmt.Printf("\n%s (%s, immutable=%v)\n", label, summary.VersionID, summary.Immutable)
	for _, day := range summary.Days {
		fmt.Printf("  %s %-24s coords=%2d gaps=%d repeats=%d original=%.1f revision=%.1f final=%.1f\n",
			day.Timezone,
			day.BusinessDate,
			day.CoordinateCount,
			day.BoundaryGapCount,
			day.RepeatedOccurrenceCount,
			day.OriginalValue,
			day.RevisionValue,
			day.FinalValue,
		)
	}
}
