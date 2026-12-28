# 11: last_seen refresh — heartbeat over the control stream

**What to build:** TouchClient currently stamps last_seen once at Hello ("connected-at"), so an agent's client list shows a stale timestamp for long-lived connections. Add a lightweight heartbeat: the client periodically sends a ping over the control stream (or the server refreshes last_seen on any inbound control traffic — pick the simpler design that doesn't add a new message type gratuitously), and the server updates last_seen. Decide and document whether the agent list should expose "online" (binary, authoritative) vs "last seen" (temporal, informative) — today online is the meaningful bit and last_seen is the misleading one; prefer making the UI lean on online and refreshing last_seen as bookkeeping.

**Blocked by:** 10 (shared framing — heartbeat rides the same conn layer).

**Status:** ready-for-human

- [x] last_seen refreshes while a client stays connected (interval decision recorded here).
- [x] Agent-facing list stops being misleading: either last_seen reflects liveness or the list exposes only online status (decision recorded).
- [x] Disconnect still clears presence as today.
- [x] Harness test: client connects, waits past one heartbeat interval, list/report shows fresh last_seen; client killed, last_seen stops advancing.
- [x] Interval chosen conservatively (control-stream chattiness is audible in the audit trail only if we choose to log pings — we do not log pings).

## Notes

- Interval decision: **30s default** (`defaultHeartbeat` in hostctl),
  overridable via `SetHeartbeat` for tests; pings are fire-and-forget
  (no reply message added — nothing needs one).
- List-semantics decision: **online stays the authoritative bit** the
  agent list is built on (`OnlineClients`); last_seen is now live
  bookkeeping (refreshed on each ping) rather than connected-at.
- Pings are deliberately NOT audited (traffic would drown the trail);
  `TestHeartbeatPingNotAudited` pins that.
- Concurrency: the heartbeat goroutine shares the control Conn with the
  loop's sends; safe because `Conn.Send` is one Write per framed line
  (conn.go doc updated to say reads are single-goroutine, sends are
  multi). `s.heartbeat` is read under `s.mu` in Connect.
- Race-detector clean (`-race` on the heartbeat tests).

## Debt origin

- Ticket 04 noted last_seen=connected-at as acceptable for v1.
