package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCLIInitCheckAndFlags(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/test\n\ngo 1.20\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if code := run([]string{"init", "--dir", tmp}); code != 0 {
		t.Fatalf("init failed with code %d", code)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".preflight.toml")); err != nil {
		t.Fatalf("expected .preflight.toml to exist: %v", err)
	}

	// Second init without --force should fail
	if code := run([]string{"init", "--dir", tmp}); code != 1 {
		t.Fatalf("expected second init without --force to return 1, got %d", code)
	}

	if code := run([]string{"check", "--dir", tmp, "--json", "--strict"}); code != 0 {
		t.Fatalf("check failed with code %d", code)
	}

	if code := run([]string{"version"}); code != 0 {
		t.Fatalf("version failed with code %d", code)
	}

	if code := run([]string{"unknown-cmd"}); code != 2 {
		t.Fatalf("expected unknown command exit code 2, got %d", code)
	}
}
