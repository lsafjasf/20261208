package main

import (
	"os"
	"testing"
)

func TestRunAcceptsDirAfterCommand(t *testing.T) {
	dir := t.TempDir()
	if err := run([]string{"init", "-dir", dir}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if _, err := os.Stat(dir + "/state.json"); err != nil {
		t.Fatalf("init did not honor trailing -dir: %v", err)
	}
}
