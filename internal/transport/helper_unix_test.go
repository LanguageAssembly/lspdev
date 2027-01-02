//go:build unix

package transport

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// lastFrames is how many frames the many-last-frames helper writes. They must
// fit in a pipe buffer, so that the helper exits before they are read.
const lastFrames = 200

const escapedPIDEnv = "LSPDEV_TRANSPORT_ESCAPED_PID"

// runPlatformHelper handles Unix-only helper behaviours.
func runPlatformHelper(mode string) (int, bool) {
	switch mode {
	case "last-frames-escaped-stdout":
		if err := spawnEscapedStdout(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		body := `{"jsonrpc":"2.0","method":"$/final","params":"` + strings.Repeat("z", 1<<20) + `"}`
		frameText := "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
		if _, err := io.WriteString(os.Stdout, frameText); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		return 0, true
	case "many-last-frames":
		const body = `{"jsonrpc":"2.0","method":"$/final"}`
		frameText := "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
		if _, err := io.WriteString(os.Stdout, strings.Repeat(frameText, lastFrames)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		return 0, true
	case "escaped-hold":
		signal.Ignore(os.Interrupt, syscall.SIGTERM)
		if path := os.Getenv(escapedPIDEnv); path != "" {
			_ = os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o600)
		}
		time.Sleep(time.Hour)
		return 0, true
	}
	return 0, false
}

func spawnEscapedStdout() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = devNull.Close() }()
	env := make([]string, 0, len(os.Environ())+1)
	for _, pair := range os.Environ() {
		if strings.HasPrefix(pair, helperEnv+"=") {
			continue
		}
		env = append(env, pair)
	}
	env = append(env, helperEnv+"=escaped-hold")
	attr := &os.ProcAttr{
		Env:   env,
		Files: []*os.File{devNull, os.Stdout, devNull},
		Sys:   &syscall.SysProcAttr{Setsid: true},
	}
	proc, err := os.StartProcess(exe, []string{exe}, attr)
	if err != nil {
		return err
	}
	_ = proc.Release()
	// Wait for the escaped process to record its pid before writing the
	// frame, so the test always knows what to clean up.
	path := os.Getenv(escapedPIDEnv)
	if path != "" {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if _, statErr := os.Stat(path); statErr == nil {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	return nil
}
