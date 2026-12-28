# rhctl

Consent-driven remote support. A self-contained Go binary on the remote
Linux host serves a **localhost web UI** the machine's owner uses to opt in
to support sessions; a central server links consenting clients with support
agents, who reach the client through a reverse tunnel. Default posture is
closed: nothing happens on the machine without a per-session click from its
owner, and access can be severed at any instant.

## Components

- **rhctl-client** — runs on the machine needing help. Serves the consent
  UI on `127.0.0.1:7780`; with the owner's approval, opens exactly one
  shell session to the requesting agent.
- **rhctl-server** — the self-hosted rendezvous. Enrolls client machines
  (tokens), authenticates agents (accounts), brokers consent, splices
  sessions, and audit-logs everything.

## Building

```sh
./build.sh          # → dist/rhctl-{client,server}-linux-{amd64,arm64}
```

Binaries are fully static (CGO off, pure-Go SQLite).

## Setup (operator)

On the server host:

```sh
sudo install dist/rhctl-server-linux-amd64 /usr/local/bin/rhctl-server
rhctl-server &                        # serve mode (see -addr, -db)
rhctl-server token issue              # → print-once enrollment token
rhctl-server agent add alice          # → print-once agent secret
```

Every admin action is audit-logged. `token revoke <client-id|token>`
closes future enrollment; an owner may also disconnect at any time from
their UI.

## Setup (machine owner)

Your operator issues the enrollment token (see above) and hands it to you —
it is your machine's identity with the support server. Install the client
with the one-liner (inspect the script first if you prefer:
`curl -fsSLO URL/install.sh && sh install.sh`):

```sh
curl -fsSL https://github.com/OWNER/rhctl/releases/latest/download/install.sh | sh
```

It detects your architecture (amd64/arm64), downloads the matching binary,
verifies it against the published SHA256SUMS, and installs to
`/usr/local/bin` (or `~/.local/bin` without root). Overrides: `RHCTL_BASE_URL`,
`RHCTL_VERSION`, `RHCTL_INSTALL_TO`, `RHCTL_ELEVATE`.

Then either run it interactively:

```sh
RHCTL_TOKEN='rh-…' rhctl-client -server SERVER:7781
```

— which prints the localhost UI address, or install it as a service (the
installer already placed the binary for you):

```sh
sudo cp packaging/systemd/rhctl-client.service /etc/systemd/system/
sudo systemctl enable --now rhctl-client
sudo systemctl edit rhctl-client
```

In the editor that `systemctl edit` opens, write (note the required first
line that blanks the packaged ExecStart):

```ini
[Service]
ExecStart=
ExecStart=/usr/local/bin/rhctl-client -server YOURSERVER:7781
Environment=RHCTL_TOKEN=rh-…
```

Then restart: `sudo systemctl restart rhctl-client`.

Open **http://127.0.0.1:7780** to see pending support requests and approve
or deny each one. Disconnect there kills any active session immediately.

### Headless machines: terminal UI

On a server you administer over SSH, run the same consent flow in the
terminal instead of a browser:

```sh
RHCTL_TOKEN='rh-…' rhctl-client -server SERVER:7781 -mode tui
```

Keys: `c` connect, `d` disconnect, `up`/`down` select a pending request,
`a` approve, `n` deny, `q` quit (quitting also disconnects). Both UIs share
the same consent engine — approve, deny, and disconnect behave identically.

## Security posture

- TLS on every link, with **trust-on-first-use certificate pinning** on by
  default: the client records the server certificate's SHA-256 fingerprint
  on first connect (`/var/lib/rhctl/pins.json` under the systemd unit,
  `~/.config/rhctl/pins.json` otherwise) and hard-refuses any later
  connection whose certificate differs. Rotate the server certificate by
  deleting the pin (or the file) once you've verified the new cert
  out-of-band — that re-enables first-use trust for one connection.
  `-pinfile` moves the store; `-no-pins` disables pinning entirely (not
  recommended). `-insecure-skip-verify` does not weaken the pin check —
  the fingerprint is still enforced.
- Enrollment tokens and agent secrets are shown once, stored hashed.
- Sessions are per-request, per-approved; no standing remote access.
- Audit log: connects, consents, sessions, severs, admin actions.
