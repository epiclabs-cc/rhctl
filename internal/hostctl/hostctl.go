// Package hostctl owns the client's consent state machine: connect to the
// server, surface agent requests, route the owner's approve/deny decisions,
// and sever on demand. Both UIs (web and terminal) are thin views over a
// State; neither touches the wire directly. The rules are the product:
// connection exists only while connected; severing is immediate and
// unconditional; an approved request opens exactly one shell stream.
package hostctl

import (
	"crypto/x509"
	"errors"
	"net"
	"os"
	"os/user"
	"sync"
	"time"

	"rhctl/internal/protocol"
	"rhctl/internal/shell"
	"rhctl/internal/transport"

	"github.com/hashicorp/yamux"
)

// Request is one agent asking for a shell.
type Request struct {
	Session string
	Agent   string
}

// heartbeatInterval is how often a connected client proves liveness to the
// server (refreshing last_seen). Tests override it.
const defaultHeartbeat = 30 * time.Second

// MaxPending bounds the consent queue. A buggy or hostile server must not
// be able to flood the owner's consent screen; beyond the cap the OLDEST
// unanswered requests are dropped — the newest requests (most likely the
// ones the user is actively being asked about) win.
const MaxPending = 8

// State is the single source of truth a UI renders and mutates.
type State struct {
	mu         sync.Mutex
	server     string
	token      string
	insecure   bool
	host, user string // identity presented at Hello
	connected  bool
	pending    []*Request // agents awaiting an answer, in arrival order
	overflow   bool       // requests were dropped for exceeding MaxPending
	ctrl       net.Conn   // live control stream; nil when disconnected
	hostSess   *yamux.Session
	sever      chan struct{}
	heartbeat  time.Duration   // ping interval; defaultHeartbeat unless overridden
	pins       *transport.Pins // TOFU pin store; nil = no pinning
	rootPool   *x509.CertPool  // webpki mode roots; with webpki=true
	webpki     bool            // ADR-0001 webpki mode (may pair with nil pool = system roots)
	serverName string          // webpki verification name; empty = derive from -server
}

// New builds a State pointed at a server with an enrollment token. Host
// and user identity default to the machine's hostname and current user.
func New(server, token string, insecure bool) *State {
	return &State{server: server, token: token, insecure: insecure,
		host: hostname(), user: username(), heartbeat: defaultHeartbeat,
		serverName: serverNameOf(server)}
}

// serverNameOf extracts the hostname for TLS verification from a
// host:port address. Empty server yields empty (caller decides).
func serverNameOf(server string) string {
	if host, _, err := net.SplitHostPort(server); err == nil {
		return host
	}
	return server
}

// UsePins enables TOFU certificate pinning against the given store. Nil
// disables pinning (test default). Takes effect on the next Connect.
func (s *State) UsePins(p *transport.Pins) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pins = p
}

// SetHeartbeat overrides the ping interval (tests and slow-network tuning).
// Takes effect on the next Connect.
func (s *State) SetHeartbeat(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heartbeat = d
}

// UseWebPKI switches the client to standard CA verification (ADR-0001):
// chain must validate against rootPool (nil = system roots) and the
// dialed server name must match the cert SAN. Disables the TOFU pin
// store entirely. serverName is the name to verify (the LB hostname);
// empty falls back to the host part of -server. Takes effect on the
// next Connect.
func (s *State) UseWebPKI(rootPool *x509.CertPool, serverName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if serverName != "" {
		s.serverName = serverName
	}
	s.rootPool = rootPool
	s.webpki = true
	s.pins = nil // pin store inert in webpki mode
}

// verificationName returns the TLS ServerName for webpki dials: the
// explicit -tls-server-name when set, else the host part of -server.
func (s *State) verificationName() string {
	if s.serverName != "" {
		return s.serverName
	}
	return serverNameOf(s.server)
}

// Identity is presented to the server at Hello: the machine's hostname and
// current user, captured at New.
func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	return h
}

func username() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	return u.Username
}

