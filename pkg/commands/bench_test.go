package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fakeBrewB(tb testing.TB, body string) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "brew")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		tb.Fatal(err)
	}
	return path
}

func BenchmarkInstalledEntriesJSON(b *testing.B) {
	type formula struct {
		Name              string                    `json:"name"`
		FullName          string                    `json:"full_name"`
		Desc              string                    `json:"desc"`
		Homepage          string                    `json:"homepage"`
		License           string                    `json:"license"`
		Tap               string                    `json:"tap"`
		Caveats           string                    `json:"caveats"`
		Dependencies      []string                  `json:"dependencies"`
		BuildDependencies []string                  `json:"build_dependencies"`
		Versions          struct{ Stable string }   `json:"versions"`
		Installed         []installedFormulaVersion `json:"installed"`
	}
	type cask struct {
		Token     string `json:"token"`
		FullToken string `json:"full_token"`
		Desc      string `json:"desc"`
		Homepage  string `json:"homepage"`
		Tap       string `json:"tap"`
		Version   string `json:"version"`
		Installed string `json:"installed"`
	}
	var payload struct {
		Formulae []formula `json:"formulae"`
		Casks    []cask    `json:"casks"`
	}
	onReq := true
	for i := range 250 {
		name := fmt.Sprintf("formula-%03d", i)
		payload.Formulae = append(payload.Formulae, formula{
			Name:              name,
			FullName:          name,
			Desc:              "Command-line tool for benchmarking Homebrew JSON decoding",
			Homepage:          "https://example.com/" + name,
			License:           "MIT",
			Tap:               "homebrew/core",
			Caveats:           "Shell completions were installed to /opt/homebrew/share/zsh/site-functions.",
			Dependencies:      []string{"openssl@3", "ca-certificates", "readline"},
			BuildDependencies: []string{"pkgconf"},
			Versions:          struct{ Stable string }{Stable: "2.1.0"},
			Installed:         []installedFormulaVersion{{Version: "2.1.0", OnRequest: &onReq}},
		})
	}
	for i := range 80 {
		token := fmt.Sprintf("cask-%03d", i)
		payload.Casks = append(payload.Casks, cask{
			Token:     token,
			FullToken: token,
			Desc:      "Desktop application for benchmarking Homebrew JSON decoding",
			Homepage:  "https://example.com/" + token,
			Tap:       "homebrew/cask",
			Version:   "3.4.5",
			Installed: "3.4.5",
		})
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		b.Fatal(err)
	}
	jsonPath := filepath.Join(b.TempDir(), "installed.json")
	if err := os.WriteFile(jsonPath, raw, 0o600); err != nil {
		b.Fatal(err)
	}
	brew := fakeBrewB(b, fmt.Sprintf("cat '%s'", jsonPath))
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		rows, err := InstalledEntries(brew)
		if err != nil || len(rows) != 330 {
			b.Fatalf("rows=%d err=%v", len(rows), err)
		}
	}
}

func BenchmarkReadInstallCounts(b *testing.B) {
	type item struct {
		Formula string `json:"formula,omitempty"`
		Cask    string `json:"cask,omitempty"`
		Count   string `json:"count"`
	}
	var formulae, casks struct {
		Items []item `json:"items"`
	}
	for i := range 3000 {
		formulae.Items = append(formulae.Items, item{
			Formula: fmt.Sprintf("pkg-%04d", i),
			Count:   fmt.Sprintf("%d,%03d", (3000-i)/10, i%1000),
		})
	}
	for i := range 1500 {
		casks.Items = append(casks.Items, item{
			Cask:  fmt.Sprintf("app-%04d", i),
			Count: fmt.Sprintf("%d,%03d", (1500-i)/10, i%1000),
		})
	}
	formulaJSON, _ := json.Marshal(formulae)
	caskJSON, _ := json.Marshal(casks)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/install/30d.json" {
			_, _ = w.Write(formulaJSON)
			return
		}
		_, _ = w.Write(caskJSON)
	}))
	defer server.Close()
	base := server.URL + "/"
	b.SetBytes(int64(len(formulaJSON) + len(caskJSON)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		counts, err := readInstallCounts(context.Background(), base)
		if err != nil || len(counts) != 4500 {
			b.Fatalf("counts=%d err=%v", len(counts), err)
		}
	}
}

