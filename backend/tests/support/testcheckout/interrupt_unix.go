//go:build !windows

package testcheckout

import (
	"os"
	"os/exec"
)

// ConfigureInterrupt needs no separate console on Unix.
func ConfigureInterrupt(*exec.Cmd) {}

// Interrupt requests a normal application shutdown.
func Interrupt(cmd *exec.Cmd) error { return cmd.Process.Signal(os.Interrupt) }
