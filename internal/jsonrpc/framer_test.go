package jsonrpc

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// badUTF8 has an invalid byte at body offset 6.
const badUTF8 = `{"a":"` + "\xff" + `"}`

const okBody = `{"jsonrpc":"2.0","method":"initialized","params":{}}`

func frame(body string) string {
	return "Content-Length: " + itoa(len(body)) + "\r\n\r\n" + body
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestReadCleanFrames(t *testing.T) {
	stream := frame(okBody) + frame(`{"jsonrpc":"2.0","id":1,"result":null}`)
	r := NewReader(strings.NewReader(stream))
	for i := range 2 {
		f, err := r.Read()
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if len(f.Anomalies) != 0 {
			t.Errorf("frame %d: unexpected anomalies %v", i, f.Anomalies)
		}
	}
	if _, err := r.Read(); !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
	if r.Offset() != int64(len(stream)) {
		t.Errorf("offset %d, want %d", r.Offset(), len(stream))
	}
}

// TestEveryAnomalyKindHasAnOffset feeds one stream per anomaly kind and
// checks the kind and the exact byte offset recorded.
func TestEveryAnomalyKindHasAnOffset(t *testing.T) {
	body := okBody
	n := itoa(len(body))
	cases := []struct {
		kind   AnomalyKind
		stream string
		offset int64
		// fatal frames end the stream with an error.
		fatal bool
	}{
		{LFSeparator, "Content-Length: " + n + "\n\r\n" + body, int64(len("Content-Length: " + n)), false},
		{StrayBytes, "\r\n" + frame(body), 0, false},
		{StrayBytes, "log line\r\n" + frame(body), 0, false},
		{MalformedHeader, "Content-Length: " + n + "\r\nno colon here\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{MissingHeaderSpace, "Content-Length:" + n + "\r\n\r\n" + body, int64(len("Content-Length:")), false},
		{HeaderCase, "content-length: " + n + "\r\n\r\n" + body, 0, false},
		{UnknownHeader, "Content-Length: " + n + "\r\nX-Debug: 1\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{DuplicateHeader, "Content-Length: " + n + "\r\nContent-Length: " + n + "\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{MissingContentLength, "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n" + body, 0, true},
		{InvalidContentLength, "Content-Length: ten\r\n\r\n" + body, 0, true},
		{ExcessiveContentLength, "Content-Length: 999999999999\r\n\r\n", 0, true},
		{HeaderTooLarge, strings.Repeat("X", DefaultMaxHeaderSize+100), DefaultMaxHeaderSize, true},
		{LegacyCharset, "Content-Length: " + n + "\r\nContent-Type: application/vscode-jsonrpc; charset=utf8\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{UnsupportedCharset, "Content-Length: " + n + "\r\nContent-Type: application/vscode-jsonrpc; charset=latin1\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{TruncatedHeader, "Content-Length: 5", int64(len("Content-Length: 5")), true},
		{TruncatedBody, "Content-Length: 100\r\n\r\n{}", int64(len("Content-Length: 100\r\n\r\n{}")), true},
		{InvalidUTF8, frame(badUTF8), int64(len(frame(badUTF8))-len(badUTF8)) + 6, false},
		{InvalidJSON, "Content-Length: 5\r\n\r\n{x:1}", int64(len("Content-Length: 5\r\n\r\n") + 1), false},
		{ContentLengthShort, "Content-Length: 5\r\n\r\n" + body, int64(len("Content-Length: 5\r\n\r\n") + 5), false},
		{ContentLengthLong, "Content-Length: 7\r\n\r\n{} [1] ", int64(len("Content-Length: 7\r\n\r\n") + 3), false},
	}
	covered := map[AnomalyKind]bool{}
	for _, c := range cases {
		t.Run(string(c.kind), func(t *testing.T) {
			f, err := NewReader(strings.NewReader(c.stream)).Read()
			if c.fatal != (err != nil) {
				t.Fatalf("err = %v, fatal = %v", err, c.fatal)
			}
			i := slices.IndexFunc(f.Anomalies, func(a Anomaly) bool { return a.Kind == c.kind })
			if i < 0 {
				t.Fatalf("no %s in %v", c.kind, f.Anomalies)
			}
			if got := f.Anomalies[i].Offset; got != c.offset {
				t.Errorf("%s at %d, want %d (%v)", c.kind, got, c.offset, f.Anomalies)
			}
			covered[c.kind] = true
		})
	}
	for _, k := range AnomalyKinds {
		if !covered[k] {
			t.Errorf("anomaly kind %s has no test case", k)
		}
	}
}

func TestOffsetsAreAbsoluteAcrossFrames(t *testing.T) {
	first := frame(okBody)
	stream := first + "Content-Length: " + itoa(len(okBody)) + "\n\n" + okBody
	r := NewReader(strings.NewReader(stream))
	if _, err := r.Read(); err != nil {
		t.Fatal(err)
	}
	f, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	if f.Offset != int64(len(first)) {
		t.Errorf("frame offset %d, want %d", f.Offset, len(first))
	}
	want := int64(len(first) + len("Content-Length: "+itoa(len(okBody))))
	if len(f.Anomalies) != 2 || f.Anomalies[0].Kind != LFSeparator || f.Anomalies[0].Offset != want {
		t.Errorf("anomalies %v, want lf-separator at %d first", f.Anomalies, want)
	}
	if !bytes.Equal(f.Raw, []byte(stream[len(first):])) {
		t.Errorf("raw %q", f.Raw)
	}
}

func TestEncodeFrameRoundTrips(t *testing.T) {
	f, err := NewReader(bytes.NewReader(EncodeFrame([]byte(okBody)))).Read()
	if err != nil || string(f.Body) != okBody || len(f.Anomalies) != 0 {
		t.Fatalf("%+v %v", f, err)
	}
}

type endlessReader struct {
	consumed int64
}

func (e *endlessReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'A'
	}
	e.consumed += int64(len(p))
	return len(p), nil
}

func TestEndlessHeaderStopsAtLimit(t *testing.T) {
	for _, limit := range []int64{DefaultMaxHeaderSize, 32} {
		t.Run(strconv.FormatInt(limit, 10), func(t *testing.T) {
			src := &endlessReader{}
			r := NewReader(src)
			r.SetMaxHeaderSize(limit)
			f, err := r.Read()
			if !errors.Is(err, ErrHeaderTooLarge) {
				t.Fatalf("err = %v, want ErrHeaderTooLarge", err)
			}
			if errors.Is(err, ErrBodyTooLarge) {
				t.Fatalf("err = %v, must be distinct from ErrBodyTooLarge", err)
			}
			// The buffered reader may have read one buffer ahead.
			if src.consumed > limit+4096 {
				t.Errorf("source consumed %d bytes, limit %d", src.consumed, limit)
			}
			if r.Offset() != limit {
				t.Errorf("offset %d, want %d", r.Offset(), limit)
			}
			if int64(len(f.Raw)) != limit {
				t.Errorf("raw length %d, want %d", len(f.Raw), limit)
			}
			i := slices.IndexFunc(f.Anomalies, func(a Anomaly) bool { return a.Kind == HeaderTooLarge })
			if i < 0 {
				t.Fatalf("no header-too-large in %v", f.Anomalies)
			}
			if got := f.Anomalies[i].Offset; got != limit {
				t.Errorf("header-too-large at %d, want %d", got, limit)
			}
		})
	}
}

func TestHeaderLimitCountsStrayAndBlankLines(t *testing.T) {
	cases := []struct {
		name   string
		stream string
		limit  int64
	}{
		{"blank lines", "\r\n\r\n\r\nContent-Length: 2\r\n\r\n{}", 20},
		{"stray line", "log line\r\nContent-Length: 2\r\n\r\n{}", 25},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := NewReader(strings.NewReader(c.stream))
			r.SetMaxHeaderSize(c.limit)
			f, err := r.Read()
			if !errors.Is(err, ErrHeaderTooLarge) {
				t.Fatalf("err = %v, want ErrHeaderTooLarge", err)
			}
			if int64(len(f.Raw)) != c.limit {
				t.Errorf("raw length %d, want %d", len(f.Raw), c.limit)
			}
		})
	}
}

func TestHeaderLimitBoundary(t *testing.T) {
	header := "Content-Length: " + itoa(len(okBody)) + "\r\n\r\n"
	r := NewReader(strings.NewReader(header + okBody))
	r.SetMaxHeaderSize(int64(len(header)))
	f, err := r.Read()
	if err != nil {
		t.Fatalf("at exact limit: %v", err)
	}
	if string(f.Body) != okBody || len(f.Anomalies) != 0 {
		t.Fatalf("body %q anomalies %v", f.Body, f.Anomalies)
	}
	r = NewReader(strings.NewReader(header + okBody))
	r.SetMaxHeaderSize(int64(len(header) - 1))
	if _, err := r.Read(); !errors.Is(err, ErrHeaderTooLarge) {
		t.Fatalf("one below limit: err = %v, want ErrHeaderTooLarge", err)
	}
}

func TestLyingContentLengthAllocatesLittle(t *testing.T) {
	stream := "Content-Length: " + strconv.FormatInt(DefaultMaxBodySize, 10) + "\r\n\r\nshort"
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f, err := NewReader(strings.NewReader(stream)).Read()
	runtime.ReadMemStats(&after)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
	}
	if string(f.Body) != "short" {
		t.Errorf("body %q, want short", f.Body)
	}
	if cap(f.Body) > 1<<20 {
		t.Errorf("body capacity %d, want growth while reading instead of the declared length", cap(f.Body))
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Errorf("allocated %d bytes for a short body with a 64 MiB Content-Length", allocated)
	}
}

