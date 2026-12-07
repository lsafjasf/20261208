package archive

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"archiveentity/internal/model"
)

type Fixture struct {
	Batch struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"batch"`
	Sources []model.Source `json:"sources"`
	Records []model.Record `json:"records"`
}

type ImportResult struct {
	BatchID       string
	Title         string
	AlreadyKnown  bool
	AddedSources  int
	AddedRecords  int
	AddedEntities int
	Skipped       int
	RevisionID    string
}

func fileDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Import applies one JSON fixture as an idempotent batch. New records always
// become independent provisional entities; no name-based merge is performed.
func (s *Service) Import(raw []byte, label string) (ImportResult, error) {
	sha := fileDigest(raw)
	var fx Fixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		return ImportResult{}, fmt.Errorf("parse fixture: %w", err)
	}
	if fx.Batch.ID == "" {
		fx.Batch.ID = "batch-" + sha[:12]
	}
	if fx.Batch.Title == "" {
		fx.Batch.Title = label
	}
	var result ImportResult
	_, err := s.transact(true, "import", label, func(st *model.State, at string) (map[string]string, error) {
		result = ImportResult{BatchID: fx.Batch.ID, Title: fx.Batch.Title}
		for _, old := range st.Batches {
			if old.ID != fx.Batch.ID {
				continue
			}
			if old.FileSHA256 != sha {
				return nil, fmt.Errorf("%w: batch %s already exists with different content", ErrConflict, fx.Batch.ID)
			}
			result.AlreadyKnown = true
			return map[string]string{
				"batch": fx.Batch.ID, "status": "already replayed", "fileSha256": sha,
			}, nil
		}

		newSources := map[int]bool{}
		newRecords := map[int]bool{}
		pendingSources := map[string]model.Source{}
		pendingRecords := map[string]model.Record{}
		var newEntities []model.Entity
		sourcePool := append(append([]model.Source{}, st.Sources...), fx.Sources...)
		for i, src := range fx.Sources {
			src.ID = strings.TrimSpace(src.ID)
			if src.AccessedAt == "" {
				src.AccessedAt = at
			}
			if err := model.ValidateSource(src); err != nil {
				return nil, err
			}
			if j := st.SourceIndex(src.ID); j >= 0 {
				if !sameSource(st.Sources[j], src) {
					return nil, fmt.Errorf("%w: source %s exists with different content", ErrConflict, src.ID)
				}
				result.Skipped++
				continue
			}
			if prev, ok := pendingSources[src.ID]; ok {
				if !sameSource(prev, src) {
					return nil, fmt.Errorf("%w: source %s appears twice with different content", ErrConflict, src.ID)
				}
				result.Skipped++
				continue
			}
			fx.Sources[i] = src
			newSources[i] = true
			pendingSources[src.ID] = src
		}
		for i, rec := range fx.Records {
			rec.Kind = strings.TrimSpace(rec.Kind)
			rec.Name = strings.TrimSpace(rec.Name)
			rec.Context = strings.TrimSpace(rec.Context)
			rec.SourceID = strings.TrimSpace(rec.SourceID)
			rec.NormalizedName = model.NormalizeName(rec.Name)
			if rec.ID == "" {
				rec.ID = "rec-" + model.ShortHash(struct {
					Kind, Name, SourceID, Context string
					Time                          model.TimeSpan
				}{rec.Kind, rec.Name, rec.SourceID, rec.Context, rec.Time})
			}
			if rec.Time.Known() && rec.Time.EndYear == 0 {
				rec.Time.EndYear = rec.Time.StartYear
			}
			rec.ImportedAt = at
			if err := model.ValidateRecord(rec, sourcePool); err != nil {
				return nil, err
			}
			if j := st.RecordIndex(rec.ID); j >= 0 {
				if !sameRecord(st.Records[j], rec) {
					return nil, fmt.Errorf("%w: record %s exists with different content", ErrConflict, rec.ID)
				}
				result.Skipped++
				continue
			}
			if prev, ok := pendingRecords[rec.ID]; ok {
				if !sameRecord(prev, rec) {
					return nil, fmt.Errorf("%w: record %s appears twice with different content", ErrConflict, rec.ID)
				}
				result.Skipped++
				continue
			}
			fx.Records[i] = rec
			newRecords[i] = true
			pendingRecords[rec.ID] = rec
			entityID := "ent-" + rec.ID
			if st.EntityIndex(entityID) >= 0 {
				return nil, fmt.Errorf("%w: provisional entity id %s is already occupied", ErrConflict, entityID)
			}
			newEntities = append(newEntities, model.Entity{
				ID:          entityID,
				Label:       rec.Name,
				Kind:        rec.Kind,
				Status:      model.StatusActive,
				Origin:      "record",
				RecordIDs:   []string{rec.ID},
				CreatedAt:   at,
				UpdatedAt:   at,
				SourceBatch: fx.Batch.ID,
			})
			if err := model.ValidateEntity(newEntities[len(newEntities)-1]); err != nil {
				return nil, err
			}
		}

		var addedSourceIDs, addedRecordIDs, addedEntityIDs []string
		for i, src := range fx.Sources {
			if newSources[i] {
				st.Sources = append(st.Sources, src)
				addedSourceIDs = append(addedSourceIDs, src.ID)
				result.AddedSources++
			}
		}
		for i, rec := range fx.Records {
			if newRecords[i] {
				st.Records = append(st.Records, rec)
				addedRecordIDs = append(addedRecordIDs, rec.ID)
				result.AddedRecords++
			}
		}

		var entityIDs []string
		for _, e := range newEntities {
			entityIDs = append(entityIDs, e.ID)
		}
		rev, err := st.AppendRevision(at, s.Actor, "import", func(r *model.Revision) {
			r.OutputIDs = entityIDs
			r.RecordIDs = addedRecordIDs
			r.Note = "replay " + fx.Batch.ID + " (" + fx.Batch.Title + ")"
		})
		if err != nil {
			return nil, err
		}
		result.RevisionID = rev.ID
		for i := range newEntities {
			newEntities[i].RevisionID = rev.ID
			st.Entities = append(st.Entities, newEntities[i])
			addedEntityIDs = append(addedEntityIDs, newEntities[i].ID)
			result.AddedEntities++
		}
		batch := model.Batch{
			ID:         fx.Batch.ID,
			Title:      fx.Batch.Title,
			FileSHA256: sha,
			ReplayedAt: at,
			SourceIDs:  addedSourceIDs,
			RecordIDs:  addedRecordIDs,
			EntityIDs:  addedEntityIDs,
			RevisionID: rev.ID,
		}
		st.Batches = append(st.Batches, batch)
		return map[string]string{
			"batch":         fx.Batch.ID,
			"addedSources":  fmt.Sprint(result.AddedSources),
			"addedRecords":  fmt.Sprint(result.AddedRecords),
			"addedEntities": fmt.Sprint(result.AddedEntities),
			"skipped":       fmt.Sprint(result.Skipped),
			"fileSha256":    sha,
		}, nil
	})
	return result, err
}

func sameSource(a, b model.Source) bool {
	return a.ID == b.ID && a.Archive == b.Archive && a.Collection == b.Collection &&
		a.Item == b.Item && a.Citation == b.Citation && a.AccessionNo == b.AccessionNo && a.URL == b.URL
}

func sameRecord(a, b model.Record) bool {
	return a.ID == b.ID && a.Kind == b.Kind && a.Name == b.Name && a.SourceID == b.SourceID &&
		a.Context == b.Context && a.Place == b.Place && a.Time.Text == b.Time.Text &&
		a.Time.StartYear == b.Time.StartYear && a.Time.EndYear == b.Time.EndYear
}
