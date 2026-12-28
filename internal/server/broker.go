package server

import (
	crypto_rand "crypto/rand"
	"encoding/base64"
	"io"
	"log"
	"net"
	"sync"
	"time"

	"rhctl/internal/protocol"
	"rhctl/internal/store"

	"github.com/hashicorp/yamux"
)

// registry tracks live peer connections: clients by enrolled id, agents by
// authenticated name. It exists so the two handlers can reach each other —
// an agent's request must find the target client's control stream, and the
// client's answer must find the requesting agent's. Yamux sessions are kept
// too: session streams (shells) are opened on them after consent.
type registry struct {
	mu         sync.Mutex
	clients    map[int64]net.Conn // client id -> control stream
	clientSess map[int64]*yamux.Session
	agents     map[string]net.Conn // agent name -> control stream
	agentSess  map[string]*yamux.Session
}

func newRegistry() *registry {
	return &registry{
		clients:    make(map[int64]net.Conn),
		clientSess: make(map[int64]*yamux.Session),
		agents:     make(map[string]net.Conn),
		agentSess:  make(map[string]*yamux.Session),
	}
}

// addClient registers the live control stream for a client id, returning
// false if another live connection already holds it.
func (r *registry) addClient(id int64, ctrl net.Conn, sess *yamux.Session) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, live := r.clients[id]; live {
		return false
	}
	r.clients[id] = ctrl
	r.clientSess[id] = sess
	return true
}

// removeClient drops the registration only if it is still ours — a stale
// handler exiting must not delete a newer connection's entry.
func (r *registry) removeClient(id int64, ctrl net.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.clients[id] == ctrl {
		delete(r.clients, id)
		delete(r.clientSess, id)
	}
}

// addAgent registers the live control stream for an agent name, returning
// false if another live connection already holds it.
func (r *registry) addAgent(name string, ctrl net.Conn, sess *yamux.Session) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, live := r.agents[name]; live {
		return false
	}
	r.agents[name] = ctrl
	r.agentSess[name] = sess
	return true
}

// removeAgent drops the registration only if it is still ours.
func (r *registry) removeAgent(name string, ctrl net.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.agents[name] == ctrl {
		delete(r.agents, name)
		delete(r.agentSess, name)
	}
}

func (r *registry) clientConn(id int64) net.Conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.clients[id]
}

func (r *registry) agentConn(name string) net.Conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.agents[name]
}

// agentSession returns the yamux session carrying an agent's streams.
func (r *registry) agentSession(ctrl net.Conn) *yamux.Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	for name, conn := range r.agents {
		if conn == ctrl {
			return r.agentSess[name]
		}
	}
	return nil
}

// agentName returns the authenticated agent name owning a control stream.
func (r *registry) agentName(ctrl net.Conn) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for name, conn := range r.agents {
		if conn == ctrl {
			return name
		}
	}
	return ""
}

// clientSession returns the yamux session carrying a client's streams.
func (r *registry) clientSession(id int64) *yamux.Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.clientSess[id]
}

// pendingSessions maps session ids to the agent connection awaiting the
// client's answer.
type pendingSessions struct {
	mu   sync.Mutex
	next int
	byID map[string]net.Conn
}

func newPendingSessions() *pendingSessions {
	return &pendingSessions{byID: make(map[string]net.Conn)}
}

// newID allocates a cryptographically random session id and remembers
// which agent awaits it. Randomness matters: a hostile client that guesses
// another session's id must not be able to complete or hijack it.
func (p *pendingSessions) newID(agentCtrl net.Conn) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var id string
	for {
		b := make([]byte, 12)
		crypto_rand.Read(b)
		id = "s-" + base64.RawURLEncoding.EncodeToString(b)
		if _, taken := p.byID[id]; !taken {
			break
		}
	}
	p.byID[id] = agentCtrl
	return id
}

func (p *pendingSessions) take(id string) net.Conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	conn := p.byID[id]
	delete(p.byID, id)
	return conn
}

// agentNameOf finds the authenticated agent name behind a control stream.
func agentNameOf(peers *Peers, agentCtrl net.Conn) string {
	return peers.Reg.agentName(agentCtrl)
}

// replyOk writes a framed message and reports whether it landed. It is a
// thin wrapper over protocol.Writer so framing stays in one place; the
// write-only Conn shares the stream with the recipient's read loop, which
// is safe because Conn never buffers writes.
func replyOk(ctrl net.Conn, msg protocol.Msg) bool {
	return protocol.Writer(ctrl).Send(msg) == nil
}

// broker routes a shell request from an authenticated agent to the target
// client's control stream. The server never grants access on its own: the
// session only materializes when the client answers Accept.
func broker(reg *registry, pend *pendingSessions, st *store.Store, agentName string, req protocol.Msg, agentCtrl net.Conn) {
	clientCtrl := reg.clientConn(req.Target)
	if clientCtrl == nil {
		replyOk(agentCtrl, protocol.Msg{Type: protocol.TypeDeny, Session: req.Session, Reason: "client not connected"})
		return
	}
	// The server owns session ids. Agent-supplied ids are not honored:
	// they would let one agent pre-register or collide with another's
	// session and route answers to the wrong agent.
	session := pend.newID(agentCtrl)
	forward := protocol.Msg{
		Type:    protocol.TypeAgentReq,
		AgentID: agentName,
		Session: session,
	}
	if !replyOk(clientCtrl, forward) {
		pend.take(session)
		replyOk(agentCtrl, protocol.Msg{Type: protocol.TypeDeny, Session: session, Reason: "client unreachable"})
		return
	}
	log.Printf("brokered agent request: agent=%s target=%d session=%s", agentName, req.Target, session)
	st.Audit("agent_request", req.Target, agentName)
}

