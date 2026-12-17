// Package server implements the rhctl server's client-facing connection
// handler: enrollment verification, registration, and (in later tickets)
// agent brokering.
package server

import (
	"bufio"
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

// Handler processes one incoming connection. Its first control message
// decides the peer kind: a Hello (client with enrollment token) or an
// AgentAuth (support agent with credentials). Agent approval of sessions
// always comes from the client — the server never grants access on its own.
func Handler(st *store.Store, sess *yamux.Session) {
	ctrl, err := transport.ControlStream(sess, false)
	if err != nil {
		sess.Close()
		return
	}
	r := bufio.NewReader(ctrl)
	first, err := readMsg(r)
	if err != nil {
		sess.Close()
		return
	}
	switch first.Type {
	case protocol.TypeHello:
		handleClient(st, sess, ctrl, r, first)
	case protocol.TypeAgentAuth:
		handleAgent(st, sess, ctrl, r, first)
	default:
		sess.Close()
	}
}

// handleClient verifies the enrollment token, registers the client, then
// runs the client control loop.
func handleClient(st *store.Store, sess *yamux.Session, ctrl net.Conn, r *bufio.Reader, msg protocol.Msg) {
	hash := enroll.Hash(msg.Token)
	client, ok, err := st.LookupToken(hash)
	if err != nil || !ok {
		log.Printf("rejected hello: bad token host=%s user=%s", msg.Host, msg.User)
		reply(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "invalid or revoked token"})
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
	reply(ctrl, protocol.Msg{Type: protocol.TypeWelcome})

	// Control loop: log and wait. Agent brokering lands with the agent
	// side (follow-on ticket). The session ends when the client disconnects.
	buf := make([]byte, 4096)
	for {
		if _, err := ctrl.Read(buf); err != nil {
			break
		}
	}
	st.ClearPresence(client.ID)
	st.Audit("disconnect", client.ID, msg.Host)
	sess.Close()
}

// handleAgent verifies agent credentials and holds the authenticated
// session open for later requests (brokering lands in later tickets).
func handleAgent(st *store.Store, sess *yamux.Session, ctrl net.Conn, r *bufio.Reader, msg protocol.Msg) {
	agent, ok, err := st.LookupAgent(msg.AgentID)
	if err != nil {
		log.Printf("agent auth error: %v", err)
		reply(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "authentication unavailable"})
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
		reply(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "invalid agent credentials"})
		st.Audit("agent_reject", 0, msg.AgentID)
		sess.Close()
		return
	}
	log.Printf("agent authenticated: id=%d name=%s", agent.ID, agent.Name)
	if err := st.Audit("agent_connect", agent.ID, agent.Name); err != nil {
		log.Printf("audit: %v", err)
	}
	reply(ctrl, protocol.Msg{Type: protocol.TypeWelcome})

	// Authenticated agent control loop: answer list requests until the
	// agent disconnects. (Brokering lands in later tickets.)
	for {
		req, err := readMsg(r)
		if err != nil {
			break
		}
		if req.Type != protocol.TypeListReq {
			log.Printf("agent %s sent unexpected %v; ignoring", agent.Name, req.Type)
			continue
		}
		clients, err := st.OnlineClients()
		if err != nil {
			log.Printf("online clients: %v", err)
			continue
		}
		entries := make([]protocol.Entry, len(clients))
		for i, c := range clients {
			entries[i] = protocol.Entry{Host: c.Host, User: c.User, LastSeen: c.LastSeen.UTC().Format(time.RFC3339)}
		}
		reply(ctrl, protocol.Msg{Type: protocol.TypeList, Clients: entries})
	}
	st.Audit("agent_disconnect", agent.ID, agent.Name)
	sess.Close()
}

func readMsg(r *bufio.Reader) (protocol.Msg, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return protocol.Msg{}, err
	}
	return protocol.Decode([]byte(line))
}

// dummyHash is a valid bcrypt hash of "invalid"; used to equalize timing
// for unknown agents.
var dummyHash = func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("invalid"), bcrypt.DefaultCost)
	return h
}()

func reply(ctrl net.Conn, msg protocol.Msg) {
	line, err := msg.Encode()
	if err != nil {
		return
	}
	ctrl.Write(append(line, '\n'))
}
