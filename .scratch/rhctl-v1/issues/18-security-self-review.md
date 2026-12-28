# 18: Security self-review against the threat model

**What to build:** a structured self-review of the codebase against the brief's security posture, written up as a document (docs/security-review.md or an ADR) listing each threat, how the current design addresses it, and any gaps found. Threats to walk (seed list, extend freely during the review):

- **MITM on client→server** — covered by TOFU pinning (ticket 13); check remaining holes (pin-store tampering by a local attacker? what protects pins.json?).
- **Token theft** — enrollment token in env/flags visible in `ps`; hashed at rest; revocation story. Flag exposure in systemd Environment is world-readable? (systemctl show vs /proc).
- **Consent bypass** — can any server-side message open a stream without an Accept? Audit the broker's gating (TypeAccept/TypeDeny handled before stream open?).
- **Framing abuse** — oversized/malformed frames (covered by ticket 10 tests; fuzz the parser if cheap).
- **Audit gaps** — events claimed in README (connects, consents, sessions, severs, admin actions) vs what store.Audit actually records; heartbeat deliberately excluded (ticket 11).
- **Agent-side** — agent secret storage (bcrypt), agent→server link security, can an agent spoof another agent or target arbitrary client IDs.
- **Supply chain/build** — static build purity, dependency surface.

Output format: threat → current mechanism → verdict (covered / partial / gap) → ticket-backlog item for each gap found. Gaps become backlog bullets, not silent TODOs.

**Blocked by:** —

**Status:** ready-for-human

- [x] Review doc exists with the seed threat list walked (extend as found).
- [x] Each threat has a verdict and a pointer to the enforcing code/test.
- [x] Every gap found becomes a backlog bullet with a one-line why.
- [x] No fix implemented inside this ticket — findings only (keeps the review honest and separate from remediation).

## Comments

- From backlog 2026-12-27: "Full security review of the app." Shape decision: self-review vs threat model first; automated tooling (govulncheck/fuzzing) may follow as its own ticket if gaps suggest it.
- Done 2026-12-28 (docs/security-review.md @ 14149f4): seed list extended with web-UI origin/CSRF, connection deadlines, request flooding, agent TLS trust. Verdicts: 3 covered, 5 partial (details in doc); 9 gaps → backlog items 1-9, ordered with web-UI origin protection first. Not backlogged: Accept-not-bound-to-request (theoretical) and newline-drain CPU drain (negligible) — rationale in doc.
