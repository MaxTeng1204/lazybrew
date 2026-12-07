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

func TestInstalledFormulaReasons(t *testing.T) {
	tests := []struct {
		name, installed, want string
	}{
		{
			name:      "current request",
			installed: `[{"version":"1.0","installed_on_request":true}]`,
			want:      "Installed by request",
		},
		{
			name:      "current dependency",
			installed: `[{"version":"1.0","installed_on_request":false}]`,
			want:      "Installed as a dependency",
		},
		{
			name:      "legacy dependency",
			installed: `[{"version":"1.0","installed_as_dependency":true,"installed_on_request":false}]`,
			want:      "Installed as a dependency",
		},
		{
			name:      "legacy dependency flag alone",
			installed: `[{"version":"1.0","installed_as_dependency":true}]`,
			want:      "Installed as a dependency",
		},
		{
			name:      "consistent versions",
			installed: `[{"version":"1.0","installed_on_request":true,"installed_as_dependency":false},{"version":"2.0","installed_on_request":true}]`,
			want:      "Installed by request",
		},
		{
			name:      "reason absent",
			installed: `[{"version":"1.0","runtime_dependencies":[{"full_name":"lib"}]}]`,
		},
		{
			name:      "reason null",
			installed: `[{"version":"1.0","installed_on_request":null}]`,
		},
		{
			name:      "one version has no reason",
			installed: `[{"version":"1.0","installed_on_request":false},{"version":"2.0"}]`,
		},
		{
			name:      "conflicting versions",
			installed: `[{"version":"1.0","installed_on_request":false},{"version":"2.0","installed_on_request":true}]`,
		},
		{
			name:      "both legacy flags true",
			installed: `[{"version":"1.0","installed_on_request":true,"installed_as_dependency":true}]`,
		},
		{
			name:      "both legacy flags false",
			installed: `[{"version":"1.0","installed_on_request":false,"installed_as_dependency":false}]`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			brew := fakeBrew(t, `
test "$#" -eq 3 && test "$1" = info && test "$2" = --json=v2 && test "$3" = --installed || exit 2
printf '%s\n' '{"formulae":[{"name":"tool","dependencies":["lib"],"installed":`+tt.installed+`}],"casks":[{"token":"app","installed":"1.0","installed_on_request":true}]}'
`)
			rows, err := InstalledEntries(brew)
			if err != nil || len(rows) != 2 {
				t.Fatalf("expected formula and cask rows, got %+v, %v", rows, err)
			}
			if got := rows[0].Details.InstallReason; got != tt.want {
				t.Errorf("formula reason = %q, want %q", got, tt.want)
			}
			if got := rows[1].Details.InstallReason; got != "" {
				t.Errorf("cask reason = %q, want empty", got)
			}
		})
	}
}

func TestValidIdentifier(t *testing.T) {
	for _, name := range []string{"node@22", "acme/tools/editor", "c++"} {
		if !ValidIdentifier(name, 1, 3) {
			t.Errorf("rejected package identifier %q", name)
		}
	}
	for _, name := range []string{"", "some name", "acme//editor", "acme/tools", "acme/tools/../editor"} {
		if ValidIdentifier(name, 1, 3) {
			t.Errorf("accepted invalid package identifier %q", name)
		}
	}
}

func TestShowCommandQuotesPreviewArguments(t *testing.T) {
	args := []string{"bundle", "check", "--file=My Team's Brewfile", ""}
	want := "brew bundle check '--file=My Team'\"'\"'s Brewfile' ''"
	if got := ShowCommand(args); got != want {
		t.Fatalf("command preview = %q, want %q", got, want)
	}
}

func TestPlainOutputNormalizesAndStripsControlSequences(t *testing.T) {
	input := "🍺\tready\r\n\x1b[32mgreen\x1b[0m\rnext\x1b]0;title\x07\x00"
	if got := PlainOutput(input); got != "🍺 ready\ngreen\nnext" {
		t.Fatalf("plain output = %q", got)
	}
}
