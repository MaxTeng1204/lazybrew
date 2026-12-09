package gui

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

type commandSession struct {
	terminal    *os.File
	events      chan tea.Msg
	inputErrors chan error
	// Only the single outstanding read command accesses pending.
	pending tea.Msg
}

type commandStarted struct{ session *commandSession }
type commandOutput string

const commandLogLimit = 256 * 1024

// forceStopDelay is how long a cancelled command may ignore SIGINT before it is killed.
var forceStopDelay = 3 * time.Second

type commandInputError struct{ err error }

func startCommand(ctx context.Context, input <-chan string, brew string, args []string, width, height int) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.CommandContext(ctx, brew, args...)
		var session *commandSession
		ready := make(chan struct{})
		cmd.Cancel = func() error {
			<-ready
			return session.interrupt()
		}
		cmd.WaitDelay = forceStopDelay
		cmd.Env = append(cmd.Environ(), "TERM=dumb", "HOMEBREW_NO_COLOR=1")
		terminal, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(max(1, width)), Rows: uint16(max(1, height))})
		if err != nil {
			return commandFinished{args: args, err: err}
		}
		session = &commandSession{terminal: terminal, events: make(chan tea.Msg, 16), inputErrors: make(chan error, 1)}
		close(ready)
		done := make(chan struct{})
		go func() {
			for {
				select {
				case <-done:
					return
				case text := <-input:
					if _, err := io.WriteString(terminal, text); err != nil {
						select {
						case session.inputErrors <- err:
						case <-done:
							return
						}
					}
				}
			}
		}()
		go func() {
			defer close(done)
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
	return func() tea.Msg {
		if s.pending != nil {
			msg := s.pending
			s.pending = nil
			return msg
		}
		var first tea.Msg
		select {
		case err := <-s.inputErrors:
			return commandInputError{err}
		case first = <-s.events:
		}
		output, ok := first.(commandOutput)
		if !ok {
			return first
		}
		// Coalesce reads for one display frame, including a prompt without a newline.
		timer := time.NewTimer(time.Second / 60)
		defer timer.Stop()
		var batch strings.Builder
		batch.WriteString(string(output))
		for batch.Len() < commandLogLimit {
			select {
			case msg := <-s.events:
				if chunk, ok := msg.(commandOutput); ok {
					batch.WriteString(string(chunk))
				} else {
					s.pending = msg
					return commandOutput(batch.String())
				}
			case <-timer.C:
				return commandOutput(batch.String())
			}
		}
		return commandOutput(batch.String())
	}
}

func (s *commandSession) control(f func(int) error) error {
	conn, err := s.terminal.SyscallConn()
	if err != nil {
		return err
	}
	var ioctlErr error
	if err := conn.Control(func(fd uintptr) { ioctlErr = f(int(fd)) }); err != nil {
		return err
	}
	return ioctlErr
}

func (s *commandSession) interrupt() error {
	// Signal the terminal's foreground job even when a paste is blocking its input.
	return s.control(func(fd int) error { return unix.IoctlSetInt(fd, unix.TIOCSIG, int(unix.SIGINT)) })
}

func (s *commandSession) resize(width, height int) error {
	return s.control(func(fd int) error {
		return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Col: uint16(max(1, width)), Row: uint16(max(1, height))})
	})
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
		text := msg.Text
		if text == "" {
			key := msg.Code
			if msg.ShiftedCode != 0 {
				key = msg.ShiftedCode
			}
			if !unicode.IsPrint(key) {
				return ""
			}
			text = string(key)
		}
		return "\x1b" + text
	}
	return msg.Text
}

// The parser keeps escape and UTF-8 state between output batches.
type commandLogCleaner struct {
	parser *ansi.Parser
	skipLF bool
}

func (c *commandLogCleaner) clean(input string) string {
	return string(c.appendClean(make([]byte, 0, len(input)), input))
}

func (c *commandLogCleaner) appendClean(dst []byte, input string) []byte {
	if c.parser == nil {
		c.parser = ansi.NewParser()
		// Escape payloads are discarded, so keep only the parser's state.
		c.parser.SetDataSize(1)
	}
	c.parser.SetHandler(ansi.Handler{
		Print: func(r rune) {
			c.skipLF = false
			if !unicode.IsControl(r) {
				dst = utf8.AppendRune(dst, r)
			}
		},
		Execute: func(b byte) {
			switch {
			case b == '\n' && c.skipLF:
			case b == '\r' || b == '\n':
				dst = append(dst, '\n')
			case b == '\t':
				dst = append(dst, ' ')
			}
			c.skipLF = b == '\r'
		},
	})
	for i := range len(input) {
		c.parser.Advance(input[i])
	}
	c.parser.SetHandler(ansi.Handler{})
	return dst
}
