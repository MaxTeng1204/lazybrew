package commands

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
	rows, err := SearchEntries(context.Background(), brew, "acme/tools/editor")
	if err != nil || len(rows) != 1 || rows[0].Name != "acme/tools/editor" || rows[0].Kind != Formula {
		t.Fatalf("catalog result was ambiguous: %+v, %v", rows, err)
	}
	rows, err = SearchEntries(context.Background(), brew, "--help")
	if err == nil || !strings.Contains(err.Error(), "network failure") || len(rows) != 1 {
		t.Fatalf("catalog should retain partial results and report a failure: %+v, %v", rows, err)
	}
}

func TestPackageDetailsAvailabilityIsLocal(t *testing.T) {
	brew := fakeBrew(t, `printf '%s\n' '{"formulae":[{"desc":"A tool","unavailable":true}]}'`)
	row := Entry{Name: "git", Kind: Formula}
	details, _ := ReadPackageDetailsContext(context.Background(), brew, row)
	if details.Unavailable || details.Desc != "A tool" {
		t.Fatalf("Homebrew metadata must not override local availability: %+v", details)
	}
	details, _ = ReadPackageDetailsContext(context.Background(), "/missing/brew", row)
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

func TestSearchEntriesStopsWhenCancelled(t *testing.T) {
	brew := fakeBrew(t, "exec sleep 30")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := SearchEntries(ctx, brew, "ripgrep"); done <- err }()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a cancelled search should report the cancellation")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a cancelled search kept running")
	}
}

func TestOutdatedEntries(t *testing.T) {
	brew := fakeBrew(t, `printf '%s\n' '{"formulae":[{"name":"git","installed_versions":["2.54","2.53"],"current_version":"2.55","pinned":true},{"name":"bad name","current_version":"1"}],"casks":[{"name":"acme/tools/editor","installed_versions":["1.0"],"current_version":"2.0"}]}'`)
	rows, err := OutdatedEntries(brew)
	if err != nil || len(rows) != 2 {
		t.Fatalf("outdated rows: %+v, %v", rows, err)
	}
	if git := rows[0]; git.Name != "git" || git.Kind != Formula || git.Version != "2.54, 2.53" || git.Latest != "2.55" || !git.Pinned || !git.Installed {
		t.Fatalf("formula row: %+v", git)
	}
	if editor := rows[1]; editor.Name != "acme/tools/editor" || editor.Kind != Cask || editor.Latest != "2.0" {
		t.Fatalf("cask row: %+v", editor)
	}
}

func TestServiceEntries(t *testing.T) {
	brew := fakeBrew(t, `printf '%s\n' '[{"name":"postgresql@16","status":"started","user":"me","file":"/p.plist","exit_code":0},{"name":"redis","status":"error","exit_code":78},{"name":"../x","status":"none"}]'`)
	rows, err := ServiceEntries(brew)
	if err != nil || len(rows) != 2 {
		t.Fatalf("service rows: %+v, %v", rows, err)
	}
	if rows[0].Name != "postgresql@16" || rows[0].Status != "started" || rows[0].Description != "User  me\nFile  /p.plist" {
		t.Fatalf("started service: %+v", rows[0])
	}
	if rows[1].Description != "Last exit code  78" {
		t.Fatalf("failed service should report its exit code: %+v", rows[1])
	}
}

func TestTapEntries(t *testing.T) {
	brew := fakeBrew(t, `printf '%s\n' 'homebrew/core' '  acme/tools  ' 'not a tap' ''`)
	rows, err := TapEntries(brew)
	if err != nil || len(rows) != 2 || rows[0].Name != "homebrew/core" || rows[1].Name != "acme/tools" || rows[1].Kind != "Tap" {
		t.Fatalf("tap rows: %+v, %v", rows, err)
	}
}

func TestReadBrewCapsStderr(t *testing.T) {
	brew := fakeBrew(t, `head -c 3000000 /dev/zero | tr '\0' x >&2; printf ok`)
	out, stderr, err := readBrew(context.Background(), brew)
	if err != nil || out != "ok" {
		t.Fatalf("a noisy stderr must not fail the read: %q, %v", out, err)
	}
	if len(stderr) != stderrLimit {
		t.Fatalf("stderr kept %d bytes, want %d", len(stderr), stderrLimit)
	}
}

func TestReadInstallCounts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/install/30d.json":
			w.Write([]byte(`{"items":[{"formula":"git","count":"1,234"},{"formula":"bad name","count":"5"},{"formula":"wget","count":"x"}]}`))
		case "/cask-install/30d.json":
			http.Error(w, "down", http.StatusBadGateway)
		}
	}))
	defer server.Close()
	counts, err := readInstallCounts(context.Background(), server.URL+"/")
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("a failed source should be reported: %v", err)
	}
	if len(counts) != 1 || counts["Formula/git"] != 1234 {
		t.Fatalf("counts from the healthy source should survive: %v", counts)
	}
}

