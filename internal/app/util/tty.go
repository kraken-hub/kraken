package util

import (
	"os"

	"github.com/moby/term"
)

// IsTerminal returns true when stdout is connected to a terminal.
func IsTerminal() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// IsStdinTerminal returns true when stdin is a terminal (not a pipe, a file
// or /dev/null).
func IsStdinTerminal() bool {
	return term.IsTerminal(os.Stdin.Fd())
}

// StdinMode decides how a `run` container or an `exec` session gets its input. A TTY needs a
// terminal on both ends (piped input through a TTY gets echoed and mangled).
// Stdin that isn't a terminal (a pipe, a file, /dev/null) is forwarded without
// a TTY, so the command reads it and sees EOF at its end; not when detached or
// non-interactive (no TTY and no input).
func StdinMode(stdinTerminal, stdoutTerminal, nonInteractive, detach bool) (tty, pipeStdin bool) {
	tty = !nonInteractive && stdinTerminal && stdoutTerminal
	pipeStdin = !detach && !nonInteractive && !stdinTerminal
	return tty, pipeStdin
}
