# 03: Agent accounts and server authentication

**What to build:** agent accounts with hashed secrets live in the server's store, and an agent can authenticate to the server (over TLS) and hold an authenticated session usable for later requests. Operator can create agent accounts (a minimal server-side path is fine; the full admin CLI is ticket 08). No agent UI yet — the deliverable is the authentication mechanism itself.

**Blocked by:** 01 (server-side enrollment enforcement).

**Status:** ready-for-agent

- [ ] Agent account creation writes name + secret hash (never plaintext) to the store.
- [ ] An agent presenting valid credentials authenticates successfully over TLS.
- [ ] Invalid credentials are rejected with a clear failure, and repeated failures don't crash the server.
- [ ] Verified through the wire-seam harness: a test agent connects, authenticates, and the server confirms the authenticated session.
