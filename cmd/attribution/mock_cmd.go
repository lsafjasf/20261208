package main

import (
	"encoding/json"
	"fmt"
	"os"

	"attribution/internal/domain"
	"attribution/internal/mockdata"
)

func runMock(args []string) error {
	fs := newFlagSet("mock")
	kind := fs.String("kind", "late", "mock batch kind: late or initial")
	out := fs.String("out", "mock-late-batch.json", "output JSON file")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var batch domain.Batch
	switch *kind {
	case "late":
		batch = mockdata.LateBatch()
	case "initial":
		batch = mockdata.InitialBatch()
	default:
		return fmt.Errorf("unknown --kind %q (want late|initial)", *kind)
	}

	data, err := json.MarshalIndent(batch, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := *out + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, *out); err != nil {
		return err
	}
	fmt.Printf("wrote %s batch %s to %s (%d records)\n", *kind, batch.BatchID, *out, len(batch.Records))
	return nil
}
