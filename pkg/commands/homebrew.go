package commands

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
	Formula = "Formula"
	Cask    = "Cask"
)

type Entry struct {
	Name, Kind, Version, Latest, Status, Description string
	InventoryName                                    string
	Installed, Pinned                                bool
	Details                                          *PackageDetails
}

type PackageDetails struct {
	Desc, Homepage, License, Tap, Caveats string
	Dependencies                          []string
	BuildDependencies                     []string                         `json:"build_dependencies"`
	DependsOn                             struct{ Formula, Cask []string } `json:"depends_on"`
	InstallReason                         string                           `json:"-"`
	Unavailable                           bool                             `json:"-"`
}

type installedFormulaVersion struct {
	Version      string
	OnRequest    *bool `json:"installed_on_request"`
	AsDependency *bool `json:"installed_as_dependency"`
}

func (v installedFormulaVersion) installReason() string {
	if v.OnRequest != nil {
		if v.AsDependency != nil && *v.OnRequest == *v.AsDependency {
			return ""
		}
		if *v.OnRequest {
			return "Installed by request"
		}
		// Current Homebrew reports only installed_on_request.
		return "Installed as a dependency"
	}
	if v.AsDependency != nil && *v.AsDependency {
		return "Installed as a dependency"
	}
	return ""
}

type brewInventory struct {
	Formulae []struct {
		PackageDetails
		Name         string
		FullName     string `json:"full_name"`
		Revision     int
		Pinned       bool
		Versions     struct{ Stable string }
		Installed    []installedFormulaVersion
		Requirements []struct{ Name string }
	}
	Casks []struct {
		PackageDetails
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

func ValidIdentifier(name string, partCounts ...int) bool {
	parts := strings.Split(name, "/")
	return slices.Contains(partCounts, len(parts)) && !slices.ContainsFunc(parts, func(part string) bool {
		return !identifierPart.MatchString(part)
	})
}

func PlainOutput(s string) string {
	s = ansi.Strip(strings.ReplaceAll(s, "\r\n", "\n"))
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == '\n' || r == '\r':
			return '\n'
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, s)
}

func ShowCommand(args []string) string {
	words := []string{"brew"}
	for _, arg := range args {
		if !commandWord.MatchString(arg) {
			arg = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		}
		words = append(words, arg)
	}
	return strings.Join(words, " ")
}

const stderrLimit = 1 << 20

// cappedBuffer keeps the first stderrLimit bytes and drops the rest without failing the writer.
// It must not embed bytes.Buffer: io.Copy would use the promoted ReadFrom and skip the cap.
type cappedBuffer struct{ buf bytes.Buffer }

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := stderrLimit - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func readBrewRaw(parent context.Context, path string, args ...string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(cmd.Environ(), "HOMEBREW_NO_COLOR=1", "HOMEBREW_NO_AUTO_UPDATE=1")
	var stderr cappedBuffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	warnings := strings.TrimSpace(PlainOutput(stderr.buf.String()))
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return stdout, warnings, fmt.Errorf("%s: %w", ShowCommand(args), err)
	}
	return stdout, warnings, nil
}

func readBrew(parent context.Context, path string, args ...string) (string, string, error) {
	stdout, warnings, err := readBrewRaw(parent, path, args...)
	return strings.TrimSpace(PlainOutput(string(stdout))), warnings, err
}

func readJSON[T any](ctx context.Context, path string, result *T, args ...string) error {
	stdout, stderr, err := readBrewRaw(ctx, path, args...)
	if err != nil {
		return errors.Join(err, stderrError(stderr))
	}
	if err := json.Unmarshal(stdout, result); err != nil {
		return fmt.Errorf("%s returned invalid JSON: %w", ShowCommand(args), err)
	}
	return nil
}

func stderrError(stderr string) error {
	if stderr == "" {
		return nil
	}
	return errors.New(stderr)
}

