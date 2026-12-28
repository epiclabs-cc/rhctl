# 29: Client/agent WebPKI mode for LB-fronted deployments

Implements the opt-in half of ADR-0001 (docs/adr/0001-agent-tls-trust-model.md):
standard WebPKI TLS verification — CA chain + hostname match, no pinning —
for deployments where the server sits behind a TLS-terminating load balancer.

**Scope (client, implement now; agent side lands with the agent binary):**

- New flag on `rhctl-client`: `-tls-mode tofu|webpki` (default `tofu`,
  current behavior bit-for-bit unchanged) — or `-webpki` boolean if a
  tri-state reads better with existing flags; decide at implementation,
  keep default = today's behavior.
- In `webpki` mode: `InsecureSkipVerify=false`, verify against system roots,
  require the dialed hostname to match the cert SAN; TOFU pin store unused
  (no reads, no writes, `-pinfile` ignored with a note).
- Interaction with existing flags: `-insecure-skip-verify` keeps its meaning
  in both modes (skip chain verification; TOFU pin check still applies in
  tofu mode per ticket 13's invariant). In webpki mode it skips verification
  outright (document that combining them is bootstrap-only, same warning).
- Modes are logged at startup (`tls: webpki verification (no pinning)` /
  `tls: TOFU pinning to <pinfile>`).

**Non-goals:** agent binary implementation (separate ticket when built);
mTLS on the LB→server leg (documented requirement in deployment.md, no
in-app code until someone runs the server behind an authenticating proxy).

**Tests (TDD through the transport seam):** webpki mode accepts a cert
chained to a test root with matching SAN and refuses wrong-host certs;
tofu path untouched (existing pin tests stay green); flag parsing and the
startup log line.

**Blocked by:** —

**Status:** ready-for-agent

## Comments

- Follow-up from ticket 26 / ADR-0001, created 2026-12-28.
- Client keep-TOFU-default rationale in ADR-0001 §Decision; LB→server
  re-encryption requirement recorded in deployment.md §TLS posture.
