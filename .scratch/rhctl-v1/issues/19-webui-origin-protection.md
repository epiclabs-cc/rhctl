# 19: Web UI origin protection

**What to build:** the localhost consent UI refuses requests that didn't come
from the user's own browsing context. A malicious webpage open in the owner's
browser can currently blind-POST approvals to `http://127.0.0.1:7780/answer`
(form posts skip CORS preflight) and a DNS-rebound hostname can read pending
session ids off the page. POST routes (`/connect`, `/disconnect`, `/answer`)
and the page GET must validate the Host is loopback (rebinding kills it) and
the Origin (when present) is the UI's own origin; otherwise 403. Test with a
spoofed-Host request and a cross-site Origin.

**Design stance:** keep the UI dependency-free (stdlib net/http middleware;
no CSRF framework). Loopback-bind alone is not sufficient — that's the point.

**Blocked by:** —

**Status:** ready-for-human

- [x] GET renders only for loopback Host (rebound hostname rejected).
- [x] POSTs rejected (403) when Origin present-and-foreign; accepted from the UI's own origin and non-browser clients (curl, systemd tooling).
- [x] Tests cover spoofed Host, foreign Origin, and legitimate same-origin flows.

## Comments

- From security-review.md gap 1 (highest). Finding at docs/security-review.md §3.
- Done 2026-12-28: sameOriginGuard middleware (stdlib only) wraps the whole mux — Host must resolve to a loopback IP or "localhost" (kills rebinding), and any Origin header not exactly `http://<Host>` is 403 (kills drive-by posts). No-Origin requests still pass (curl/tooling). One subtlety: 403 for scheme-mismatched Origin (https://) too, since only our exact origin is trusted. TestSameOriginGuard covers all 8 cases.
