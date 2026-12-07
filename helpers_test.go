package planreview

import "testing"

func newMock(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := BuildMock(dir)
	if err != nil {
		t.Fatalf("BuildMock: %v", err)
	}
	return store, dir
}
