package evidencepack

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return store
}

func TestSaveDoesNotOverwriteExistingPackage(t *testing.T) {
	store := newTestStore(t)
	pkg, err := Build(NewMockSource("v1"), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(pkg); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	if err := store.Save(pkg); !errors.Is(err, ErrExists) {
		t.Fatalf("second Save should fail with ErrExists, got %v", err)
	}

	loaded, err := store.Get(pkg.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if loaded.DataVersion != "v1" || !loaded.Complete {
		t.Fatalf("loaded package mismatch: %#v", loaded)
	}

	manifest := filepath.Join(store.packageDir(pkg.ID), "package.json")
	info, err := os.Stat(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o444 {
		t.Fatalf("package manifest should be read-only, got %o", info.Mode().Perm())
	}
}

func TestNewDataVersionCreatesSeparatePackage(t *testing.T) {
	store := newTestStore(t)
	oldPkg, _ := Build(NewMockSource("data-2026-12-01"), fixedNow)
	newPkg, _ := Build(NewMockSource("data-2026-12-08"), fixedNow)
	if err := store.Save(oldPkg); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(newPkg); err != nil {
		t.Fatalf("updated data must create a new package: %v", err)
	}
	if oldPkg.ID == newPkg.ID {
		t.Fatal("package IDs must differ across data versions")
	}
	if !store.Has(oldPkg.ID) || !store.Has(newPkg.ID) {
		t.Fatal("both packages must coexist without overwriting")
	}
}

func TestSelectiveExportGapsGeneratedWithPackage(t *testing.T) {
	store := newTestStore(t)
	pkg, _ := Build(NewMockSource("v1", KindSample), fixedNow)
	if err := store.Save(pkg); err != nil {
		t.Fatal(err)
	}

	record, err := store.Export(pkg, []Kind{KindQuery, KindChart, KindSample}, fixedNow)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}

	reasons := map[Kind]string{}
	for _, gap := range record.Gaps {
		reasons[gap.Kind] = gap.Reason
	}
	if _, ok := reasons[KindModelVersion]; !ok {
		t.Fatal("omitted model version must appear in the gap list")
	}
	if _, ok := reasons[KindSample]; !ok {
		t.Fatal("missing sample must appear in the gap list")
	}

	gapsFile := filepath.Join(store.exportDir(record.ExportID), "gaps.json")
	if _, err := os.Stat(gapsFile); err != nil {
		t.Fatalf("gap list must be generated alongside the export: %v", err)
	}
	if _, err := os.Stat(record.ZipPath); err != nil {
		t.Fatalf("export zip missing: %v", err)
	}
	if _, err := store.Export(pkg, []Kind{KindQuery, KindChart, KindSample}, fixedNow); !errors.Is(err, ErrExists) {
		t.Fatalf("re-export must not overwrite, got %v", err)
	}
}

func TestSupplementAndAuthzDoNotMutatePackage(t *testing.T) {
	store := newTestStore(t)
	pkg, _ := Build(NewMockSource("v1", KindSample), fixedNow)
	if err := store.Save(pkg); err != nil {
		t.Fatal(err)
	}

	before, err := Snapshot(store.packageDir(pkg.ID))
	if err != nil {
		t.Fatal(err)
	}

	fill := Artifact{
		Kind:    KindSample,
		ID:      "v1-sample-supplement",
		Title:   "补送样本",
		Content: []byte("sample: 1000 rows, delivered late"),
		Metadata: map[string]string{
			"data_version": "v1",
			"source":       "local-mock",
		},
	}
	rec, err := store.Supplement(pkg.ID, fill, fixedNow)
	if err != nil {
		t.Fatalf("Supplement: %v", err)
	}

	grant, err := store.GrantAccess(pkg.ID, "analyst@example.com", "viewer", fixedNow, time.Time{})
	if err != nil {
		t.Fatalf("GrantAccess: %v", err)
	}

	after, err := Snapshot(store.packageDir(pkg.ID))
	if err != nil {
		t.Fatal(err)
	}
	if !snapshotsEqual(before, after) {
		t.Fatal("supplement and authorization must not modify any file in the original package")
	}

	reloaded, _ := store.Get(pkg.ID)
	for _, check := range reloaded.Checks {
		if check.Kind == KindSample && check.Present {
			t.Fatal("original check result must remain missing after supplement")
		}
	}

	ok, err := store.CanAccess(pkg.ID, grant.Grantee, fixedNow)
	if err != nil || !ok {
		t.Fatalf("granted viewer should have access, ok=%v err=%v", ok, err)
	}
	ok, _ = store.CanAccess(pkg.ID, "stranger@example.com", fixedNow)
	if ok {
		t.Fatal("ungranted grantee must not have access")
	}

	if _, err := store.Supplement(pkg.ID, fill, fixedNow); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate supplement must be rejected, got %v", err)
	}
	if _, err := store.GrantAccess(pkg.ID, grant.Grantee, "viewer", fixedNow, time.Time{}); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate grant must be rejected, got %v", err)
	}

	payload, err := os.ReadFile(filepath.Join(store.root, filepath.FromSlash(rec.StoredPath)))
	if err != nil {
		t.Fatalf("supplement payload missing: %v", err)
	}
	if string(payload) != string(fill.Content) {
		t.Fatal("supplement payload content mismatch")
	}
}

func snapshotsEqual(a, b map[string]FileEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for path, entry := range a {
		other, ok := b[path]
		if !ok || other != entry {
			return false
		}
	}
	return true
}

func TestAuthorizationExpiry(t *testing.T) {
	store := newTestStore(t)
	pkg, _ := Build(NewMockSource("v1"), fixedNow)
	if err := store.Save(pkg); err != nil {
		t.Fatal(err)
	}
	expires := fixedNow.Add(24 * time.Hour)
	if _, err := store.GrantAccess(pkg.ID, "temp@example.com", "viewer", fixedNow, expires); err != nil {
		t.Fatal(err)
	}
	ok, _ := store.CanAccess(pkg.ID, "temp@example.com", fixedNow.Add(time.Hour))
	if !ok {
		t.Fatal("grant should be valid before expiry")
	}
	ok, _ = store.CanAccess(pkg.ID, "temp@example.com", fixedNow.Add(25*time.Hour))
	if ok {
		t.Fatal("grant must be denied after expiry")
	}
}
