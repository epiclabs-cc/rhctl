package harness_test

import (
	"encoding/hex"
	"testing"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
	"rhctl/internal/server"

	"golang.org/x/crypto/bcrypt"
)

// Ticket 03: an agent presenting valid credentials authenticates and holds
// an authenticated session.
func TestAgentAuthSuccess(t *testing.T) {
	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "lovelace-secret"); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	c := harness.DialClient(t, srv)
	c.AgentAuth("ada", "lovelace-secret")

	msg := c.ReadMsg()
	if msg.Type != protocol.TypeWelcome {
		t.Fatalf("want Welcome, got %+v", msg)
	}
}

// Ticket 03: invalid credentials are rejected with a clear failure.
func TestAgentAuthBadSecret(t *testing.T) {
	srv := harness.StartServer(t)
	if err := srv.AddAgent("grace", "hopper-secret"); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	c := harness.DialClient(t, srv)
	c.AgentAuth("grace", "wrong-secret")

	msg := c.ReadMsg()
	if msg.Type != protocol.TypeReject {
		t.Fatalf("want Reject, got %+v", msg)
	}
	if msg.Reason == "" {
		t.Fatalf("want a non-empty reason on reject")
	}
}

// Ticket 03: unknown agents are rejected the same way.
func TestAgentAuthUnknownAgent(t *testing.T) {
	srv := harness.StartServer(t)

	c := harness.DialClient(t, srv)
	c.AgentAuth("nobody", "whatever")

	msg := c.ReadMsg()
	if msg.Type != protocol.TypeReject {
		t.Fatalf("want Reject, got %+v", msg)
	}
}

// Ticket 03: repeated failed attempts don't crash the server — a fresh
// connection with valid credentials still works afterwards. (Since ticket
// 21 the limiter throttles same-source failures; reset it to keep this
// ticket's premise — resilience, not rate policy — isolated.)
func TestAgentAuthRepeatedFailuresThenSuccess(t *testing.T) {
	server.ResetRateLimit()
	t.Cleanup(server.ResetRateLimit)
	srv := harness.StartServer(t)
	if err := srv.AddAgent("linus", "kernel-secret"); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	for i := 0; i < server.MaxAuthFailures-1; i++ {
		c := harness.DialClient(t, srv)
		c.AgentAuth("linus", "bad-"+string(rune('a'+i)))
		if msg := c.ReadMsg(); msg.Type != protocol.TypeReject {
			t.Fatalf("attempt %d: want Reject, got %+v", i, msg)
		}
		c.Close()
	}

	c := harness.DialClient(t, srv)
	c.AgentAuth("linus", "kernel-secret")
	if msg := c.ReadMsg(); msg.Type != protocol.TypeWelcome {
		t.Fatalf("after failures want Welcome, got %+v", msg)
	}
}

// Ticket 03: secrets are stored only as hashes — plaintext never reaches
// the database.
func TestAgentSecretsStoredHashedOnly(t *testing.T) {
	srv := harness.StartServer(t)
	const secret = "plaintext-secret"
	if err := srv.AddAgent("margaret", secret); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	rows, err := srv.DB.AllAgentsRaw()
	if err != nil {
		t.Fatalf("raw agents: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("want 1 agent row, got %d", len(rows))
	}
	if rows[0].SecretHash == "" {
		t.Fatalf("secret must be stored hashed; got empty hash")
	}
	// The stored hash must be a bcrypt hash that verifies against the
	// plaintext secret (bcrypt hashes embed a random salt and never the
	// plaintext itself).
	h, err := hex.DecodeString(rows[0].SecretHash)
	if err != nil {
		t.Fatalf("decode stored hash: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword(h, []byte(secret)); err != nil {
		t.Fatalf("stored hash should verify against secret: %v", err)
	}
}
