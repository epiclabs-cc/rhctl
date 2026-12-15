# rhctl v1 — consent-driven remote shell support

**Status:** ready-for-agent

## Problem Statement

When a machine's owner needs remote help troubleshooting, today's options are
either ad-hoc (SSH credentials handed over, never cleanly revoked) or
heavyweight (VPN access, standing accounts). The owner has no easy way to say
"help me now" and "stop now" — access is either awkward to grant or lingers
past the moment it was needed.

## Solution

rhctl: a self-contained binary on the remote host serving a localhost web UI.
The owner opts in with one button; a support agent on the central server sees
the consenting client and opens an interactive shell through a reverse
tunnel. Disabling severs everything instantly. Default posture is closed;
nothing is granted automatically.

The full intent, roles, and settled design decisions live in
`docs/project-brief.md`. This spec covers the v1 slice: token-enrolled
clients, agent-initiated shell sessions, TLS + yamux transport, SQLite-backed
server state, and audit logging.

## User Stories

1. As a remote host owner, I want to download one static binary for my
   architecture (amd64 or arm64), so that setup is a single copy + run.
2. As a remote host owner, I want to enroll with a token issued by the
   server's operator, so that only authorized hosts link to the server.
3. As a remote host owner, I want a localhost web page showing my connection
   state at all times, so that I always know whether support access exists.
4. As a remote host owner, I want a single "Connect" button, so that opting
   in to a support session takes one click.
5. As a remote host owner, I want a single "Disconnect" button that severs
   the link immediately, so that I can cut off support access at any moment,
   even mid-command.
6. As a remote host owner, I want access requests to require my explicit
   approval in the UI, so that no agent can open a shell without my consent.
7. As a remote host owner, I want the binary to make no outbound connection
   until I connect, so that my default posture is closed.
8. As a remote host owner, I want to run rhctl as a systemd service, so that
   the control UI survives reboots without me re-launching it.
9. As a support agent, I want to log in to the server with my own account,
   so that my actions are attributable to me.
10. As a support agent, I want a list of currently-connected clients (host,
    user, seen-at), so that I know whom I can help right now.
11. As a support agent, I want to request a shell on a connected client, so
    that I can troubleshoot it.
12. As a support agent, I want to know when the client approves or denies my
    request, so that I don't wait on a silent wall.
13. As a support agent, I want my shell session to end the instant the client
    disconnects, so that I never operate a host the owner has cut off.
14. As a server operator, I want to issue enrollment tokens, so that I
    control which hosts may enroll.
15. As a server operator, I want to revoke a token, so that a lost or
    compromised host can't reconnect.
16. As a server operator, I want to create agent accounts, so that I control
    who can support clients.
17. As a server operator, I want connect/disconnect/session events in an
    audit log, so that I can answer "who touched what, when".
18. As a server operator, I want all traffic TLS-encrypted, so that support
    sessions can't be intercepted on the wire.
19. As a server operator, I want the server to be one binary + one SQLite
    file, so that self-hosting has near-zero operational burden.
20. As a server operator, I want to supply my own TLS certificate (or have
    one auto-generated), so that the server fits both casual and strict
    deployments.

## Implementation Decisions

Decided in the grilling session (recorded in `docs/project-brief.md`):

- **Go, Linux amd64/arm64**, two binaries (client, server), static, no CGO
  (SQLite via the pure-Go driver).
- **Transport**: the client holds one persistent outbound TLS connection to
  the server; a yamux session multiplexes a control stream plus one stream
  per shell session. The agent reaches the client exclusively through the
  server (reverse tunnel). Agent↔server uses HTTPS/WebSocket.
- **Consent flow**: agent request → server forwards on the client's control
  stream → client UI shows approve/deny → client answers Accept/Deny → only
  then does the server splice the streams. The server never grants access on
  its own; Disable closes all streams at once.
- **Identity**: enrollment tokens (random, SHA-256 hashed at rest, compared
  digest-to-digest); agent accounts with hashed secrets on the server.
  Token revocation = the server rejects the Hello.
- **Server state**: SQLite in WAL mode — clients, agents, audit tables
  (schema exists in the store package).
- **Audit**: append-only events (connect, disconnect, agent_open,
  session_end) with timestamps, client ids, and details.
- **TLS**: everywhere from day one. v1 ships an ephemeral self-signed server
  cert plus a client bootstrap flag to skip verification; a follow-up adds
  TOFU pinning or operator-supplied certs.
- **Packaging**: single static binary + documented systemd unit for the
  "configured as a service" mode.

Existing scaffold (this is a continuation, not greenfield): protocol message
types, TLS+yamux transport helpers, token issuance/hashing, SQLite store, a
minimal client web UI with connect/disconnect, and a server accept/Hello
loop already build and pass a local smoke test.

## Testing Decisions

- Tests exercise external behavior through the widest seam available: the
  two binaries talking over the wire. A test spins up the server on a
  loopback port, connects a client, and asserts on observable outcomes
  (registration visible to agents, audit rows written, session spliced after
  approval, all streams dead after disable).
- The control-message protocol is tested by encoding/decoding round trips
  and by the server's reaction to malformed Hellos — not by inspecting
  internal call graphs.
- Token/hash behavior is tested through the store: issue, persist, verify,
  reject-after-revoke.
- Prior art: the smoke test performed during scaffolding (server + client on
  ephemeral ports, HTTP assertions against the client UI) is the template for
  the automated integration tests.

## Out of Scope

- File transfer, screen share, or any modality beyond an interactive shell.
- Peer-to-peer transports, including WireGuard (candidate for a future
  standing "service mode").
- Session I/O recording (the audit design leaves room for it).
- mTLS certificate management; native packages (.deb/.rpm).
- Windows/macOS clients; hosted/cloud deployment.
- Agent-facing UI polish beyond what's needed to demo the flow.

## Further Notes

- The client web UI is the sole client-side control plane; there is no
  CLI-only override of the consent flow.
- "Configured as a service" only removes the need to re-launch the binary;
  it never implies standing access — sessions still require per-session
  consent.
- The server's self-signed-cert bootstrap mode is deliberately temporary and
  flagged (`-insecure-skip-verify` on the client) so it can't pass unnoticed.
