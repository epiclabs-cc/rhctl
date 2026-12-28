# 26: Agent trust model (research/design)

**What to build:** a decided, written answer to "how does an agent binary
verify the server before sending its secret?" — there is no agent binary
in-tree, so agent-side TLS verification is currently undefined and
unreviewable. This is a research/decide ticket, not an implementation: options
include (a) agents use TOFU pinning like clients (same pins.json mechanism),
(b) WebPKI verification with operator-supplied certs, (c) pinned fingerprint
baked into agent config at issuance. Output: a decision (ADR or a section in
docs/architecture.md), and — if implementation follows — a follow-up ticket.

**Type:** research/decision ticket; may resolve with "defer, document
assumption only" if the owner prefers.

**Blocked by:** —

**Status:** ready-for-human

- [ ] Options compared (TOFU reuse vs WebPKI vs baked pin) with trade-offs.
- [ ] Decision recorded (ADR or architecture.md section).
- [ ] Follow-up implementation ticket created if the decision demands code.

## Comments

- From security-review.md gap 8. Finding at docs/security-review.md §1.
- Marked ready-for-human: trust-model choice is the maintainer's call, not an agent's.
