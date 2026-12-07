package handoff

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

func decodeFile(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

// LoadScope reads and validates the hand-off manifest.
func LoadScope(path string) (Scope, error) {
	var scope Scope
	if err := decodeFile(path, &scope); err != nil {
		return Scope{}, err
	}
	if scope.HandoffID == "" {
		return Scope{}, fmt.Errorf("scope: handoff_id is required")
	}
	if scope.ReceiverTeam == "" {
		return Scope{}, fmt.Errorf("scope: receiver_team is required")
	}
	if len(scope.Items) == 0 {
		return Scope{}, fmt.Errorf("scope: at least one item is required")
	}

	seen := make(map[string]struct{}, len(scope.Items))
	for i, item := range scope.Items {
		if item.ID == "" {
			return Scope{}, fmt.Errorf("scope: item %d has no id", i)
		}
		if _, ok := seen[item.ID]; ok {
			return Scope{}, fmt.Errorf("scope: duplicate item id %q", item.ID)
		}
		seen[item.ID] = struct{}{}
		switch item.Kind {
		case KindTask, KindDocument:
		default:
			return Scope{}, fmt.Errorf("scope: item %q has unknown kind %q", item.ID, item.Kind)
		}
	}
	return scope, nil
}

// LoadReceipts reads per-item sign-off receipts and checks the hand-off ID.
func LoadReceipts(path, handoffID string) (ReceiptFile, error) {
	var receipts ReceiptFile
	if err := decodeFile(path, &receipts); err != nil {
		return ReceiptFile{}, err
	}
	if receipts.HandoffID == "" {
		return ReceiptFile{}, fmt.Errorf("receipts: handoff_id is required")
	}
	if receipts.HandoffID != handoffID {
		return ReceiptFile{}, fmt.Errorf("receipts: handoff_id %q does not match scope %q", receipts.HandoffID, handoffID)
	}
	return receipts, nil
}

// LoadReplacements reads the replacement relationship file and checks the
// hand-off ID.
func LoadReplacements(path, handoffID string) (ReplacementFile, error) {
	var replacements ReplacementFile
	if err := decodeFile(path, &replacements); err != nil {
		return ReplacementFile{}, err
	}
	if replacements.HandoffID == "" {
		return ReplacementFile{}, fmt.Errorf("replacements: handoff_id is required")
	}
	if replacements.HandoffID != handoffID {
		return ReplacementFile{}, fmt.Errorf("replacements: handoff_id %q does not match scope %q", replacements.HandoffID, handoffID)
	}
	if replacements.Documents == nil {
		replacements.Documents = map[string]DocumentReplacement{}
	}
	return replacements, nil
}

// LoadAttachmentInventory reads the local mock attachment inventory.
func LoadAttachmentInventory(path string) (AttachmentInventory, error) {
	var inventory AttachmentInventory
	if err := decodeFile(path, &inventory); err != nil {
		return AttachmentInventory{}, err
	}
	if inventory.Attachments == nil {
		return AttachmentInventory{}, errors.New("attachments: attachments list is required")
	}
	return inventory, nil
}

// Inputs bundles the JSON files that make up a hand-off check.
type Inputs struct {
	Scope        Scope
	Receipts     ReceiptFile
	Replacements ReplacementFile
	Attachments  AttachmentInventory
}

// LoadInputs reads all four input files and cross-checks their hand-off IDs.
func LoadInputs(scopePath, receiptsPath, replacementsPath, attachmentsPath string) (Inputs, error) {
	scope, err := LoadScope(scopePath)
	if err != nil {
		return Inputs{}, err
	}
	receipts, err := LoadReceipts(receiptsPath, scope.HandoffID)
	if err != nil {
		return Inputs{}, err
	}
	replacements, err := LoadReplacements(replacementsPath, scope.HandoffID)
	if err != nil {
		return Inputs{}, err
	}
	inventory, err := LoadAttachmentInventory(attachmentsPath)
	if err != nil {
		return Inputs{}, err
	}
	return Inputs{
		Scope:        scope,
		Receipts:     receipts,
		Replacements: replacements,
		Attachments:  inventory,
	}, nil
}
