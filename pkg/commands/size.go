package commands

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// InstalledFormulaSize measures all installed kegs of a formula.
func InstalledFormulaSize(brew, name string) (string, error) {
	if !ValidIdentifier(name, 1, 3) {
		return "", fmt.Errorf("invalid formula name")
	}
	path, _, err := readBrew(context.Background(), brew, "--cellar", name)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "du", "-sk", "--", path).Output()
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(output))
	if len(fields) == 0 {
		return "", fmt.Errorf("missing disk usage")
	}
	kb, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%.1f MiB", float64(kb)/1024), nil
}
