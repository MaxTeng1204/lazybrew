package commands

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// These tests read from the real Homebrew, so they only run when asked:
//
//	LAZYBREW_REAL_BREW=1 go test ./pkg/commands -run TestRealHomebrew -v
//
// They are read-only and catch Homebrew changing the JSON or flags the parsers depend on.
func realBrew(t *testing.T) string {
	t.Helper()
	if os.Getenv("LAZYBREW_REAL_BREW") == "" {
		t.Skip("set LAZYBREW_REAL_BREW=1 to read from the real Homebrew")
	}
	path, err := exec.LookPath("brew")
	if err != nil {
		t.Skip("brew is not on PATH")
	}
	// Reading must not update Homebrew or send analytics.
	t.Setenv("HOMEBREW_NO_AUTO_UPDATE", "1")
	t.Setenv("HOMEBREW_NO_ANALYTICS", "1")
	t.Setenv("HOMEBREW_NO_ENV_HINTS", "1")
	return path
}

func TestRealHomebrewInstalledAndOutdated(t *testing.T) {
	brew := realBrew(t)
	installed, err := InstalledEntries(brew)
	if err != nil {
		t.Fatalf("brew info --installed: %v", err)
	}
	if len(installed) == 0 {
		t.Skip("nothing is installed")
	}
	for _, row := range installed {
		if !ValidIdentifier(row.Name, 1, 3) || row.Version == "" || !row.Installed || (row.Kind != Formula && row.Kind != Cask) {
			t.Fatalf("unexpected installed row: %+v", row)
		}
	}
	if _, err := OutdatedEntries(brew); err != nil {
		t.Fatalf("brew outdated: %v", err)
	}
	if _, err := TapEntries(brew); err != nil {
		t.Fatalf("brew tap: %v", err)
	}
}

func TestRealHomebrewSizesAndDates(t *testing.T) {
	brew := realBrew(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	sizes, err := InstalledSizes(ctx, brew)
	if err != nil {
		t.Fatalf("sizes: %v", err)
	}
	times, err := InstalledTimes(ctx, brew)
	if err != nil {
		t.Fatalf("receipt dates: %v", err)
	}
	installed, _ := InstalledEntries(brew)
	if len(installed) == 0 {
		t.Skip("nothing is installed")
	}
	if len(sizes) == 0 || len(times) == 0 {
		t.Fatalf("expected sizes and dates for %d installed packages, got %d and %d", len(installed), len(sizes), len(times))
	}
	for key, seconds := range times {
		if seconds < 1_000_000_000 || seconds > time.Now().Add(24*time.Hour).Unix() {
			t.Fatalf("%s has an implausible install date %d", key, seconds)
		}
	}
}

func TestRealHomebrewSearchAndDetails(t *testing.T) {
	brew := realBrew(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rows, err := SearchEntries(ctx, brew, "ripgrep")
	if err != nil {
		t.Fatalf("brew search: %v", err)
	}
	var found Entry
	for _, row := range rows {
		if row.Name == "ripgrep" && row.Kind == Formula {
			found = row
		}
	}
	if found.Name == "" {
		t.Fatalf("searching for ripgrep did not list the formula: %v", rows)
	}
	details, latest := ReadPackageDetailsContext(ctx, brew, found)
	if details == nil || details.Unavailable || latest == "" || !strings.HasPrefix(details.Homepage, "http") || details.License == "" {
		t.Fatalf("brew info --json=v2 returned unusable details: %+v (latest %q)", details, latest)
	}
	enriched, err := EnrichEntries(ctx, brew, []Entry{found, {Name: "rectangle", Kind: Cask}})
	if err != nil {
		t.Fatalf("enrich: %v", err)
	}
	for _, row := range enriched {
		if row.Description == "" {
			t.Errorf("%s %s has no description after enrichment", row.Kind, row.Name)
		}
	}
}

func TestRealHomebrewAnalytics(t *testing.T) {
	realBrew(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	counts, err := ReadInstallCounts(ctx)
	if err != nil {
		t.Fatalf("analytics download: %v", err)
	}
	if len(counts) < 1000 || len(PopularEntries(counts, 50)) < 50 {
		t.Fatalf("analytics format changed: %d counts", len(counts))
	}
}
