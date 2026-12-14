package tui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/versatile-sh/vxc/audit/report"
)

const (
	defaultRows = 24
	defaultCols = 80
	readChunk   = 256
	sigintExit  = 130
	enterScreen = "\x1b[?1049h\x1b[?25l"
	leaveScreen = "\x1b[?25h\x1b[?1049l"
	clearScreen = "\x1b[H\x1b[2J"
)

// IsTerminal reports whether both in and out are character devices, the condition for the interactive browser.
func IsTerminal(in *os.File, out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && isChar(in) && isChar(f)
}

func isChar(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Run browses r on the terminal in, drawing to out, until the user quits; it restores the terminal on exit and on SIGINT or SIGTERM.
func Run(r *report.Report, in *os.File, out io.Writer) error {
	restore, err := rawMode(in, out)
	if err != nil {
		return err
	}
	defer restore()
	done := make(chan struct{})
	defer close(done)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		select {
		case <-sig:
			restore()
			os.Exit(sigintExit)
		case <-done:
		}
	}()
	return loop(NewState(r), in, out)
}

func loop(s State, in *os.File, out io.Writer) error {
	draw(s, in, out)
	buf := make([]byte, readChunk)
	var pending []byte
	for !s.Done {
		n, err := in.Read(buf)
		if n > 0 {
			keys, rest := Decode(append(pending, buf[:n]...))
			pending = rest
			s = applyKeys(s, keys, out)
			draw(s, in, out)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tui: read input: %w", err)
		}
	}
	return nil
}

func applyKeys(s State, keys []Key, out io.Writer) State {
	for _, k := range keys {
		var text string
		s, text = Update(s, k)
		if text != "" {
			_, _ = io.WriteString(out, OSC52(text))
		}
		if s.Done {
			break
		}
	}
	return s
}

func draw(s State, in *os.File, out io.Writer) {
	cols, rows := termSize(in)
	lines := Render(s, cols, rows)
	_, _ = io.WriteString(out, clearScreen+strings.Join(lines, "\r\n"))
}

func rawMode(in *os.File, out io.Writer) (func(), error) {
	saved, err := stty(in, "-g")
	if err != nil {
		return nil, fmt.Errorf("tui: save terminal mode: %w", err)
	}
	if _, err := stty(in, "-icanon", "-echo"); err != nil {
		return nil, fmt.Errorf("tui: raw mode: %w", err)
	}
	_, _ = io.WriteString(out, enterScreen)
	var once sync.Once
	restore := func() {
		once.Do(func() {
			_, _ = io.WriteString(out, leaveScreen)
			_, _ = stty(in, saved)
		})
	}
	return restore, nil
}

func termSize(in *os.File) (int, int) {
	out, err := stty(in, "size")
	if err != nil {
		return defaultCols, defaultRows
	}
	f := strings.Fields(out)
	if len(f) != 2 {
		return defaultCols, defaultRows
	}
	rows, errR := strconv.Atoi(f[0])
	cols, errC := strconv.Atoi(f[1])
	if errR != nil || errC != nil || rows < 1 || cols < 1 {
		return defaultCols, defaultRows
	}
	return cols, rows
}

func stty(in *os.File, args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = in
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("stty %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}
