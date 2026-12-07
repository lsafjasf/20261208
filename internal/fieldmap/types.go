// Package fieldmap maintains table schema versions, semantic aliases,
// human-confirmed field mappings, and denominator routing.
//
// Every field identity is fully qualified by table, schema version, and
// physical field name. Equal field names in different tables never share an
// identity. Confirmation is only valid when meaning, unit, and grain all
// agree between the reviewed correspondence and the schema metadata.
package fieldmap

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
)

const (
	// LedgerFormat is the persisted JSON ledger format identifier.
	LedgerFormat = "fieldmap-ledger/v1"
	// ReportFormat is the end-to-end report format identifier.
	ReportFormat = "fieldmap-report/v1"
)

// Ref is the stable, table-qualified identity of one physical field.
type Ref struct {
	Table         string `json:"table"`
	SchemaVersion string `json:"schemaVersion"`
	Name          string `json:"name"`
}

// Key returns the persistent identity key used by maps and audit records.
func (r Ref) Key() string {
	return strings.Join([]string{r.Table, r.SchemaVersion, r.Name}, "|")
}

// Display returns a human-readable qualified reference.
func (r Ref) Display() string {
	return fmt.Sprintf("%s@%s.%s", r.Table, r.SchemaVersion, r.Name)
}

func (r Ref) valid() bool {
	return r.Table != "" && r.SchemaVersion != "" && r.Name != ""
}

// Dimensions are the three business properties that a human must confirm.
type Dimensions struct {
	Meaning string `json:"meaning"`
	Unit    string `json:"unit"`
	Grain   string `json:"grain"`
}

// Equal reports whether all three confirmation dimensions match exactly.
func (d Dimensions) Equal(other Dimensions) bool {
	return d.Meaning == other.Meaning && d.Unit == other.Unit && d.Grain == other.Grain
}

// Differences returns human-readable mismatches between two dimension sets.
func (d Dimensions) Differences(other Dimensions) []string {
	var differences []string
	if d.Meaning != other.Meaning {
		differences = append(differences, fmt.Sprintf("meaning: %q != %q", d.Meaning, other.Meaning))
	}
	if d.Unit != other.Unit {
		differences = append(differences, fmt.Sprintf("unit: %q != %q", d.Unit, other.Unit))
	}
	if d.Grain != other.Grain {
		differences = append(differences, fmt.Sprintf("grain: %q != %q", d.Grain, other.Grain))
	}
	return differences
}

// Field is one column in one immutable table schema version.
type Field struct {
	Ref
	DataType    string   `json:"dataType"`
	Label       string   `json:"label"`
	Aliases     []string `json:"aliases,omitempty"`
	Description string   `json:"description,omitempty"`
	Dimensions
}

// Schema is one version of a table structure.
type Schema struct {
	Table       string  `json:"table"`
	Version     string  `json:"version"`
	ReleasedAt  string  `json:"releasedAt"`
	Description string  `json:"description,omitempty"`
	Fields      []Field `json:"fields"`
}

// Catalog contains all maintained table schema versions and field samples.
type Catalog struct {
	Schemas []Schema `json:"schemas"`
}

// Lexicon contains deterministic abbreviation and synonym aids. These only
// generate candidates; they never confirm a correspondence by themselves.
type Lexicon struct {
	Abbreviations map[string]string   `json:"abbreviations,omitempty"`
	Synonyms      map[string][]string `json:"synonyms,omitempty"`
}

// NormalizeKey creates a stable comparison key for names and aliases.
func NormalizeKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// StableID derives a short deterministic ID from stable business parts.
func StableID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return prefix + "-" + hex.EncodeToString(sum[:])[:12]
}
