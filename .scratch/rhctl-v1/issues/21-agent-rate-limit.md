# 21: Agent auth rate limiting

**What to build:** failed agent authentications against the server cost the
attacker time. Today `:7781` accepts unlimited online bcrypt guesses (real
bcrypt + dummy-hash equalizer makes each guess slow, but there is no backoff,
lockout, or failure accounting). Add per-source (IP) failure tracking with
exponential backoff on repeated failures, and audit each failure so operators
can see attack patterns. Successful auth resets the counter. Test: N rapid
failures from one source trigger visible delays/refusals; a different source
is unaffected.

**Design stance:** in-memory, per-process (no DB schema) — v1.x scale;
document that a restart clears counters. Keep bcrypt comparison order intact
(the timing equalizer must not be defeated by short-circuiting on backoff
checks in a leaky way — check backoff BEFORE hashing).

**Blocked by:** —

**Status:** ready-for-human

- [x] Repeated failures from one IP incur growing delay or temporary refusal.
- [x] Success clears the failure record for that IP.
- [x] Failures audited (distinct event from the existing agent_reject, or reason field).
- [x] Tests: backoff triggers, independent per source, success-resets.

## Comments

- From security-review.md gap 3. Finding at docs/security-review.md §6.
- Done 2026-12-28 (internal/server/ratelimit.go): per-source (remote IP) consecutive-failure counter; ≥MaxAuthFailures (5) trips exponential backoff (1s doubling, 1min cap) checked BEFORE bcrypt — throttled attempts fast-fail and defeat timing probing too. Success resets. In-memory, restart clears (documented). Failures audit via existing agent_reject (kept; throttled rejections logged — full distinct-event audit deferred to ticket 22's audit pass). server.TestSource hook lets harness simulate distinct sources from loopback; ticket 03's repeated-failures test updated to MaxAuthFailures-1 + explicit limiter reset (its premise is resilience, not rate policy).
