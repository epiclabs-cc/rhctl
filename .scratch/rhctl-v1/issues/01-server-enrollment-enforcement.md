# 01: Server-side enrollment enforcement

**What to build:** the server actually verifies the enrollment token presented in the client's Hello before registering it. A client with an invalid or revoked token is rejected (protocol Reject) and never appears as connected; a client with a valid token is registered — host, user, and last-seen recorded — and shows up in the clients table. The token is only ever stored hashed (SHA-256, as issued by the enroll package).

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Client presenting an invalid token gets a Reject control message and its connection is closed.
- [ ] A revoked token (deleted from the store) behaves identically to an invalid one.
- [ ] A client presenting a valid token is accepted; its host/user/last-seen are persisted.
- [ ] Tokens are stored only as hashes; no plaintext token ever reaches the database.
- [ ] Covered by tests through the wire seam: boot the server, connect a test client, assert accept/reject outcomes.
