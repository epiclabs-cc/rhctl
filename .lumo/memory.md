# Memory

Notes Lumo Code keeps across sessions. Edit freely.

- rhctl v1 design settled via grilling: Go, Linux amd64/arm64, static binary + embedded localhost UI, systemd unit for service mode, single outbound TLS conn w/ yamux, token enrollment, agent accounts, SQLite WAL, shell-only sessions, TLS everywhere, self-hosted. Brief at docs/project-brief.md.
- rhctl workflow per iteration: implement tickets TDD-style through internal/harness wire-seam, then run code-review skill (standards+spec) via agent__explore before commit. Found real bugs in review round 1 (revoke-after-connect no-op, stale presence). Remaining dup debt: cert gen (harness vs server), JSON framing (server vs harness).
- rhctl TDD loop: write red wire test in internal/harness → implement → `export PATH=$PATH:/usr/local/go/bin && gofmt -w cmd internal && go build ./... && go vet ./... && go test ./...` → review via two parallel agent__explore tasks (standards / spec, diff saved to /tmp since subagents lack bash) → fix → mark ticket ready-for-human → commit. Tickets 01-05 done as of 0cda4b9; next: 06 shell splice, 07 systemd, 08 admin CLI, 09 polish.
- rhctl tickets 01-06 done (a2f3f99). Ticket 06 gotcha: shell.Run must Close its stream on exit or server splice hangs and session_end never audits; harness tests use ONE bidirectional stream per side (go shell.Run(stream, stream)), not two. Session ids are crypto-random ("s-"+b64, server-owned). Next spine: 07 systemd/packaging, then 08 admin CLI, 09 polish.
