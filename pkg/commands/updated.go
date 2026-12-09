package commands

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync"
)

// InstalledTimes reads when each installed formula and cask was last installed or upgraded, as Unix seconds,
// from the receipt Homebrew writes with every install. Keys match InstalledSizes. It returns what it could read.
func InstalledTimes(ctx context.Context, brew string) (map[string]int64, error) {
	roots, rootErr := ReadBrewRoots(ctx, brew)
	times, err := InstalledTimesAt(roots)
	return times, errors.Join(rootErr, err)
}

// InstalledTimesAt reads install receipt timestamps concurrently under resolved Homebrew roots.
func InstalledTimesAt(roots BrewRoots) (map[string]int64, error) {
	dirs := [2]struct{ kind, dir string }{{Formula, roots.Cellar}, {Cask, roots.Caskroom}}
	var parts [2]map[string]int64
	var errs [2]error
	var group sync.WaitGroup
	for i, root := range dirs {
		if root.dir == "" {
			continue
		}
		group.Go(func() {
			parts[i] = make(map[string]int64)
			errs[i] = readReceiptTimes(parts[i], root.kind, root.dir)
		})
	}
	group.Wait()
	times := make(map[string]int64, len(parts[0])+len(parts[1]))
	for _, part := range parts {
		maps.Copy(times, part)
	}
	return times, errors.Join(errs[:]...)
}

func readReceiptTimes(times map[string]int64, kind, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !ValidIdentifier(entry.Name(), 1) {
			continue
		}
		// A formula keeps one receipt per installed version; a cask keeps one for the package.
		receipts, _ := filepath.Glob(filepath.Join(dir, entry.Name(), "*", "INSTALL_RECEIPT.json"))
		if kind == Cask {
			receipts = []string{filepath.Join(dir, entry.Name(), ".metadata", "INSTALL_RECEIPT.json")}
		}
		for _, receipt := range receipts {
			var data struct{ Time int64 }
			if raw, err := os.ReadFile(receipt); err == nil && json.Unmarshal(raw, &data) == nil && data.Time > 0 {
				key := kind + "/" + entry.Name()
				times[key] = max(times[key], data.Time)
			}
		}
	}
	return nil
}
