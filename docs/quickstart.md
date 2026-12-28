# Quickstart (machine owner)

You need: an enrollment token from your operator (looks like `rh-…`, about
46 characters total) and the address of their rhctl server (`SERVER:7781`).

## 1. Install the client

One line (inspect first if you prefer: `curl -fsSLO URL/install.sh && sh install.sh`):

```sh
curl -fsSL https://github.com/epiclabs-cc/rhctl/releases/latest/download/install.sh | sh
```

This detects your architecture (amd64/arm64), verifies the download against
the published SHA256SUMS, and installs `rhctl-client` to `/usr/local/bin`
(or `~/.local/bin` if you have no root). Manual alternative: grab
`rhctl-client-linux-<amd64|arm64>` from the release page and install it
yourself.

## 2. Connect

```sh
RHCTL_TOKEN='rh-…' rhctl-client -server SERVER:7781
```

The client dials the server (outbound only — nothing listens on your
machine except a localhost UI) and prints the UI address.

## 3. Watch and approve

Open **http://127.0.0.1:7780**. When an agent requests a session you'll see
the request; click **approve** to open one interactive shell, or **deny**.
The connection view also has **disconnect**, which cuts the session
instantly, even mid-command.

Headless box? Run the same flow in the terminal instead:

```sh
RHCTL_TOKEN='rh-…' rhctl-client -server SERVER:7781 -mode tui
```

Keys: `c` connect, `d` disconnect, `up`/`down` select, `a` approve, `n` deny,
`q` quit (quitting disconnects too).

That's it. Nothing runs without your click, and access dies the moment you
disconnect. For running it permanently as a systemd service, see
[Setup](setup.md).
