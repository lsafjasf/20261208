// Package mockattachments provides a local, in-memory mock of an attachment
// service. It intentionally knows only the attachments listed in its JSON
// inventory, so any other reference produces a missing-attachment warning.
package mockattachments

import "handoffcheck/internal/handoff"

// Store is a local mock attachment service backed by an inventory file.
type Store struct {
	byID map[string]handoff.Attachment
}

// New builds a mock store from the parsed inventory.
func New(inventory handoff.AttachmentInventory) *Store {
	byID := make(map[string]handoff.Attachment, len(inventory.Attachments))
	for _, attachment := range inventory.Attachments {
		if attachment.ID != "" {
			byID[attachment.ID] = attachment
		}
	}
	return &Store{byID: byID}
}

// Lookup reports whether the mock service can resolve an attachment ID.
func (s *Store) Lookup(id string) (handoff.Attachment, bool) {
	attachment, ok := s.byID[id]
	return attachment, ok
}

// Len returns the number of known attachments.
func (s *Store) Len() int { return len(s.byID) }
