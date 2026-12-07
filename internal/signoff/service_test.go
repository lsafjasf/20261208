package signoff_test

import (
	"strings"
	"testing"
	"time"

	"evidenceledger/internal/domain"
	"evidenceledger/internal/signoff"
	"evidenceledger/internal/store"
)

func testRegistry() *domain.Registry {
	return &domain.Registry{
		Metrics: []domain.Metric{{ID: "m1", ClauseID: "c1", Name: "指标", Owner: "owner-a"}},
		Attachments: []domain.Attachment{{
			ID: "att1", Name: "附件",
			Versions: []domain.AttachmentVersion{
				{Version: "v1", UploadedAt: time.Now(), Superseded: true},
				{Version: "v2", UploadedAt: time.Now(), Superseded: false},
			},
		}},
		Evidence: []domain.EvidenceRef{
			{ID: "e-active", MetricID: "m1", Kind: domain.EvidenceAttachment,
				AttachmentID: "att1", Version: "v2", SectionRelation: "当前版本关系"},
			{ID: "e-stale", MetricID: "m1", Kind: domain.EvidenceAttachment,
				AttachmentID: "att1", Version: "v1", SectionRelation: "旧版本关系"},
		},
	}
}

func TestRecordRejectsNonOwnerAndStaleBasis(t *testing.T) {
	dataStore := store.New(t.TempDir())
	registry := testRegistry()
	service := signoff.NewService(registry, dataStore)

	if _, err := service.Record(signoff.Request{
		MetricID: "m1", Owner: "intruder", Decision: "approved", Confirmed: true,
	}); err == nil || !strings.Contains(err.Error(), "负责人") {
		t.Fatalf("非负责人签核必须被拒绝，得到 %v", err)
	}

	if _, err := service.Record(signoff.Request{
		MetricID: "m1", Owner: "owner-a", Decision: "approved",
		BasisRefs: []string{"e-stale"}, Confirmed: true,
	}); err == nil || !strings.Contains(err.Error(), "当前有效") {
		t.Fatalf("已失效的旧附件引用不能作为签核依据，得到 %v", err)
	}
}

func TestRecordPersistsEachSignOffAsJSON(t *testing.T) {
	dataStore := store.New(t.TempDir())
	registry := testRegistry()
	service := signoff.NewService(registry, dataStore)

	record, err := service.Record(signoff.Request{
		MetricID: "m1", Owner: "owner-a", Decision: "approved",
		Reason: "核对通过", BasisRefs: []string{"e-active"}, Confirmed: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := dataStore.LoadSignOffs()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].ID != record.ID || !loaded[0].Confirmed {
		t.Fatalf("每次签核依据必须单独保留为 JSON，得到 %#v", loaded)
	}
	if len(registry.SignOffs) != 1 {
		t.Fatal("签核记录应同步并入台账")
	}
}
