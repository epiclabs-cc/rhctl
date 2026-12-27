package shell

import (
	"io"
	"strings"
	"testing"
)

// Ticket 06, client-side unit: Run pipes input through a real PTY shell and
// delivers its output. A trivial echoed command proves the round trip.
func TestRunEchoesCommand(t *testing.T) {
	toShell := newPipeBuffer()
	fromShell := newPipeBuffer()

	done := make(chan error, 1)
	go func() { done <- Run(toShell, fromShell) }()

	// Wait for output readiness indirectly: just write the command; the
	// shell will echo it regardless of when it starts.
	toShell.p <- []byte("echo rhctl-smoke-$$; exit\r\n")

	err := <-done
	if err != nil {
		t.Fatalf("shell run: %v", err)
	}
	out := fromShell.String()
	if !strings.Contains(out, "rhctl-smoke-") {
		t.Fatalf("want echoed marker in output, got %q", out)
	}
}

// pipeBuffer is an in-memory io.Reader/io.Writer pair fed by a channel.
type pipeBuffer struct {
	p     chan []byte
	accum [][]byte
}

func newPipeBuffer() *pipeBuffer { return &pipeBuffer{p: make(chan []byte, 32)} }

// close marks the pipe ended.
func (b *pipeBuffer) Close() error { return nil }

func (b *pipeBuffer) Read(p []byte) (int, error) {
	bs, ok := <-b.p
	if !ok {
		return 0, io.EOF
	}
	n := copy(p, bs)
	if n < len(bs) {
		go func(rest []byte) { b.p <- rest }(bs[n:])
	}
	return n, nil
}

func (b *pipeBuffer) Write(p []byte) (int, error) {
	b.accum = append(b.accum, append([]byte(nil), p...))
	return len(p), nil
}

func (b *pipeBuffer) String() string {
	var sb strings.Builder
	for _, chunk := range b.accum {
		sb.Write(chunk)
	}
	return sb.String()
}
