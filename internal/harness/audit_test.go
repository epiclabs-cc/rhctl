package harness_test

// Ticket 22: audit completeness. The trail must record consent outcomes
// (the client's deny), auth-unavailable errors, duplicate-connection
// refusals, and answers to unknown/expired sessions — previously silent.

import (
	"strings"
	"testing"
	"time"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
	"rhctl/internal/store"
)

// auditEvents returns the event names recorded so far.
func auditEvents(t *testing.T, srv *harness.Server) []string {
	t.Helper()
	rows, err := srv.DB.RecentAudit(100)
	if err != nil {
		t.Fatalf("recent audit: %v", err)
	}
	var out []string
	for _, r := range rows {
		out = append(out, r.Event)
	}
	return out
}

func hasEvent(events []string, name string) bool {
	for _, e := range events {
		if e == name {
			return true
		}
	}
	return false
}

// TestAuditDeny: a client's denial is an audited consent outcome, tied to
// agent and session.
func TestAuditDeny(t *testing.T) {
	srv, cl, ag, target := setupConsent(t)

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	cl.Answer(protocol.TypeDeny, req.Session)
	ag.ReadMsg() // agent sees the deny

	deadline := time.Now().Add(3 * time.Second)
	for {
		events := auditEvents(t, srv)
		if hasEvent(events, "deny") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no deny audit; have %v", events)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestAuditDuplicateConnect: a second connection with the same enrollment
// token while the first is live is refused — and audited.
func TestAuditDuplicateConnect(t *testing.T) {
	srv := harness.StartServer(t)
	token := srv.Enroll()

	cl := harness.DialClient(t, srv)
	cl.Hello(token, "host-a", "alice")
	cl.ReadMsg() // Welcome

	dup := harness.DialClient(t, srv)
	dup.Hello(token, "host-a", "alice")
	// Two replies arrive: the routine Welcome (sent before the registry
	// check) and the duplicate rejection. The rejection is the last one.
	var last protocol.Msg
	for i := 0; i < 2; i++ {
		last = dup.ReadMsg()
	}
	if last.Type != protocol.TypeReject || last.Reason != "client already connected" {
		t.Fatalf("want duplicate Reject, got %+v", last)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		for _, e := range auditEvents(t, srv) {
			if e == "duplicate_connect" {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("no duplicate_connect audit")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestAuditExpiredAnswer: an answer naming a session the server never
// issued (or already consumed) is audited — it indicates confusion,
// a race, or an attacker probing the answer path.
func TestAuditExpiredAnswer(t *testing.T) {
	srv, cl, _, _ := setupConsent(t)

	cl.Answer(protocol.TypeAccept, "s-never-issued")

	deadline := time.Now().Add(3 * time.Second)
	for {
		rows, err := srv.DB.RecentAudit(100)
		if err != nil {
			t.Fatalf("recent audit: %v", err)
		}
		for _, r := range rows {
			if r.Event == "stale_answer" && strings.Contains(r.Detail, "s-never-issued") {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("no stale_answer audit")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestAuditAuthUnavailable: a store failure during agent auth is audited
// (event auth_unavailable) rather than vanishing into stderr.
func TestAuditAuthUnavailable(t *testing.T) {
	srv := harness.StartServer(t)
	srv.BreakAgents() // force LookupAgent to fail
	t.Cleanup(srv.FixAgents)

	c := harness.DialClient(t, srv)
	c.AgentAuth("ada", "whatever")
	if msg := c.ReadMsg(); msg.Type != protocol.TypeReject || msg.Reason != "authentication unavailable" {
		t.Fatalf("want auth-unavailable Reject, got %+v", msg)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		if hasEvent(auditEvents(t, srv), "auth_unavailable") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no auth_unavailable audit")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// silence the unused import when store usage shifts during implementation
var _ = store.AuditEntry{}
