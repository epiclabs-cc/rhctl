package harness_test

// Ticket 20: connection deadlines. An unauthenticated peer must be reaped
// after a bounded grace period instead of holding a goroutine + socket
// forever, and an authenticated client that stops heartbeating must be
// reaped after its ping budget lapses — while a healthy heartbeating
// client survives comfortably past one missed beat.

import (
	"testing"
	"time"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
	"rhctl/internal/server"
)

// interval is the test heartbeat interval used with deadline tests.
const interval = 100 * time.Millisecond

// TestUnauthenticatedPeerReaped: a yamux session that connects but never
// sends a first message must not hold a connection indefinitely. Observable
// outcome: after the auth grace period (plus margin), the session is dead —
// writing through its control stream errors.
func TestUnauthenticatedPeerReaped(t *testing.T) {
	server.SetDeadlines(interval, 5*interval)
	t.Cleanup(func() { server.SetDeadlines(0, 0) })

	srv := harness.StartServer(t)
	c := harness.DialClient(t, srv) // connected at TLS/yamux level, silent at protocol level

	time.Sleep(2 * interval)
	if err := c.PingErr(); err == nil {
		t.Fatal("silent peer still holding an open session after auth grace period")
	}
}

// TestAuthenticatedClientSurvivesBudget: an authenticated client that
// heartbeats more slowly than one ping interval must NOT be reaped —
// the reap threshold is several intervals, so jitter cannot evict.
func TestAuthenticatedClientSurvivesBudget(t *testing.T) {
	server.SetDeadlines(interval, 5*interval)
	t.Cleanup(func() { server.SetDeadlines(0, 0) })

	srv := harness.StartServer(t)
	token := srv.Enroll()
	c := harness.DialClient(t, srv)
	c.Hello(token, "host", "user")
	waitForReply(t, c, protocol.TypeWelcome)

	// Stay silent far longer than one heartbeat interval but well inside
	// the reap budget, then prove the session is still alive.
	time.Sleep(2 * interval)
	c.Ping()
	waitForSeen(t, srv)
	if err := c.PingErr(); err != nil {
		t.Fatalf("healthy client reaped prematurely: %v", err)
	}
}

// TestSilentAuthenticatedClientReaped: an authenticated client that never
// pings again must eventually be reaped; its presence disappears.
func TestSilentAuthenticatedClientReaped(t *testing.T) {
	server.SetDeadlines(interval, 5*interval)
	t.Cleanup(func() { server.SetDeadlines(0, 0) })

	srv := harness.StartServer(t)
	token := srv.Enroll()
	c := harness.DialClient(t, srv)
	c.Hello(token, "host", "user")
	waitForReply(t, c, protocol.TypeWelcome)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(online(t, srv)) == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("silent client still registered after ping budget")
}
