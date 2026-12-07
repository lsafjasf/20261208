package archive

import (
	"encoding/json"
	"fmt"
	"strings"

	"archiveentity/internal/model"
)

func MarshalState(st *model.State) ([]byte, error) {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// resolveCitation accepts record:<id>, source:<id>, or a bare id that
// resolves to exactly one kind. Entity citations are rejected because an
// entity is a hypothesis, not a source fact.
func resolveCitation(st *model.State, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("%w: empty citation", ErrEvidence)
	}
	switch {
	case strings.HasPrefix(ref, "record:"):
		id := strings.TrimSpace(strings.TrimPrefix(ref, "record:"))
		if _, ok := st.RecordByID(id); !ok {
			return "", fmt.Errorf("%w: record %s cannot be traced; it does not exist", ErrEvidence, id)
		}
		return "record:" + id, nil
	case strings.HasPrefix(ref, "source:"):
		id := strings.TrimSpace(strings.TrimPrefix(ref, "source:"))
		if _, ok := st.SourceByID(id); !ok {
			return "", fmt.Errorf("%w: source %s cannot be traced; it does not exist", ErrEvidence, id)
		}
		return "source:" + id, nil
	case strings.HasPrefix(ref, "entity:"):
		return "", fmt.Errorf("%w: %s is a derived entity, cite its record or source instead", ErrEvidence, ref)
	}
	_, isRecord := st.RecordByID(ref)
	_, isSource := st.SourceByID(ref)
	switch {
	case isRecord && isSource:
		return "", fmt.Errorf("%w: bare id %s is ambiguous; use record: or source:", ErrEvidence, ref)
	case isRecord:
		return "record:" + ref, nil
	case isSource:
		return "source:" + ref, nil
	default:
		return "", fmt.Errorf("%w: citation %q cannot be traced; hints are not facts", ErrEvidence, ref)
	}
}

func citationCoversEntity(st *model.State, e model.Entity, normalized string) bool {
	switch {
	case strings.HasPrefix(normalized, "record:"):
		rid := strings.TrimPrefix(normalized, "record:")
		for _, id := range e.RecordIDs {
			if id == rid {
				return true
			}
		}
	case strings.HasPrefix(normalized, "source:"):
		sid := strings.TrimPrefix(normalized, "source:")
		for _, rid := range e.RecordIDs {
			if r, ok := st.RecordByID(rid); ok && r.SourceID == sid {
				return true
			}
		}
	}
	return false
}

// sealEvidence validates the rationale and citations, ensures every required
// entity is covered by at least one exact source observation, and returns the
// canonical citation references to persist.
func sealEvidence(st *model.State, basis, cites []string, required []model.Entity) ([]string, []string, error) {
	var cleanBasis []string
	for _, b := range basis {
		if b = strings.TrimSpace(b); b != "" {
			cleanBasis = append(cleanBasis, b)
		}
	}
	if len(cleanBasis) == 0 {
		return nil, nil, fmt.Errorf("%w: at least one --basis rationale is required", ErrEvidence)
	}
	var normalized []string
	seen := map[string]bool{}
	for _, c := range cites {
		ref, err := resolveCitation(st, c)
		if err != nil {
			return nil, nil, err
		}
		if !seen[ref] {
			seen[ref] = true
			normalized = append(normalized, ref)
		}
	}
	if len(normalized) == 0 {
		return nil, nil, fmt.Errorf("%w: at least one --cite reference is required", ErrEvidence)
	}
	for _, e := range required {
		covered := false
		for _, c := range normalized {
			if citationCoversEntity(st, e, c) {
				covered = true
				break
			}
		}
		if !covered {
			return nil, nil, fmt.Errorf("%w: entity %s has no cited record/source", ErrEvidence, e.ID)
		}
	}
	return cleanBasis, normalized, nil
}
