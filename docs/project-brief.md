# rhctl — Remote Host Control

## Intent

rhctl makes remote support safe and consent-driven. A small, easy-to-install
binary runs on a **remote system** (the machine needing help); it serves a local
webpage on localhost and lets the machine's owner opt in to a support session at
their own pace. A **support agent** connects to a central server, sees consenting
clients, and reaches back into the remote system to troubleshoot or operate it —
only while the client permits it.

The product's defining property is consent: remote access is never granted by
default, never persists silently, and can be cut off from the client side at any
moment.

## Roles

- **Client** — the remote host user/system running the rhctl binary.
- **Server** — the rendezvous/link service that clients connect to and agents
  connect from.
- **Support agent** — the helper operating the remote system from the server
  side.

## Core behavior

- rhctl is a single self-contained binary on the remote system, designed for
  easy installation.
- The binary serves a built-in web page on `localhost` — the client-side UI for
  controlling the connection.
- Connecting to the server links the client and the server; the agent can then
  see the client connection from the server side and connect back to the remote
  system.
- The client-side user can enable and disable the connection at will at any
  time.
- Access to remote clients is never automatically granted from the server side,
  unless explicitly left open or configured as a service.
- Security is built in, not bolted on.

## Constraints and principles

- Default posture is closed: no inbound access to the client exists unless the
  client (or an explicit configuration choice) opens it.
- The client-side UI must make the current state obvious and controllable
  (connected / disconnected / open-for-service).
- Long-lived or standing access requires deliberate configuration ("as a
  service"), not an accident of leaving a session running.

## Decisions (settled in the grilling session)

- **Platforms**: Linux-only, amd64 and arm64, for both client and server.
- **Language**: Go for both binaries.
- **Packaging**: a single static binary with the client web UI embedded
  (`embed.FS`), plus a documented systemd unit for "configured as a service"
  mode. Native packages (.deb/.rpm) deferred.
- **Session (v1)**: interactive shell only. File transfer and screen share are
  follow-on tickets.
- **Transport**: the client makes one persistent outbound TLS connection to
  the server; the agent reaches the client over HTTPS/WebSocket through the
  server (reverse tunnel). Streams are multiplexed with yamux over TLS.
  Peer-to-peer and WireGuard are deferred; WireGuard is a candidate transport
  for a future standing "service mode".
- **Transport security**: TLS everywhere from day one — token-authed TLS for
  client→server, HTTPS/WSS for agent→server. No plaintext mode. mTLS cert
  management deferred.
- **Identity**: enrollment tokens issued by the server (pasted into the client
  UI or baked in at install); agents authenticate with accounts on the server.
  Revoking a token disconnects the client.
- **State**: SQLite in WAL mode on the server, holding enrollment tokens,
  client records and agent accounts.
- **Audit (v1)**: connect/disconnect events logged on the server. Full session
  I/O recording is deferred but the design leaves room for it.
- **Control plane**: the localhost web UI is the client user's sole control
  plane; disabling the connection severs all streams immediately, dropping the
  agent mid-command.
