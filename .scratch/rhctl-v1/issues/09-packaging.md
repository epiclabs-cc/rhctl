# 09: Systemd unit and packaging polish

**What to build:** the client's "run as a service" mode ships for real: a documented systemd unit (user or system level, with the operator choosing how to pass server/token flags) plus build instructions/CI outputs producing static linux-amd64 and linux-arm64 binaries. Final operability slice, only meaningful once the behavior it packages is real.

**Blocked by:** 07 (immediate-sever semantics).

**Status:** ready-for-human

- [x] Documented systemd unit installs and starts the client as a service; UI reachable on localhost after reboot.
- [x] Service mode never implies standing access — sessions still require per-session consent.
- [x] Static binaries build for linux-amd64 and linux-arm64 without CGO.
- [x] README/install doc covers download, enroll, connect, and service setup.

## Notes

- `build.sh`: CGO off, `-trimpath -ldflags "-s -w"`, dist/ artifacts for
  both arches; verified statically linked via `file` (incl. a real arm64
  build).
- Unit: system-level, DynamicUser + full systemd sandboxing (overall
  exposure 3.7 OK per `systemd-analyze security --offline`). Client writes
  no state, so the hardening is safe. Token flows in via
  `Environment=RHCTL_TOKEN=…` or an EnvironmentFile — the client binary
  gained RHCTL_TOKEN env support for exactly this (smoke-tested).
- README: operator + owner flows (enroll/issue → connect → approve),
  sandboxing rationale, and the `-insecure-skip-verify` caveat stated as
  unsafe bootstrap-only; pinning noted as planned (matches spec's TOFU
  deferral).
- Review-fixes applied: README/unit flag-style and `systemctl edit` blank
  ExecStart line corrected; contradictory per-owner-unit advice removed;
  token no longer on a shell line in the unit.
