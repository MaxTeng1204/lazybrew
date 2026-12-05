package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

const (
	formula = "Formula"
	cask    = "Cask"
)

type entry struct {
	name, kind, version, latest, status, description string
	inventoryName                                    string
	installed, pinned                                bool
	details                                          *packageDetails
}

type packageDetails struct {
	Desc, Homepage, License, Tap, Caveats string
	Dependencies                          []string
	BuildDependencies                     []string                         `json:"build_dependencies"`
	DependsOn                             struct{ Formula, Cask []string } `json:"depends_on"`
	unavailable                           bool
}

type brewInventory struct {
	Formulae []struct {
		packageDetails
		Name      string
		FullName  string `json:"full_name"`
		Revision  int
		Pinned    bool
		Versions  struct{ Stable string }
		Installed []struct{ Version string }
	}
	Casks []struct {
		packageDetails
		Token     string
		FullToken string `json:"full_token"`
		Version   string
		Installed string
		Pinned    bool
	}
}

var (
	identifierPart = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+@-]*$`)
	commandWord    = regexp.MustCompile(`^[a-zA-Z0-9._+@/=-]+$`)
)

func validIdentifier(name string, partCounts ...int) bool {
	parts := strings.Split(name, "/")
	return slices.Contains(partCounts, len(parts)) && !slices.ContainsFunc(parts, func(part string) bool {
		return !identifierPart.MatchString(part)
	})
}

func plainOutput(s string) string {
	s = ansi.Strip(strings.ReplaceAll(s, "\r\n", "\n"))
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == '\n':
			return r
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, s)
}

func showCommand(args []string) string {
	words := []string{"brew"}
	for _, arg := range args {
		if !commandWord.MatchString(arg) {
			arg = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		}
		words = append(words, arg)
	}
	return strings.Join(words, " ")
}

func readBrew(path string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(cmd.Environ(), "HOMEBREW_NO_COLOR=1", "HOMEBREW_NO_AUTO_UPDATE=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	output, warnings := strings.TrimSpace(plainOutput(string(stdout))), strings.TrimSpace(plainOutput(stderr.String()))
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return output, warnings, fmt.Errorf("%s: %w", showCommand(args), err)
	}
	return output, warnings, nil
}

func readJSON[T any](path string, result *T, args ...string) error {
	output, stderr, err := readBrew(path, args...)
	if err != nil {
		return errors.Join(err, stderrError(stderr))
	}
	if err := json.Unmarshal([]byte(output), result); err != nil {
		return fmt.Errorf("%s returned invalid JSON: %w", showCommand(args), err)
	}
	return nil
}

func stderrError(stderr string) error {
	if stderr == "" {
		return nil
	}
	return errors.New(stderr)
}

func installedEntries(path string) ([]entry, error) {
	var inventory brewInventory
	err := readJSON(path, &inventory, "info", "--json=v2", "--installed")
	var rows []entry
	for _, f := range inventory.Formulae {
		name := f.FullName
		if name == "" {
			name = f.Name
		}
		if !validIdentifier(name, 1, 3) || len(f.Installed) == 0 {
			continue
		}
		var versions []string
		for _, installed := range f.Installed {
			versions = append(versions, installed.Version)
		}
		rows = append(rows, entry{name: name, kind: formula, version: strings.Join(versions, ", "),
			latest: formulaVersion(f.Versions.Stable, f.Revision), description: f.Desc, installed: true, pinned: f.Pinned, details: &f.packageDetails})
	}
	for _, c := range inventory.Casks {
		name := c.FullToken
		if name == "" {
			name = c.Token
		}
		if !validIdentifier(name, 1, 3) || c.Installed == "" {
			continue
		}
		rows = append(rows, entry{name: name, kind: cask, version: c.Installed, latest: c.Version,
			description: c.Desc, installed: true, pinned: c.Pinned, details: &c.packageDetails})
	}
	return rows, err
}

func formulaVersion(stable string, revision int) string {
	if stable != "" && revision > 0 {
		return stable + "_" + strconv.Itoa(revision)
	}
	return stable
}

func readPackageDetails(path string, row entry) (*packageDetails, string) {
	if !validIdentifier(row.name, 1, 3) || (row.kind != formula && row.kind != cask) {
		return &packageDetails{unavailable: true}, ""
	}
	var inventory brewInventory
	if err := readJSON(path, &inventory, "info", "--json=v2", "--"+strings.ToLower(row.kind), "--", row.name); err == nil {
		if row.kind == formula && len(inventory.Formulae) == 1 {
			f := inventory.Formulae[0]
			return &f.packageDetails, formulaVersion(f.Versions.Stable, f.Revision)
		}
		if row.kind == cask && len(inventory.Casks) == 1 {
			c := inventory.Casks[0]
			return &c.packageDetails, c.Version
		}
	}
	return &packageDetails{unavailable: true}, ""
}
func outdatedEntries(path string) ([]entry, error) {
	type outdated struct {
		Name      string
		Installed []string `json:"installed_versions"`
		Current   string   `json:"current_version"`
		Pinned    bool
	}
	var inventory struct{ Formulae, Casks []outdated }
	err := readJSON(path, &inventory, "outdated", "--json=v2")
	var rows []entry
	for kind, packages := range map[string][]outdated{formula: inventory.Formulae, cask: inventory.Casks} {
		for _, p := range packages {
			if validIdentifier(p.Name, 1, 3) {
				rows = append(rows, entry{name: p.Name, kind: kind, version: strings.Join(p.Installed, ", "),
					latest: p.Current, installed: true, pinned: p.Pinned})
			}
		}
	}
	return rows, err
}

func serviceEntries(path string) ([]entry, error) {
	var services []struct {
		Name, Status, User, File string
		ExitCode                 *int `json:"exit_code"`
	}
	err := readJSON(path, &services, "services", "list", "--json")
	var rows []entry
	for _, s := range services {
		if !validIdentifier(s.Name, 1, 3) {
			continue
		}
		var details []string
		if s.User != "" {
			details = append(details, "User  "+s.User)
		}
		if s.File != "" {
			details = append(details, "File  "+s.File)
		}
		if s.ExitCode != nil && *s.ExitCode != 0 {
			details = append(details, fmt.Sprintf("Last exit code  %d", *s.ExitCode))
		}
		rows = append(rows, entry{name: s.Name, kind: "Service", status: s.Status, description: strings.Join(details, "\n")})
	}
	return rows, err
}

func tapEntries(path string) ([]entry, error) {
	output, stderr, err := readBrew(path, "tap")
	var rows []entry
	for name := range strings.Lines(output) {
		name = strings.TrimSpace(name)
		if validIdentifier(name, 2) {
			rows = append(rows, entry{name: name, kind: "Tap"})
		}
	}
	if err != nil {
		return rows, errors.Join(err, stderrError(stderr))
	}
	return rows, nil
}

func searchEntries(path, query string) ([]entry, error) {
	qualified := validIdentifier(query, 3)
	repository := ""
	if qualified {
		parts := strings.Split(query, "/")
		if strings.EqualFold(parts[0], "homebrew") {
			repository = strings.TrimPrefix(parts[1], "homebrew-")
		}
	}
	var rows [2][]entry
	var errs [2]error
	var group sync.WaitGroup
	for i, kind := range []string{formula, cask} {
		group.Go(func() {
			output, stderr, err := readBrew(path, "search", "--"+strings.ToLower(kind), "--", query)
			if err != nil {
				if !strings.Contains("\n"+stderr, "\nError: No formulae or casks found for ") {
					errs[i] = errors.Join(err, stderrError(stderr))
				}
				return
			}
			for line := range strings.Lines(output) {
				parts := strings.Fields(line)
				if len(parts) == 0 || !validIdentifier(parts[0], 1, 3) {
					continue
				}
				row := entry{name: parts[0], kind: kind}
				if qualified {
					// Keep the tap in commands even when Homebrew returns a short name.
					row.name = query
					if (kind == formula && repository == "core") || (kind == cask && repository == "cask") {
						row.inventoryName = parts[0]
					}
				}
				rows[i] = append(rows[i], row)
			}
		})
	}
	group.Wait()
	return append(rows[0], rows[1]...), errors.Join(errs[:]...)
}
