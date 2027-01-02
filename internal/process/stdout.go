package process

import (
	"os"
	"sync"
	"sync/atomic"
)

// stdoutPipe records whether anyone has read the child's stdout and whether
// that reader has seen EOF, so Close can wait for it to drain the last frames.
type stdoutPipe struct {
	f         *os.File
	eof       chan struct{}
	closeErr  error
	eofOnce   sync.Once
	closeOnce sync.Once
	started   atomic.Bool
}

func newStdoutPipe(f *os.File) *stdoutPipe {
	return &stdoutPipe{f: f, eof: make(chan struct{})}
}

func (s *stdoutPipe) Read(p []byte) (int, error) {
	s.started.Store(true)
	n, err := s.f.Read(p)
	if err != nil {
		s.signalEOF()
	}
	return n, err
}

func (s *stdoutPipe) Close() error {
	s.closeOnce.Do(func() {
		s.signalEOF()
		s.closeErr = s.f.Close()
	})
	return s.closeErr
}

func (s *stdoutPipe) signalEOF() {
	s.eofOnce.Do(func() { close(s.eof) })
}
