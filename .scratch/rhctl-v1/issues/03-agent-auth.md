# 03: Agent accounts and server authentication

**What to build:** agent accounts with hashed secrets live in the server's store, and an agent can authenticate to the server (over TLS) and hold an authenticated session usable for later requests. Operator can create agent accounts (a minimal server-side path is fine; the full admin CLI is ticket 08). No agent UI yet — the deliverable is the authentication mechanism itself.

**Blocked by:** 01 (server-side enrollment enforcement).

**Status:** ready-for-human

- [x] Agent account creation writes name + secret hash (never plaintext) to the store.
- [x] An agent presenting valid credentials authenticates successfully over TLS.
- [x] Invalid credentials are rejected with a clear failure, and repeated failures don't crash the server.
- [x] Verified through the wire-seam harness: a test agent connects, authenticates, and the server confirms the authenticated session.

## Notes

- Full admin CLI is ticket 08; this ticket ships the store + wire mechanism
  (creation path is exercised by the harness; operator-facing creation lands
  with 08).
- Audit events `agent_reject`, `agent_connect`, `agent_disconnect` added
  (benign creep per review; spec story 17 wants them) and the schema comment
  vocabulary was reconciled.
- Review fixes: unknown-agent bcrypt timing equalized via dummy-hash burn;
  store-error path now replies Reject instead of hanging the agent;
  hash-storage test strengthened to verify the stored hash with bcrypt.
