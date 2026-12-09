package gui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/commands"
)

func benchInstalledModel(tb testing.TB, count int) model {
	tb.Helper()
	m := newTestModel("/unused/brew")
	m.fact = factBiggest
	m = updateModel(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	rows := make([]commands.Entry, count)
	counts := make(commands.InstallCounts, count)
	sizes := make(map[string]uint64, count)
	times := make(map[string]int64, count)
	for i := range count {
		kind := commands.Formula
		reason := "Installed by request"
		if i%3 == 0 {
			reason = "Installed as a dependency"
		}
		if i%4 == 0 {
			kind = commands.Cask
			reason = ""
		}
		name := fmt.Sprintf("pkg-%04d", i)
		rows[i] = commands.Entry{
			Name:        name,
			Kind:        kind,
			Version:     fmt.Sprintf("1.%d.0", i%20),
			Latest:      fmt.Sprintf("1.%d.1", i%20),
			Installed:   true,
			Pinned:      i%15 == 0,
			Description: "A realistic Homebrew package description for terminal benchmarking and layout measurement",
			Details: &commands.PackageDetails{
				Desc:              "A realistic Homebrew package description for terminal benchmarking and layout measurement",
				License:           "MIT",
				Homepage:          "https://example.com/" + name,
				Tap:               "homebrew/core",
				Dependencies:      []string{"openssl@3", "ca-certificates", "readline", "sqlite"},
				BuildDependencies: []string{"pkgconf", "cmake"},
				Caveats:           "Add this tool to your PATH to enable shell completions and helper scripts.",
				InstallReason:     reason,
			},
		}
		key := kind + "/" + name
		counts[key] = uint64((count - i) * 1000)
		sizes[key] = uint64((i%500 + 1) * 1024)
		times[key] = 1_700_000_000 + int64(i*3600)
	}
	m = updateModel(m, pageLoaded{page: installedPage, rows: rows})
	m = updateModel(m, installCountsLoaded{counts: counts})
	m = updateModel(m, installedTimesLoaded{request: m.sizesRequest, times: times})
	m = updateModel(m, installedSizesLoaded{request: m.sizesRequest, sizes: sizes})
	return m
}

func BenchmarkRenderInstalled(b *testing.B) {
	m := benchInstalledModel(b, 300)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = m.render()
	}
}

func BenchmarkRenderWithCommandLog(b *testing.B) {
	m := benchInstalledModel(b, 300)
	m.logTitle = "Upgrade package"
	m.logView.SetContent("brew upgrade --formula pkg-0001\n\nAlready up-to-date.")
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = m.render()
	}
}

func BenchmarkUpdateNavigate(b *testing.B) {
	m := benchInstalledModel(b, 300)
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		msg := down
		if i%2 == 1 {
			msg = up
		}
		updated, _ := m.Update(msg)
		m = updated.(model)
	}
}

func BenchmarkUpdateAndRenderScroll(b *testing.B) {
	m := benchInstalledModel(b, 300)
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		msg := down
		if i%2 == 1 {
			msg = up
		}
		updated, _ := m.Update(msg)
		m = updated.(model)
		_ = m.render()
	}
}

func BenchmarkSyncTableFilter(b *testing.B) {
	m := benchInstalledModel(b, 300)
	m.page = discoverPage
	catalog := make([]commands.Entry, 2000)
	for i := range catalog {
		kind := commands.Formula
		if i%4 == 0 {
			kind = commands.Cask
		}
		catalog[i] = commands.Entry{
			Name:        fmt.Sprintf("pkg-%04d", i),
			Kind:        kind,
			Description: "Utility for managing packages and local development workflows",
		}
	}
	m.pages[discoverPage] = pageState{rows: catalog, filter: "015", loaded: true}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		m.syncTable(true)
	}
}

func BenchmarkMetadataArrival(b *testing.B) {
	base := benchInstalledModel(b, 300)
	sizesMsg := installedSizesLoaded{request: base.sizesRequest, sizes: base.sizes}
	timesMsg := installedTimesLoaded{request: base.sizesRequest, times: base.updated}
	countsMsg := installCountsLoaded{counts: base.installCounts}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		m := base
		updated, _ := m.Update(timesMsg)
		updated, _ = updated.(model).Update(sizesMsg)
		_, _ = updated.(model).Update(countsMsg)
	}
}

func BenchmarkCommandOutputStreaming(b *testing.B) {
	chunk := commandOutput(strings.Repeat("==> Pouring package--1.0.0.arm64_sequoia.bottle.tar.gz\n", 75)) // ~4 KiB
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		m := newTestModel("/unused/brew")
		m.resize(120, 30)
		m.runCommand(inspect("", "", "Upgrade package", "upgrade", "--formula", "git"))
		m.command = &commandSession{events: make(chan tea.Msg, 1)}
		for range 64 {
			updated, _ := m.Update(chunk)
			m = updated.(model)
		}
		updated, _ := m.Update(commandLogDue{})
		_ = updated.(model)
	}
}
