# 09: Systemd unit and packaging polish

**What to build:** the client's "run as a service" mode ships for real: a documented systemd unit (user or system level, with the operator choosing how to pass server/token flags) plus build instructions/CI outputs producing static linux-amd64 and linux-arm64 binaries. Final operability slice, only meaningful once the behavior it packages is real.

**Blocked by:** 07 (immediate-sever semantics).

**Status:** ready-for-agent

- [ ] Documented systemd unit installs and starts the client as a service; UI reachable on localhost after reboot.
- [ ] Service mode never implies standing access — sessions still require per-session consent.
- [ ] Static binaries build for linux-amd64 and linux-arm64 without CGO.
- [ ] README/install doc covers download, enroll, connect, and service setup.
