# 23: Bound pending consent requests

**What to build:** the client's consent queue can no longer be flooded. The
server may forward many `agent_req` messages and hostctl appends each to an
unbounded `pending` list, letting a buggy or hostile server render the web/TUI
consent screens unusable (and burying the real request among fakes). Cap
pending requests (small constant, e.g. 8): beyond the cap, oldest unanswered
requests are dropped with a visible "overflow" marker in both UIs (the user
must know consent information is being elided — never silently).

**Design stance:** cap lives in hostctl (the consent core), not the UIs —
both views inherit it. Overflow should be observable, not just dropped.

**Blocked by:** —

**Status:** ready-for-human

- [x] Pending list never exceeds the cap; oldest dropped first.
- [x] Both UIs surface overflow (badge/line) rather than hiding it.
- [x] Tests: cap enforcement + overflow signaling via hostctl seam.

## Comments

- From security-review.md gap 5. Finding at docs/security-review.md §3.
- Done 2026-12-28: hostctl.MaxPending=8; TypeAgentReq handler drops oldest beyond cap and sets overflow flag. Flag stays set until the queue drains fully (all pending answered), so UIs render a persistent marker, not a transient flash — then clears. Both views (web: orange banner; TUI: `!! request overflow !!` line) surface it. Discarded-on-disconnect also resets. Test floods cap+2 requests over the wire and asserts size, overflow set, drain, overflow cleared.
