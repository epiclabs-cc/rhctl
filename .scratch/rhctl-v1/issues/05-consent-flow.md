# 05: Consent flow — agent request, client approve/deny

**What to build:** the core consent mechanism wired end-to-end. An authenticated agent requests a shell on a connected client; the server forwards the request on the client's control stream; the client's web UI shows who is asking with approve/deny buttons; the client's answer routes back to the agent. The server never grants access on its own — a shell exists only after the client's explicit approval. This slice terminates at "approval (or denial) delivered to the agent"; the actual shell is ticket 06.

**Blocked by:** 04 (agent client list).

**Status:** ready-for-agent

- [ ] Agent request reaches the client UI with the requesting agent's identity.
- [ ] Client approve → agent receives approval; client deny → agent receives denial.
- [ ] The server cannot open a session without a client Accept; deny leaves no stream open.
- [ ] Unauthenticated agents cannot submit requests.
- [ ] Harness test drives the full request → UI → answer round trip.
