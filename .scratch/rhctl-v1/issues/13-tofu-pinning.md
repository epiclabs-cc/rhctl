# 13: TOFU certificate pinning for the client

**What to build:** today the client can only trust the server by skipping TLS verification (-insecure-skip-verify), which lets any MITM on the path steal the enrollment token on first connect. Implement trust-on-first-use: on the first successful TLS handshake, the client persists the server certificate's fingerprint (pin); on every later connect, verification requires the pinned fingerprint and refuses to talk to a server presenting a different one (with a loud, actionable error — the escape hatch for legitimate server-cert rotation is a documented operator action, e.g. deleting the pin file, not a silent fallback). The pin store is a small local file owned by the client (location decision recorded here; must respect the systemd unit's ProtectSystem=strict — the client currently writes nothing, this becomes its first writable path, so either keep unit hardening and pin a tiny ReadWritePaths= dir, or store in a place that needs no extra grant). README security-posture section updated; -insecure-skip-verify remains but its docs move to "unpinned bootstrap only".

**Blocked by:** 12 (TUI — sequencing decision; pinning is bigger-surface than the others but order among 11/12/13 is flexible. If pinning lands before the TUI extraction, keep the change inside the transport dial seam so it doesn't churn the UI work).

**Status:** ready-for-human

- [x] First connect pins the server cert fingerprint; pin is persisted locally.
- [x] Later connects verify against the pin; mismatch = hard refusal with actionable error.
- [x] Server cert rotation has a documented, operator-run recovery path.
- [x] Pin storage works under the shipped systemd unit's sandboxing (unit updated if a writable path is needed).
- [x] Harness test: MITM simulation (different cert after pinning) is refused; same cert accepted; first-connect-with-existing-pin of wrong cert refused.
- [x] README security posture updated; -insecure-skip-verify docs say what it now means alongside pinning.

## Notes

- **Storage decision:** default `$RHCTL_HOME/pins.json` if set, else
  `~/.config/rhctl/pins.json`; the systemd unit sets
  `StateDirectory=rhctl` + `RHCTL_HOME=/var/lib/rhctl`, so the dynamic
  user writes to `/var/lib/rhctl/pins.json` and `ProtectSystem=strict`
  stays intact (unit updated accordingly).
- **Keying:** pin is keyed by the addr string exactly as dialed — two
  spellings of one server (DNS vs IP) are two independent TOFU
  identities. Operators standardize on one spelling; documented in
  pins.go.
- `ErrPinMismatch` names rotation and MITM both; `-no-pins` kill-switch
  exists for exceptional cases but the documented recovery is deleting
  the pin entry (Forget in-process, or remove the file) after
  out-of-band verification of the new cert.
- Pin check runs regardless of `-insecure-skip-verify` — the flag only
  weakens CA-chain verification, never the pin.
- Hardening from review: temp file via os.CreateTemp (unpredictable
  name) + chmod 0600 + rename; Forget now holds the lock across persist
  (was a resurrect race); persist errors carry path context.
- Tests: first-connect pins the served fingerprint; matching pin
  accepted; mismatched pin refused (ErrPinMismatch); Forget then re-pin;
  store survives reload.

## Comments

- Debt origin: v1 review + README already warn the flag is unsafe; this ticket makes trust real. One-time read of the pin file is acceptable; keep format trivial (hex fingerprint + server addr).
