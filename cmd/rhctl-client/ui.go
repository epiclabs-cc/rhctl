package main

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"

	"rhctl/internal/protocol"
	"rhctl/internal/shell"
	"rhctl/internal/transport"

	"github.com/hashicorp/yamux"
)

// pendingRequest is one agent asking for a shell.
type pendingRequest struct {
	Session string
	Agent   string
}

// uiState is the single source of truth the web UI renders and mutates.
// The connection exists only while connected is true: disable severs it
// immediately and unconditionally.
type uiState struct {
	mu        sync.Mutex
	server    string
	token     string
	insecure  bool
	connected bool
	pending   []*pendingRequest // agents awaiting an answer, in arrival order
	ctrl      net.Conn          // live control stream; nil when disconnected
	hostSess  *yamux.Session    // the live yamux session; nil when disconnected
	sever     chan struct{}     // closed to tear the connection down
}

func newUIState(server, token string, insecure bool) *uiState {
	return &uiState{server: server, token: token, insecure: insecure}
}

// Connect dials the server and runs the control loop until severed.
func (s *uiState) Connect() error {
	s.mu.Lock()
	if s.connected {
		s.mu.Unlock()
		return errors.New("already connected")
	}
	s.sever = make(chan struct{})
	sever := s.sever
	s.connected = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.connected = false
		s.pending = nil
		s.ctrl = nil
		s.hostSess = nil
		s.mu.Unlock()
	}()

	sess, err := transport.DialClient(s.server, "rhctl-server", s.insecure)
	if err != nil {
		return err
	}
	defer sess.Close()

	ctrl, err := transport.ControlStream(sess, true)
	if err != nil {
		return err
	}
	// Hello (carrying the enrollment token), then serve agent requests:
	// surface each in the web UI, route the user's answer back. The loop
	// terminates when the user severs or the server drops us.
	msg := protocol.Msg{Type: protocol.TypeHello, Token: s.token, Host: hostname(), User: username()}
	line, err := msg.Encode()
	if err != nil {
		return err
	}
	if _, err := ctrl.Write(append(line, '\n')); err != nil {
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

	r := bufio.NewReader(ctrl)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			break
		}
		incoming, err := protocol.Decode([]byte(line))
		if err != nil {
			continue
		}
		switch incoming.Type {
		case protocol.TypeAgentReq:
			s.mu.Lock()
			s.pending = append(s.pending, &pendingRequest{Session: incoming.Session, Agent: incoming.AgentID})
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

// Answer routes the user's approve/deny decision for a session to the
// server. Deny leaves no stream open; Accept also opens this client's
// session stream and services it with an interactive PTY shell — that
// stream is the consented access.
func (s *uiState) Answer(session string, accept bool) error {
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
	line, err := protocol.Msg{Type: typ, Session: session}.Encode()
	if err != nil {
		return err
	}
	if _, err = ctrl.Write(append(line, '\n')); err != nil {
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
func (s *uiState) Disconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.connected && s.sever != nil {
		close(s.sever)
	}
}

// Connected reports the current state for the UI.
func (s *uiState) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connected
}

// Pending returns the agent requests awaiting an answer, in arrival order.
func (s *uiState) Pending() []*pendingRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*pendingRequest(nil), s.pending...)
}

// htmlEscape escapes a string for safe interpolation into HTML text and
// attribute values. Agent-controlled data (names, session ids) passes
// through here before reaching the page.
func htmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&#34;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func serveUI(addr string, s *uiState) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		status := "disconnected"
		button := "Connect"
		action := "/connect"
		if s.Connected() {
			status = "connected"
			button = "Disconnect"
			action = "/disconnect"
		}
		// Note: no external assets; rendered inline on purpose.
		html := `<!doctype html><html><body style="font-family:sans-serif;text-align:center;margin-top:10vh">
<h1>rhctl</h1><p>Connection status: ` + status + `</p>
<form method="post" action="` + action + `"><button style="font-size:1.2em;padding:.5em 2em">` + button + `</button></form>`
		if reqs := s.Pending(); len(reqs) > 0 {
			for _, p := range reqs {
				agent, session := htmlEscape(p.Agent), htmlEscape(p.Session)
				html += `<p><b>Support agent ` + agent + ` requests a shell.</b></p>
<form method="post" action="/answer" style="display:inline"><input type="hidden" name="session" value="` + session + `"><input type="hidden" name="decision" value="accept"><button style="font-size:1.2em;padding:.5em 2em;color:green">Approve</button></form>
<form method="post" action="/answer" style="display:inline"><input type="hidden" name="session" value="` + session + `"><input type="hidden" name="decision" value="deny"><button style="font-size:1.2em;padding:.5em 2em;color:red">Deny</button></form>`
			}
		}
		html += `</body></html>`
		w.Write([]byte(html))
	})
	mux.HandleFunc("/connect", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		go s.Connect() // non-blocking; UI reflects state on next render
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/disconnect", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		s.Disconnect()
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/answer", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if err := s.Answer(r.FormValue("session"), r.FormValue("decision") == "accept"); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	return http.ListenAndServe(addr, mux)
}