func TestLargeBodyRoundTripsExactly(t *testing.T) {
	body := `{"jsonrpc":"2.0","method":"big","params":"` + strings.Repeat("a", 4<<20) + `"}`
	stream := frame(body)
	r := NewReader(strings.NewReader(stream))
	f, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Anomalies) != 0 {
		t.Fatalf("anomalies %v", f.Anomalies)
	}
	if !bytes.Equal(f.Body, []byte(body)) {
		t.Fatalf("body differs: got %d bytes, want %d", len(f.Body), len(body))
	}
	if !bytes.Equal(f.Raw, []byte(stream)) {
		t.Fatalf("raw differs: got %d bytes, want %d", len(f.Raw), len(stream))
	}
	if r.Offset() != int64(len(stream)) {
		t.Errorf("offset %d, want %d", r.Offset(), len(stream))
	}
}

func TestStrayLogBeforeGoodFrame(t *testing.T) {
	var logs strings.Builder
	for logs.Len() < 100<<10 {
		logs.WriteString("server log line without a header prefix abcdefghijklmnopqrstuvwxyz\r\n")
	}
	stream := logs.String() + frame(okBody)
	f, err := NewReader(strings.NewReader(stream)).Read()
	if err != nil {
		t.Fatal(err)
	}
	if string(f.Body) != okBody {
		t.Fatalf("body %q, want %q", f.Body, okBody)
	}
	if !bytes.Equal(f.Raw, []byte(stream)) {
		t.Fatalf("raw %d bytes, want %d", len(f.Raw), len(stream))
	}
	if f.Offset != int64(logs.Len()) {
		t.Errorf("offset %d, want %d", f.Offset, logs.Len())
	}
	if !slices.ContainsFunc(f.Anomalies, func(a Anomaly) bool { return a.Kind == StrayBytes }) {
		t.Errorf("anomalies %v, want stray-bytes", f.Anomalies)
	}
}
