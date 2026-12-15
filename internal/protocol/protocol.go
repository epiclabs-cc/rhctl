// Package protocol defines the wire messages exchanged between rhctl client
// and server over the control stream of the yamux session.
package protocol

import "encoding/json"

// MsgType identifies a control-plane message. Sessions themselves are carried
// on dedicated yamux streams; these messages travel on the control stream.
type MsgType int

const (
	TypeHello    MsgType = iota // client announces itself (token, host info)
	TypeWelcome                 // server accepts the enrollment
	TypeReject                  // server refuses (bad token, revoked, disabled)
	TypeAgentReq                // agent wants a shell on this client
	TypeAccept                  // client approves the requested session
	TypeDeny                    // client refuses the requested session
	TypeEnd                     // client disabled the connection; sever everything
)

// Msg is one control-plane message.
type Msg struct {
	Type    MsgType `json:"type"`
	Host    string  `json:"host,omitempty"`     // TypeHello: hostname of the client machine
	User    string  `json:"user,omitempty"`     // TypeHello: username of the local user
	Token   string  `json:"token,omitempty"`    // TypeHello: enrollment token
	AgentID string  `json:"agent_id,omitempty"` // TypeAgentReq: who is asking
	Session string  `json:"session,omitempty"`  // session id for Accept/Deny/streams
	Reason  string  `json:"reason,omitempty"`   // Reject/Deny explanation
}

// Encode serialises a Msg as a single JSON line.
func (m Msg) Encode() ([]byte, error) { return json.Marshal(m) }

// Decode parses a JSON line into a Msg.
func Decode(b []byte) (Msg, error) {
	var m Msg
	err := json.Unmarshal(b, &m)
	return m, err
}
