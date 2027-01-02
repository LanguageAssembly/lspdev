//go:build windows

package buildrun

import (
	"fmt"
	"os/exec"
)

// group leaves the build as it is: exec.CommandContext kills the build
// process when the context ends.
func group(*exec.Cmd) {}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if cmd.Process.Pid <= 1 {
		return fmt.Errorf("buildrun: refusing to kill process with pid %d", cmd.Process.Pid)
	}
	_ = cmd.Process.Kill()
	return nil
}
