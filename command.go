package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/creack/pty"
)

type commandSession struct {
	terminal *os.File
	events   chan tea.Msg
}

type commandStarted struct{ session *commandSession }
type commandOutput string

func startCommand(brew string, args []string, width, height int) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command(brew, args...)
		cmd.Env = append(cmd.Environ(), "TERM=dumb", "HOMEBREW_NO_COLOR=1")
		terminal, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(max(1, width)), Rows: uint16(max(1, height))})
		if err != nil {
			return commandFinished{args: args, err: err}
		}
		session := &commandSession{terminal: terminal, events: make(chan tea.Msg)}
		go func() {
			defer close(session.events)
			defer terminal.Close()
			buf := make([]byte, 4096)
			var readErr error
			for {
				n, err := terminal.Read(buf)
				if n > 0 {
					session.events <- commandOutput(string(buf[:n]))
				}
				if err != nil {
					if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.EIO) {
						readErr = err
					}
					break
				}
			}
			session.events <- commandFinished{args: args, err: errors.Join(cmd.Wait(), readErr)}
		}()
		return commandStarted{session}
	}
}

func (s *commandSession) read() tea.Cmd {
	return func() tea.Msg { return <-s.events }
}

func (s *commandSession) resize(width, height int) error {
	return pty.Setsize(s.terminal, &pty.Winsize{Cols: uint16(max(1, width)), Rows: uint16(max(1, height))})
}

func commandInput(msg tea.KeyPressMsg) string {
	if msg.Mod&tea.ModCtrl != 0 && msg.Code >= 'a' && msg.Code <= 'z' {
		return string(rune(msg.Code - 'a' + 1))
	}
	switch msg.Code {
	case tea.KeyEnter:
		return "\r"
	case tea.KeyBackspace:
		return "\x7f"
	case tea.KeyTab:
		return "\t"
	case tea.KeyEscape:
		return "\x1b"
	case tea.KeyUp:
		return "\x1b[A"
	case tea.KeyDown:
		return "\x1b[B"
	case tea.KeyRight:
		return "\x1b[C"
	case tea.KeyLeft:
		return "\x1b[D"
	case tea.KeyDelete:
		return "\x1b[3~"
	}
	if msg.Mod&tea.ModAlt != 0 {
		return "\x1b" + msg.Text
	}
	return msg.Text
}
