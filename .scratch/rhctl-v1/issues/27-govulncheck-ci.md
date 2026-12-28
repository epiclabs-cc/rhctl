# 27: govulncheck in CI

**What to build:** continuous vulnerability checking of the dependency
surface (5 direct + ~24 indirect deps). Run `govulncheck ./...` as a CI step
(or a documented local command if no CI exists yet), non-blocking-warning
initially, and record how a failure is handled. Also note (not implement)
vendoring as a follow-on decision.

**Blocked by:** —

**Status:** ready-for-human

- [x] govulncheck runs (script target).
- [x] Failure-handling convention recorded in the script header.
- [x] Baseline result captured (clean, with toolchain version noted).

## Comments

- From security-review.md gap 9. Finding at docs/security-review.md §7.
- Small by design; pairs naturally with any CI setup the repo gains.
- Done 2026-12-28 (scripts/vulncheck.sh): resolves a toolchain satisfying go.mod (prefers a goX.Y.Z binary over an older `go` on PATH), installs govulncheck on first use, runs ./... — **No vulnerabilities found** baseline. Along the way: bumped go directive 1.26.0 → 1.26.12 — govulncheck exposed 23 reachable stdlib vulns at go1.26.1 (net/http, mime/multipart et al.; all fixed in 1.26.12); full build+vet+test re-run green on 1.26.12. Triage convention in the script header: reachable findings block (upgrade or accepted-risk ticket); unreachable module-level ones don't block but shrink over time. NOTE: an actual CI workflow file is pending the repo landing (ticket 28) — the script is the contract; add `.github/workflows/vuln.yml` running `sh scripts/vulncheck.sh` weekly + on push when the repo exists. Vendoring left as noted follow-on per ticket scope.
