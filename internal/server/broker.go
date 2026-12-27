package server

import (
	"fmt"
	"log"
	"net"
	"sync"

	"rhctl/internal/protocol"
	"rhctl/internal/store"
)

// registry tracks live peer connections: clients by enrolled id, agents by
// authenticated name. It exists so the two handlers can reach each other —
// an agent's request must find the target client's control stream, and the
// client's answer must find the requesting agent's.
type registry struct {
	mu      sync.Mutex
	clients map[int64]net.Conn  // client id -> control stream
	agents  map[string]net.Conn // agent name -> control stream
}

func newRegistry() *registry {
	return &registry{
		clients: make(map[int64]net.Conn),
		agents:  make(map[string]net.Conn),
	}
}

// addClient registers the live control stream for a client id, returning
// false if another live connection already holds it.
func (r *registry) addClient(id int64, ctrl net.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, live := r.clients[id]; live {
		return false
	}
	r.clients[id] = ctrl
	return true
}

// removeClient drops the registration only if it is still ours — a stale
// handler exiting must not delete a newer connection's entry.
func (r *registry) removeClient(id int64, ctrl net.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.clients[id] == ctrl {
		delete(r.clients, id)
	}
}

// addAgent registers the live control stream for an agent name, returning
// false if another live connection already holds it.
func (r *registry) addAgent(name string, ctrl net.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, live := r.agents[name]; live {
		return false
	}
	r.agents[name] = ctrl
	return true
}

// removeAgent drops the registration only if it is still ours.
func (r *registry) removeAgent(name string, ctrl net.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.agents[name] == ctrl {
		delete(r.agents, name)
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

// newID allocates a fresh session id and remembers which agent awaits it.
func (p *pendingSessions) newID(agentCtrl net.Conn) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next++
	id := fmt.Sprintf("s%d", p.next)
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

// replyOk writes a message and reports whether it landed.
func replyOk(ctrl net.Conn, msg protocol.Msg) bool {
	line, err := msg.Encode()
	if err != nil {
		return false
	}
	_, err = ctrl.Write(append(line, '\n'))
	return err == nil
}

func reply(ctrl net.Conn, msg protocol.Msg) {
	replyOk(ctrl, msg)
}

// broker routes a shell request from an authenticated agent to the target
// client's control stream. The server never grants access on its own: the
// session only materializes when the client answers Accept.
func broker(reg *registry, pend *pendingSessions, st *store.Store, agentName string, req protocol.Msg, agentCtrl net.Conn) {
	clientCtrl := reg.clientConn(req.Target)
	if clientCtrl == nil {
		reply(agentCtrl, protocol.Msg{Type: protocol.TypeDeny, Session: req.Session, Reason: "client not connected"})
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
		reply(agentCtrl, protocol.Msg{Type: protocol.TypeDeny, Session: session, Reason: "client unreachable"})
		return
	}
	log.Printf("brokered agent request: agent=%s target=%d session=%s", agentName, req.Target, session)
	st.Audit("agent_request", req.Target, agentName)
}

// deliverAnswer routes a control message for a pending session (the
// client's Accept/Deny) back to the requesting agent. Deny leaves no stream
// open — there is nothing to open.
func deliverAnswer(peers *Peers, msg protocol.Msg) {
	agentCtrl := peers.Pend.take(msg.Session)
	if agentCtrl == nil {
		log.Printf("answer for unknown session %s; dropping", msg.Session)
		return
	}
	answer := protocol.Msg{Type: msg.Type, Session: msg.Session}
	if msg.Type == protocol.TypeDeny && msg.Reason != "" {
		answer.Reason = msg.Reason
	}
	if !replyOk(agentCtrl, answer) {
		log.Printf("agent gone before answer for session %s", msg.Session)
	}
	log.Printf("delivered %v for session %s", msg.Type, msg.Session)
}
