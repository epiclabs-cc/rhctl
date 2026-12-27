// Package admin implements the server binary's operator subcommands:
// issuing and revoking enrollment tokens, and creating agent accounts.
// Secrets are generated here and printed exactly once; only hashes are
// stored. Every action is audit-logged.
package admin

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"

	"rhctl/internal/enroll"
	"rhctl/internal/store"

	"golang.org/x/crypto/bcrypt"
)

// randomSecret returns a fresh printable secret: 24 chars of base64.
func randomSecret() (string, error) {
	raw := make([]byte, 18)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// audit wraps st.Audit, ignoring the error (the CLI has nowhere to put it
// beyond reporting failure of the command itself).
func audit(st *store.Store, event, detail string) error {
	return st.Audit(event, 0, detail)
}

// IssueToken generates a fresh enrollment token, stores only its hash,
// prints the plaintext token to out exactly once, and returns it.
func IssueToken(st *store.Store, out, errOut io.Writer) (string, error) {
	token, hash, err := enroll.NewToken()
	if err != nil {
		return "", err
	}
	id, err := st.EnrollToken(hash)
	if err != nil {
		return "", err
	}
	if _, err := fmt.Fprintf(out, "enrollment token (stored only as a hash; show it to the machine owner now):\n  %s\n", token); err != nil {
		return "", err
	}
	auditErr := audit(st, "token_issue", fmt.Sprintf("client_id=%d", id))
	if auditErr != nil {
		fmt.Fprintf(errOut, "warning: audit write failed: %v\n", auditErr)
	}
	return token, nil
}

// RevokeToken deletes the enrollment token with the given client id so any
// future connection presenting it is refused.
func RevokeToken(st *store.Store, id int64, out, errOut io.Writer) error {
	if err := st.RevokeToken(id); err != nil {
		return err
	}
	fmt.Fprintf(out, "revoked enrollment token for client %d\n", id)
	return audit(st, "token_revoke", fmt.Sprintf("client_id=%d", id))
}

// RevokeTokenByToken deletes the enrollment token matching the plaintext
// token (an alternative to revoking by id, for operators who kept the
// printout). The plaintext is never stored or logged; only its hash is
// looked up.
func RevokeTokenByToken(st *store.Store, token string, out, errOut io.Writer) error {
	client, ok, err := st.LookupToken(enroll.Hash(token))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no client enrolled with that token")
	}
	if err := st.RevokeToken(client.ID); err != nil {
		return err
	}
	fmt.Fprintf(out, "revoked enrollment token for client %d\n", client.ID)
	return audit(st, "token_revoke", fmt.Sprintf("client_id=%d by=token", client.ID))
}

// AddAgent creates an agent account with a generated secret, stores only the
// bcrypt hash, prints the plaintext secret to out exactly once, and returns
// it.
func AddAgent(st *store.Store, name string, out, errOut io.Writer) (string, error) {
	secret, err := randomSecret()
	if err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	if err := st.CreateAgent(name, hash); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintf(out, "agent %q created (secret shown once, stored hashed):\n  %s\n", name, secret); err != nil {
		return "", err
	}
	auditErr := audit(st, "agent_add", "agent="+name)
	if auditErr != nil {
		fmt.Fprintf(errOut, "warning: audit write failed: %v\n", auditErr)
	}
	return secret, nil
}
