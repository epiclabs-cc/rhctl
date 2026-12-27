# 05: Consent flow — agent request, client approve/deny

**What to build:** the core consent mechanism wired end-to-end. An authenticated agent requests a shell on a connected client; the server forwards the request on the client's control stream; the client's web UI shows who is asking with approve/deny buttons; the client's answer routes back to the agent. The server never grants access on its own — a shell exists only after the client's explicit approval. This slice terminates at "approval (or denial) delivered to the agent"; the actual shell is ticket 06.

**Blocked by:** 04 (agent client list).

**Status:** ready-for-human

- [x] Agent request reaches the client UI with the requesting agent's identity.
- [x] Client approve → agent receives approval; client deny → agent receives denial.
- [x] The server cannot open a session without a client Accept; deny leaves no stream open.
- [x] Unauthenticated agents cannot submit requests (refused at auth; sessions torn down).
- [x] Harness test drives the full request → UI → answer round trip.

## Notes

- `TypeAgentReq{AgentID, Session, Target}`; server owns session ids
  (`s1, s2, …`) — agent-supplied ids deliberately not honored.
- Shared `server.Peers` registry (clients by id, agents by name) +
  pending-sessions map route requests and answers; duplicate connections
  for the same client/agent are refused; stale-handler teardown uses
  compare-and-delete.
- Client UI queues multiple pending requests (arrival order) and
  HTML-escapes agent-controlled strings (agent name, session id) before
  rendering — review caught an injection→auto-approve risk.
- Review-noted for later: a second `TypeAgentReq` for the same client while
  one is pending still works (queued); pending entries leak if an agent
  disconnects before the answer (no timeout yet) — ticket 06/09 territory.
- No test drives the actual HTTP UI yet (wire-level only); web UI tests are
  a known gap carried by ticket 02's debt.
