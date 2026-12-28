# Security self-review against the threat model

Self-review of the v1.x codebase against the brief's security posture
([project-brief.md](project-brief.md)). Facts verified against source
(commit 14149f4); each finding cites the enforcing code or test. Format:
threat → current mechanism → verdict (**covered** / **partial** / **gap**).
Every gap is carried to `.scratch/rhctl-v1/backlog.md` — nothing is fixed
inside this review (findings only, per the ticket).

## Threat walk

### 1. MITM on client→server

**Mechanism:** TOFU pinning (`internal/transport`). First connect records the
server leaf cert's SHA-256 fingerprint into the pin store; every later dial
hard-refuses on mismatch (`DialClientTOFU`, transport.go:47-51, `ErrPinMismatch`),
even with `-insecure-skip-verify` (ordering at transport.go:34-56). TLS 1.2
minimum. Store hygiene is sound: dir 0700, temp-file + `Chmod(0600)` + atomic
rename (pins.go:101-123); corrupt JSON fails startup (`LoadPins` error →
`log.Fatalf`, main.go:46-49) rather than silently re-pinning.

**Verdict: covered** for a *network* attacker. Scope limits, stated plainly:

- **partial (local attacker):** pins.json is user-owned with no integrity
  protection — a local attacker with the user's rights can rewrite a pin and
  thereby pin their own cert. TOFU defends the network leg only, never local
  compromise. *(gap → backlog: document scope, consider OS keyring/MAC later)*
- **partial (rotation UX):** pins are keyed by the dialed address string; the
  server cert regenerates at every server restart, so each restart re-triggers
  refusals until clients forget the pin. `Pins.Forget` exists (pins.go:86) but
  **no CLI exposes it** — deletion of the file is the only mechanism. *(gap →
  backlog: pin-management CLI or documented procedure)*
- **agent side:** there is no agent binary in-tree; agent TLS verification
  cannot be assessed here. *(gap → backlog: define agent-side trust model)*

### 2. Token theft

**Mechanism:** tokens are `rh-` + base64url(32 random bytes) (`enroll.go:18`),
stored server-side as SHA-256 only (`internal/store`), revoked via
`token revoke` (audited). Client accepts `-token` (ps-visible) or
`RHCTL_TOKEN` (same-user-readable via /proc only).

**Verdict: partial.**
- Under the shipped systemd unit: **covered** — `EnvironmentFile=/etc/rhctl/client.env`
  (0600) or unit `Environment=` under `DynamicUser=yes` keeps the token out of
  argv and invisible to other users.
- Manual `-token` invocation leaks the token to `ps`. *(gap → backlog: warn in
  docs, or read from a 0600 file/stdin)*

### 3. Consent bypass

**Mechanism:** audited the full path (`internal/server/broker.go`,
`internal/hostctl/hostctl.go`): agent `agent_request` → server discards
agent-supplied ids, mints a crypto-random session id (broker.go:191-194) →
forwards to client → **only** a client-originated `TypeAccept` (from the local
user's click/key) opens the shell stream. The server never opens streams
unsolicited; the client's control loop acts on nothing but `agent_req` and
`TypeEnd` (hostctl.go:175-184); unknown types are silently ignored.

**Verdict: covered.** Residual hardness worth stating: the client's Accept is
not cryptographically bound to the specific pending request it displayed —
any Accept with a pending session id completes that session. Exploitation
requires controlling the server *and* guessing a crypto-random id in flight,
so it is theoretical; noting it keeps the model honest. *(no backlog item —
design acceptable for v1.x)*

Related finding: the **web UI has no origin protection** — no Host check, no
CSRF token, no CORS restrictions on POST `/connect`, `/disconnect`, `/answer`
(ui.go). A malicious webpage in the user's browser can blind-POST approvals
(form posts skip preflight), and DNS-rebinding can read pending session ids
off the page. Loopback binding reduces but does not remove this. *(gap →
backlog: Origin/Host validation on the UI)*

Also: `agent_req` floods — the server can queue unbounded pending requests
(hostctl.go:176-179), rendering the UI unusable. *(gap → backlog: cap
pending requests)*

### 4. Framing abuse

**Mechanism:** `protocol.Conn` caps lines at 1 MiB incrementally — oversized
input is drained to the newline without buffering it, then errors terminally
(conn.go:70-96); malformed JSON is terminal (server.go:127). Worst case per
line ≈ 1 MiB + bufio overhead. Covered by ticket 10 tests.

**Verdict: covered.** Cheap residual: a peer can send unlimited
newline-free bytes draining through a 4 KiB buffer (CPU/IO only). *(not
backlogged — negligible)*

### 5. Audit gaps

Claimed: connects, consents, sessions, severs, admin actions.
Actually audited: `token_issue`, `token_revoke`, `agent_add` (admin);
`connect`, `reject`, `disconnect`, `agent_connect`, `agent_reject`,
`agent_disconnect`, `agent_request`, `agent_open`, `session_end`
(reasons: incomplete / client_severed / agent_left / shell_exit).
Heartbeat pings deliberately excluded (ticket 11).

**Verdict: partial.** Not audited, security-relevant: client deny decisions
(consent outcomes are the point of the product); duplicate-connection
rejections; answers to unknown/expired sessions; agent error paths such as
"authentication unavailable" (server.go:152). *(gap → backlog: audit deny +
auth-unavailable at minimum)*

### 6. Agent-side abuse

**Mechanism:** bcrypt verification with a genuine dummy-hash timing
equalizer for unknown agent names (server.go:156-166, 218-221). Agents can
request sessions only against currently-connected token-valid clients; ids
are server-minted, so no client spoofing from the agent side. Any
authenticated agent may request any online client — the client's consent is
the gate, matching the brief.

**Verdict: partial.** **No rate limiting or lockout** on agent auth: online
brute force at bcrypt speed is possible against `:7781`. *(gap → backlog:
per-source failure backoff)* Related: an **unauthenticated peer can hold a
connection open indefinitely** — no read/write deadlines anywhere in the
server's connection handling, so dead or hostile sockets hold goroutines
forever. *(gap → backlog: deadlines + idle reaping)*

### 7. Supply chain / build / shell

**Mechanism:** 5 direct deps (bubbletea, creack/pty, hashicorp/yamux,
x/crypto, modernc.org/sqlite) + ~24 indirect, no vendoring; `build.sh` ships
`CGO_ENABLED=0 -trimpath -ldflags="-s -w"`. Shell spawn is hardcoded
(`/bin/bash --norc -i`, fallback `/bin/sh -i`, shell.go:16-19) — no
agent/user-controllable argv, no injection surface at spawn; the agent
receives raw PTY I/O by design. Client-side shell sandboxing equals the
client process's systemd sandbox (shipped unit hardening listed in
deployment.md); when run manually the shell inherits the invoking user's
full rights.

