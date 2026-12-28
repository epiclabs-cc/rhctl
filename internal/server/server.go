// Package server implements the rhctl server's client-facing connection
// handler: enrollment verification, registration, and (in later tickets)
// agent brokering.
package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log"
	"math/big"
	"net"
	"time"

	"rhctl/internal/enroll"
	"rhctl/internal/protocol"
	"rhctl/internal/store"
	"rhctl/internal/transport"

	"github.com/hashicorp/yamux"
	"golang.org/x/crypto/bcrypt"
)

// BuildCert creates a self-signed TLS certificate with the given validity
// window. Both the server binary (long-lived) and the test harness
// (short-lived) use this one builder.
func BuildCert(lifetime time.Duration) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "rhctl-server"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(lifetime),
		DNSNames:     []string{"rhctl-server"},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

// SelfSignedCert generates an ephemeral one-year TLS certificate. A stable,
// operator-supplied certificate is a follow-up; this is sufficient for
// token-authenticated v1 links.
func SelfSignedCert() (tls.Certificate, error) {
	return BuildCert(365 * 24 * time.Hour)
}

// Peers is the shared connection registry threaded through all handlers.
// It exists so an agent's request can reach the target client and the
// client's answer can reach the requesting agent.
type Peers struct {
	Reg  *registry
	Pend *pendingSessions
}

// NewPeers creates the shared peer state for one running server.
func NewPeers() *Peers {
	return &Peers{Reg: newRegistry(), Pend: newPendingSessions()}
}

// AuthGrace bounds how long a freshly accepted session may sit without
// sending its first message (Hello or AgentAuth). Keeps an unauthenticated
// peer from holding a goroutine + socket forever.
const AuthGrace = 30 * time.Second

// PingBudget bounds how long an authenticated client may stay silent. The
// client heartbeats every 30s (defaultHeartbeat); the budget spans several
// intervals so jitter and short stalls never evict a healthy client.
const PingBudget = 5 * time.Minute

// Testing knobs: tests shorten the deadlines without changing behavior.
// Zero means "use the production constants".
var (
	testAuthGrace  time.Duration
	testPingBudget time.Duration
)

// authGrace reports the effective auth-grace duration.
func authGrace() time.Duration {
	if testAuthGrace != 0 {
		return testAuthGrace
	}
	return AuthGrace
}

// pingBudget reports the effective ping-budget duration.
func pingBudget() time.Duration {
	if testPingBudget != 0 {
		return testPingBudget
	}
	return PingBudget
}

// LookupAgent is the strategy the server uses to resolve agent names;
// nil means the direct store lookup. Tests swap it to inject store
// failures (auth-unavailable path).
var LookupAgent func(st *store.Store, name string) (store.Agent, bool, error)

// lookupAgent resolves an agent via the swappable strategy, defaulting
// to the store's direct lookup when no override is installed.
func lookupAgent(st *store.Store, name string) (store.Agent, bool, error) {
	if LookupAgent != nil {
		return LookupAgent(st, name)
	}
	return st.LookupAgent(name)
}

// SetDeadlines overrides both deadlines (tests only; zero restores defaults).
func SetDeadlines(authGrace, pingBudget time.Duration) {
	testAuthGrace, testPingBudget = authGrace, pingBudget
}

// Handler processes one incoming connection. Its first control message
// decides the peer kind: a Hello (client with enrollment token) or an
// AgentAuth (support agent with credentials). Agent approval of sessions
// always comes from the client — the server never grants access on its own.
func Handler(peers *Peers, st *store.Store, sess *yamux.Session) {
	ctrl, err := transport.ControlStream(sess, false)
	if err != nil {
		sess.Close()
		return
	}
	_ = ctrl.SetDeadline(time.Now().Add(authGrace()))
	conn := protocol.NewConn(ctrl)
	first, err := conn.Next()
	if err != nil {
		sess.Close()
		return
	}
	switch first.Type {
	case protocol.TypeHello:
		handleClient(peers, st, sess, ctrl, conn, first)
	case protocol.TypeAgentAuth:
		handleAgent(peers, st, sess, ctrl, conn, first)
	default:
		sess.Close()
	}
}

