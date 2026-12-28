package admin_test

// Ticket 08: the operator CLI. Tokens are issued once and stored hashed;
// revocation refuses future connections with that token; agent accounts are
// created with generated secrets printed once. Every action is audited.

import (
	"bytes"
	"testing"

	"rhctl/internal/admin"
	"rhctl/internal/enroll"
	"rhctl/internal/harness"
	"rhctl/internal/protocol"
	"rhctl/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// TokenIssuePrintsOnce: the plaintext token appears in exactly one output
// (stdout), and only its hash lands in the database.
func TestTokenIssuePrintsOnce(t *testing.T) {
	st := openStore(t)
	var stdout, stderr bytes.Buffer

	token, err := admin.IssueToken(st, &stdout, &stderr)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if token == "" {
		t.Fatal("empty token")
	}
	if !bytes.Contains(stdout.Bytes(), []byte(token)) {
		t.Fatal("token not printed to stdout")
	}

	rows, err := st.AllClientsRaw()
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("want 1 client row, got %d", len(rows))
	}
	if rows[0].TokenHex != enroll.HashHex(token) {
		t.Fatal("stored hash does not match issued token")
	}

	// Second issue must not repeat the first token.
	stdout.Reset()
	if _, err := admin.IssueToken(st, &stdout, &stderr); err != nil {
		t.Fatalf("second issue: %v", err)
	}
	if bytes.Contains(stdout.Bytes(), []byte(token)) {
		t.Fatal("same token issued twice")
	}
}

// TokenRevokePreventsConnect: after revoke, a client presenting that token
// is refused by the real server handler. The harness boots a server over
// the same store.
func TestTokenRevokePreventsConnect(t *testing.T) {
	st := openStore(t)
	var stdout bytes.Buffer
	token, err := admin.IssueToken(st, &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	rows, err := st.AllClientsRaw()
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	id := rows[0].ID

	srv := harness.StartServerWithDB(t, st)

	// Before revoke the token works.
	cl := harness.DialClient(t, srv)
	cl.Hello(token, "host1", "user1")
	if resp := cl.ReadMsg(); resp.Type == protocol.TypeReject {
		t.Fatalf("pre-revoke hello rejected: %s", resp.Reason)
	}
	cl.Close()

	// Revoke by id.
	if err := admin.RevokeToken(st, id, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	// After revoke the same token is refused.
	cl2 := harness.DialClient(t, srv)
	defer cl2.Close()
	cl2.Hello(token, "host1", "user1")
	if resp := cl2.ReadMsg(); resp.Type != protocol.TypeReject {
		t.Fatal("post-revoke hello was accepted")
	}
}

// RevokeTokenByTokenPreventsConnect: the operator can revoke using the
// plaintext token they kept instead of the client id.
func TestRevokeTokenByTokenPreventsConnect(t *testing.T) {
	st := openStore(t)
	var stdout bytes.Buffer
	token, err := admin.IssueToken(st, &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	srv := harness.StartServerWithDB(t, st)
	cl := harness.DialClient(t, srv)
	cl.Hello(token, "h", "u")
	if resp := cl.ReadMsg(); resp.Type == protocol.TypeReject {
		t.Fatalf("pre-revoke hello rejected: %s", resp.Reason)
	}
	cl.Close()

	if err := admin.RevokeTokenByToken(st, token, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("revoke by token: %v", err)
	}

	cl2 := harness.DialClient(t, srv)
	defer cl2.Close()
	cl2.Hello(token, "h", "u")
	if resp := cl2.ReadMsg(); resp.Type != protocol.TypeReject {
		t.Fatal("post-revoke hello was accepted")
	}

	// Unknown tokens refuse cleanly.
	if err := admin.RevokeTokenByToken(st, "rh-nonexistent", &stdout, &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for unknown token")
	}
}

// AgentAddPrintsSecretOnce: the generated secret appears exactly once, and
// the stored hash matches it; the account authenticates through the server.
func TestAgentAddPrintsSecretOnce(t *testing.T) {
	st := openStore(t)
	var stdout bytes.Buffer
	secret, err := admin.AddAgent(st, "alice", &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if secret == "" {
		t.Fatal("empty secret")
	}
	if !bytes.Contains(stdout.Bytes(), []byte(secret)) {
		t.Fatal("secret not printed to stdout")
	}

	rows, err := st.AllAgentsRaw()
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(rows) != 1 || rows[0].Name != "alice" {
		t.Fatalf("want agent alice, got %+v", rows)
	}

	// The account must authenticate against the server's agent auth.
	if err := harness.CheckAgentAuth(t, st, "alice", secret); err != nil {
		t.Fatalf("auth with generated secret: %v", err)
	}
}

// AdminActionsAreAudited: issue, revoke and agent-add all leave audit rows.
func TestAdminActionsAreAudited(t *testing.T) {
	st := openStore(t)
	var stdout bytes.Buffer
	admin.IssueToken(st, &stdout, &bytes.Buffer{})
	admin.AddAgent(st, "bob", &stdout, &bytes.Buffer{})
	admin.RevokeToken(st, 1, &stdout, &bytes.Buffer{})

	rows, err := st.RecentAudit(100)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Event] = true
	}
	for _, want := range []string{"token_issue", "token_revoke", "agent_add"} {
		if !seen[want] {
			t.Errorf("audit event %q not recorded", want)
		}
	}
}