func BenchmarkInstalledSizesAndTimes(b *testing.B) {
	root := b.TempDir()
	cellar, caskroom := filepath.Join(root, "Cellar"), filepath.Join(root, "Caskroom")
	for i := range 60 {
		dir := filepath.Join(cellar, fmt.Sprintf("pkg-%03d", i), "1.0.0")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "INSTALL_RECEIPT.json"), []byte(`{"time":1700000000}`), 0o600); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bin"), make([]byte, 8*1024), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	for i := range 20 {
		meta := filepath.Join(caskroom, fmt.Sprintf("app-%03d", i), ".metadata")
		if err := os.MkdirAll(meta, 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(meta, "INSTALL_RECEIPT.json"), []byte(`{"time":1700000000}`), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	brew := fakeBrewB(b, fmt.Sprintf(`case "$1" in --cellar) echo '%s';; --caskroom) echo '%s';; *) exit 2;; esac`, cellar, caskroom))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		times, err := InstalledTimes(context.Background(), brew)
		if err != nil || len(times) != 80 {
			b.Fatalf("times=%d err=%v", len(times), err)
		}
		sizes, err := InstalledSizes(context.Background(), brew)
		if err != nil || len(sizes) != 80 {
			b.Fatalf("sizes=%d err=%v", len(sizes), err)
		}
	}
}

func BenchmarkInstalledSizesAndTimesSharedRoots(b *testing.B) {
	root := b.TempDir()
	cellar, caskroom := filepath.Join(root, "Cellar"), filepath.Join(root, "Caskroom")
	for i := range 60 {
		dir := filepath.Join(cellar, fmt.Sprintf("pkg-%03d", i), "1.0.0")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "INSTALL_RECEIPT.json"), []byte(`{"time":1700000000}`), 0o600); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bin"), make([]byte, 8*1024), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	for i := range 20 {
		meta := filepath.Join(caskroom, fmt.Sprintf("app-%03d", i), ".metadata")
		if err := os.MkdirAll(meta, 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(meta, "INSTALL_RECEIPT.json"), []byte(`{"time":1700000000}`), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	brew := fakeBrewB(b, fmt.Sprintf(`case "$1" in --cellar) echo '%s';; --caskroom) echo '%s';; *) exit 2;; esac`, cellar, caskroom))
	roots, err := ReadBrewRoots(context.Background(), brew)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		times, err := InstalledTimesAt(roots)
		if err != nil || len(times) != 80 {
			b.Fatalf("times=%d err=%v", len(times), err)
		}
		sizes, err := InstalledSizesAt(context.Background(), roots)
		if err != nil || len(sizes) != 80 {
			b.Fatalf("sizes=%d err=%v", len(sizes), err)
		}
	}
}

func BenchmarkReadInstallCountsCached(b *testing.B) {
	counts := make(InstallCounts, 4500)
	for i := range 3000 {
		counts[fmt.Sprintf("Formula/pkg-%04d", i)] = uint64(3000 - i)
	}
	for i := range 1500 {
		counts[fmt.Sprintf("Cask/app-%04d", i)] = uint64(1500 - i)
	}
	cachePath := filepath.Join(b.TempDir(), "analytics.json")
	saveAnalyticsCache(cachePath, counts)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		got, err := readInstallCountsCached(context.Background(), "http://unused/", cachePath, time.Hour, false)
		if err != nil || len(got) != 4500 {
			b.Fatalf("counts=%d err=%v", len(got), err)
		}
	}
}
