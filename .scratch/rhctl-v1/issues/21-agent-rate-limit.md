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

**Status:** ready-for-agent

- [ ] Repeated failures from one IP incur growing delay or temporary refusal.
- [ ] Success clears the failure record for that IP.
- [ ] Failures audited (distinct event from the existing agent_reject, or reason field).
- [ ] Tests: backoff triggers, independent per source, success-resets.

## Comments

- From security-review.md gap 3. Finding at docs/security-review.md §6.
