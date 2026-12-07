package main

import (
	"encoding/json"
	"fmt"
	"os"

	"attribution/internal/domain"
	"attribution/internal/mockdata"
)

func runIngest(args []string) error {
	fs := newFlagSet("ingest")
	dataDir := fs.String("data-dir", mockdata.DataDir, "artifact data directory")
	in := fs.String("in", "", "batch JSON file (use `attribution mock` to generate one)")
	nowFlag := fs.String("now", "", "delivery clock RFC3339 (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return fmt.Errorf("--in is required")
	}
	now, err := parseNow(*nowFlag)
	if err != nil {
		return err
	}

	data, err := os.ReadFile(*in)
	if err != nil {
		return fmt.Errorf("read batch: %w", err)
	}
	var batch domain.Batch
	if err := json.Unmarshal(data, &batch); err != nil {
		return fmt.Errorf("parse batch %s: %w", *in, err)
	}

	svc, _, err := openService(*dataDir)
	if err != nil {
		return err
	}
	defer svc.Close()

	result, err := svc.Ingest(batch, now)
	if err != nil {
		return err
	}
	d := result.Delivery
	fmt.Printf("ingested %s (#%d, %s): sent=%d accepted=%d duplicate=%d\n",
		d.BatchID, d.DeliverySeq, d.Kind, d.SentRecords, d.AcceptedRecords, d.DuplicateRecords)
	for _, sn := range result.Snapshots {
		fmt.Printf("  recomputed window %s -> %s value=%g records=%d late=%d/%g\n",
			sn.WindowID, sn.SnapshotID, sn.Agg.Value, sn.Agg.RecordCount,
			sn.Agg.LateRecordCount, sn.Agg.LateValue)
	}
	return nil
}
