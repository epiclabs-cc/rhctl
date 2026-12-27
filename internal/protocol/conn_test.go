package protocol_test

// Ticket 10: shared framing. NewConn/Send/Next are the one implementation
// of newline-JSON control framing, with a hard cap on line length so a
// hostile peer cannot force unbounded allocation with a giant line.

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"rhctl/internal/protocol"
)

func TestSendThenNextRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	rw := &nopRW{buf: &buf, reads: bytes.NewReader(nil)}
	conn := protocol.NewConn(rw)

	if err := conn.Send(protocol.Msg{Type: protocol.TypeHello, Token: "tok", Host: "h", User: "u"}); err != nil {
		t.Fatalf("send: %v", err)
	}
	// Read through a second conn fed by what we wrote.
	in := protocol.NewConn(&nopRW{buf: &bytes.Buffer{}, reads: bytes.NewReader(buf.Bytes())})
	m, err := in.Next()
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	if m.Type != protocol.TypeHello || m.Token != "tok" || m.Host != "h" || m.User != "u" {
		t.Fatalf("round-trip mismatch: %+v", m)
	}
}

// nopRW is a ReadWriter whose writes land in a buffer; reads are served by
// a caller-provided reader (test-side pipe split).
type nopRW struct {
	buf   *bytes.Buffer
	reads io.Reader
}

func (w *nopRW) Write(p []byte) (int, error) { return w.buf.Write(p) }
func (w *nopRW) Read(p []byte) (int, error)  { return w.reads.Read(p) }

// OversizedFrameRejected: a peer sending more than the cap without a
// newline gets ErrTooLarge.
func TestOversizedFrameRejected(t *testing.T) {
	// A 2 MiB line of 'a' with no newline: over the 1 MiB cap.
	big := strings.Repeat("a", 2<<20) + "\n"
	in := protocol.NewConn(readOnly(big))

	_, err := in.Next()
	if !errors.Is(err, protocol.ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}

// OversizedFrameThenGoodFrame: after consuming an oversized line, framing
// stays aligned — a subsequent good message is readable.
func TestOversizedFrameThenGoodFrame(t *testing.T) {
	big := strings.Repeat("a", 2<<20) + "\n"
	payload := `{"type":0,"token":"t"}` + "\n"
	in := protocol.NewConn(readOnly(big + payload))

	if _, err := in.Next(); !errors.Is(err, protocol.ErrTooLarge) {
		t.Fatalf("first: want ErrTooLarge, got %v", err)
	}
	m, err := in.Next()
	if err != nil {
		t.Fatalf("after oversize: %v", err)
	}
	if m.Type != protocol.TypeHello || m.Token != "t" {
		t.Fatalf("alignment lost: %+v", m)
	}
}

// ExactMaxLineAccepted: a line of exactly maxLine bytes is within the cap
// (the guard rejects strictly-greater).
func TestExactMaxLineAccepted(t *testing.T) {
	// Pad the "user" string so the total JSON line is exactly maxLine
	// bytes including the newline.
	core := `{"type":0,"token":"t","user":"`
	body := `"}`
	pad := maxLine - 1 - len(core) - len(body)
	if pad < 0 {
		t.Fatalf("test setup: core too long")
	}
	line := core + strings.Repeat("p", pad) + body + "\n"
	if len(line) != maxLine {
		t.Fatalf("test setup: line is %d bytes, want %d", len(line), maxLine)
	}
	in := protocol.NewConn(readOnly(line))
	m, err := in.Next()
	if err != nil {
		t.Fatalf("exactly-maxLine line rejected: %v", err)
	}
	if m.Type != protocol.TypeHello {
		t.Fatalf("type: %v", m.Type)
	}
}

// MalformedLineDecodeError: a decode failure is reported as an error the
// caller can tell apart from transport death (callers own tolerance).
func TestMalformedLineDecodeError(t *testing.T) {
	in := protocol.NewConn(readOnly("{not json}\n"))
	_, err := in.Next()
	if err == nil {
		t.Fatal("want decode error")
	}
	if errors.Is(err, protocol.ErrTooLarge) {
		t.Fatal("decode error misclassified as too-large")
	}
}

// maxLine mirrors the package-private cap for boundary tests.
const maxLine = 1 << 20

// readOnly adapts a string as a ReadWriter with a sinking writer.
func readOnly(s string) io.ReadWriter {
	return &nopRW{buf: &bytes.Buffer{}, reads: strings.NewReader(s)}
}
