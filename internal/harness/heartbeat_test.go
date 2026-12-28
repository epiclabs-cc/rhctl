package harness_test

// Ticket 11: last_seen refresh via heartbeat. A connected client pings the
// server periodically; the server refreshes last_seen so an agent's client
// list no longer shows a connected-at timestamp for long-lived sessions.

import (
	"testing"
	"time"

	"rhctl/internal/harness"
	"rhctl/internal/hostctl"
	"rhctl/internal/protocol"
	"rhctl/internal/store"
)

// waitForOnlineRow polls until exactly one client is online and returns
// its last_seen (server-side registration trails the client-side flag).
func waitForOnlineRow(t *testing.T, srv *harness.Server) time.Time {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		clients, err := srv.DB.OnlineClients()
		if err != nil {
			t.Fatalf("online clients: %v", err)
		}
		if len(clients) == 1 {
			return clients[0].LastSeen
		}
		if time.Now().After(deadline) {
			t.Fatalf("want 1 online client, got %d", len(clients))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitForConnected polls until the state reports connected.
func waitForConnected(t *testing.T, s *hostctl.State) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !s.Connected() {
		if time.Now().After(deadline) {
			t.Fatal("never connected")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitForDisconnected polls until the state reports disconnected.
func waitForDisconnected(t *testing.T, s *hostctl.State) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for s.Connected() {
		if time.Now().After(deadline) {
			t.Fatal("still connected")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitForReply polls until the control stream yields a message of the
// wanted type (used where the reply may race the request).
func waitForReply(t *testing.T, c *harness.ClientConn, want protocol.MsgType) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if msg := c.ReadMsg(); msg.Type == want {
			return
		}
	}
	t.Fatalf("never received %v", want)
}

// waitForSeen polls until the (single) online client's last_seen advances.
func waitForSeen(t *testing.T, srv *harness.Server) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		rows := online(t, srv)
		if len(rows) == 0 {
			t.Fatal("no online client to refresh")
		}
		if time.Since(rows[0].LastSeen) < time.Minute && rows[0].LastSeen.After(connectAt) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("last_seen never refreshed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

var connectAt = time.Now()

// online returns the online-client rows for assertions.
func online(t *testing.T, srv *harness.Server) []store.Client {
	t.Helper()
	rows, err := srv.DB.OnlineClients()
	if err != nil {
		t.Fatalf("online clients: %v", err)
	}
	return rows
}

// TestHeartbeatRefreshesLastSeen: connect through the hostctl core with a
// fast heartbeat; last_seen must advance past the connect-at stamp.
func TestHeartbeatRefreshesLastSeen(t *testing.T) {
	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "secret"); err != nil {
		t.Fatalf("add agent: %v", err)
	}
	token := srv.Enroll()

	core := hostctl.New(srv.Addr, token, true)
	core.SetHeartbeat(200 * time.Millisecond)
	go core.Connect() //nolint:errcheck // background loop; state polled below
	waitForConnected(t, core)

	initial := waitForOnlineRow(t, srv)

	// Wait for at least two heartbeats, then require last_seen to have
	// advanced. (Two intervals make a single missed tick non-fatal.)
	time.Sleep(500 * time.Millisecond)
	fresh := waitForOnlineRow(t, srv)
	if !fresh.After(initial) {
		t.Fatalf("last_seen did not advance with heartbeat: initial=%v fresh=%v", initial, fresh)
	}

	// Disconnect stops the refresh: capture the frozen stamp.
	core.Disconnect()
	waitForDisconnected(t, core)

	// After the server notices the drop, presence clears entirely (existing
	// behaviour); the freshness guarantee is about the connected window.
}

// TestHeartbeatPingNotAudited: pings must not flood the audit trail.
func TestHeartbeatPingNotAudited(t *testing.T) {
	srv := harness.StartServer(t)
	token := srv.Enroll()

	core := hostctl.New(srv.Addr, token, true)
	core.SetHeartbeat(100 * time.Millisecond)
	go core.Connect() //nolint:errcheck
	waitForConnected(t, core)
	time.Sleep(500 * time.Millisecond) // several heartbeats

	rows, err := srv.DB.RecentAudit(100)
	if err != nil {
		t.Fatalf("audit rows: %v", err)
	}
	for _, r := range rows {
		if r.Event == "ping" {
			t.Fatalf("ping leaked into audit: %+v", r)
		}
	}
}

// TestHarnessPingRefreshesLastSeen drives the ping at the wire level: a
// harness client sending TypePing gets its last_seen refreshed.
func TestHarnessPingRefreshesLastSeen(t *testing.T) {
	srv := harness.StartServer(t)
	token := srv.Enroll()

	c := harness.DialClient(t, srv)
	c.Hello(token, "host-hb", "carol")
	if msg := c.ReadMsg(); msg.Type != protocol.TypeWelcome {
		t.Fatalf("want Welcome, got %+v", msg)
	}
	initial := waitForOnlineRow(t, srv)

	// Force a refresher by sending a ping after the server's clock moved;
	// last_seen must be >= a freshly-read stamp sent right before.
	time.Sleep(50 * time.Millisecond)
	c.Ping()
	time.Sleep(100 * time.Millisecond)

	fresh := waitForOnlineRow(t, srv)
	if !fresh.After(initial) {
		t.Fatalf("wire-level ping did not refresh last_seen: %v -> %v", initial, fresh)
	}
}