// Connect dials the server and runs the control loop until severed. The
// server drop tears the session down; the owner's sever channel wins races.
func (s *State) Connect() error {
	s.mu.Lock()
	if s.connected {
		s.mu.Unlock()
		return errors.New("already connected")
	}
	s.sever = make(chan struct{})
	sever := s.sever
	s.connected = true
	heartbeat := s.heartbeat // read under mu; SetHeartbeat takes effect next Connect
	pins := s.pins
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.connected = false
		s.pending = nil
		s.overflow = false
		s.ctrl = nil
		s.hostSess = nil
		s.mu.Unlock()
	}()

	var sess *yamux.Session
	var err error
	switch {
	case s.rootPool != nil || s.webpki:
		// ADR-0001 webpki mode: verify the CA chain + SAN; no pinning.
		sess, err = transport.DialClientWebPKI(s.server, s.verificationName(), s.rootPool)
	case pins != nil:
		sess, err = transport.DialClientTOFU(s.server, "rhctl-server", s.insecure, pins)
	default:
		sess, err = transport.DialClient(s.server, "rhctl-server", s.insecure)
	}
	if err != nil {
		return err
	}
	defer sess.Close()

	ctrl, err := transport.ControlStream(sess, true)
	if err != nil {
		return err
	}
	conn := protocol.NewConn(ctrl)
	if err := conn.Send(protocol.Msg{Type: protocol.TypeHello, Token: s.token, Host: s.host, User: s.user}); err != nil {
		return err
	}
	s.mu.Lock()
	s.ctrl = ctrl
	s.hostSess = sess
	s.mu.Unlock()

	stop := make(chan struct{})
	go func() {
		<-sever
		sess.Close()
		close(stop)
	}()

	// Heartbeat: prove liveness so last_seen stays fresh while connected.
	// Uses the shared conn: protocol.Conn.Send does exactly one Write per
	// framed message and yamux stream writes are goroutine-safe, so a ping
	// interleaved with an Answer send cannot corrupt frames.
	go func() {
		ticker := time.NewTicker(heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if err := conn.Send(protocol.Msg{Type: protocol.TypePing}); err != nil {
					return // control loop will notice the dead link too
				}
			}
		}
	}()

	for {
		incoming, err := conn.Next()
		if err != nil {
			// Transport death or a protocol violation from the server: the
			// link is over either way. Tear down the yamux session so no
			// zombie UI state says connected.
			sess.Close()
			break
		}
		switch incoming.Type {
		case protocol.TypeAgentReq:
			s.mu.Lock()
			s.pending = append(s.pending, &Request{Session: incoming.Session, Agent: incoming.AgentID})
			if len(s.pending) > MaxPending {
				// Bounded queue: drop the oldest, and SAY so — the owner must
				// know consent information was elided (never silent drops).
				s.pending = s.pending[len(s.pending)-MaxPending:]
				s.overflow = true
			}
			s.mu.Unlock()
		case protocol.TypeEnd:
			sess.Close()
			<-stop
			return nil
		}
	}
	<-stop
	return nil
}

// Answer routes the owner's approve/deny decision for a session to the
// server. Deny leaves no stream open; Accept also opens this client's
// session stream and services it with an interactive PTY shell — that
// stream is the consented access.
func (s *State) Answer(session string, accept bool) error {
	s.mu.Lock()
	ctrl := s.ctrl
	var sess *yamux.Session
	if s.hostSess != nil {
		sess = s.hostSess
	}
	if ctrl != nil {
		for i, p := range s.pending {
			if p.Session == session {
				s.pending = append(s.pending[:i], s.pending[i+1:]...)
				// A fully drained queue means the elision story is over: the
				// owner has seen (and answered) everything currently held.
				if len(s.pending) == 0 {
					s.overflow = false
				}
				break
			}
		}
	}
	s.mu.Unlock()
	if ctrl == nil || sess == nil {
		return errors.New("not connected")
	}
	typ := protocol.TypeDeny
	if accept {
		typ = protocol.TypeAccept
	}
	if err := protocol.NewConn(ctrl).Send(protocol.Msg{Type: typ, Session: session}); err != nil {
		return err
	}
	if !accept {
		return nil
	}
	// Approved: open the session stream and hand it to a shell until the
	// shell exits or the stream dies. Must happen before the server's
	// splice window times out (10s).
	stream, err := sess.Open()
	if err != nil {
		return err
	}
	go shell.Run(stream, stream)
	return nil
}

// Disconnect severs the connection immediately.
func (s *State) Disconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.connected && s.sever != nil {
		close(s.sever)
	}
}

// Connected reports the current state for the UI.
func (s *State) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connected
}

// Pending returns the agent requests awaiting an answer, in arrival order.
func (s *State) Pending() []*Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*Request(nil), s.pending...)
}

// Overflow reports whether requests were dropped because the pending queue
// exceeded MaxPending. The flag stays set until the queue drains fully
// (every pending request answered), letting both UIs render a persistent
// "some requests were elided" marker rather than a transient flash.
func (s *State) Overflow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.overflow
}
