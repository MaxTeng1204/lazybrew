package commands

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// WebURL accepts only plain http and https links. Package homepages come from tap metadata,
// so anything else (file:, javascript:, embedded credentials, control characters) is refused.
func WebURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	if PlainOutput(raw) != raw || strings.ContainsAny(raw, " \n") {
		return "", false
	}
	return raw, true
}

// FormulaPageURL is the package's page on formulae.brew.sh. Packages from other taps have no
// page there, so they link to the tap's repository instead.
func FormulaPageURL(row Entry) (string, bool) {
	page := map[string]string{Formula: "formula", Cask: "cask"}[row.Kind]
	if page == "" || !ValidIdentifier(row.Name, 1, 3) {
		return "", false
	}
	parts := strings.Split(row.Name, "/")
	if len(parts) == 3 {
		repository := strings.TrimPrefix(parts[1], "homebrew-")
		official := strings.EqualFold(parts[0], "homebrew") && (repository == "core" && row.Kind == Formula || repository == "cask" && row.Kind == Cask)
		if !official {
			return "https://github.com/" + url.PathEscape(parts[0]) + "/homebrew-" + url.PathEscape(repository), true
		}
	}
	return "https://formulae.brew.sh/" + page + "/" + url.PathEscape(parts[len(parts)-1]), true
}

// OpenURL hands a link to the system opener (macOS open) after checking it.
func OpenURL(ctx context.Context, opener, raw string) error {
	link, ok := WebURL(raw)
	if !ok {
		return fmt.Errorf("refusing to open %q", PlainOutput(raw))
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// -- keeps the link from ever being read as an option.
	if output, err := exec.CommandContext(ctx, opener, "--", link).CombinedOutput(); err != nil {
		return errors.Join(err, stderrError(strings.TrimSpace(PlainOutput(string(output)))))
	}
	return nil
}
