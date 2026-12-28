# Architecture

How rhctl's pieces fit. Intent and settled decisions live in
[project-brief.md](project-brief.md); this is the mechanical reality.
Terms follow [GLOSSARY.md](../GLOSSARY.md) when it exists.

## Roles and connections

```
agent ──TLS──▶ server ◀──TLS── client (dialer)
                 │
                 ▼
             spliced shell session (client-dialed, agent-operated)
```

The **client** is the dialer. It opens one persistent TLS connection to the
server's single listener (`:7781`) and multiplexes everything over it with
**yamux**: the first stream is the *control stream* (newline-delimited JSON
messages, 1 MiB line cap, `internal/protocol`); each **approved session**
opens one additional stream carrying the interactive shell.

Note the asymmetry with the brief's "reverse tunnel" phrasing: mechanically
there is no inbound TCP to the client ever. The server splices the agent's
shell bytes onto the client-dialed stream in both directions
(`internal/server/broker.go`). Default posture stays closed: firewalls that
block all inbound traffic are compatible with rhctl.

The **agent** connects to the same listener over TLS and authenticates with
`TypeAgentAuth` (name + secret; bcrypt-verified with a dummy-hash timing
equalizer). The agent sees consenting clients and requests a session via the
server; there is no direct agent↔client connection.

## Consent state machine (client side)

Owned by `internal/hostctl.State`; both UIs are views over it.

- **disconnected** — no TLS connection (or torn down).
- **connecting/connected** — control stream established, `Hello` (hostname +
  user identity) accepted by the server (`Welcome`); 30 s ping heartbeat
  refreshes presence.
- **pending request** — server relays an agent request; client UI surfaces it.
- **approved** — client sends `TypeAccept` and *it* opens the shell stream and
  runs an interactive PTY (`shell.Run`). Approval must happen within the
  server's 10-second splice window (`internal/server/broker.go`).
- **denied** — `TypeDeny`, no stream opened.
- **severed** — `Disconnect()` tears down the entire yamux session
  immediately; the server audits `session_end reason=client_severed`.

Both UIs (web on `127.0.0.1:7780`, Bubble Tea TUI via `-mode tui`) call the
same State methods; approve/deny/disconnect behave identically in both.

## Trust on first use (TOFU)

The server presents a self-signed ECDSA P-256 certificate (CN
`rhctl-server`, one-year validity), regenerated at each start. On first
connect the client records the leaf certificate's SHA-256 fingerprint in
`$RHCTL_HOME/pins.json` (default `~/.config/rhctl/pins.json`; the systemd
unit sets `RHCTL_HOME=/var/lib/rhctl`). Every later connection is
hard-refused on mismatch (`ErrPinMismatch`), even with
`-insecure-skip-verify`. Because the cert is ephemeral, **every server
restart re-pins** — rotation is therefore "restart the server and delete the
pin file on clients you manage". TLS minimum version is 1.2 on all links.

## Identity and enrollment

Enrollment tokens are `rh-` + base64url(32 random bytes) (43 base64 chars,
so ~46 characters total), issued by
`rhctl-server token issue`, shown once, stored server-side as SHA-256 hashes.
Revocation (`token revoke`) closes future enrollment. Agent accounts are
created with `agent add <name>`, secret shown once, bcrypt-hashed.

## TLS trust models (ADR-0001)

Two sanctioned verification modes, chosen per deployment:

- **WebPKI (recommended, designed-for):** standard CA-chain verification
  with hostname match, for deployments fronting the server with a TLS-
  terminating load balancer (certs renew transparently — no pin churn).
  Agents default to this.
- **TOFU (fallback):** the pinning mechanism below, for direct connections
  to the server's self-signed cert. Clients default to this; agents opt in
  for LB-less deployments.

Full reasoning and consequences (including the LB→server re-encryption
requirement): [docs/adr/0001-agent-tls-trust-model.md](adr/0001-agent-tls-trust-model.md).

## Audit

All brokered activity is audit-logged in the server's SQLite (WAL) database:
`token_issue`, `token_revoke`, `agent_add` (admin actions); `connect`,
`reject`, `disconnect`, `duplicate_connect`, `agent_connect`, `agent_reject`,
`agent_disconnect`, `auth_unavailable`, `agent_request`, `deny` (a consent
outcome — agent and session recorded), `stale_answer` (answer for an unknown
or consumed session), `agent_open`, and `session_end` with reason
`client_severed | agent_left | shell_exit | incomplete`. Heartbeat pings are
deliberately not audited.
