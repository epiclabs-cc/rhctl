// Package harness is the wire-seam test fixture for rhctl: it boots the real
// server (and helpers for the client side) on ephemeral loopback ports so
// tests assert only on externally observable outcomes — HTTP responses, DB
// rows, and wire messages.
package harness

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"rhctl/internal/enroll"
	"rhctl/internal/protocol"
	"rhctl/internal/server"
	"rhctl/internal/store"
	"rhctl/internal/transport"

	"github.com/hashicorp/yamux"
	"golang.org/x/crypto/bcrypt"
)

// Server is one booted rhctl server under test.
type Server struct {
	T       *testing.T
	DB      *store.Store
	Addr    string                            // loopback host:port for client connections
	RootPEM []byte                            // non-empty when booted with TLSWebPKICert: the test root, for client trust pools
	SrvName string                            // SAN the server cert carries (webpki boot); "" = classic testCert
	EnrollF func(t *testing.T) (token string) // issues + persists a token
	done    chan struct{}
}

// StartServer boots a server with its own temp SQLite database and an
// ephemeral TLS listener. Cleanup closes everything on test end.
func StartServer(t *testing.T) *Server {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "rhctl-test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	cert := testCert(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	sessions, err := transport.ServeServer(ln, cert)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	s := &Server{
		T:    t,
		DB:   st,
		Addr: ln.Addr().String(),
		done: make(chan struct{}),
	}
	peers := server.NewPeers()
	go func() {
		for sess := range sessions {
			go server.Handler(peers, st, sess)
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		st.Close()
	})
	return s
}

// TLSWebPKICert builds a CA-signed server certificate for host with a
// proper SAN, returning (tls.Certificate, root PEM for client pools).
// ADR-0001 webpki-mode tests use this instead of the classic self-signed
// testCert.
func TLSWebPKICert(t *testing.T, host string) (tls.Certificate, []byte) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "rhctl harness root"},
		NotBefore:    time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, &caTmpl, &caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafTmpl := x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		DNSNames: []string{host}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, &leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	return tls.Certificate{Certificate: [][]byte{leafDER, caDER}, PrivateKey: leafKey}, rootPEM
}

// StartServerWebPKI boots like StartServer but serves a CA-signed cert
// for host, exposing RootPEM for client trust pools.
func StartServerWebPKI(t *testing.T, host string) *Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "rhctl-test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	cert, rootPEM := TLSWebPKICert(t, host)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	sessions, err := transport.ServeServer(ln, cert)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	s := &Server{
		T: t, DB: st, Addr: ln.Addr().String(),
		RootPEM: rootPEM, SrvName: host,
		done: make(chan struct{}),
	}
	peers := server.NewPeers()
	go func() {
		for sess := range sessions {
			go server.Handler(peers, st, sess)
		}
	}()
	t.Cleanup(func() { ln.Close(); st.Close() })
	return s
}

// Enroll issues a fresh token, persists its hash, and returns the plaintext
// exactly once.
func (s *Server) Enroll() string {
	s.T.Helper()
	token, hash, err := enroll.NewToken()
	if err != nil {
		s.T.Fatalf("new token: %v", err)
	}
	if _, err := s.DB.EnrollToken(hash); err != nil {
		s.T.Fatalf("enroll token: %v", err)
	}
	return token
}

// lookupAgentOrDefault wraps store.LookupAgent, honoring the fault switch.
// Installed as the server's agent-lookup strategy so tests can inject the
// auth-unavailable path without reaching into the store.
func lookupAgentOrDefault(st *store.Store, name string) (store.Agent, bool, error) {
	if breakLookupAgents.Load() {
		return store.Agent{}, false, errors.New("injected lookup failure")
	}
	return st.LookupAgent(name)
}

// AddAgent creates an agent account with a bcrypt-hashed secret.
func (s *Server) AddAgent(name, secret string) error {
	h, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.DB.CreateAgent(name, h)
}

// BreakAgents forces st.LookupAgent to fail (fault injection for the
// auth-unavailable audit path); FixAgents restores normal behavior.
func (s *Server) BreakAgents() {
	breakLookupAgents.Store(true)
	server.LookupAgent = lookupAgentOrDefault
}
func (s *Server) FixAgents() {
	breakLookupAgents.Store(false)
	server.LookupAgent = nil // restore default (direct store call)
}

var breakLookupAgents atomic.Bool

