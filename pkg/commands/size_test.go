package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledFormulaSize(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package"), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	brew := fakeBrew(t, fmt.Sprintf("printf '%%s\\n' '%s'\n", dir))
	size, err := InstalledFormulaSize(brew, "example")
	if err != nil || size == "" {
		t.Fatalf("installed size = %q, error = %v", size, err)
	}
	if _, err := InstalledFormulaSize(brew, "../example"); err == nil {
		t.Fatal("invalid formula name was accepted")
	}
}
