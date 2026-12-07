// Package mockgen materializes the local mock scenario: two sources with
// injected duplicate keys, empty keys and unmatched keys, plus the JSON
// documents for permissions, source registry and exception rules.
package mockgen

import (
	"encoding/json"
	"os"
	"path/filepath"

	"joinaudit/internal/model"
	"joinaudit/internal/store"
)

type row map[string]any

// Generate writes the complete mock tree under root and returns a short
// summary of what was injected.
func Generate(root string) (string, error) {
	dir := func(parts ...string) string {
		return filepath.Join(append([]string{root}, parts...)...)
	}

	left := []row{
		{"record_id": "O-1001", "cust_key": "K-001", "amount": 120.0, "region": "east", "owner": "alice"},
		{"record_id": "O-1002", "cust_key": "K-002", "amount": 80.5, "region": "north", "owner": "bob"},
		{"record_id": "O-1003", "cust_key": "K-002", "amount": 64.0, "region": "north", "owner": "carol"},
		{"record_id": "O-1004", "cust_key": "K-003", "amount": 210.0, "region": "south", "owner": "dave"},
		{"record_id": "O-1005", "cust_key": "K-003", "amount": 99.9, "region": "south", "owner": "erin"},
		{"record_id": "O-1006", "cust_key": "K-004", "amount": 15.0, "region": "west", "owner": "frank"},
		{"record_id": "O-1007", "cust_key": "K-005", "amount": 42.0, "region": "east", "owner": "grace"},
		{"record_id": "O-1008", "cust_key": "", "amount": 7.5, "region": "west", "owner": "heidi"},
		{"record_id": "O-1009", "cust_key": "", "amount": 3.0, "region": "west", "owner": "ivan"},
		{"record_id": "O-1010", "cust_key": "K-009", "amount": 500.0, "region": "north", "owner": "judy"},
		{"record_id": "O-1011", "cust_key": "K-001", "amount": 33.2, "region": "east", "owner": "alice"},
	}

	right := []row{
		{"record_id": "C-001", "cust_key": "K-001", "name": "Acme Co", "tier": "gold", "contact_email": "acme@example.test"},
		{"record_id": "C-002", "cust_key": "K-002", "name": "Beta LLC", "tier": "silver", "contact_email": "beta@example.test"},
		{"record_id": "C-003", "cust_key": "K-003", "name": "Cyan Inc", "tier": "bronze", "contact_email": "cyan@example.test"},
		{"record_id": "C-004", "cust_key": "K-003", "name": "Cyan Branch", "tier": "bronze", "contact_email": "cyan2@example.test"},
		{"record_id": "C-005", "cust_key": "K-004", "name": "Delta Gmbh", "tier": "gold", "contact_email": "delta@example.test"},
		{"record_id": "C-006", "cust_key": "", "name": "Unknown One", "tier": "none", "contact_email": "u1@example.test"},
		{"record_id": "C-007", "cust_key": "", "name": "Unknown Two", "tier": "none", "contact_email": "u2@example.test"},
		{"record_id": "C-008", "cust_key": "K-006", "name": "Echo Sarl", "tier": "silver", "contact_email": "echo@example.test"},
		{"record_id": "C-009", "cust_key": "K-002", "name": "Beta Sub", "tier": "silver", "contact_email": "beta-sub@example.test"},
	}

	if err := writeJSON(dir("data", "left_orders.json"), left); err != nil {
		return "", err
	}
	if err := writeJSON(dir("data", "right_customers.json"), right); err != nil {
		return "", err
	}
	if err := writeConfig(root); err != nil {
		return "", err
	}

	return "left=11 rows (dup keys K-001/K-002/K-003, empty x2, unmatched K-009); " +
		"right=9 rows (dup K-002/K-003, empty x2, unmatched K-006)", nil
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func writeConfig(root string) error {
	sources, err := store.Open[model.Source](filepath.Join(root, "config", "sources.json"))
	if err != nil {
		return err
	}
	sources.Put("left_orders", model.Source{
		ID: "left_orders", Name: "Orders (mock)", Path: "data/left_orders.json",
		KeyField: "cust_key", Side: "left",
	})
	sources.Put("right_customers", model.Source{
		ID: "right_customers", Name: "Customers (mock)", Path: "data/right_customers.json",
		KeyField: "cust_key", Side: "right",
	})
	if err := sources.Save(); err != nil {
		return err
	}

	perms, err := store.Open[model.RolePermission](filepath.Join(root, "config", "permissions.json"))
	if err != nil {
		return err
	}
	perms.Put("admin", model.RolePermission{Role: "admin", Sources: map[string]model.SourceGrant{
		"left_orders":     {Access: "full"},
		"right_customers": {Access: "full"},
	}})
	perms.Put("analyst", model.RolePermission{Role: "analyst", Sources: map[string]model.SourceGrant{
		"left_orders":     {Access: "full"},
		"right_customers": {Access: "redact", RedactFields: []string{"contact_email"}},
	}})
	perms.Put("guest", model.RolePermission{Role: "guest", Sources: map[string]model.SourceGrant{
		"left_orders":     {Access: "redact", RedactFields: []string{"amount"}},
		"right_customers": {Access: "redact", RedactFields: []string{"contact_email"}},
	}})
	if err := perms.Save(); err != nil {
		return err
	}

	exceptions, err := store.Open[model.ExceptionRule](filepath.Join(root, "config", "exceptions.json"))
	if err != nil {
		return err
	}
	exceptions.Put("K-002", model.ExceptionRule{
		JoinKey: "K-002", Action: "flag",
		Reason:    "known 2x2 fanout for Beta LLC orders, tolerated by data governance",
		CreatedBy: "data-steward",
	})
	return exceptions.Save()
}
