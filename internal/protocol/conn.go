// Conn frames protocol messages over a control stream: newline-delimited
// JSON with a hard cap on line length, so a hostile peer cannot force
// unbounded memory by sending a giant line without a newline. Reads belong
// to one goroutine; concurrent Sends are safe (each is a single Write of
// one framed line — yamux/net.Conn writes are goroutine-safe), so a
// heartbeat goroutine may share the Conn with the control loop's sends.
package protocol

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// maxLine is the largest control message we accept. Every legitimate
// message is a few hundred bytes; lists grow with the client count, and
// even thousands of entries stay far below this.
const maxLine = 1 << 20 // 1 MiB

// ErrTooLarge reports a control message over the cap.
var ErrTooLarge = errors.New("control message exceeds maximum size")

// ErrClosed wraps the expected connection-death errors so callers can
// treat "peer went away" uniformly.
var ErrClosed = errors.New("connection closed")

// Conn reads and writes framed messages on one control stream.
type Conn struct {
	r *bufio.Reader
	w io.Writer
}

// NewConn wraps a control stream. The bufio.Reader takes ownership of
// buffered reading for this connection's lifetime; reads (Next) belong to
// one goroutine while Sends may come from several.
func NewConn(rw io.ReadWriter) *Conn {
	return &Conn{r: bufio.NewReaderSize(rw, 4096), w: rw}
}

// Writer returns a send-only Conn over w, for write-only participants
// (the broker replying on a stream whose read loop belongs to another
// goroutine). A Conn never buffers writes, so sharing the underlying
// stream with a reader-side Conn is safe; each Conn must still be used by
// only one goroutine.
func Writer(w io.Writer) *Conn {
	return &Conn{w: w}
}

// Next reads one message, blocking until a complete line arrives. Errors:
// io.EOF-family and net errors mean the peer is gone; ErrTooLarge means the
// peer tried to overflow the frame — both are terminal for the connection.
func (c *Conn) Next() (Msg, error) {
	c.mustRead()
	line, err := c.readLimited()
	if err != nil {
		return Msg{}, err
	}
	m, err := Decode(line)
	if err != nil {
		return Msg{}, fmt.Errorf("decoding control message: %w", err)
	}
	return m, nil
}

// readLimited reads one newline-terminated line, refusing lines over
// maxLine. The cap is enforced incrementally; when exceeded, the rest of
// the oversized line (through its newline) is consumed and discarded so
// the stream stays aligned for subsequent frames.
func (c *Conn) readLimited() ([]byte, error) {
	var buf []byte
	over := false
	for {
		chunk, err := c.r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			if !over {
				buf = append(buf, chunk...)
				if len(buf) > maxLine {
					over = true // keep draining to newline; stop buffering
				}
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		if over {
			return nil, ErrTooLarge
		}
		buf = append(buf, chunk...)
		if len(buf) > maxLine {
			return nil, ErrTooLarge
		}
		return trim(buf), nil
	}
}

// trim removes the trailing newline from a framed line.
func trim(line []byte) []byte {
	if n := len(line); n > 0 && line[n-1] == '\n' {
		line = line[:n-1]
	}
	return line
}

// Send encodes and writes one message with its newline.
func (c *Conn) Send(m Msg) error {
	line, err := m.Encode()
	if err != nil {
		return err
	}
	_, err = c.w.Write(append(line, '\n'))
	return err
}

// Next on a send-only Conn is a programming error.
func (c *Conn) mustRead() {
	if c.r == nil {
		panic("protocol.Conn: reading from a write-only Conn")
	}
}
