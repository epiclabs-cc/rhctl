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

**Status:** ready-for-human (decision made and documented; no agent code needed)

- [x] Options compared (TOFU reuse vs WebPKI vs baked pin) with trade-offs.
- [x] Decision recorded (ADR-0001 + architecture.md section + deployment.md TLS-posture section).
- [x] Follow-up implementation ticket created: 29 (client WebPKI mode).

## Comments

- From security-review.md gap 8. Finding at docs/security-review.md §1.
- Marked ready-for-human: trust-model choice is the maintainer's call, not an agent's.
- DECIDED 2026-12-28 (owner): WebPKI for agents, driven by the owner's stated deployment — a TLS-terminating load balancer with a public cert in front of the server. Reasoning: TOFU pinning would fight LB cert auto-renewal (routine `ErrPinMismatch` churn); WebPKI verification chains to public roots and rotates transparently; no first-connect MITM window for a reusable agent secret. TOFU stays as the documented fallback for direct/no-LB deployments. Contract: LB→server leg must re-encrypt (or mTLS), never plain TCP. Recorded in docs/adr/0001-agent-tls-trust-model.md; summary section in architecture.md; deployment.md gained the TLS-posture/LB section. Implementation split: ticket 29 (client webpki mode) now; agent binary itself is a future ticket owning its half.
