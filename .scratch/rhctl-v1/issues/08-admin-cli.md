# 08: Server admin CLI — tokens and agent accounts

**What to build:** the server binary gains subcommands for operators: issue an enrollment token (printing it once), revoke a token, and create agent accounts. Closes the operator stories; independent of the shell pipeline, so it proceeds alongside tickets 04–07.

**Blocked by:** 03 (agent accounts and server authentication).

**Status:** ready-for-human

- [x] `token issue` prints a fresh token exactly once; its hash is stored.
- [x] `token revoke <id|token>` prevents any future connection with that token (accepts client id or plaintext token).
- [x] `agent add <name>` creates an account with a generated secret (printed once, stored hashed).
- [x] All admin actions are audit-logged (token_issue, token_revoke, agent_add).
- [x] Harness test issues a token, connects a client with it, revokes it, and asserts reconnect is rejected.

## Notes

- Logic lives in `internal/admin` (called by `rhctl-server token …` /
  `agent add` subcommands), so it's testable without spawning the binary;
  the binary smoke test confirmed the UX.
- `revoke` resolves the plaintext token via `LookupToken(enroll.Hash(..))`
  and deletes that client row — plaintext never stored or logged.
- Consistent audit failure policy: action completes, warning to stderr
  (the alternative — failing a revoke whose store change already happened
  — would lie about state).
- Review-fix: single-arg invocation no longer panics; positional/flag
  scanning deduped via `firstPositional`.
