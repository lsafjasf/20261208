package mockattachments

import (
	"testing"

	"handoffcheck/internal/handoff"
)

func TestStoreLookup(t *testing.T) {
	store := New(handoff.AttachmentInventory{
		Attachments: []handoff.Attachment{
			{ID: "ATT-1", Ref: "mock://one"},
			{ID: "ATT-2", Ref: "mock://two"},
		},
	})

	attachment, ok := store.Lookup("ATT-1")
	if !ok || attachment.Ref != "mock://one" {
		t.Fatalf("Lookup(ATT-1) = %+v, %t", attachment, ok)
	}
	if _, ok := store.Lookup("ATT-MISSING"); ok {
		t.Fatal("missing attachment must not resolve")
	}
	if store.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", store.Len())
	}
}
