package commands

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// InstalledTimes reads when each installed formula and cask was last installed or upgraded, as Unix seconds,
// from the receipt Homebrew writes with every install. Keys match InstalledSizes. It returns what it could read.
func InstalledTimes(ctx context.Context, brew string) (map[string]int64, error) {
	times := make(map[string]int64)
	var errs []error
	for _, root := range []struct{ kind, flag string }{{Formula, "--cellar"}, {Cask, "--caskroom"}} {
		dir, _, err := readBrew(ctx, brew, root.flag)
		if err == nil {
			err = readReceiptTimes(times, root.kind, dir)
		}
		errs = append(errs, err)
	}
	return times, errors.Join(errs...)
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