**Verdict: covered** for injection; **partial** on supply chain (no vendoring
/ lockfile pinning review, no govulncheck). *(gap → backlog: run govulncheck
in CI; revisit vendoring)*

## Summary table

| Threat | Verdict | Enforcing code |
|---|---|---|
| MITM client→server | covered (network) / partial (local, rotation) | transport.go, pins.go; agent trust now decided: ADR-0001 |
| Token theft | partial (systemd fine; `-token` leaks to ps) | main.go, unit |
| Consent bypass | covered (web-UI origin + request-flood are adjacent gaps) | broker.go, hostctl.go, ui.go |
| Framing abuse | covered | protocol/conn.go + ticket 10 tests |
| Audit gaps | partial (deny & auth-unavailable unaudited) | server.go, broker.go |
| Agent-side abuse | partial (no rate limit, no deadlines) | server.go |
| Supply chain / shell | covered (injection) / partial (deps) | build.sh, shell.go, go.mod |

## Backlog items raised

1. **Web UI origin protection** — Host/Origin check or CSRF token on
   POST routes; blocks drive-by approval and DNS-rebinding reads. (highest)
2. **Connection deadlines** — read/write/idle deadlines on all server
   connections; prevents indefinite goroutine/socket holding.
3. **Agent auth rate limiting** — per-source failure backoff or lockout.
4. **Audit deny + auth-unavailable** — consent outcomes belong in the audit
   trail; duplicate-connection rejections too.
5. **Pending-request cap** — bound `hostctl.pending` so the server can't
   flood the UI.
6. **Pin-management CLI** — expose `Pins.Forget` (e.g. `rhctl-client -forget-pin ADDR`);
   rotation today requires file deletion.
7. **`-token` ps exposure** — CLOSED by ticket 25: `-tokenfile PATH`
   (0600-enforced) and `-token -` (stdin); precedence
   `-token` > `-tokenfile` > stdin > `RHCTL_TOKEN`.
8. **Agent trust model** — CLOSED by ticket 26 / ADR-0001: WebPKI
   verification for agents (LB-fronted deployments), TOFU as documented
   fallback; implementation follow-up is ticket 29 (client webpki mode).
9. **govulncheck in CI** — DONE by ticket 27: `scripts/vulncheck.sh`
   (toolchain-aware); go.mod bumped to go 1.26.12, which also cleared 23
   reachable stdlib findings. Baseline: **No vulnerabilities found**;
   CI workflow file waits for the repo landing (ticket 28).

## Method note

Static review by code inspection (two parallel evidence passes over
cmd/, internal/, packaging/, build.sh, go.mod), facts cited to source lines
at commit 14149f4. Automated follow-ups (govulncheck, parser fuzzing)
deliberately left to a separate ticket per the ticket's shape decision.
