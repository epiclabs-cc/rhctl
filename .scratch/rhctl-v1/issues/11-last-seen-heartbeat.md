# 11: last_seen refresh — heartbeat over the control stream

**What to build:** TouchClient currently stamps last_seen once at Hello ("connected-at"), so an agent's client list shows a stale timestamp for long-lived connections. Add a lightweight heartbeat: the client periodically sends a ping over the control stream (or the server refreshes last_seen on any inbound control traffic — pick the simpler design that doesn't add a new message type gratuitously), and the server updates last_seen. Decide and document whether the agent list should expose "online" (binary, authoritative) vs "last seen" (temporal, informative) — today online is the meaningful bit and last_seen is the misleading one; prefer making the UI lean on online and refreshing last_seen as bookkeeping.

**Blocked by:** 10 (shared framing — heartbeat rides the same conn layer).

**Status:** ready-for-agent

- [ ] last_seen refreshes while a client stays connected (interval decision recorded here).
- [ ] Agent-facing list stops being misleading: either last_seen reflects liveness or the list exposes only online status (decision recorded).
- [ ] Disconnect still clears presence as today.
- [ ] Harness test: client connects, waits past one heartbeat interval, list/report shows fresh last_seen; client killed, last_seen stops advancing.
- [ ] Interval chosen conservatively (control-stream chattiness is audible in the audit trail only if we choose to log pings — we do not log pings).

## Comments

- Debt origin: ticket 04 noted last_seen=connected-at as acceptable for v1.
