package harness_test

import (
	"testing"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
)

// setupConsent wires a server, a connected client, and an authenticated
// agent, returning the client's enrolled id.
func setupConsent(t *testing.T) (*harness.Server, *harness.ClientConn, *harness.ClientConn, int64) {
	t.Helper()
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
	list := ag.ReadMsg()
	if list.Type != protocol.TypeList || len(list.Clients) != 1 {
		t.Fatalf("want one client in list, got %+v", list)
	}
	return srv, cl, ag, list.Clients[0].ID
}

// Ticket 05: client approves; the agent learns the session was accepted.
func TestConsentApproved(t *testing.T) {
	_, cl, ag, target := setupConsent(t)

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	if req.Type != protocol.TypeAgentReq || req.AgentID != "ada" || req.Session == "" {
		t.Fatalf("client: want forwarded AgentReq with session, got %+v", req)
	}

	cl.Answer(protocol.TypeAccept, req.Session)

	ans := ag.ReadMsg()
	if ans.Type != protocol.TypeAccept || ans.Session != req.Session {
		t.Fatalf("agent: want Accept for %s, got %+v", req.Session, ans)
	}
}

// Ticket 05: client denies; the agent learns the session was denied, with
// no stream opened (that is ticket 06, but nothing may leak here).
func TestConsentDenied(t *testing.T) {
	_, cl, ag, target := setupConsent(t)

	ag.ShellReq(target, "")
	req := cl.ReadMsg()

	cl.Answer(protocol.TypeDeny, req.Session)

	ans := ag.ReadMsg()
	if ans.Type != protocol.TypeDeny || ans.Session != req.Session {
		t.Fatalf("agent: want Deny for %s, got %+v", req.Session, ans)
	}
}

// Ticket 05: a request aimed at a non-connected client is denied outright
// without ever reaching a human.
func TestConsentUnknownTarget(t *testing.T) {
	_, _, ag, _ := setupConsent(t)

	ag.ShellReq(9999, "")
	ans := ag.ReadMsg()
	if ans.Type != protocol.TypeDeny {
		t.Fatalf("want Deny, got %+v", ans)
	}
}

// Ticket 05: two sessions to two distinct clients are tracked
// independently — each answer routes to its own request, in order. Session
// ids are server-owned; the server echoes whatever id it assigned.
func TestConsentIndependentSessions(t *testing.T) {
	srv, cl1, ag, target1 := setupConsent(t)
	token2 := srv.Enroll()
	cl2 := harness.DialClient(t, srv)
	cl2.Hello(token2, "host-b", "bob")
	cl2.ReadMsg()
	target2 := target1 + 1

	ag.ShellReq(target1, "")
	req1 := cl1.ReadMsg()
	if req1.Session == "" || req1.AgentID != "ada" {
		t.Fatalf("client 1: want forwarded request with server-assigned session, got %+v", req1)
	}

	ag.ShellReq(target2, "")
	req2 := cl2.ReadMsg()
	if req2.Session == "" || req2.Session == req1.Session {
		t.Fatalf("client 2: want a distinct server-assigned session, got %+v", req2)
	}

	cl2.Answer(protocol.TypeAccept, req2.Session)
	ans2 := ag.ReadMsg()
	if ans2.Type != protocol.TypeAccept || ans2.Session != req2.Session {
		t.Fatalf("agent: want Accept for %s, got %+v", req2.Session, ans2)
	}

	cl1.Answer(protocol.TypeDeny, req1.Session)
	ans1 := ag.ReadMsg()
	if ans1.Type != protocol.TypeDeny || ans1.Session != req1.Session {
		t.Fatalf("agent: want Deny for %s, got %+v", req1.Session, ans1)
	}
}
