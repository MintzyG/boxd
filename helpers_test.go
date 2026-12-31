package boxd

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

// --- normalizePort ---

func TestNormalizePort(t *testing.T) {
	tests := []struct{ in, want string }{
		{"5432", "5432/tcp"},
		{"80", "80/tcp"},
		{"5432/tcp", "5432/tcp"},
		{"5432/udp", "5432/udp"},
	}
	for _, tc := range tests {
		if got := normalizePort(tc.in); got != tc.want {
			t.Errorf("normalizePort(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// --- isIgnored ---

func TestIsIgnored(t *testing.T) {
	tests := []struct {
		patterns []string
		path     string
		want     bool
	}{
		// simple filename
		{[]string{"secret.txt"}, "secret.txt", true},
		{[]string{"secret.txt"}, "other.txt", false},
		// bare name matches subdirectory prefix
		{[]string{"vendor"}, "vendor/foo.go", true},
		{[]string{"vendor"}, "pkg/vendor/foo.go", false},
		// glob
		{[]string{"*.log"}, "app.log", true},
		{[]string{"*.log"}, "app.go", false},
		// root anchor
		{[]string{"/vendor"}, "vendor/foo.go", true},
		{[]string{"/vendor"}, "pkg/foo.go", false},
		// double-star
		{[]string{"**/*.go"}, "pkg/foo.go", true},
		{[]string{"**/*.go"}, "pkg/sub/foo.go", true},
		{[]string{"**/*.go"}, "pkg/foo.txt", false},
		// negation: exclude all then re-include
		{[]string{"*.go", "!main.go"}, "main.go", false},
		{[]string{"*.go", "!main.go"}, "other.go", true},
	}
	for _, tc := range tests {
		got := isIgnored(tc.patterns, tc.path)
		if got != tc.want {
			t.Errorf("isIgnored(%v, %q) = %v, want %v", tc.patterns, tc.path, got, tc.want)
		}
	}
}

// --- readDockerLine ---

func makeDockerFrame(payload string) []byte {
	b := make([]byte, 8+len(payload))
	b[0] = 1 // stdout
	binary.BigEndian.PutUint32(b[4:], uint32(len(payload)))
	copy(b[8:], payload)
	return b
}

func TestReadDockerLine(t *testing.T) {
	payload := "hello from container\n"
	frame := makeDockerFrame(payload)
	r := bufio.NewReader(bytes.NewReader(frame))
	line, err := readDockerLine(r)
	if err != nil {
		t.Fatal(err)
	}
	if line != "hello from container" {
		t.Errorf("got %q, want %q", line, "hello from container")
	}
}

func TestReadDockerLineMultiple(t *testing.T) {
	var buf bytes.Buffer
	for _, msg := range []string{"line one\n", "line two\n", "line three\n"} {
		buf.Write(makeDockerFrame(msg))
	}
	r := bufio.NewReader(&buf)
	want := []string{"line one", "line two", "line three"}
	for _, w := range want {
		line, err := readDockerLine(r)
		if err != nil {
			t.Fatal(err)
		}
		if line != w {
			t.Errorf("got %q, want %q", line, w)
		}
	}
}

// --- poll ---

func TestPollSuccess(t *testing.T) {
	calls := 0
	err := poll(t.Context(), 100*time.Millisecond, 10*time.Millisecond,
		testErr("timeout"),
		func() (bool, error) {
			calls++
			return calls >= 3, nil
		},
	)
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestPollTimeout(t *testing.T) {
	err := poll(t.Context(), 50*time.Millisecond, 10*time.Millisecond,
		testErr("timed out"),
		func() (bool, error) { return false, nil },
	)
	if err == nil || err.Error() != "timed out" {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

type testErr string

func (e testErr) Error() string { return string(e) }

// --- hostPlatform ---

func TestHostPlatform(t *testing.T) {
	p := hostPlatform()
	if len(p) == 0 {
		t.Fatal("hostPlatform returned empty string")
	}
	if p[:6] != "linux/" {
		t.Errorf("hostPlatform = %q, want linux/<arch>", p)
	}
}
