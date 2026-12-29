# rhctl - Remote Host Control

Consent-driven remote support. A self-contained Go binary on the remote
Linux host serves a **localhost web UI** the machine's owner uses to opt in
to support sessions; a central server links consenting clients with support
agents, who reach the client through the connection the client itself
dialed. Default posture is closed: nothing happens on the machine without a
per-session click from its owner, and access can be severed at any instant.

## Components

- **rhctl-client** — runs on the machine needing help. Serves the consent
  UI on `127.0.0.1:7780`; with the owner's approval, opens exactly one
  shell session to the requesting agent.
- **rhctl-server** — the self-hosted rendezvous. Enrolls client machines
  (tokens), authenticates agents (accounts), brokers consent, splices
  sessions, and audit-logs everything.

## Documentation

| Doc | For |
|-----|-----|
| [Quickstart](docs/quickstart.md) | machine owners: install, connect, approve — the 5-minute path |
| [Setup](docs/setup.md) | full reference: server ops, client flags, systemd service |
| [Architecture](docs/architecture.md) | contributors and security-minded readers: how the pieces fit |
| [Deployment & hardening](docs/deployment.md) | operators: firewall posture, sandboxing, cert/pin rotation, audit review |
| [Security self-review](docs/security-review.md) | threat model walk: verdicts per threat, gaps tracked in backlog |
| [Project brief](docs/project-brief.md) | intent, roles, settled design decisions |

## Building

```sh
./build.sh          # → dist/rhctl-{client,server}-linux-{amd,arm}64 + SHA256SUMS
```

Binaries are fully static (CGO off, pure-Go SQLite).

## Install (machine owner)

```sh
curl -fsSL https://github.com/epiclabs-cc/rhctl/releases/latest/download/install.sh | sh
```

Verifies against the published SHA256SUMS; installs to `/usr/local/bin`
(or `~/.local/bin` without root). Then see the
[quickstart](docs/quickstart.md) — you'll need an enrollment token from
your operator.

## Security posture

- TLS on every link (1.2 minimum), with **trust-on-first-use certificate
  pinning** on by default; the pin check survives `-insecure-skip-verify`.
  Details and rotation: [deployment.md](docs/deployment.md).
- Enrollment tokens and agent secrets are shown once, stored hashed.
- Sessions are per-request, per-approved; no standing remote access outside
  explicit service mode (see [setup.md](docs/setup.md)).
- Audit log: connects, consents, sessions, severs, admin actions.

## Status & license

v1.x is in active development. Apache-2.0 licensed — see
[LICENSE](LICENSE).
