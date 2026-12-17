package harness_test

import (
	"testing"
	"time"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
)

// Ticket 04: an authenticated agent requests the client list and sees the
// connected client with host, user, and seen-at.
func TestAgentSeesConnectedClient(t *testing.T) {
	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "secret"); err != nil {
		t.Fatalf("add agent: %v", err)
	}
	token := srv.Enroll()

	cl := harness.DialClient(t, srv)
	cl.Hello(token, "host-a", "alice")
	if msg := cl.ReadMsg(); msg.Type != protocol.TypeWelcome {
		t.Fatalf("client: want Welcome, got %+v", msg)
	}

	ag := harness.DialClient(t, srv)
	ag.AgentAuth("ada", "secret")
	if msg := ag.ReadMsg(); msg.Type != protocol.TypeWelcome {
		t.Fatalf("agent: want Welcome, got %+v", msg)
	}
	ag.ListReq()

	msg := ag.ReadMsg()
	if msg.Type != protocol.TypeList {
		t.Fatalf("want TypeList, got %+v", msg)
	}
	if len(msg.Clients) != 1 {
		t.Fatalf("want 1 client, got %+v", msg.Clients)
	}
	e := msg.Clients[0]
	if e.Host != "host-a" || e.User != "alice" || e.LastSeen == "" {
		t.Fatalf("want host-a/alice with seen-at, got %+v", e)
	}
}

// Ticket 04: a client that disconnects disappears from the list.
func TestAgentListDropsDisconnectedClient(t *testing.T) {
	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "secret"); err != nil {
		t.Fatalf("add agent: %v", err)
	}
	token := srv.Enroll()

	cl := harness.DialClient(t, srv)
	cl.Hello(token, "host-b", "bob")
	cl.ReadMsg()
	cl.Close()

	ag := harness.DialClient(t, srv)
	ag.AgentAuth("ada", "secret")
	ag.ReadMsg()

	// Poll until presence clearing (async on the server) has landed.
	deadline := time.Now().Add(2 * time.Second)
	for {
		ag.ListReq()
		msg := ag.ReadMsg()
		if msg.Type != protocol.TypeList {
			t.Fatalf("want TypeList, got %+v", msg)
		}
		if len(msg.Clients) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("disconnected client still listed: %+v", msg.Clients)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Ticket 04: an unauthenticated agent gets no client data — the server
// never replies with a list and the connection is refused outright.
func TestUnauthenticatedAgentGetsNoList(t *testing.T) {
	srv := harness.StartServer(t)
	token := srv.Enroll()

	cl := harness.DialClient(t, srv)
	cl.Hello(token, "host-c", "carol")
	cl.ReadMsg()

	bad := harness.DialClient(t, srv)
	bad.AgentAuth("nope", "nope")
	if msg := bad.ReadMsg(); msg.Type != protocol.TypeReject {
		t.Fatalf("want Reject, got %+v", msg)
	}

	// Asking anyway yields nothing: the session is already torn down.
	bad.ListReq()
	if _, err := bad.Ctrl.Read(make([]byte, 1)); err == nil {
		t.Fatalf("expected closed connection for unauthenticated agent")
	}
}
