# 07: Immediate-sever semantics and session-end audit

**What to build:** the client's Disconnect button becomes a guaranteed, tested invariant: pressing it (or the client process dying) drops the agent mid-command, kills every open stream within the yamux session immediately, and writes session_end audit events on the server. Turns the smoke-test behavior into a contract.

**Blocked by:** 06 (splice the shell session).

**Status:** ready-for-human

- [x] Disconnect during an active agent shell drops the agent immediately (observable at the agent's end).
- [x] All streams die on sever; the agent cannot continue issuing commands (reads hit EOF; no output follows a post-sever write).
- [x] Client death (process kill, network loss) behaves identically to a UI Disconnect.
- [x] session_end audit event recorded with client id and reason (client_severed / agent_left / shell_exit / incomplete).
- [x] Harness tests cover sever-mid-command and unclean-death paths.

## Notes

- Sever works by TCP teardown of the client's whole yamux session
  (the Disconnect path closes it), so every stream on it dies at once.
- Reason attribution in splice: client session closed → `client_severed`
  (covers UI disconnect, process kill, network loss — the owner's
  guarantee is identical in all three); otherwise agent session closed →
  `agent_left`; else the shell itself exited → `shell_exit`.
- Harness `ClientConn.Kill()` closes the raw TCP conn under TLS — no
  graceful yamux goodbye — to model process death. `DialClient` now dials
  manually to keep that conn.
- Known TCP caveat (tested around): a small write after sever may
  succeed into local socket buffers; the contract asserted is that reads
  EOF and no output ever flows back.
