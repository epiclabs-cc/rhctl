# 08: Server admin CLI — tokens and agent accounts

**What to build:** the server binary gains subcommands for operators: issue an enrollment token (printing it once), revoke a token, and create agent accounts. Closes the operator stories; independent of the shell pipeline, so it proceeds alongside tickets 04–07.

**Blocked by:** 03 (agent accounts and server authentication).

**Status:** ready-for-agent

- [ ] `token issue` prints a fresh token exactly once; its hash is stored.
- [ ] `token revoke <id|hash>` prevents any future connection with that token.
- [ ] `agent add <name>` creates an account with a generated secret (printed once, stored hashed).
- [ ] All admin actions are audit-logged.
- [ ] Harness test issues a token, connects a client with it, revokes it, and asserts reconnect is rejected.
