package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// duBatch keeps each du invocation well under the argument size limit.
const duBatch = 500

// InstalledSizes measures the disk usage, in KiB, of every installed formula and cask with a few du calls.
// Keys are "Formula/<name>" and "Cask/<token>" using the directory name, so tap packages match their short name.
// It returns whatever it could measure, plus an error for each root that failed.
func InstalledSizes(ctx context.Context, brew string) (map[string]uint64, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	sizes := make(map[string]uint64)
	var errs []error
	// Caskroom holds symlinks to the installed apps, so casks are measured through them.
	for _, root := range []struct{ kind, flag string }{{Formula, "--cellar"}, {Cask, "--caskroom"}} {
		dir, _, err := readBrew(ctx, brew, root.flag)
		if err == nil {
			err = measureDirectories(ctx, sizes, root.kind, dir)
		}
		errs = append(errs, err)
	}
	return sizes, errors.Join(errs...)
}

func measureDirectories(ctx context.Context, sizes map[string]uint64, kind, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() && ValidIdentifier(entry.Name(), 1) {
			paths = append(paths, filepath.Join(dir, entry.Name()))
		}
	}
	args := []string{"-sk"}
	if kind == Cask {
		args = []string{"-skL"}
	}
	var errs []error
	for start := 0; start < len(paths); start += duBatch {
		batch := paths[start:min(start+duBatch, len(paths))]
		// du exits non-zero for a dangling link or unreadable file but still reports the rest.
		output, err := exec.CommandContext(ctx, "du", append(args, append([]string{"--"}, batch...)...)...).Output()
		for line := range strings.Lines(string(output)) {
			kb, path, found := strings.Cut(strings.TrimSpace(line), "\t")
			if value, parseErr := strconv.ParseUint(kb, 10, 64); found && parseErr == nil {
				sizes[kind+"/"+filepath.Base(path)] = value
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && len(output) == 0 {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// FormatSize shows a size in KiB with the largest fitting binary unit.
func FormatSize(kb uint64) string {
	switch {
	case kb >= 1<<20:
		return fmt.Sprintf("%.1f GiB", float64(kb)/(1<<20))
	case kb >= 1<<10:
		return fmt.Sprintf("%.1f MiB", float64(kb)/(1<<10))
	default:
		return fmt.Sprintf("%d KiB", kb)
	}
}
