# 07: Immediate-sever semantics and session-end audit

**What to build:** the client's Disconnect button becomes a guaranteed, tested invariant: pressing it (or the client process dying) drops the agent mid-command, kills every open stream within the yamux session immediately, and writes session_end audit events on the server. Turns the smoke-test behavior into a contract.

**Blocked by:** 06 (splice the shell session).

**Status:** ready-for-agent

- [ ] Disconnect during an active agent shell drops the agent immediately (observable at the agent's end).
- [ ] All streams die on sever; the agent cannot continue issuing commands.
- [ ] Client death (process kill, network loss) behaves identically to a UI Disconnect.
- [ ] session_end audit event recorded with client id and reason.
- [ ] Harness tests cover sever-mid-command and unclean-death paths.
