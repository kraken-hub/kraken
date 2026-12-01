package util

import "testing"

func TestStdinMode(t *testing.T) {
	tests := []struct {
		name                                          string
		stdinTerminal, stdoutTerminal, nonInt, detach bool
		wantTTY, wantPipe                             bool
	}{
		{name: "interactive terminal", stdinTerminal: true, stdoutTerminal: true, wantTTY: true},
		{name: "non-interactive terminal", stdinTerminal: true, stdoutTerminal: true, nonInt: true},
		{name: "terminal stdin, piped stdout", stdinTerminal: true},
		{name: "piped stdin from a terminal", stdoutTerminal: true, wantPipe: true},
		{name: "piped stdin and stdout", wantPipe: true},
		{name: "piped stdin, non-interactive", nonInt: true},
		{name: "piped stdin, detached", detach: true},
		{name: "detached terminal", stdinTerminal: true, stdoutTerminal: true, detach: true, wantTTY: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tty, pipe := StdinMode(tc.stdinTerminal, tc.stdoutTerminal, tc.nonInt, tc.detach)
			if tty != tc.wantTTY || pipe != tc.wantPipe {
				t.Errorf("StdinMode = (tty %v, pipe %v), want (tty %v, pipe %v)", tty, pipe, tc.wantTTY, tc.wantPipe)
			}
		})
	}
}