// handleClient verifies the enrollment token, registers the client, then
// runs the client control loop.
func handleClient(peers *Peers, st *store.Store, sess *yamux.Session, ctrl net.Conn, conn *protocol.Conn, msg protocol.Msg) {
	hash := enroll.Hash(msg.Token)
	client, ok, err := st.LookupToken(hash)
	if err != nil || !ok {
		log.Printf("rejected hello: bad token host=%s user=%s", msg.Host, msg.User)
		replyOk(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "invalid or revoked token"})
		st.Audit("reject", 0, msg.Host+"/"+msg.User)
		sess.Close()
		return
	}
	if err := st.TouchClient(client.ID, msg.Host, msg.User); err != nil {
		log.Printf("touch client: %v", err)
	}
	log.Printf("client hello: id=%d host=%s user=%s", client.ID, msg.Host, msg.User)
	if err := st.Audit("connect", client.ID, msg.Host+"/"+msg.User); err != nil {
		log.Printf("audit: %v", err)
	}
	replyOk(ctrl, protocol.Msg{Type: protocol.TypeWelcome})
	if !peers.Reg.addClient(client.ID, ctrl, sess) {
		log.Printf("duplicate client connection: id=%d; refusing", client.ID)
		replyOk(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "client already connected"})
		st.Audit("duplicate_connect", client.ID, msg.Host+"/"+msg.User)
		sess.Close()
		return
	}
	defer peers.Reg.removeClient(client.ID, ctrl)

	// Authenticated: relax the auth grace to the ping budget. The client
	// heartbeats every defaultHeartbeat; a conn silent for a full budget
	// is dead (NAT gone, host asleep, hostile socket) and must be reaped.
	_ = ctrl.SetDeadline(time.Now().Add(pingBudget()))

	// Control loop: answer agent-request messages and wait until the
	// client disconnects.
	for {
		req, err := conn.Next()
		if err != nil {
			break
		}
		// Every message proves liveness: slide the reap deadline forward.
		_ = ctrl.SetDeadline(time.Now().Add(pingBudget()))
		switch req.Type {
		case protocol.TypeAccept, protocol.TypeDeny:
			deliverAnswer(peers, st, client.ID, req)
		case protocol.TypePing:
			// Heartbeat: liveness bookkeeping only — refresh last_seen;
			// deliberately not audited (ping traffic would drown the trail).
			if err := st.TouchSeen(client.ID); err != nil {
				log.Printf("touch seen: %v", err)
			}
		}
	}
	st.ClearPresence(client.ID)
	st.Audit("disconnect", client.ID, msg.Host)
	sess.Close()
}

// handleAgent verifies agent credentials and holds the authenticated
// session open for later requests: client list and shell requests.
func handleAgent(peers *Peers, st *store.Store, sess *yamux.Session, ctrl net.Conn, conn *protocol.Conn, msg protocol.Msg) {
	source := sourceOf(ctrl)
	if wait := sharedLimiter.throttle(source); wait > 0 {
		log.Printf("throttled agent auth from %s: %v remaining", source, wait)
		replyOk(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "too many failed attempts; try later"})
		sess.Close()
		return
	}
	agent, ok, err := lookupAgent(st, msg.AgentID)
	if err != nil {
		log.Printf("agent auth error: %v", err)
		replyOk(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "authentication unavailable"})
		st.Audit("auth_unavailable", 0, msg.AgentID+": "+err.Error())
		sess.Close()
		return
	}
	if !ok {
		// Burn a bcrypt comparison against a dummy hash so unknown agents
		// and wrong-password agents take comparable time.
		bcrypt.CompareHashAndPassword(dummyHash, []byte(msg.Secret))
	}
	if !ok || bcrypt.CompareHashAndPassword(agent.SecretHash, []byte(msg.Secret)) != nil {
		log.Printf("rejected agent auth: name=%s", msg.AgentID)
		sharedLimiter.recordFailure(source)
		replyOk(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "invalid agent credentials"})
		st.Audit("agent_reject", 0, msg.AgentID)
		sess.Close()
		return
	}
	log.Printf("agent authenticated: id=%d name=%s", agent.ID, agent.Name)
	sharedLimiter.recordSuccess(source)
	if err := st.Audit("agent_connect", agent.ID, agent.Name); err != nil {
		log.Printf("audit: %v", err)
	}
	replyOk(ctrl, protocol.Msg{Type: protocol.TypeWelcome})
	if !peers.Reg.addAgent(agent.Name, ctrl, sess) {
		log.Printf("duplicate agent connection: name=%s; refusing", agent.Name)
		replyOk(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "agent already connected"})
		sess.Close()
		return
	}
	defer peers.Reg.removeAgent(agent.Name, ctrl)

	// Authenticated: relax the auth grace to the ping budget. Agents have
	// no heartbeat yet, but every control message slides the deadline; the
	// budget bounds how long a vanished agent holds its goroutine.
	_ = ctrl.SetDeadline(time.Now().Add(pingBudget()))

	// Authenticated agent control loop: answer list requests and broker
	// shell requests to the target client's control stream until the agent
	// disconnects.
	for {
		req, err := conn.Next()
		if err != nil {
			break
		}
		switch req.Type {
		case protocol.TypeListReq:
			sendClientList(st, ctrl)
		case protocol.TypeAgentReq:
			broker(peers.Reg, peers.Pend, st, agent.Name, req, ctrl)
		default:
			log.Printf("agent %s sent unexpected %v; ignoring", agent.Name, req.Type)
		}
		_ = ctrl.SetDeadline(time.Now().Add(pingBudget()))
	}
	st.Audit("agent_disconnect", agent.ID, agent.Name)
	sess.Close()
}

// sendClientList answers an authenticated agent's list request.
func sendClientList(st *store.Store, ctrl net.Conn) {
	clients, err := st.OnlineClients()
	if err != nil {
		log.Printf("online clients: %v", err)
		return
	}
	entries := make([]protocol.Entry, len(clients))
	for i, c := range clients {
		entries[i] = protocol.Entry{ID: c.ID, Host: c.Host, User: c.User, LastSeen: c.LastSeen.UTC().Format(time.RFC3339)}
	}
	replyOk(ctrl, protocol.Msg{Type: protocol.TypeList, Clients: entries})
}

// dummyHash is a valid bcrypt hash of "invalid"; used to equalize timing
// for unknown agents.
var dummyHash = func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("invalid"), bcrypt.DefaultCost)
	return h
}()
