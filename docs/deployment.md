# Deployment & hardening checklist

For operators running the server, and anyone managing fleets of clients.
Reference: [setup.md](setup.md), [architecture.md](architecture.md).

## Network posture

- The **client needs only outbound** TLS to `SERVER:7781`. Its UI listens on
  `127.0.0.1:7780` (loopback only). A firewall denying all inbound traffic to
  clients is the intended posture, not an obstacle.
- The **server** must accept inbound TLS on its listen address (default
  `:7781`) from both clients and agents. TLS 1.2 minimum on all links.

## systemd sandboxing (client unit as shipped)

`packaging/systemd/rhctl-client.service` already includes: `DynamicUser=yes`,
`NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`,
`RestrictAddressFamilies`, `RestrictNamespaces`, `RestrictSUIDSGID`,
`LockPersonality`, `MemoryDenyWriteExecute`, `SystemCallArchitectures=native`,
and an empty `CapabilityBoundingSet=`. Don't weaken these when overriding
ExecStart via `systemctl edit` — overlay sections only replace what you write,
so ship your ExecStart/Environment without touching the hardening lines.

## TLS posture & load balancers

- TLS 1.2 minimum on all links (client→front, agent→front).
- **Behind a load balancer:** TLS terminates at the LB with a WebPKI cert;
  peers verify the CA chain (ADR-0001), so no pinning is involved.
- **LB→server leg:** the TLS contract does NOT end at the LB. Re-encrypt
  (LB↔server TLS, verifying the server's self-signed cert or adding mTLS
  at the backend). Plain TCP on this leg strips TLS internally and is not
  a supported posture.
- Direct-to-server deployments (no LB): TOFU pinning as described below.

### Client flags (implemented)

LB-fronted clients opt in with:

```sh
rhctl-client -server LB-HOSTNAME:7781 -tls-mode webpki [-tls-ca org-root.pem] [-tls-server-name CERT-SAN]
```

- Default `-tls-mode tofu` is unchanged behavior.
- `webpki` verifies the CA chain + SAN and ignores the pin store entirely —
  LB certificate rotation is transparent, no `pin forget` churn.
- `-tls-ca` narrows trust to a specific PEM (e.g. your org's root); default
  is the system roots.
- `-tls-server-name` overrides the verification name when the LB cert's SAN
  differs from the dialed address.
- `-insecure-skip-verify` is rejected in webpki mode: verification IS the
  mode. Bootstrap convenience belongs to tofu.

## Pin store (TOFU)

TOFU is the **fallback** trust mode for direct connections (ADR-0001);
deployments fronting the server with a TLS-terminating load balancer use
WebPKI verification instead and skip pinning entirely.

- Location: `$RHCTL_HOME/pins.json` (unit: `/var/lib/rhctl/pins.json`),
  else `~/.config/rhctl/pins.json`; written 0600 atomically.
- Pins are keyed by the address string exactly as dialed — DNS name and IP
  produce separate pins; be consistent in configs.
- **Certificate rotation:** the server cert is self-signed and regenerated on
  each server start, so planned rotation is: stop server → restart → delete
  the pin entry (currently: remove the `addr` key from `pins.json`, or the
  file) on affected clients → they re-pin on next connect. Verify the new
  fingerprint out-of-band if you can; deleting the pin blindly re-enables
  first-use trust for one connection.
- Clients only ever reconnect successfully to a server whose cert matches the
  pin — an attacker with a different cert is refused even if TLS chain
  validation is skipped.

## Secrets

- Enrollment tokens and agent secrets print once at creation; rotate by
  issuing a replacement and revoking the old one (`token revoke`).
- Back up the server's `rhctl.db` (contains only hashes, not secrets) — see
  [setup.md](setup.md#server). A plain copy of a live WAL database can be a
  torn snapshot; stop the server first when consistency matters.

## Audit review

All connect/consent/session/admin events land in the server's audit log
(event names in [architecture.md](architecture.md#audit)). Recommended
routine: review `session_end` reasons and `agent_request` cadence for
patterns (unexpected hours, repeated denies followed by an approve).

## Known gaps (v1.x, honest list)

- SHA256SUMS in releases is unsigned — a compromised release host could swap
  binary and checksums together. Verify fingerprints out-of-band for
  high-assurance installs.
- No server systemd unit ships in v1; run the server under your own
  supervisor.
- Per-pin removal now exists (`rhctl-client pin list|forget ADDR`); there
  is still no bulk-rotate command — forgetting every pin means deleting the
  file.
- mTLS and full session I/O recording are deferred (see project-brief).
