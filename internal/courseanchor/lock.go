package courseanchor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

func canonicalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	return json.Marshal(generic)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func Fingerprint(v any) (string, error) {
	b, err := canonicalJSON(v)
	if err != nil {
		return "", err
	}
	return sha256Hex(b), nil
}

func LockHash(c Course) (string, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	var packageMap map[string]any
	if err := json.Unmarshal(raw, &packageMap); err != nil {
		return "", err
	}
	delete(packageMap, "lock_sha256")
	return Fingerprint(packageMap)
}

func ValidateCourse(c Course) error {
	if c.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema version %q", c.SchemaVersion)
	}
	if c.CourseID == "" || len(c.Segments) == 0 {
		return fmt.Errorf("course must have an id and at least one segment")
	}

	segments := make(map[string]Segment, len(c.Segments))
	for _, segment := range c.Segments {
		if segment.ID == "" {
			return fmt.Errorf("segment id must not be empty")
		}
		if _, exists := segments[segment.ID]; exists {
			return fmt.Errorf("duplicate segment id %q", segment.ID)
		}
		segments[segment.ID] = segment
	}

	anchors := make(map[string]Anchor, len(c.Anchors))
	for _, anchor := range c.Anchors {
		if anchor.ID == "" {
			return fmt.Errorf("anchor id must not be empty")
		}
		if _, exists := anchors[anchor.ID]; exists {
			return fmt.Errorf("duplicate anchor id %q", anchor.ID)
		}
		if _, exists := segments[anchor.SegmentID]; !exists {
			return fmt.Errorf("anchor %q references unknown segment %q", anchor.ID, anchor.SegmentID)
		}
		anchors[anchor.ID] = anchor
	}

	for _, segment := range c.Segments {
		for _, anchorID := range segment.AnchorIDs {
			anchor, exists := anchors[anchorID]
			if !exists {
				return fmt.Errorf("segment %q references unknown anchor %q", segment.ID, anchorID)
			}
			if anchor.SegmentID != segment.ID {
				return fmt.Errorf("anchor %q belongs to %q, not %q", anchor.ID, anchor.SegmentID, segment.ID)
			}
		}
	}

	terms := make(map[string]Term, len(c.Terms))
	for _, term := range c.Terms {
		if term.ID == "" || term.Surface == "" || term.CanonicalDefinition == "" {
			return fmt.Errorf("term %q is incomplete", term.ID)
		}
		if _, exists := terms[term.ID]; exists {
			return fmt.Errorf("duplicate term id %q", term.ID)
		}
		if _, exists := anchors[term.AnchorID]; !exists {
			return fmt.Errorf("term %q references unknown anchor %q", term.ID, term.AnchorID)
		}
		terms[term.ID] = term
	}

	expectedLock, err := LockHash(c)
	if err != nil {
		return err
	}
	if c.LockSHA256 != "" && c.LockSHA256 != expectedLock {
		return fmt.Errorf("course lock mismatch: have %s, want %s", c.LockSHA256, expectedLock)
	}
	return nil
}
