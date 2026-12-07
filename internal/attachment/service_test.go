package attachment_test

import (
	"testing"
	"time"

	"evidenceledger/internal/attachment"
	"evidenceledger/internal/domain"
	"evidenceledger/internal/store"
)

func TestReplaceMarksOldVersionAndAppendsManifestRevision(t *testing.T) {
	dataStore := store.New(t.TempDir())
	registry := &domain.Registry{
		Attachments: []domain.Attachment{{
			ID: "att1", Name: "附件",
			Versions: []domain.AttachmentVersion{
				{Version: "v1", UploadedAt: time.Now(), Superseded: false},
			},
		}},
	}
	service := attachment.NewService(registry, dataStore)

	updated, err := service.Replace("att1", "v2", "new content", "例行换版")
	if err != nil {
		t.Fatal(err)
	}
	current, ok := updated.Current()
	if !ok || current.Version != "v2" {
		t.Fatalf("替换后当前版本应为 v2，得到 %#v", current)
	}
	if !updated.Versions[0].Superseded {
		t.Fatal("旧版本必须标记为已替换并保留")
	}

	revisions, err := dataStore.LoadAttachmentManifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(revisions) != 1 || revisions[0].Revision != 1 {
		t.Fatalf("附件清单应追加一个版本快照，得到 %#v", revisions)
	}
	entry := revisions[0].Attachments[0]
	if entry.CurrentVersion != "v2" || len(entry.SupersededVersions) != 1 ||
		entry.SupersededVersions[0] != "v1" {
		t.Fatalf("清单需同时记录当前版本与已替换版本，得到 %#v", entry)
	}
}

func TestReplaceUnknownAttachmentFails(t *testing.T) {
	dataStore := store.New(t.TempDir())
	service := attachment.NewService(&domain.Registry{}, dataStore)
	if _, err := service.Replace("missing", "v2", "x", ""); err == nil {
		t.Fatal("替换不存在的附件必须报错")
	}
}