// StartServerWithDB boots a server handler over an existing store (the
// caller owns its lifecycle) with an ephemeral TLS listener.
func StartServerWithDB(t *testing.T, st *store.Store) *Server {
	t.Helper()
	cert := testCert(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	sessions, err := transport.ServeServer(ln, cert)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	s := &Server{
		T:    t,
		DB:   st,
		Addr: ln.Addr().String(),
		done: make(chan struct{}),
	}
	peers := server.NewPeers()
	go func() {
		for sess := range sessions {
			go server.Handler(peers, st, sess)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return s
}

// CheckAgentAuth verifies a name/secret pair against the store the way the
// server's agent-auth handler does (bcrypt compare).
func CheckAgentAuth(t *testing.T, st *store.Store, name, secret string) error {
	t.Helper()
	agent, ok, err := st.LookupAgent(name)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("agent not found")
	}
	if bcrypt.CompareHashAndPassword(agent.SecretHash, []byte(secret)) != nil {
		return errors.New("secret mismatch")
	}
	return nil
}

// testCert is a throwaway self-signed cert via the shared builder; tests
// dial with verification off (the same bootstrap mode the client binary
// exposes).
func testCert(t *testing.T) tls.Certificate {
	t.Helper()
	cert, err := server.BuildCert(time.Hour)
	if err != nil {
		t.Fatalf("cert: %v", err)
	}
	return cert
}

// ClientConn is a test client connected to a Server over the wire.
type ClientConn struct {
	T    *testing.T
	Sess *yamux.Session
	Ctrl net.Conn
	R    *bufio.Reader
	raw  net.Conn // underlying TCP conn, for unclean-kill simulation
}

// DialClient connects a test client to the server's client port.
func DialClient(t *testing.T, srv *Server) *ClientConn {
	t.Helper()
	raw, err := net.Dial("tcp", srv.Addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conf := &tls.Config{ServerName: "rhctl-server", MinVersion: tls.VersionTLS12,
		InsecureSkipVerify: true}
	conn := tls.Client(raw, conf)
	if err := conn.Handshake(); err != nil {
		raw.Close()
		t.Fatalf("tls handshake: %v", err)
	}
	sess, err := yamux.Client(conn, nil)
	if err != nil {
		raw.Close()
		t.Fatalf("yamux: %v", err)
	}
	ctrl, err := transport.ControlStream(sess, true)
	if err != nil {
		raw.Close()
		t.Fatalf("control stream: %v", err)
	}
	t.Cleanup(func() { sess.Close() })
	return &ClientConn{T: t, Sess: sess, Ctrl: ctrl, R: bufio.NewReader(ctrl), raw: raw}
}

// Hello sends a Hello with the given token and host/user identity.
func (c *ClientConn) Hello(token, host, user string) {
	c.T.Helper()
	msg := protocol.Msg{Type: protocol.TypeHello, Token: token, Host: host, User: user}
	c.send(msg)
}

// AgentAuth sends an agent authentication message.
func (c *ClientConn) AgentAuth(name, secret string) {
	c.T.Helper()
	c.send(protocol.Msg{Type: protocol.TypeAgentAuth, AgentID: name, Secret: secret})
}

func (c *ClientConn) send(msg protocol.Msg) {
	c.T.Helper()
	line, err := msg.Encode()
	if err != nil {
		c.T.Fatalf("encode: %v", err)
	}
	if _, err := c.Ctrl.Write(append(line, '\n')); err != nil {
		c.T.Fatalf("write: %v", err)
	}
}

// Close shuts the client connection down.
func (c *ClientConn) Close() {
	if c.Sess != nil {
		c.Sess.Close()
	}
}

// Kill rips out the underlying TCP connection without a graceful yamux
// close — the observable equivalent of the client process being killed.
func (c *ClientConn) Kill() {
	if c.raw != nil {
		c.raw.Close()
	}
}
func (c *ClientConn) ListReq() {
	c.T.Helper()
	c.send(protocol.Msg{Type: protocol.TypeListReq})
}

// ShellReq asks for a shell on the client with the given id, under session.
func (c *ClientConn) ShellReq(target int64, session string) {
	c.T.Helper()
	c.send(protocol.Msg{Type: protocol.TypeAgentReq, Target: target, Session: session})
}

// Answer sends the client's approve/deny decision for a session.
func (c *ClientConn) Answer(typ protocol.MsgType, session string) {
	c.T.Helper()
	c.send(protocol.Msg{Type: typ, Session: session})
}

// Ping sends a client heartbeat.
func (c *ClientConn) Ping() {
	c.T.Helper()
	c.send(protocol.Msg{Type: protocol.TypePing})
}

// PingErr sends a heartbeat and reports whether the write succeeded. A
// reaped session's stream errors — the observability seam for liveness tests.
func (c *ClientConn) PingErr() error {
	line, err := protocol.Msg{Type: protocol.TypePing}.Encode()
	if err != nil {
		return err
	}
	_, werr := c.Ctrl.Write(append(line, '\n'))
	return werr
}

// OpenStream opens a new yamux stream on the connection (the per-session
// data channel used for shell traffic).
func (c *ClientConn) OpenStream() net.Conn {
	c.T.Helper()
	stream, err := c.Sess.Open()
	if err != nil {
		c.T.Fatalf("open stream: %v", err)
	}
	return stream
}

// ReadMsg reads one control message from the server.
func (c *ClientConn) ReadMsg() protocol.Msg {
	c.T.Helper()
	line, err := c.R.ReadString('\n')
	if err != nil {
		if err == io.EOF {
			c.T.Log("control stream closed by server")
			c.T.Fail()
			return protocol.Msg{}
		}
		c.T.Fatalf("read: %v", err)
	}
	msg, err := protocol.Decode([]byte(line))
	if err != nil {
		c.T.Fatalf("decode %q: %v", line, err)
	}
	return msg
}
