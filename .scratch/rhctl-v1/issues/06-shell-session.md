# 06: Splice the shell session

**What to build:** after client approval, the server splices the agent's and client's yamux streams into a working PTY shell on the client host: the agent types commands and sees output on the remote machine. Session ends when either side disconnects. This is the product's heartbeat, demoable by actually driving a remote shell through the full consent path.

**Blocked by:** 05 (consent flow).

**Status:** ready-for-agent

- [ ] Approved session yields an interactive PTY shell on the client host, driven by the agent.
- [ ] No stream exists until the client accepts; Accept opens exactly one session.
- [ ] Either side disconnecting ends the session cleanly (no hung streams).
- [ ] agent_open and session_end audit events are recorded on the server.
- [ ] Harness test: approve via UI, run a trivial command through the shell, assert output; disconnect and assert teardown.
