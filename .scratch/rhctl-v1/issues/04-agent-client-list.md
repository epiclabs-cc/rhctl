# 04: Agent client list

**What to build:** an authenticated agent can list the currently-connected clients — host, user, and last-seen — so they know whom they can help right now. Disconnected clients drop off the list. End-to-end demoable: connect a client via the harness, agent sees it; disconnect, agent no longer sees it.

**Blocked by:** 02 (integration test harness), 03 (agent accounts and server authentication).

**Status:** ready-for-human

- [x] Authenticated agent requests the client list and receives currently-connected clients with host, user, seen-at.
- [x] A client that disconnects disappears from the list.
- [x] An unauthenticated agent gets no client data.
- [x] Harness test covers connect → visible, disconnect → gone.

## Notes

- `TypeListReq`/`TypeList` control messages with `Entry{Host, User, LastSeen}`
  (RFC 3339).
- Review fixes: online/offline tracked via a dedicated `online` column
  instead of a blank-host heuristic; cert builders deduped —
  `server.BuildCert(lifetime)` shared by binary and harness.
- Known follow-ups (not this ticket): presence refresh while connected
  (last_seen is connected-at today); deterministic disconnect signal instead
  of poll loops in tests; `DialClient`/`ClientConn` naming covers agent peers
  too.
