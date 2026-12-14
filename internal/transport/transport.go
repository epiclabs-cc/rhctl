// Package transport wires TLS with yamux multiplexing: one persistent
// client→server connection, control stream plus one stream per session.
package transport

import (
	"crypto/tls"
	"io"
	"net"

	"github.com/hashicorp/yamux"
)

// DialClient connects from the client to the server address over TLS and
// wraps the connection in a yamux session. insecure skips server
// certificate verification (v1 bootstrap mode; TOFU pinning is planned).
func DialClient(addr, serverName string, insecure bool) (*yamux.Session, error) {
	conf := &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12,
		InsecureSkipVerify: insecure}
	conn, err := tls.Dial("tcp", addr, conf)
	if err != nil {
		return nil, err
	}
	return yamux.Client(conn, nil)
}

// ServeServer accepts TLS connections from clients and hands each caller a
// yamux server session via the returned channel.
func ServeServer(ln net.Listener, cert tls.Certificate) (<-chan *yamux.Session, error) {
	tlsLn := tls.NewListener(ln, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})
	out := make(chan *yamux.Session)
	go func() {
		for {
			conn, err := tlsLn.Accept()
			if err != nil {
				close(out)
				return
			}
			s, err := yamux.Server(conn, nil)
			if err != nil {
				conn.Close()
				continue
			}
			out <- s
		}
	}()
	return out, nil
}

// ControlStream opens (client side) or accepts (server side) the control
// stream — stream 0 semantics: first stream on the session.
func ControlStream(sess *yamux.Session, client bool) (net.Conn, error) {
	if client {
		return sess.Open()
	}
	return sess.Accept()
}

// CopyClose pumps src into dst until EOF, then closes both sides.
func CopyClose(dst io.WriteCloser, src io.ReadCloser) {
	defer dst.Close()
	defer src.Close()
	io.Copy(dst, src)
}
