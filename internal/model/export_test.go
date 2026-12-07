package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestPersistedStructsHaveOnlyExportedFields(t *testing.T) {
	persisted := []any{
		ExceptionApproval{},
		ExportRecord{},
		ApprovalBasis{},
		GroupDecision{},
		DimensionCheck{},
		ExportResponse{},
	}
	for _, item := range persisted {
		typ := reflect.TypeOf(item)
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if !field.IsExported() {
				t.Fatalf("%s.%s is unexported and would be dropped by encoding/json", typ.Name(), field.Name)
			}
		}
	}
}

func TestApprovalValidityJSONRoundTrip(t *testing.T) {
	approval := ExceptionApproval{
		ID:         "apv-x",
		TenantID:   "t-acme",
		Dimensions: []string{"region", "city"},
		ValidFrom:  "2026-01-01T00:00:00Z",
		ValidUntil: "2027-01-01T00:00:00Z",
	}
	data, err := json.Marshal(approval)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got ExceptionApproval
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.ValidFrom != approval.ValidFrom || got.ValidUntil != approval.ValidUntil {
		t.Fatalf("validity window lost in JSON round trip: %+v", got)
	}
}
