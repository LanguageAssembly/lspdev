//go:build unix

package process

import (
	"os"
	"syscall"
	"testing"
)

func TestSignalGroupRefusesInvalidPID(t *testing.T) {
	for _, pid := range []int{-1, 0, 1} {
		if err := signalGroup(&os.Process{Pid: pid}, syscall.SIGKILL); err == nil {
			t.Errorf("signalGroup pid %d: got nil error, want refusal", pid)
		}
	}
}
