# 20: Server connection deadlines + idle reaping

**What to build:** every server-side connection eventually dies even when the
peer goes silent. Today the client and agent control loops block forever on
`conn.Next()` with no deadlines — an unauthenticated peer can hold a
goroutine + socket indefinitely, and a dead NAT'd client lingers invisibly.
Add read deadlines scaled to the heartbeat interval (a client that misses
several pings is reaped), and an idle/auth deadline on freshly accepted
conns (must authenticate within N seconds). Behavior test: a silent fake
client is dropped; an authenticated client staying silent is NOT dropped
before its ping budget expires.

**Design stance:** deadlines live in the server's conn handling, not the
protocol package; make the auth-phase deadline short and the
authenticated-phase budget derived from the existing heartbeat constants so
client and server can't drift apart.

**Blocked by:** —

**Status:** ready-for-human

- [x] Unauthenticated conn is closed after a bounded grace period.
- [x] Authenticated conn missing multiple heartbeats is reaped and audited (disconnect).
- [x] Healthy heartbeating clients survive well past their budget (no flapping).
- [x] Tests: silent-peer reaping + authenticated-survival, via the harness.

## Comments

- From security-review.md gap 2. Finding at docs/security-review.md §6.
- Done 2026-12-28 (c0...): SetReadDeadline-based — AuthGrace (30s, unauthenticated first message), PingBudget (5 min authenticated, slid forward on every control message). Agent loop covered too. server.SetDeadlines() test knob lets the harness shrink constants (tests run in ~1s vs 45s+ with production values); zero restores defaults. Note: reap audits as existing "disconnect" event (the deadline error breaks the loop into the same path) — arguably wants its own reason; noted for ticket 22's audit pass.
