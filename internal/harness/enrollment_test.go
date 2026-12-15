package harness_test

import (
	"testing"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
	"rhctl/internal/store"
)

// Ticket 01: a client presenting a valid enrollment token is accepted
// (Welcome), its host/user presence recorded, and a connect audit written.
func TestValidTokenIsAccepted(t *testing.T) {
	srv := harness.StartServer(t)
	token := srv.Enroll()

	c := harness.DialClient(t, srv)
	c.Hello(token, "host-a", "alice")

	msg := c.ReadMsg()
	if msg.Type != protocol.TypeWelcome {
		t.Fatalf("want Welcome, got %+v", msg)
	}

	clients, err := srv.DB.OnlineClients()
	if err != nil {
		t.Fatalf("online clients: %v", err)
	}
	if len(clients) != 1 || clients[0].Host != "host-a@alice" {
		t.Fatalf("want registered client host-a@alice, got %+v", clients)
	}

	entries, err := srv.DB.RecentAudit(10)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	found := false
	for _, e := range entries {
		if e.Event == "connect" {
			found = true
		}
	}
	if !found {
		t.Fatalf("want a connect audit event, got %+v", entries)
	}
}

// Ticket 01: an invalid token is rejected and the client never registers.
func TestInvalidTokenIsRejected(t *testing.T) {
	srv := harness.StartServer(t)
	_ = srv.Enroll() // a valid token exists, but the client presents another

	c := harness.DialClient(t, srv)
	c.Hello("rh-not-a-real-token", "host-b", "mallory")

	msg := c.ReadMsg()
	if msg.Type != protocol.TypeReject {
		t.Fatalf("want Reject, got %+v", msg)
	}

	clients, err := srv.DB.OnlineClients()
	if err != nil {
		t.Fatalf("online clients: %v", err)
	}
	if len(clients) != 0 {
		t.Fatalf("want no registered clients, got %+v", clients)
	}
}

// Ticket 01: a revoked token behaves identically to an invalid one.
func TestRevokedTokenIsRejected(t *testing.T) {
	srv := harness.StartServer(t)
	token := srv.Enroll()
	if err := srv.DB.RevokeToken(1); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	c := harness.DialClient(t, srv)
	c.Hello(token, "host-c", "bob")

	msg := c.ReadMsg()
	if msg.Type != protocol.TypeReject {
		t.Fatalf("want Reject after revoke, got %+v", msg)
	}
}

// Ticket 01: no plaintext token ever reaches the database — only hashes.
func TestTokensStoredHashedOnly(t *testing.T) {
	srv := harness.StartServer(t)
	token := srv.Enroll()

	c := harness.DialClient(t, srv)
	c.Hello(token, "host-d", "carol")
	c.ReadMsg()

	clients, err := srv.DB.AllClientsRaw()
	if err != nil {
		t.Fatalf("raw clients: %v", err)
	}
	if len(clients) != 1 {
		t.Fatalf("want 1 client row, got %d", len(clients))
	}
	row := clients[0]
	if row.TokenPlaintext != "" || row.TokenHex == "" {
		t.Fatalf("token must be stored hashed; got plaintext=%q hex=%q", row.TokenPlaintext, row.TokenHex)
	}
	if row.TokenHex == token {
		t.Fatalf("stored token equals plaintext")
	}
	// Cross-check the stored hash is the SHA-256 of the token.
	if got := store.HashHex(token); got != row.TokenHex {
		t.Fatalf("stored hash mismatch: want %s got %s", store.HashHex(token), row.TokenHex)
	}
}