// deliverAnswer routes a control message for a pending session (the
// client's Accept/Deny) back to the requesting agent. On Accept, the two
// sides are told which session is live and the server starts waiting for
// both session streams to splice them. Deny leaves no stream open — there
// is nothing to open.
func deliverAnswer(peers *Peers, st *store.Store, clientID int64, msg protocol.Msg) {
	agentCtrl := peers.Pend.take(msg.Session)
	if agentCtrl == nil {
		log.Printf("answer for unknown session %s; dropping", msg.Session)
		st.Audit("stale_answer", clientID, "session="+msg.Session)
		return
	}
	if msg.Type != protocol.TypeAccept {
		answer := protocol.Msg{Type: msg.Type, Session: msg.Session}
		if msg.Type == protocol.TypeDeny && msg.Reason != "" {
			answer.Reason = msg.Reason
		}
		if !replyOk(agentCtrl, answer) {
			log.Printf("agent gone before answer for session %s", msg.Session)
		}
		if msg.Type == protocol.TypeDeny {
			// Deny is a consent outcome — exactly what the audit trail exists
			// to show. Reason rides along when the client supplied one.
			detail := "agent=" + agentNameOf(peers, agentCtrl) + " session=" + msg.Session
			if msg.Reason != "" {
				detail += " reason=" + msg.Reason
			}
			st.Audit("deny", clientID, detail)
		}
		log.Printf("delivered %v for session %s", msg.Type, msg.Session)
		return
	}
	// Accepted: the agent gets the confirmation, both sides know the
	// session id, and the splice begins when their streams arrive.
	if !replyOk(agentCtrl, protocol.Msg{Type: protocol.TypeAccept, Session: msg.Session}) {
		log.Printf("agent gone before accept for session %s", msg.Session)
		return
	}
	agentSess := peers.Reg.agentSession(agentCtrl)
	clientSess := peers.Reg.clientSession(clientID)
	if agentSess == nil || clientSess == nil {
		log.Printf("cannot splice session %s: missing yamux session", msg.Session)
		return
	}
	st.Audit("agent_open", clientID, "agent="+agentNameOf(peers, agentCtrl)+" session="+msg.Session)
	go splice(st, clientID, msg.Session, agentSess, clientSess)
	log.Printf("session %s approved; splicing agent and client streams", msg.Session)
}

// splice waits for one session stream from each side (the first stream each
// opens after consent) and bridges them until either side closes. Streams
// must arrive within streamWait; when it ends, the session is closed and
// audited.
const streamWait = 10 * time.Second

func splice(st *store.Store, clientID int64, session string, agentSess, clientSess *yamux.Session) {
	type accepted struct {
		stream net.Conn
		err    error
	}
	agentCh := make(chan accepted, 1)
	clientCh := make(chan accepted, 1)
	go func() {
		s, err := agentSess.Accept()
		agentCh <- accepted{s, err}
	}()
	go func() {
		s, err := clientSess.Accept()
		clientCh <- accepted{s, err}
	}()
	timer := time.NewTimer(streamWait)
	defer timer.Stop()
	var agentStream, clientStream net.Conn
	for agentStream == nil || clientStream == nil {
		select {
		case a := <-agentCh:
			agentStream = a.stream
		case c := <-clientCh:
			clientStream = c.stream
		case <-timer.C:
			log.Printf("session %s: streams not opened within %v; aborting", session, streamWait)
			st.Audit("session_end", clientID, "session="+session+" reason=incomplete")
			if agentStream != nil {
				agentStream.Close()
			}
			if clientStream != nil {
				clientStream.Close()
			}
			return
		}
	}
	if agentStream == nil || clientStream == nil { // defensive; can't happen
		return
	}
	log.Printf("session %s spliced: piping agent <-> client shell", session)
	done := make(chan struct{}, 2)
	go func() {
		io.Copy(agentStream, clientStream)
		done <- struct{}{}
	}()
	go func() {
		io.Copy(clientStream, agentStream)
		done <- struct{}{}
	}()
	<-done // one direction ended; kill both
	agentStream.Close()
	clientStream.Close()
	// Why it ended: if the client's yamux session is gone, the client
	// severed (UI disconnect, process death, network loss) — all the
	// same guarantee from the owner's point of view. If the client is
	// alive it was the agent side or the shell itself ending; distinguish
	// by who closed first (we observe only the survivor, so both-dead
	// cases honestly report the client as the severer — it always is,
	// since a shell exit never kills the client session).
	reason := "shell_exit"
	switch {
	case clientSess.IsClosed():
		reason = "client_severed"
	case agentSess.IsClosed():
		reason = "agent_left"
	}
	st.Audit("session_end", clientID, "session="+session+" reason="+reason)
	log.Printf("session %s ended (%s)", session, reason)
}
