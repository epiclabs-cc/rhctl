# 04: Agent client list

**What to build:** an authenticated agent can list the currently-connected clients — host, user, and last-seen — so they know whom they can help right now. Disconnected clients drop off the list. End-to-end demoable: connect a client via the harness, agent sees it; disconnect, agent no longer sees it.

**Blocked by:** 02 (integration test harness), 03 (agent accounts and server authentication).

**Status:** ready-for-agent

- [ ] Authenticated agent requests the client list and receives currently-connected clients with host, user, seen-at.
- [ ] A client that disconnects disappears from the list.
- [ ] An unauthenticated agent gets no client data.
- [ ] Harness test covers connect → visible, disconnect → gone.
