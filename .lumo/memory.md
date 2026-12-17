# Memory

Notes Lumo Code keeps across sessions. Edit freely.

- rhctl v1 design settled via grilling: Go, Linux amd64/arm64, static binary + embedded localhost UI, systemd unit for service mode, single outbound TLS conn w/ yamux, token enrollment, agent accounts, SQLite WAL, shell-only sessions, TLS everywhere, self-hosted. Brief at docs/project-brief.md.
- rhctl workflow per iteration: implement tickets TDD-style through internal/harness wire-seam, then run code-review skill (standards+spec) via agent__explore before commit. Found real bugs in review round 1 (revoke-after-connect no-op, stale presence). Remaining dup debt: cert gen (harness vs server), JSON framing (server vs harness).
