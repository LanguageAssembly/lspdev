//go:build unix

package transport

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/LanguageAssembly/lspdev/internal/jsonrpc"
)

func TestStdioCloseDrainsLastFramesWithEscapedStdout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "escaped.pid")
	spec := helperSpec(t, "last-frames-escaped-stdout")
	spec.Env[escapedPIDEnv] = pidFile
	link, err := Stdio(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pid := readEscapedPID(pidFile)
		if pid > 1 {
			killEscaped(pid)
			waitEscapedGone(pid)
		}
	})
	var mu sync.Mutex
	var inbound []byte
	conn := link.Conn(jsonrpc.Options{Tap: func(e jsonrpc.Event) {
		if e.Direction == jsonrpc.Inbound && len(e.Raw) > 0 {
			mu.Lock()
			inbound = append(inbound, e.Raw...)
			mu.Unlock()
		}
	}})
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- link.Close(t.Context()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("close: %v", err)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("Close took %v; stdout drain is unbounded", elapsed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close hung with an escaped grandchild holding stdout")
	}
	select {
	case <-conn.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("connection read loop stayed blocked after Close")
	}
	_ = conn.Close()
	body := `{"jsonrpc":"2.0","method":"$/final","params":"` + strings.Repeat("z", 1<<20) + `"}`
	want := "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
	mu.Lock()
	got := bytes.Clone(inbound)
	mu.Unlock()
	if string(got) != want {
		t.Fatalf("inbound frames: got %d bytes, want %d; last frame was %s", len(got), len(want), lossNote(got, want))
	}
}

func lossNote(got []byte, want string) string {
	if len(got) < len(want) {
		return "truncated or missing"
	}
	return "different"
}

func readEscapedPID(path string) int {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(path); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return pid
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	return 0
}

func killEscaped(pid int) {
	if pid <= 1 {
		panic("refusing to kill invalid escaped pid " + strconv.Itoa(pid))
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

func waitEscapedGone(pid int) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A reader that is busy with one frame when the server exits still gets the
// frames behind it.
func TestStdioCloseWaitsForABusyReader(t *testing.T) {
	link, err := Stdio(t.Context(), helperSpec(t, "many-last-frames"))
	if err != nil {
		t.Fatal(err)
	}
	first := make(chan struct{})
	var seen atomic.Int32
	conn := link.Conn(jsonrpc.Options{Tap: func(jsonrpc.Event) {
		if seen.Add(1) == 1 {
			close(first)
			time.Sleep(50 * time.Millisecond)
		}
	}})
	<-first
	<-link.Process().Done()
	if err := link.Close(t.Context()); err != nil {
		t.Errorf("close: %v", err)
	}
	_ = conn.Close()
	if got := seen.Load(); got != lastFrames {
		t.Errorf("saw %d frames, want %d", got, lastFrames)
	}
}
