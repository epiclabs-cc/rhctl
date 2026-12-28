# 16: curl|bash installer for the client

**What to build:** a one-line install for the machine owner: `curl https://…/install.sh | bash` (or piped through `sh`). Script: detects arch (uname -m → amd64/arm64), downloads the matching binary from **GitHub releases** (decision recorded 2026-12-27), verifies a checksum, installs to /usr/local/bin (sudo when needed; refuse cleanly on unsupported arch/OS), and prints the next step (token + `-server` invocation or systemd setup). The base URL should be a variable at the top so hosting can move later.

**Open questions to settle while implementing:**

- Exact repo/release URL (depends on where the repo lands — tracked as open debt).
- Checksum source: a SHA256SUMS file next to the assets, signed how in v1.x? (unsigned checksum file is still better than nothing; note the gap honestly).
- Whether the installer also writes the systemd unit or leaves that to the README.

**Design stance:** never `curl | bash` the binary itself — the script downloads, verifies, then installs; piping a *binary* to bash is a mistake. The script must fail loudly and leave nothing half-installed.

**Blocked by:** —

**Status:** ready-for-agent

- [ ] install.sh in repo root or scripts/, parameterized base URL.
- [ ] Arch detection amd64/arm64; explicit refusal otherwise.
- [ ] Checksum verification before install; clean failure with nothing half-written.
- [ ] sudo handling sane (use it only when target needs it, never silently).
- [ ] README links the one-liner (setup section for machine owners).

## Comments

- From backlog 2026-12-27: "Option to install the client using a simple 'curl ... | bash' command." Hosting decision: GitHub releases.
- Note: ticket 17 (docs review) should document what this installs — implement 16 before or alongside 17.
