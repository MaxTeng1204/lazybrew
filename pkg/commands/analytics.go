package commands

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type InstallCounts map[string]uint64

const analyticsBase = "https://formulae.brew.sh/api/analytics/"

// ReadInstallCounts returns every count it could read, plus an error for each source that failed.
func ReadInstallCounts(ctx context.Context) (InstallCounts, error) {
	return readInstallCounts(ctx, analyticsBase)
}

func readInstallCounts(ctx context.Context, base string) (InstallCounts, error) {
	client := &http.Client{Timeout: 12 * time.Second}
	var counts [2]InstallCounts
	var errs [2]error
	var group sync.WaitGroup
	for i, item := range []struct{ kind, category string }{{Formula, "install"}, {Cask, "cask-install"}} {
		group.Go(func() {
			counts[i], errs[i] = fetchInstallCounts(ctx, client, base+item.category+"/30d.json", item.kind)
		})
	}
	group.Wait()
	result := make(InstallCounts)
	for _, c := range counts {
		maps.Copy(result, c)
	}
	return result, errors.Join(errs[:]...)
}

func fetchInstallCounts(ctx context.Context, client *http.Client, url, kind string) (InstallCounts, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	var data struct {
		Items []struct {
			Formula string
			Cask    string
			Count   string
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	counts := make(InstallCounts)
	for _, row := range data.Items {
		name := row.Formula
		if kind == Cask {
			name = row.Cask
		}
		if !ValidIdentifier(name, 1) {
			continue
		}
		if count, err := strconv.ParseUint(strings.ReplaceAll(row.Count, ",", ""), 10, 64); err == nil {
			counts[kind+"/"+name] = count
		}
	}
	return counts, nil
}

// FormatInstallCount abbreviates a 30-day install count for a narrow column.
func FormatInstallCount(count uint64) string {
	switch {
	case count >= 999_950:
		return fmt.Sprintf("%.1fM", float64(count)/1e6)
	case count >= 1000:
		return fmt.Sprintf("%.1fk", float64(count)/1e3)
	default:
		return strconv.FormatUint(count, 10)
	}
}

// PopularEntries lists the perKind most installed formulae and casks, ordered by name like any catalog result.
func PopularEntries(counts InstallCounts, perKind int) []Entry {
	var rows []Entry
	for _, kind := range []string{Formula, Cask} {
		var group []Entry
		for key := range counts {
			if name, found := strings.CutPrefix(key, kind+"/"); found {
				group = append(group, Entry{Name: name, Kind: kind})
			}
		}
		slices.SortFunc(group, func(a, b Entry) int {
			if order := cmp.Compare(counts[kind+"/"+b.Name], counts[kind+"/"+a.Name]); order != 0 {
				return order
			}
			return strings.Compare(a.Name, b.Name)
		})
		rows = append(rows, group[:min(perKind, len(group))]...)
	}
	slices.SortFunc(rows, func(a, b Entry) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Kind, b.Kind))
	})
	return rows
}
