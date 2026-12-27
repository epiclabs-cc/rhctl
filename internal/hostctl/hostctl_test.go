package hostctl_test

// Ticket 12: the consent state machine (internal/hostctl) is the single
// core behind both UIs. These tests drive it against the real server over
// the wire, proving the extracted core preserves the web UI's behaviour —
// the TUI inherits correctness from here, not from its own tests.

import (
	"bufio"
	"strings"
	"testing"
	"time"

	"rhctl/internal/harness"
	"rhctl/internal/hostctl"
	"rhctl/internal/protocol"
)

// newCore wires a server + enrolled token + a hostctl.State pointed at it.
func newCore(t *testing.T) (*harness.Server, *hostctl.State, string) {
	t.Helper()
	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "secret"); err != nil {
		t.Fatalf("add agent: %v", err)
	}
	token := srv.Enroll()
	return srv, hostctl.New(srv.Addr, token, true), token
}

// waitForConnected polls until the state reports connected.
func waitForConnected(t *testing.T, s *hostctl.State) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !s.Connected() {
		if time.Now().After(deadline) {
			t.Fatal("state never became connected")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// agentDial authenticates an agent harness connection.
func agentDial(t *testing.T, srv *harness.Server) *harness.ClientConn {
	t.Helper()
	ag := harness.DialClient(t, srv)
	ag.AgentAuth("ada", "secret")
	if msg := ag.ReadMsg(); msg.Type != protocol.TypeWelcome {
		t.Fatalf("agent: want Welcome, got %+v", msg)
	}
	return ag
}

// requestShell has the agent request a shell of the (single) connected
// client and waits for it to surface in the core's Pending list.
func requestShell(t *testing.T, srv *harness.Server, core *hostctl.State) (*harness.ClientConn, *hostctl.Request) {
	t.Helper()
	ag := agentDial(t, srv)
	ag.ListReq()
	list := ag.ReadMsg()
	if list.Type != protocol.TypeList || len(list.Clients) != 1 {
		t.Fatalf("want one client, got %+v", list)
	}
	ag.ShellReq(list.Clients[0].ID, "")

	deadline := time.Now().Add(3 * time.Second)
	for {
		pending := core.Pending()
		if len(pending) > 0 {
			return ag, pending[0]
		}
		if time.Now().After(deadline) {
			t.Fatal("request never surfaced in Pending")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestCoreConnectRequestApprove exercises the full consent path through
// the extracted core: connect, receive a request in Pending, approve, and
// the agent gets a working shell.
func TestCoreConnectRequestApprove(t *testing.T) {
	srv, core, _ := newCore(t)
	go core.Connect() //nolint:errcheck // background loop; state polled below
	waitForConnected(t, core)

	ag, req := requestShell(t, srv, core)
	if req.Agent != "ada" {
		t.Fatalf("request from %q, want ada", req.Agent)
	}

	// Approve through the core — the exact call a TUI keypress makes.
	if err := core.Answer(req.Session, true); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if ans := ag.ReadMsg(); ans.Type != protocol.TypeAccept || ans.Session != req.Session {
		t.Fatalf("agent: want Accept, got %+v", ans)
	}

	// The shell the core opened must answer commands.
	astream := ag.OpenStream()
	reader := bufio.NewReader(astream)
	astream.Write([]byte("echo core-$$; exit\r\n"))
	deadline := time.Now().Add(5 * time.Second)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("shell output: %v", err)
		}
		if strings.Contains(line, "core-") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no shell echo through core-approved session")
		}
	}
}

// TestCoreDenyRejectsAgent: deny through the core and the agent learns so.
func TestCoreDenyRejectsAgent(t *testing.T) {
	srv, core, _ := newCore(t)
	go core.Connect() //nolint:errcheck
	waitForConnected(t, core)

	ag, req := requestShell(t, srv, core)

	if err := core.Answer(req.Session, false); err != nil {
		t.Fatalf("deny: %v", err)
	}
	if ans := ag.ReadMsg(); ans.Type != protocol.TypeDeny || ans.Session != req.Session {
		t.Fatalf("agent: want Deny, got %+v", ans)
	}
	// Pending cleared after the decision.
	if len(core.Pending()) != 0 {
		t.Fatalf("pending not cleared: %+v", core.Pending())
	}
}

// TestCoreDisconnectSeversImmediately: the owner's disconnect kills the
// whole session even mid-shell — the agent's stream dies.
func TestCoreDisconnectSeversImmediately(t *testing.T) {
	srv, core, _ := newCore(t)
	go core.Connect() //nolint:errcheck
	waitForConnected(t, core)

	ag, req := requestShell(t, srv, core)
	if err := core.Answer(req.Session, true); err != nil {
		t.Fatalf("approve: %v", err)
	}

	astream := ag.OpenStream()
	astream.Write([]byte("sleep 30\r\n"))
	time.Sleep(200 * time.Millisecond)

	core.Disconnect()

	astream.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		if _, err := astream.Read(make([]byte, 1024)); err != nil {
			break
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for core.Connected() {
		if time.Now().After(deadline) {
			t.Fatal("still connected after disconnect")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
