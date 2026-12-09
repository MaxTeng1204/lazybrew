package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebURLOnlyAllowsPlainWebLinks(t *testing.T) {
	for _, ok := range []string{"https://git-scm.com", "http://example.org/a?b=c#d", "https://github.com/BurntSushi/ripgrep"} {
		if _, got := WebURL(ok); !got {
			t.Errorf("%q should be allowed", ok)
		}
	}
	for _, bad := range []string{
		"", "git-scm.com", "file:///etc/passwd", "javascript:alert(1)", "ftp://example.org", "-a Calculator",
		"https://user:pass@example.org", "https://", "https://exa mple.org", "https://example.org/\nfoo", "https://example.org/\x1b[31m",
	} {
		if _, got := WebURL(bad); got {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestFormulaPageURL(t *testing.T) {
	for _, test := range []struct {
		row  Entry
		want string
	}{
		{Entry{Name: "git", Kind: Formula}, "https://formulae.brew.sh/formula/git"},
		{Entry{Name: "openssl@3", Kind: Formula}, "https://formulae.brew.sh/formula/openssl@3"},
		{Entry{Name: "rectangle", Kind: Cask}, "https://formulae.brew.sh/cask/rectangle"},
		{Entry{Name: "homebrew/core/git", Kind: Formula}, "https://formulae.brew.sh/formula/git"},
		{Entry{Name: "homebrew/cask/rectangle", Kind: Cask}, "https://formulae.brew.sh/cask/rectangle"},
		{Entry{Name: "Homebrew/homebrew-cask/bruno", Kind: Cask}, "https://formulae.brew.sh/cask/bruno"},
		{Entry{Name: "acme/tools/editor", Kind: Cask}, "https://github.com/acme/homebrew-tools"},
		{Entry{Name: "acme/homebrew-tools/editor", Kind: Cask}, "https://github.com/acme/homebrew-tools"},
		{Entry{Name: "homebrew/core/git", Kind: Cask}, "https://github.com/homebrew/homebrew-core"},
		{Entry{Name: "a/b", Kind: Formula}, ""},
		{Entry{Name: "git", Kind: "Service"}, ""},
		{Entry{Name: "../x", Kind: Formula}, ""},
	} {
		got, ok := FormulaPageURL(test.row)
		if got != test.want || ok != (test.want != "") {
			t.Errorf("FormulaPageURL(%+v) = %q, %v; want %q", test.row, got, ok, test.want)
		}
	}
}

func TestOpenURLPassesTheLinkAfterDoubleDash(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args")
	opener := fakeBrew(t, fmt.Sprintf(`printf '%%s\n' "$@" > '%s'`, log))
	if err := OpenURL(context.Background(), opener, "https://git-scm.com"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(log); string(got) != "--\nhttps://git-scm.com\n" {
		t.Fatalf("opener arguments = %q", got)
	}
}

func TestOpenURLRefusesUnsafeLinksAndReportsFailures(t *testing.T) {
	log := filepath.Join(t.TempDir(), "ran")
	opener := fakeBrew(t, fmt.Sprintf("touch '%s'", log))
	if err := OpenURL(context.Background(), opener, "file:///etc/passwd"); err == nil {
		t.Fatal("a file link must be refused")
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("the opener must not run for a refused link")
	}
	failing := fakeBrew(t, "echo 'no browser' >&2; exit 1")
	if err := OpenURL(context.Background(), failing, "https://example.org"); err == nil || !strings.Contains(err.Error(), "no browser") {
		t.Fatalf("a failing opener should report its output, got %v", err)
	}
}
