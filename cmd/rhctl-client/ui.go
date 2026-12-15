package main

import (
	"errors"
	"net/http"
	"sync"

	"rhctl/internal/protocol"
	"rhctl/internal/transport"
)

// uiState is the single source of truth the web UI renders and mutates.
// The connection exists only while connected is true: disable severs it
// immediately and unconditionally.
type uiState struct {
	mu        sync.Mutex
	server    string
	token     string
	insecure  bool
	connected bool
	sever     chan struct{} // closed to tear the connection down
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
	// Hello (carrying the enrollment token), then await agent requests /
	// end signals. v1 keeps this loop minimal: it terminates when the user
	// severs or the server drops us.
	msg := protocol.Msg{Type: protocol.TypeHello, Token: s.token, Host: hostname(), User: username()}
	line, err := msg.Encode()
	if err != nil {
		return err
	}
	if _, err := ctrl.Write(append(line, '\n')); err != nil {
		return err
	}

	stop := make(chan struct{})
	go func() {
		<-sever
		sess.Close()
		close(stop)
	}()
	<-stop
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
<form method="post" action="` + action + `"><button style="font-size:1.2em;padding:.5em 2em">` + button + `</button></form>
</body></html>`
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
	return http.ListenAndServe(addr, mux)
}
