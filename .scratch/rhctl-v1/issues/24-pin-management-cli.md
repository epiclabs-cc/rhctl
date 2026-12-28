# 24: Pin management CLI

**What to build:** cert rotation without hand-editing state files.
`Pins.Forget(addr)` exists in internal/transport but nothing calls it —
today the documented rotation procedure is "delete pins.json", which drops
pins for every server the user talks to. Add a client subcommand or flag
(e.g. `rhctl-client -forget-pin ADDR` or a `pin list|forget ADDR` mode) that
lists pinned addresses and forgets one. Update deployment.md's rotation
procedure to use it.

**Design stance:** reuse the existing flag-parsing style; the command acts
on the same pin store the client uses (respecting `-pinfile`/`RHCTL_HOME`).
No daemon interaction needed — offline file operation is fine.

**Blocked by:** —

**Status:** ready-for-agent

- [ ] List pins: address + fingerprint (+ file path used).
- [ ] Forget one pin by address; unknown address is a clean error.
- [ ] Works with -pinfile and RHCTL_HOME overrides.
- [ ] deployment.md rotation section updated to the new procedure.

## Comments

- From security-review.md gap 6. Finding at docs/security-review.md §1.
