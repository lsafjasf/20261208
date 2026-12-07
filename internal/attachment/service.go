package attachment

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"evidenceledger/internal/domain"
	"evidenceledger/internal/store"
)

// Service 处理附件版本替换，并在附件清单 JSON 中追加版本快照。
type Service struct {
	registry *domain.Registry
	store    *store.Store
	now      func() time.Time
}

func NewService(registry *domain.Registry, dataStore *store.Store) *Service {
	return &Service{
		registry: registry,
		store:    dataStore,
		now:      time.Now,
	}
}

// Replace 用新版本替换附件当前版本。
// 旧版本与旧的证据引用都保留在台账中，但评估时不再计入覆盖。
func (service *Service) Replace(attachmentID, newVersion, content, reason string) (domain.Attachment, error) {
	for index := range service.registry.Attachments {
		attachment := &service.registry.Attachments[index]
		if attachment.ID != attachmentID {
			continue
		}
		current, ok := attachment.Current()
		if !ok {
			return domain.Attachment{}, fmt.Errorf("附件 %s 没有可替换的当前版本", attachmentID)
		}
		if current.Version == newVersion {
			return domain.Attachment{}, fmt.Errorf("版本 %s 已经是当前版本", newVersion)
		}
		for versionIndex := range attachment.Versions {
			if !attachment.Versions[versionIndex].Superseded {
				attachment.Versions[versionIndex].Superseded = true
			}
		}
		sum := sha256.Sum256([]byte(content))
		attachment.Versions = append(attachment.Versions, domain.AttachmentVersion{
			Version:    newVersion,
			SHA256:     hex.EncodeToString(sum[:]),
			UploadedAt: service.now().UTC(),
			Superseded: false,
		})

		if err := service.store.SaveRegistry(service.registry); err != nil {
			return domain.Attachment{}, err
		}
		if _, err := service.store.AppendAttachmentManifest(service.buildManifest(reason)); err != nil {
			return domain.Attachment{}, err
		}
		return *attachment, nil
	}
	return domain.Attachment{}, fmt.Errorf("附件 %s 不存在", attachmentID)
}

// SnapshotManifest 为当前台账生成一份附件清单快照（init 时写入初始版本）。
func (service *Service) SnapshotManifest(reason string) (store.AttachmentManifestRevision, error) {
	revision := service.buildManifest(reason)
	revisions, err := service.store.AppendAttachmentManifest(revision)
	if err != nil {
		return store.AttachmentManifestRevision{}, err
	}
	return revisions[len(revisions)-1], nil
}

func (service *Service) buildManifest(reason string) store.AttachmentManifestRevision {
	entries := make([]store.ManifestEntry, 0, len(service.registry.Attachments))
	for _, attachment := range service.registry.Attachments {
		entry := store.ManifestEntry{
			AttachmentID:       attachment.ID,
			Name:               attachment.Name,
			SupersededVersions: []string{},
		}
		for _, version := range attachment.Versions {
			if version.Superseded {
				entry.SupersededVersions = append(entry.SupersededVersions, version.Version)
			} else {
				entry.CurrentVersion = version.Version
			}
		}
		entries = append(entries, entry)
	}
	return store.AttachmentManifestRevision{
		Reason:      reason,
		RecordedAt:  service.now().UTC(),
		Attachments: entries,
	}
}