func InstalledEntries(path string) ([]Entry, error) {
	var inventory brewInventory
	err := readJSON(context.Background(), path, &inventory, "info", "--json=v2", "--installed")
	var rows []Entry
	for _, f := range inventory.Formulae {
		name := f.FullName
		if name == "" {
			name = f.Name
		}
		if !ValidIdentifier(name, 1, 3) || len(f.Installed) == 0 {
			continue
		}
		var versions []string
		reason := f.Installed[0].installReason()
		for _, installed := range f.Installed {
			versions = append(versions, installed.Version)
			if reason != "" && reason != installed.installReason() {
				reason = ""
			}
		}
		f.PackageDetails.InstallReason = reason
		rows = append(rows, Entry{Name: name, Kind: Formula, Version: strings.Join(versions, ", "),
			Latest: formulaVersion(f.Versions.Stable, f.Revision), Description: f.Desc, Installed: true, Pinned: f.Pinned, Details: &f.PackageDetails})
	}
	for _, c := range inventory.Casks {
		name := c.FullToken
		if name == "" {
			name = c.Token
		}
		if !ValidIdentifier(name, 1, 3) || c.Installed == "" {
			continue
		}
		rows = append(rows, Entry{Name: name, Kind: Cask, Version: c.Installed, Latest: c.Version,
			Description: c.Desc, Installed: true, Pinned: c.Pinned, Details: &c.PackageDetails})
	}
	return rows, err
}

func formulaVersion(stable string, revision int) string {
	if stable != "" && revision > 0 {
		return stable + "_" + strconv.Itoa(revision)
	}
	return stable
}

func ReadPackageDetailsContext(ctx context.Context, path string, row Entry) (*PackageDetails, string) {
	if !ValidIdentifier(row.Name, 1, 3) || (row.Kind != Formula && row.Kind != Cask) {
		return &PackageDetails{Unavailable: true}, ""
	}
	var inventory brewInventory
	if err := readJSON(ctx, path, &inventory, "info", "--json=v2", "--"+strings.ToLower(row.Kind), "--", row.Name); err == nil {
		if row.Kind == Formula && len(inventory.Formulae) == 1 {
			f := inventory.Formulae[0]
			return &f.PackageDetails, formulaVersion(f.Versions.Stable, f.Revision)
		}
		if row.Kind == Cask && len(inventory.Casks) == 1 {
			c := inventory.Casks[0]
			return &c.PackageDetails, c.Version
		}
	}
	return &PackageDetails{Unavailable: true}, ""
}

func OutdatedEntries(path string) ([]Entry, error) {
	type outdated struct {
		Name      string
		Installed []string `json:"installed_versions"`
		Current   string   `json:"current_version"`
		Pinned    bool
	}
	var inventory struct{ Formulae, Casks []outdated }
	err := readJSON(context.Background(), path, &inventory, "outdated", "--json=v2")
	var rows []Entry
	for _, group := range []struct {
		kind     string
		packages []outdated
	}{{Formula, inventory.Formulae}, {Cask, inventory.Casks}} {
		for _, p := range group.packages {
			if ValidIdentifier(p.Name, 1, 3) {
				rows = append(rows, Entry{Name: p.Name, Kind: group.kind, Version: strings.Join(p.Installed, ", "),
					Latest: p.Current, Installed: true, Pinned: p.Pinned})
			}
		}
	}
	return rows, err
}

