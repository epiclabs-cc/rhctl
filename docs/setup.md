# Setup

Operator (server) and machine-owner (client) reference. Quickstart path:
[quickstart.md](quickstart.md). How it works: [architecture.md](architecture.md).

## Server

```sh
sudo install dist/rhctl-server-linux-amd64 /usr/local/bin/rhctl-server
rhctl-server                              # serve mode
rhctl-server token issue                  # → print-once enrollment token
rhctl-server agent add alice              # → print-once agent secret
```

| Flag    | Default   | Meaning                                          |
|---------|-----------|--------------------------------------------------|
| `-addr` | `:7781`   | listen address for client **and** agent connections |
| `-db`   | `rhctl.db`| SQLite file (WAL mode); relative to CWD          |
| `-version`/`--version` | — | print version |

Admin subcommands (all accept `-db`): `token issue`, `token revoke <client-id|token>`,
`agent add <name>`. Secrets print once; only hashes are stored. Every admin
action is audit-logged.

**Backups:** the database is a single SQLite file — stop the server (or rely
on WAL) and copy `rhctl.db`. Tokens and agent hashes live only there.

No systemd unit ships for the server in v1; run it under your supervisor of
choice. Note the server regenerates its self-signed certificate on every
start — clients re-pin after each restart (see [deployment.md](deployment.md)).

## Client

```sh
RHCTL_TOKEN='rh-…' rhctl-client -server SERVER:7781
```

Precedence: `-token` arg > `-tokenfile` > `-token -` (stdin) > `RHCTL_TOKEN`.
Prefer `-tokenfile` or the env var over an argv `-token`: anything on the
command line is visible to `ps`. The tokenfile is rejected unless mode 0600.

| Flag                     | Default            | Meaning |
|--------------------------|--------------------|---------|
| `-server`                | *(required)*       | server address `host:7781` |
| `-token`                 | env `RHCTL_TOKEN`  | enrollment token (`rh-…`); `-token -` reads one line from stdin. Note: argv values are ps-visible |
| `-tokenfile`             | *(none)*           | file holding the token, **mode 0600 required** — the ps-safe alternative |
| `-addr`                  | `127.0.0.1:7780`   | localhost web UI listen address |
| `-mode`                  | `web`              | `web` or `tui` |
| `-pinfile`               | `$RHCTL_HOME/pins.json`, else `~/.config/rhctl/pins.json` | TOFU pin store (tofu mode only) |
| `-tls-mode`              | `tofu`             | `tofu` (pin store verification, default) or `webpki` (standard CA-chain verification for load-balancer deployments — see [deployment.md](deployment.md), ADR-0001). In webpki mode the pin store is inert |
| `-tls-ca`                | system roots       | webpki mode only: PEM file with the root CA(s) to trust (e.g. your organization's CA) |
| `-tls-server-name`       | host part of `-server` | webpki mode only: hostname to verify against the certificate SAN |
| `-no-pins`               | off                | disable pinning (not recommended) |
| `-insecure-skip-verify`  | off                | tofu mode only: bootstrap without chain verification; the pin check still applies. Rejected (loudly) in webpki mode |
| `-version`/`--version`   | —                  | print version |

Install as a service (after the installer or manual binary install):

```sh
sudo cp packaging/systemd/rhctl-client.service /etc/systemd/system/
sudo systemctl enable --now rhctl-client
sudo systemctl edit rhctl-client
```

In the editor, blank the packaged ExecStart first, then set yours:

```ini
[Service]
ExecStart=
ExecStart=/usr/local/bin/rhctl-client -server YOURSERVER:7781
Environment=RHCTL_TOKEN=rh-…
```

```sh
sudo systemctl restart rhctl-client
```

The unit runs as a dynamic user with `StateDirectory=rhctl`
(`/var/lib/rhctl`, holding the pin store). Enabling it means the client
reconnects automatically — that is the brief's deliberate "configured as a
service" mode; the consent UI still gates every individual session.
