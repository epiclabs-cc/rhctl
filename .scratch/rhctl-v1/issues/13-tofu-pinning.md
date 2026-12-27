# 13: TOFU certificate pinning for the client

**What to build:** today the client can only trust the server by skipping TLS verification (-insecure-skip-verify), which lets any MITM on the path steal the enrollment token on first connect. Implement trust-on-first-use: on the first successful TLS handshake, the client persists the server certificate's fingerprint (pin); on every later connect, verification requires the pinned fingerprint and refuses to talk to a server presenting a different one (with a loud, actionable error — the escape hatch for legitimate server-cert rotation is a documented operator action, e.g. deleting the pin file, not a silent fallback). The pin store is a small local file owned by the client (location decision recorded here; must respect the systemd unit's ProtectSystem=strict — the client currently writes nothing, this becomes its first writable path, so either keep unit hardening and pin a tiny ReadWritePaths= dir, or store in a place that needs no extra grant). README security-posture section updated; -insecure-skip-verify remains but its docs move to "unpinned bootstrap only".

**Blocked by:** 12 (TUI — sequencing decision; pinning is bigger-surface than the others but order among 11/12/13 is flexible. If pinning lands before the TUI extraction, keep the change inside the transport dial seam so it doesn't churn the UI work).

**Status:** ready-for-agent

- [ ] First connect pins the server cert fingerprint; pin is persisted locally.
- [ ] Later connects verify against the pin; mismatch = hard refusal with actionable error.
- [ ] Server cert rotation has a documented, operator-run recovery path.
- [ ] Pin storage works under the shipped systemd unit's sandboxing (unit updated if a writable path is needed).
- [ ] Harness test: MITM simulation (different cert after pinning) is refused; same cert accepted; first-connect-with-existing-pin of wrong cert refused.
- [ ] README security posture updated; -insecure-skip-verify docs say what it now means alongside pinning.

## Comments

- Debt origin: v1 review + README already warn the flag is unsafe; this ticket makes trust real. One-time read of the pin file is acceptable; keep format trivial (hex fingerprint + server addr).
