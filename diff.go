package coursetrans

// ChangeKind classifies what happened to an anchored paragraph.
type ChangeKind string

const (
	ChangeAdded    ChangeKind = "added"
	ChangeRemoved  ChangeKind = "removed"
	ChangeModified ChangeKind = "modified"
)

// Change describes one paragraph affected by a source revision.
type Change struct {
	AnchorID  string     `json:"anchor_id"`
	Kind      ChangeKind `json:"kind"`
	OldHash   string     `json:"old_hash,omitempty"`
	NewHash   string     `json:"new_hash,omitempty"`
	OldText   string     `json:"old_text,omitempty"`
	NewText   string     `json:"new_text,omitempty"`
	Paragraph Paragraph  `json:"paragraph"`
}

// DiffRevisions compares two material revisions by anchor IDs using an LCS
// implemented with the Go standard library only. Only affected paragraphs are
// returned; unchanged anchors produce no change.
func DiffRevisions(old, new CourseMaterial) []Change {
	oldByID := make(map[string]Paragraph, len(old.Paragraphs))
	newByID := make(map[string]Paragraph, len(new.Paragraphs))
	for _, paragraph := range old.Paragraphs {
		oldByID[paragraph.AnchorID] = paragraph
	}
	for _, paragraph := range new.Paragraphs {
		newByID[paragraph.AnchorID] = paragraph
	}

	oldIDs := make([]string, len(old.Paragraphs))
	for i, paragraph := range old.Paragraphs {
		oldIDs[i] = paragraph.AnchorID
	}
	newIDs := make([]string, len(new.Paragraphs))
	for i, paragraph := range new.Paragraphs {
		newIDs[i] = paragraph.AnchorID
	}

	common := lcsSet(oldIDs, newIDs)

	var changes []Change
	for _, paragraph := range new.Paragraphs {
		if common[paragraph.AnchorID] {
			previous := oldByID[paragraph.AnchorID]
			newHash := SourceHash(paragraph.Text)
			oldHash := SourceHash(previous.Text)
			if oldHash != newHash {
				changes = append(changes, Change{
					AnchorID:  paragraph.AnchorID,
					Kind:      ChangeModified,
					OldHash:   oldHash,
					NewHash:   newHash,
					OldText:   previous.Text,
					NewText:   paragraph.Text,
					Paragraph: paragraph,
				})
			}
			continue
		}
		changes = append(changes, Change{
			AnchorID:  paragraph.AnchorID,
			Kind:      ChangeAdded,
			NewHash:   SourceHash(paragraph.Text),
			NewText:   paragraph.Text,
			Paragraph: paragraph,
		})
	}

	for _, paragraph := range old.Paragraphs {
		if !common[paragraph.AnchorID] {
			changes = append(changes, Change{
				AnchorID:  paragraph.AnchorID,
				Kind:      ChangeRemoved,
				OldHash:   SourceHash(paragraph.Text),
				OldText:   paragraph.Text,
				Paragraph: paragraph,
			})
		}
	}
	return changes
}

// lcsSet returns the set of anchor IDs participating in a longest common
// subsequence of the two revisions.
func lcsSet(a, b []string) map[string]bool {
	rows, cols := len(a)+1, len(b)+1
	table := make([]int, rows*cols)
	at := func(i, j int) int { return table[i*cols+j] }
	set := func(i, j, v int) { table[i*cols+j] = v }

	for i := 1; i < rows; i++ {
		for j := 1; j < cols; j++ {
			if a[i-1] == b[j-1] {
				set(i, j, at(i-1, j-1)+1)
			} else if at(i-1, j) >= at(i, j-1) {
				set(i, j, at(i-1, j))
			} else {
				set(i, j, at(i, j-1))
			}
		}
	}

	common := make(map[string]bool)
	i, j := len(a), len(b)
	for i > 0 && j > 0 {
		switch {
		case a[i-1] == b[j-1]:
			common[a[i-1]] = true
			i--
			j--
		case at(i-1, j) >= at(i, j-1):
			i--
		default:
			j--
		}
	}
	return common
}
