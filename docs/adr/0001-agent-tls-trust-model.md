# ADR-0001: Agent-side TLS trust model (WebPKI-first, TOFU as fallback)

Date: 2026-12-28 · Status: accepted · Decides ticket 26 · Context: no agent
binary exists in-tree yet; the agent-side TLS story was undefined
(security-review.md gap 8, threat §1).

## Decision

An agent binary verifies the rhctl server with **standard WebPKI
verification** — a normal CA chain (typically terminated at an operator-run
TLS load balancer), no certificate pinning. This is the designed-for,
recommended mode.

- **No first-connect window.** An agent's secret (a bcrypt-verified account
  credential, reusable) is never presented to an unverified peer — unlike an
  enrollment token, it is not single-use, so a MITM at first connect would be
  materially worse for agents than for clients.
- **Rotation is transparent.** Certificate renewal at the LB never triggers
  the pin-mismatch/refusal/re-pin churn that TOFU would. This was the decisive
  factor: the operator's stated deployment puts a TLS-terminating load
  balancer (with a public cert) in front of the server, making WebPKI the
  path of least resistance rather than the expensive option.
- **Trusted base is the public CA system** — accepted, because that base is
  already being trusted for the LB cert itself.

**Fallback for direct-to-server deployments (no LB):** agents may use the
same **TOFU pinning** as clients (`internal/transport/pins.go` mechanism).
Where the server presents its self-signed ECDSA cert directly, the
first-connect MITM residual applies to agents exactly as documented for
clients (architecture.md §TOFU). If TOFU is chosen for an agent, the
operator rotates pins via `rhctl-client pin list|forget` equivalents (or
deletes the agent's pin store file).

## Expected outcomes

- Agent implementation has a definite verification recipe: default = WebPKI
  verification (TLS 1.2+, verify chain against system roots, require
  server hostname match); `-no-pins`-equivalent not needed, TOFU is the
  opt-in for LB-less deployments (opposite polarity from the client binary,
  where TOFU is the default).
- Certificates renew at the LB without client/agent-visible churn; no
  pin-forget ceremonies on scheduled rotation.
- Operators running without an LB get a coherent story (TOFU) rather than
  being forced to buy a cert or run a CA.
- Security review threat §1 gap 8 (agent-side trust undefined) closes.

## Consequences / related requirements

- **LB→server leg:** TLS must not silently terminate at the LB. The
  deployment contract is re-encryption (LB↔server TLS) at minimum; mTLS to
  the backend is preferable. Plain TCP behind the LB would strip TLS from
  the internal leg, violating the "TLS everywhere" posture
  (project-brief). Documented in deployment.md alongside this ADR.
- **Clients behind the LB:** clients currently default to TOFU against the
  server's self-signed cert; a deployment with an LB needs a client-side
  WebPKI mode (standard verification, pinning off). Tracked as ticket 29 —
  a small flag/config addition, not a redesign; the TOFU path stays default
  and untouched.
- The `rhctl-server` self-signed cert generation stays as-is; it remains
  the fallback origin for direct connections and re-encryption targets.
