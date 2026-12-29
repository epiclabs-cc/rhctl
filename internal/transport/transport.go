// Package transport wires TLS with yamux multiplexing: one persistent
// client→server connection, control stream plus one stream per session.
package transport

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/hashicorp/yamux"
)

// DialClient connects from the client to the server address over TLS and
// wraps the connection in a yamux session. insecure skips server
// certificate verification (v1 bootstrap mode).
func DialClient(addr, serverName string, insecure bool) (*yamux.Session, error) {
	conf := &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12,
		InsecureSkipVerify: insecure}
	conn, err := tls.Dial("tcp", addr, conf)
	if err != nil {
		return nil, err
	}
	return yamux.Client(conn, nil)
}

// DialClientWebPKI dials with standard WebPKI verification (ADR-0001):
// the certificate must chain to the roots in pool and the ServerName must
// match the cert's SAN. No pinning is consulted or written — deployment
// rotation is transparent in this mode. serverName must be the dialed
// hostname (TLS verification needs it; IP-literal addresses must use a
// cert with an IP SAN and pass that IP as serverName). nil pool means
// the system roots.
func DialClientWebPKI(addr, serverName string, pool *x509.CertPool) (*yamux.Session, error) {
	conf := &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12,
		RootCAs: pool} // InsecureSkipVerify stays false: this mode verifies.
	conn, err := tls.Dial("tcp", addr, conf)
	if err != nil {
		return nil, err
	}
	return yamux.Client(conn, nil)
}

// DialClientTOFU dials with trust-on-first-use pinning: if pins holds a
// fingerprint for addr, the server's leaf cert must match it (hard refusal
// otherwise); if unpinned, the first successful handshake pins whatever
// cert the server presented. insecure additionally skips verification
// (bootstrap); the pin check runs regardless — TOFU protects even a
// bootstrap connection after its first success.
func DialClientTOFU(addr, serverName string, insecure bool, pins *Pins) (*yamux.Session, error) {
	conf := &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12,
		InsecureSkipVerify: insecure}
	conn, err := tls.Dial("tcp", addr, conf)
	if err != nil {
		return nil, err
	}
	state := conn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		conn.Close()
		return nil, errors.New("server presented no certificate")
	}
	fp := Fingerprint(state.PeerCertificates[0].Raw)
	if pinned, ok := pins.PinFor(addr); ok {
		if pinned != fp {
			conn.Close()
			return nil, fmt.Errorf("%w: pinned %s, got %s", ErrPinMismatch, pinned, fp)
		}
	} else if err := pins.Save(addr, fp); err != nil {
		conn.Close()
		return nil, fmt.Errorf("saving first-use pin: %w", err)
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
