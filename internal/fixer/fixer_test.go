package fixer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCopyDirCopiesFilesAndDirectories(t *testing.T) {
	_, dest := copyDirFixture(t)

	data, err := os.ReadFile(filepath.Join(dest, "_platform_specific", "linux_x64", "libwidevinecdm.so"))
	if err != nil {
		t.Fatalf("shared library was not copied: %v", err)
	}
	if string(data) != "binary" {
		t.Fatalf("unexpected shared library contents: %q", data)
	}

	data, err = os.ReadFile(filepath.Join(dest, "manifest.json"))
	if err != nil {
		t.Fatalf("manifest.json was not copied: %v", err)
	}
	if string(data) != `{"version":"1.0"}` {
		t.Fatalf("unexpected manifest contents: %q", data)
	}
}

func TestCopyDirPreservesFilePermissions(t *testing.T) {
	// Windows does not support Unix permission bits: os.Stat reports 0666 for
	// writable files and 0444 for read-only ones, so the executable bit can
	// never be observed there.
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix permission bits")
	}

	_, dest := copyDirFixture(t)

	info, err := os.Stat(filepath.Join(dest, "_platform_specific", "linux_x64", "libwidevinecdm.so"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0111 == 0 {
		t.Fatalf("expected executable permissions on copied shared library, got %o", info.Mode().Perm())
	}
}

func copyDirFixture(t *testing.T) (src, dest string) {
	t.Helper()

	src = t.TempDir()
	dest = filepath.Join(t.TempDir(), "WidevineCdm")

	libDir := filepath.Join(src, "_platform_specific", "linux_x64")
	if err := os.MkdirAll(libDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libDir, "libwidevinecdm.so"), []byte("binary"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "manifest.json"), []byte(`{"version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	if err := copyDir(src, dest); err != nil {
		t.Fatalf("copyDir failed: %v", err)
	}

	return src, dest
}

func TestCheckLinuxWidevine(t *testing.T) {
	userData := t.TempDir()

	if needed, _ := checkLinuxWidevine(userData); !needed {
		t.Fatal("expected fix needed when WidevineCdm directory is missing")
	}

	wvVersionDir := filepath.Join(userData, "WidevineCdm", "4.10.3112.0")
	if err := os.MkdirAll(wvVersionDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wvVersionDir, "manifest.json"), []byte(`{"version":"4.10.3112.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	if needed, _ := checkLinuxWidevine(userData); !needed {
		t.Fatal("expected fix needed when hint file is missing")
	}

	hintBytes, _ := json.Marshal(widevineHint{Path: wvVersionDir})
	hintFile := filepath.Join(userData, "WidevineCdm", "latest-component-updated-widevine-cdm")
	if err := os.WriteFile(hintFile, hintBytes, 0644); err != nil {
		t.Fatal(err)
	}

	if needed, reason := checkLinuxWidevine(userData); needed {
		t.Fatalf("expected no fix needed when manifest and hint file are valid, got reason: %s", reason)
	}
}