func TestReadInstallCountsDiskCache(t *testing.T) {
	var hits atomic.Int64
	var failCask atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/install/30d.json":
			w.Write([]byte(`{"items":[{"formula":"git","count":"1,234"}]}`))
		case "/cask-install/30d.json":
			if failCask.Load() {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			w.Write([]byte(`{"items":[{"cask":"editor","count":"500"}]}`))
		}
	}))
	defer server.Close()
	cachePath := filepath.Join(t.TempDir(), "lazybrew", "analytics.json")

	// Partial failure must not write the cache.
	failCask.Store(true)
	if _, err := readInstallCountsCached(context.Background(), server.URL+"/", cachePath, time.Hour, false); err == nil {
		t.Fatal("expected partial failure error")
	}
	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatal("partial failure should not be cached")
	}

	// Clean fetch populates the cache; a second read uses the cache without HTTP requests.
	failCask.Store(false)
	hits.Store(0)
	counts, err := readInstallCountsCached(context.Background(), server.URL+"/", cachePath, time.Hour, false)
	if err != nil || counts["Formula/git"] != 1234 || counts["Cask/editor"] != 500 || hits.Load() != 2 {
		t.Fatalf("initial fetch: counts=%v err=%v hits=%d", counts, err, hits.Load())
	}
	counts, err = readInstallCountsCached(context.Background(), server.URL+"/", cachePath, time.Hour, false)
	if err != nil || counts["Formula/git"] != 1234 || hits.Load() != 2 {
		t.Fatalf("cache hit should avoid HTTP: counts=%v err=%v hits=%d", counts, err, hits.Load())
	}

	// Refresh bypasses the cache.
	counts, err = readInstallCountsCached(context.Background(), server.URL+"/", cachePath, time.Hour, true)
	if err != nil || counts["Formula/git"] != 1234 || hits.Load() != 4 {
		t.Fatalf("refresh should bypass cache: counts=%v err=%v hits=%d", counts, err, hits.Load())
	}

	// Expired or corrupt cache falls back to HTTP.
	counts, err = readInstallCountsCached(context.Background(), server.URL+"/", cachePath, 0, false)
	if err != nil || counts["Formula/git"] != 1234 || hits.Load() != 6 {
		t.Fatalf("expired cache should refetch: counts=%v err=%v hits=%d", counts, err, hits.Load())
	}
	if err := os.WriteFile(cachePath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	counts, err = readInstallCountsCached(context.Background(), server.URL+"/", cachePath, time.Hour, false)
	if err != nil || counts["Formula/git"] != 1234 || hits.Load() != 8 {
		t.Fatalf("corrupt cache should fall back to HTTP: counts=%v err=%v hits=%d", counts, err, hits.Load())
	}
}

func TestPopularEntriesKeepsTheTopOfEachKindInNameOrder(t *testing.T) {
	counts := InstallCounts{
		"Formula/zlib": 900, "Formula/git": 500, "Formula/wget": 100, "Formula/tiny": 1,
		"Cask/firefox": 50, "Cask/editor": 70, "Cask/rare": 2,
	}
	rows := PopularEntries(counts, 2)
	var got []string
	for _, row := range rows {
		got = append(got, row.Kind+"/"+row.Name)
	}
	want := []string{"Cask/editor", "Cask/firefox", "Formula/git", "Formula/zlib"}
	if !slices.Equal(got, want) {
		t.Fatalf("popular rows = %v, want %v", got, want)
	}
	if len(PopularEntries(nil, 5)) != 0 || len(PopularEntries(counts, 100)) != len(counts) {
		t.Fatal("a short or empty ranking should not pad or fail")
	}
}

func TestEnrichEntriesFillsDetailsAndDropsLinuxOnlyFormulae(t *testing.T) {
	brew := fakeBrew(t, `
case "$*" in
  'info --json=v2 --formula -- git glibc')
    printf '%s\n' '{"formulae":[{"name":"git","desc":"Version control","versions":{"stable":"2.55"},"revision":1,"license":"GPL-2.0-only"},{"name":"glibc","desc":"C library","requirements":[{"name":"linux"}]}]}';;
  'info --json=v2 --cask -- editor')
    printf '%s\n' '{"casks":[{"token":"editor","desc":"A text editor","version":"2.0,20"}]}';;
  *) echo "unexpected: $*" >&2; exit 2;;
esac
`)
	rows := []Entry{{Name: "editor", Kind: Cask}, {Name: "git", Kind: Formula}, {Name: "glibc", Kind: Formula}}
	enriched, err := EnrichEntries(context.Background(), brew, rows)
	if err != nil || len(enriched) != 2 {
		t.Fatalf("enriched = %+v, %v", enriched, err)
	}
	editor, git := enriched[0], enriched[1]
	if editor.Name != "editor" || editor.Description != "A text editor" || editor.Latest != "2.0,20" || editor.Details == nil {
		t.Fatalf("cask not enriched: %+v", editor)
	}
	if git.Name != "git" || git.Description != "Version control" || git.Latest != "2.55_1" || git.Details == nil || git.Details.License != "GPL-2.0-only" {
		t.Fatalf("formula not enriched: %+v", git)
	}
	if rows[2].Details != nil || len(rows) != 3 {
		t.Fatal("the caller's rows must not change")
	}
}

func TestEnrichEntriesFailureKeepsTheRows(t *testing.T) {
	brew := fakeBrew(t, `echo 'Error: No available formula with the name "gone"' >&2; exit 1`)
	rows := []Entry{{Name: "git", Kind: Formula}, {Name: "gone", Kind: Formula}}
	enriched, err := EnrichEntries(context.Background(), brew, rows)
	if err == nil || !strings.Contains(err.Error(), "No available formula") || len(enriched) != 2 || enriched[0].Details != nil {
		t.Fatalf("a failed lookup should return the plain rows and the error: %+v, %v", enriched, err)
	}
	if enriched, err = EnrichEntries(context.Background(), "/missing/brew", nil); err != nil || len(enriched) != 0 {
		t.Fatalf("nothing to look up should not run brew: %+v, %v", enriched, err)
	}
}
