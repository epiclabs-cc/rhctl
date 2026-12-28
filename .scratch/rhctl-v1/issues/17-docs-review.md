# 17: Docs review — quickstart, technical overview, setup, deployment

**What to build:** one documentation pass with four deliverables:

1. **Quickstart for end-users (client owners)** — the 5-minute path: get token from operator, install (curl|bash per ticket 16 or manual), run, approve a session. Distinct from the current README setup section: shorter, task-first, no design rationale.
2. **Technical overview** — how the pieces fit: client ↔ server ↔ agent, yamux-over-TLS, control stream vs session streams, consent state machine, TOFU pinning, audit. Audience: a contributor or security-minded operator. Current source of truth is scattered across README + project-brief; give it one home (docs/architecture.md or similar — location decided in the ticket).
3. **Setup docs** — server ops (enroll, agents, revocation, DB location, backups) and client setup (flags table, systemd, TUI mode), extracted from README once README grows past casual size.
4. **Deployment** — hardening checklist: systemd sandboxing (units as shipped), pin-store location, firewall posture (client needs only outbound), TLS/Cert rotation.

Keep README as the front door linking to these; don't duplicate content.

**Blocked by:** 16 (installer) — the quickstart and setup docs must reflect what the installer actually does.

**Status:** ready-for-agent

- [ ] Quickstart doc written and linked from README.
- [ ] Technical overview doc written (single home for the architecture facts).
- [ ] Setup split out (server + client), README trimmed to entry points.
- [ ] Deployment/hardening doc written.
- [ ] No fact contradicts project-brief.md; cross-links from brief added where the brief defers detail.

## Comments

- From backlog 2026-12-27: "Quickstart guide for end-users (client)" and "Docs review, including technical overview of the app, setup docs (server + client) and deployment" — combined into one pass by decision (2026-12-27).
