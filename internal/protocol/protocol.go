// Package protocol defines the wire messages exchanged between rhctl client
// and server over the control stream of the yamux session.
package protocol

import "encoding/json"

// MsgType identifies a control-plane message. Sessions themselves are carried
// on dedicated yamux streams; these messages travel on the control stream.
type MsgType int

const (
	TypeHello     MsgType = iota // client announces itself (token, host info)
	TypeWelcome                  // server accepts the enrollment / agent auth
	TypeReject                   // server refuses (bad token, revoked, disabled, bad agent creds)
	TypeAgentAuth                // agent announces itself (name, secret) to become authenticated
	TypeAgentReq                 // agent wants a shell on this client
	TypeAccept                   // client approves the requested session
	TypeDeny                     // client refuses the requested session
	TypeEnd                      // client disabled the connection; sever everything
	TypeListReq                  // authenticated agent asks for the connected-client list
	TypeList                     // server answers with the client entries
	TypePing                     // client heartbeat; refreshes last_seen, no reply
)

// Msg is one control-plane message.
type Msg struct {
	Type    MsgType `json:"type"`
	Host    string  `json:"host,omitempty"`     // TypeHello: hostname of the client machine
	User    string  `json:"user,omitempty"`     // TypeHello: username of the local user
	Token   string  `json:"token,omitempty"`    // TypeHello: enrollment token
	AgentID string  `json:"agent_id,omitempty"` // TypeAgentAuth: agent name / TypeAgentReq: who is asking
	Secret  string  `json:"secret,omitempty"`   // TypeAgentAuth: agent secret
	Session string  `json:"session,omitempty"`  // session id for AgentReq/Accept/Deny/streams
	Target  int64   `json:"target,omitempty"`   // TypeAgentReq: client id the agent wants
	Reason  string  `json:"reason,omitempty"`   // Reject/Deny explanation
	Clients []Entry `json:"clients,omitempty"`  // TypeList: connected clients
}

// Entry is one connected client as reported in a TypeList message. ID is
// the client identifier agents use as Target in a shell request.
type Entry struct {
	ID       int64  `json:"id"`
	Host     string `json:"host"`
	User     string `json:"user"`
	LastSeen string `json:"last_seen"` // RFC 3339
}

// Encode serialises a Msg as a single JSON line.
func (m Msg) Encode() ([]byte, error) { return json.Marshal(m) }

// Decode parses a JSON line into a Msg.
func Decode(b []byte) (Msg, error) {
	var m Msg
	err := json.Unmarshal(b, &m)
	return m, err
}
