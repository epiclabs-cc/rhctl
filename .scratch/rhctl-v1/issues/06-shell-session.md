# 06: Splice the shell session

**What to build:** after client approval, the server splices the agent's and client's yamux streams into a working PTY shell on the client host: the agent types commands and sees output on the remote machine. Session ends when either side disconnects. This is the product's heartbeat, demoable by actually driving a remote shell through the full consent path.

**Blocked by:** 05 (consent flow).

**Status:** ready-for-human

- [x] Approved session yields an interactive PTY shell on the client host, driven by the agent.
- [x] No stream exists until the client accepts; Accept opens exactly one session.
- [x] Either side disconnecting ends the session cleanly (no hung streams).
- [x] agent_open and session_end audit events are recorded on the server.
- [x] Harness test: approve via UI-equivalent path, run a trivial command through the shell, assert output; disconnect and assert teardown.

## Notes

- `internal/shell.Run`: PTY-backed bash (--norc, sh fallback) attached to a
  session stream; closes the stream when the shell exits (this is what
  releases the server's splice and records `session_end`).
- Server `splice`: waits ≤10s for one stream from each side, bridges both
  directions, audits incomplete openings as `session_end:incomplete`.
- Real client wired: Approve sends Accept then opens the session stream and
  serves it with `shell.Run`.
- Review fixes: cryptographically random session ids (guessable ids would
  let a hostile client complete others' pending sessions);
  `agent_open` detail now names the agent; splice no longer hangs forever
  when a side never opens its stream.
- Remaining (noted for ticket 09 / follow-ups): harness tests drive the
  consent path directly, not through the real binary's HTTP UI; session ids
  now random but tests assert on echoed ids, not literal values (fine).
