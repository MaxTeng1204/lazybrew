package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeBrew(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "brew")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCatalogSeparatesNoResultsFromFailure(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  'search --formula -- acme/tools/editor') printf '%s\n' 'editor';;
  'search --cask -- acme/tools/editor')
    printf '%s\n' 'Warning: test warning' 'Error: No formulae or casks found for "editor".' >&2
    exit 1;;
  'search --formula -- --help') printf '%s\n' 'help2man';;
  'search --cask -- --help') printf '%s\n' 'network failure' >&2; exit 1;;
  *) exit 2;;
esac
`)
	rows, err := SearchEntries(brew, "acme/tools/editor")
	if err != nil || len(rows) != 1 || rows[0].Name != "acme/tools/editor" || rows[0].Kind != Formula {
		t.Fatalf("catalog result was ambiguous: %+v, %v", rows, err)
	}
	rows, err = SearchEntries(brew, "--help")
	if err == nil || !strings.Contains(err.Error(), "network failure") || len(rows) != 1 {
		t.Fatalf("catalog should retain partial results and report a failure: %+v, %v", rows, err)
	}
}

func TestPackageDetailsAvailabilityIsLocal(t *testing.T) {
	brew := fakeBrew(t, `printf '%s\n' '{"formulae":[{"desc":"A tool","unavailable":true}]}'`)
	row := Entry{Name: "git", Kind: Formula}
	details, _ := ReadPackageDetails(brew, row)
	if details.Unavailable || details.Desc != "A tool" {
		t.Fatalf("Homebrew metadata must not override local availability: %+v", details)
	}
	details, _ = ReadPackageDetails("/missing/brew", row)
	if !details.Unavailable {
		t.Fatal("a failed read should mark package metadata unavailable")
	}
}
