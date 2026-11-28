package detector

import (
	"os"
	"path/filepath"
	"testing"
)

type noopLogger struct{}

func (noopLogger) Info(string, ...interface{})  {}
func (noopLogger) Warn(string, ...interface{})  {}
func (noopLogger) Error(string, ...interface{}) {}

func TestResolveVersionDirFlatLinuxInstall(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "helium"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	got, err := resolveVersionDir(base, "linux", noopLogger{})
	if err != nil {
		t.Fatalf("expected flat Linux install to succeed, got error: %v", err)
	}
	if got != base {
		t.Fatalf("expected %q, got %q", base, got)
	}
}

func TestResolveVersionDirFlatDirFailsWithoutHeliumBinary(t *testing.T) {
	base := t.TempDir()

	if _, err := resolveVersionDir(base, "linux", noopLogger{}); err == nil {
		t.Fatal("expected error when no version folders and no helium binary exist")
	}
	if _, err := resolveVersionDir(base, "windows", noopLogger{}); err == nil {
		t.Fatal("expected error on windows when no version folders exist")
	}
}

func TestResolveVersionDirPicksLatestVersion(t *testing.T) {
	base := t.TempDir()
	for _, v := range []string{"0.18.0.1", "0.19.10.2", "0.19.2.1"} {
		if err := os.Mkdir(filepath.Join(base, v), 0755); err != nil {
			t.Fatal(err)
		}
	}

	got, err := resolveVersionDir(base, "linux", noopLogger{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join(base, "0.19.10.2")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	gotMac, err := resolveVersionDir(base, "darwin", noopLogger{})
	if err != nil {
		t.Fatalf("unexpected error on darwin: %v", err)
	}
	wantMac := filepath.Join(base, "0.19.10.2", "Libraries")
	if gotMac != wantMac {
		t.Fatalf("expected %q, got %q", wantMac, gotMac)
	}
}
