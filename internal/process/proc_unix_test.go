//go:build unix

package process

import (
	"context"
	"testing"
	"time"
)

func TestCloseIsBoundedByEscapedGrandchildStderr(t *testing.T) {
	spec := helperSpec(t, "spawn-escaped-stderr")
	spec.GracePeriod = 100 * time.Millisecond
	p, err := Start(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close(context.Background()) })
	var grand struct {
		PID int `json:"pid"`
	}
	readJSONLine(t, p.Stdout(), &grand)
	escaped := grand.PID
	t.Cleanup(func() {
		killEscaped(escaped)
		waitGone(escaped)
	})
	if !alive(escaped) {
		t.Fatalf("escaped grandchild %d is not running", escaped)
	}
	done := make(chan struct{})
	start := time.Now()
	go func() {
		defer close(done)
		_ = p.Close(t.Context())
	}()
	select {
	case <-done:
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("Close took %v; stderr drain is unbounded", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close hung on an escaped grandchild holding stderr")
	}
	if !p.Forced() {
		t.Fatal("expected a forced shutdown")
	}
}

func TestWaitIsBoundedByEscapedGrandchildStderr(t *testing.T) {
	spec := helperSpec(t, "spawn-escaped-stderr-and-exit")
	p, err := Start(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close(context.Background()) })
	var grand struct {
		PID int `json:"pid"`
	}
	readJSONLine(t, p.Stdout(), &grand)
	escaped := grand.PID
	t.Cleanup(func() {
		killEscaped(escaped)
		waitGone(escaped)
	})
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- p.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("wait: %v", err)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("Wait took %v; stderr drain is unbounded", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Wait hung on an escaped grandchild holding stderr")
	}
}

func TestCloseIsBoundedByEscapedGrandchildStdout(t *testing.T) {
	spec := helperSpec(t, "spawn-escaped-stdout")
	spec.GracePeriod = 100 * time.Millisecond
	p, err := Start(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close(context.Background()) })
	var grand struct {
		PID int `json:"pid"`
	}
	readJSONLine(t, p.Stdout(), &grand)
	escaped := grand.PID
	t.Cleanup(func() {
		killEscaped(escaped)
		waitGone(escaped)
	})
	if !alive(escaped) {
		t.Fatalf("escaped grandchild %d is not running", escaped)
	}
	readDone := make(chan error, 1)
	go func() {
		var b [1]byte
		_, rerr := p.Stdout().Read(b[:])
		readDone <- rerr
	}()
	deadline := time.Now().Add(2 * time.Second)
	for !p.stdout.started.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !p.stdout.started.Load() {
		t.Fatal("stdout reader did not block")
	}
	closeDone := make(chan struct{})
	start := time.Now()
	go func() {
		defer close(closeDone)
		_ = p.Close(t.Context())
	}()
	select {
	case <-closeDone:
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("Close took %v; stdout drain is unbounded", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close hung on an escaped grandchild holding stdout")
	}
	select {
	case rerr := <-readDone:
		if rerr == nil {
			t.Fatal("blocked stdout read returned nil error after Close")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stdout reader stayed blocked after Close")
	}
}
