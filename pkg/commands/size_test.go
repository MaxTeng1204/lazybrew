package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func writeSized(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestInstalledSizes(t *testing.T) {
	root := t.TempDir()
	cellar, caskroom, apps := filepath.Join(root, "Cellar"), filepath.Join(root, "Caskroom"), filepath.Join(root, "Apps")
	writeSized(t, filepath.Join(cellar, "wget", "1.0", "bin", "wget"), 256*1024)
	writeSized(t, filepath.Join(cellar, "wget", "1.1", "bin", "wget"), 256*1024)
	writeSized(t, filepath.Join(cellar, "openssl@3", "3.0", "lib"), 64*1024)
	writeSized(t, filepath.Join(apps, "Editor.app", "binary"), 512*1024)
	if err := os.MkdirAll(filepath.Join(caskroom, "editor", "2.0"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(apps, "Editor.app"), filepath.Join(caskroom, "editor", "2.0", "Editor.app")); err != nil {
		t.Fatal(err)
	}
	brew := fakeBrew(t, fmt.Sprintf(`case "$1" in --cellar) echo '%s';; --caskroom) echo '%s';; *) exit 2;; esac`, cellar, caskroom))

	sizes, err := InstalledSizes(context.Background(), brew)
	if err != nil {
		t.Fatal(err)
	}
	if got := sizes["Formula/wget"]; got < 512 || got > 600 {
		t.Fatalf("every installed version should be counted, got %d KiB", got)
	}
	if got := sizes["Formula/openssl@3"]; got < 64 || got > 100 {
		t.Fatalf("openssl size = %d KiB", got)
	}
	if got := sizes["Cask/editor"]; got < 512 {
		t.Fatalf("a cask should be measured through its app link, got %d KiB", got)
	}
	if _, found := sizes["Formula/editor"]; found {
		t.Fatal("kinds must not mix")
	}
}

func TestInstalledSizesReportsFailedRoot(t *testing.T) {
	root := t.TempDir()
	writeSized(t, filepath.Join(root, "Cellar", "wget", "1.0", "wget"), 8*1024)
	brew := fakeBrew(t, fmt.Sprintf(`case "$1" in --cellar) echo '%s/Cellar';; *) exit 1;; esac`, root))
	sizes, err := InstalledSizes(context.Background(), brew)
	if err == nil || sizes["Formula/wget"] == 0 {
		t.Fatalf("a failing cask root should not hide formula sizes: %v, %v", sizes, err)
	}
}

func TestFormatSizeAndCounts(t *testing.T) {
	for kb, want := range map[uint64]string{0: "0 KiB", 812: "812 KiB", 1536: "1.5 MiB", 3 << 20: "3.0 GiB"} {
		if got := FormatSize(kb); got != want {
			t.Errorf("FormatSize(%d) = %q, want %q", kb, got, want)
		}
	}
	for count, want := range map[uint64]string{7: "7", 999: "999", 1234: "1.2k", 999_949: "999.9k", 999_950: "1.0M", 12_345_678: "12.3M"} {
		if got := FormatInstallCount(count); got != want {
			t.Errorf("FormatInstallCount(%d) = %q, want %q", count, got, want)
		}
	}
}

func TestInstalledTimesUsesTheNewestReceipt(t *testing.T) {
	root := t.TempDir()
	cellar, caskroom := filepath.Join(root, "Cellar"), filepath.Join(root, "Caskroom")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(cellar, "wget", "1.0", "INSTALL_RECEIPT.json"), `{"time": 100}`)
	write(filepath.Join(cellar, "wget", "1.1", "INSTALL_RECEIPT.json"), `{"time": 300}`)
	write(filepath.Join(cellar, "broken", "1.0", "INSTALL_RECEIPT.json"), `{"time": null}`)
	write(filepath.Join(cellar, "noreceipt", "1.0", "bin"), "x")
	write(filepath.Join(caskroom, "editor", ".metadata", "INSTALL_RECEIPT.json"), `{"time": 200}`)
	brew := fakeBrew(t, fmt.Sprintf(`case "$1" in --cellar) echo '%s';; --caskroom) echo '%s';; *) exit 2;; esac`, cellar, caskroom))

	times, err := InstalledTimes(context.Background(), brew)
	if err != nil {
		t.Fatal(err)
	}
	if times["Formula/wget"] != 300 || times["Cask/editor"] != 200 {
		t.Fatalf("times = %v", times)
	}
	if _, found := times["Formula/broken"]; found {
		t.Error("a receipt without a time should be skipped")
	}
	if _, found := times["Formula/noreceipt"]; found {
		t.Error("a package without a receipt should be skipped")
	}
}

func TestReadBrewRootsSharedAcrossSizesAndTimes(t *testing.T) {
	root := t.TempDir()
	cellar, caskroom := filepath.Join(root, "Cellar"), filepath.Join(root, "Caskroom")
	writeSized(t, filepath.Join(cellar, "wget", "1.0", "bin", "wget"), 16*1024)
	if err := os.WriteFile(filepath.Join(cellar, "wget", "1.0", "INSTALL_RECEIPT.json"), []byte(`{"time":42}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(caskroom, "editor", ".metadata"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caskroom, "editor", ".metadata", "INSTALL_RECEIPT.json"), []byte(`{"time":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(root, "calls")
	brew := fakeBrew(t, fmt.Sprintf(`printf '%%s\n' "$1" >> '%s'; case "$1" in --cellar) echo '%s';; --caskroom) echo '%s';; *) exit 2;; esac`, calls, cellar, caskroom))

	roots, err := ReadBrewRoots(context.Background(), brew)
	if err != nil || roots.Cellar != cellar || roots.Caskroom != caskroom {
		t.Fatalf("roots = %+v, err = %v", roots, err)
	}
	times, err := InstalledTimesAt(roots)
	if err != nil || times["Formula/wget"] != 42 || times["Cask/editor"] != 99 {
		t.Fatalf("times = %v, err = %v", times, err)
	}
	sizes, err := InstalledSizesAt(context.Background(), roots)
	if err != nil || sizes["Formula/wget"] == 0 {
		t.Fatalf("sizes = %v, err = %v", sizes, err)
	}
	raw, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(os.ExpandEnv(string(raw))); got == 0 {
		t.Fatal("expected brew calls")
	}
	lines := 0
	for _, b := range raw {
		if b == '\n' {
			lines++
		}
	}
	if lines != 2 {
		t.Fatalf("expected 2 brew invocations (cellar + caskroom), got %d:\n%s", lines, raw)
	}
}