func ServiceEntries(path string) ([]Entry, error) {
	var services []struct {
		Name, Status, User, File string
		ExitCode                 *int `json:"exit_code"`
	}
	err := readJSON(context.Background(), path, &services, "services", "list", "--json")
	var rows []Entry
	for _, s := range services {
		if !ValidIdentifier(s.Name, 1, 3) {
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
		rows = append(rows, Entry{Name: s.Name, Kind: "Service", Status: s.Status, Description: strings.Join(details, "\n")})
	}
	return rows, err
}

func TapEntries(path string) ([]Entry, error) {
	output, stderr, err := readBrew(context.Background(), path, "tap")
	var rows []Entry
	for name := range strings.Lines(output) {
		name = strings.TrimSpace(name)
		if ValidIdentifier(name, 2) {
			rows = append(rows, Entry{Name: name, Kind: "Tap"})
		}
	}
	if err != nil {
		return rows, errors.Join(err, stderrError(stderr))
	}
	return rows, nil
}

func SearchEntries(ctx context.Context, path, query string) ([]Entry, error) {
	if query == "" {
		query = "/.*/"
	}
	qualified := ValidIdentifier(query, 3)
	repository := ""
	if qualified {
		parts := strings.Split(query, "/")
		if strings.EqualFold(parts[0], "homebrew") {
			repository = strings.TrimPrefix(parts[1], "homebrew-")
		}
	}
	var rows [2][]Entry
	var errs [2]error
	var group sync.WaitGroup
	for i, kind := range []string{Formula, Cask} {
		group.Go(func() {
			output, stderr, err := readBrew(ctx, path, "search", "--"+strings.ToLower(kind), "--", query)
			if err != nil {
				if !strings.Contains("\n"+stderr, "\nError: No formulae or casks found for ") {
					errs[i] = errors.Join(err, stderrError(stderr))
				}
				return
			}
			for line := range strings.Lines(output) {
				parts := strings.Fields(line)
				if len(parts) == 0 || !ValidIdentifier(parts[0], 1, 3) {
					continue
				}
				row := Entry{Name: parts[0], Kind: kind}
				if qualified {
					// Keep the tap in commands even when Homebrew returns a short name.
					row.Name = query
					if (kind == Formula && repository == "core") || (kind == Cask && repository == "cask") {
						row.InventoryName = parts[0]
					}
				}
				rows[i] = append(rows[i], row)
			}
		})
	}
	group.Wait()
	return append(rows[0], rows[1]...), errors.Join(errs[:]...)
}

// EnrichEntries fills in descriptions and details for catalog rows with one brew call per kind.
// It drops formulae that only run on Linux, which the analytics behind the popular list include.
// If brew fails it returns the rows unchanged with the error, so the rows stay usable.
func EnrichEntries(ctx context.Context, path string, rows []Entry) ([]Entry, error) {
	var names [2][]string
	for _, row := range rows {
		if ValidIdentifier(row.Name, 1, 3) {
			kind := 0
			if row.Kind == Cask {
				kind = 1
			}
			names[kind] = append(names[kind], row.Name)
		}
	}
	var inventories [2]brewInventory
	var errs [2]error
	var group sync.WaitGroup
	for i, kind := range []string{Formula, Cask} {
		if len(names[i]) > 0 {
			group.Go(func() {
				args := append([]string{"info", "--json=v2", "--" + strings.ToLower(kind), "--"}, names[i]...)
				errs[i] = readJSON(ctx, path, &inventories[i], args...)
			})
		}
	}
	group.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		return rows, err
	}
	formulae := make(map[string]int)
	for i, f := range inventories[0].Formulae {
		formulae[f.Name] = i
	}
	casks := make(map[string]int)
	for i, c := range inventories[1].Casks {
		casks[c.Token] = i
	}
	enriched := make([]Entry, 0, len(rows))
	for _, row := range rows {
		if i, found := formulae[row.Name]; found && row.Kind == Formula {
			f := &inventories[0].Formulae[i]
			if slices.ContainsFunc(f.Requirements, func(r struct{ Name string }) bool { return r.Name == "linux" }) {
				continue
			}
			row.Details, row.Description, row.Latest = &f.PackageDetails, PlainOutput(f.Desc), PlainOutput(formulaVersion(f.Versions.Stable, f.Revision))
		} else if i, found := casks[row.Name]; found && row.Kind == Cask {
			c := &inventories[1].Casks[i]
			row.Details, row.Description, row.Latest = &c.PackageDetails, PlainOutput(c.Desc), PlainOutput(c.Version)
		}
		enriched = append(enriched, row)
	}
	return enriched, nil
}
