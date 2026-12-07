package mockdata

import (
	"bytes"
	"encoding/json"

	"outlierreview/internal/domain"
)

// InputFile is the on-disk format of one ingestion round.
type InputFile struct {
	Round   string          `json:"round"`
	Records []domain.Record `json:"records"`
}

// Decode parses an input JSON document. json.Number is enabled so original
// numeric precision survives before domain.ParseNumber normalizes it.
func Decode(data []byte) (InputFile, error) {
	var in InputFile
	dec := json.NewDecoder(newReader(data))
	dec.UseNumber()
	if err := dec.Decode(&in); err != nil {
		return InputFile{}, err
	}
	return in, nil
}

func newReader(data []byte) *bytes.Reader {
	return bytes.NewReader(data)
}

// Dataset builds the local mock dataset covering boundary cases:
// a genuine extreme event, a fat-finger entry error, a non-finite value,
// a missing value, and evidence-bound violations.
func Dataset() InputFile {
	return InputFile{
		Round: "mock-r1",
		Records: []domain.Record{
			rec("r01", "amount", "100", "ledger", 0, 100000),
			rec("r02", "amount", "102", "ledger", 0, 100000),
			rec("r03", "amount", "98", "ledger", 0, 100000),
			rec("r04", "amount", "101", "ledger", 0, 100000),
			rec("r05", "amount", "99", "ledger", 0, 100000),
			rec("r06", "amount", "103", "ledger", 0, 100000),
			rec("r07", "amount", "97", "ledger", 0, 100000),
			rec("r08", "amount", "100", "ledger", 0, 100000),
			rec("r09", "amount", "100", "ledger", 0, 100000),
			rec("r10", "amount", "950", "ledger", 0, 100000),
			rec("r11", "amount", "999999", "ledger", 0, 100000),
			rec("r12", "amount", "NaN", "ledger", 0, 100000),
			rec("r13", "amount", "", "ledger", 0, 100000),
			rec("r14", "amount", "-50", "ledger", 0, 100000),
			rec("r15", "amount", "+Inf", "ledger", 0, 100000),
		},
	}
}

// DatasetWithChangedEvidence mirrors Dataset but narrows the ledger bound for
// r10, simulating a source-system correction that must reopen a confirmed
// extreme value.
func DatasetWithChangedEvidence() InputFile {
	ds := Dataset()
	ds.Round = "mock-r2"
	for i := range ds.Records {
		if ds.Records[i].ID == "r10" {
			ds.Records[i].Evidence.Max = 500
			ds.Records[i].Evidence.Note = "reconciled ledger feed"
		}
	}
	return ds
}

func rec(id, field, raw, source string, min, max float64) domain.Record {
	return domain.Record{
		ID:       id,
		Field:    field,
		Original: domain.ParseNumber(raw),
		Evidence: domain.Evidence{Source: source, Min: min, Max: max},
		SeenAt:   "2026-12-08T00:00:00Z",
	}
}
