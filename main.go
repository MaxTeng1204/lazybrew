package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"
	"github.com/MaxTeng1204/lazybrew/pkg/gui"
)

func main() {
	if len(os.Args) > 1 {
		fmt.Fprintln(os.Stderr, "Usage: lazybrew")
		if len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
			return
		}
		os.Exit(2)
	}
	if runtime.GOOS != "darwin" {
		fmt.Fprintln(os.Stderr, "Lazybrew requires macOS.")
		os.Exit(1)
	}
	brew, err := exec.LookPath("brew")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Lazybrew could not find brew on PATH. Load your Homebrew shellenv and try again.")
		os.Exit(1)
	}
	if _, err := tea.NewProgram(gui.NewModel(brew)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "lazybrew:", err)
		os.Exit(1)
	}
}
