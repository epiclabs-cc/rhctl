# 27: govulncheck in CI

**What to build:** continuous vulnerability checking of the dependency
surface (5 direct + ~24 indirect deps). Run `govulncheck ./...` as a CI step
(or a documented local command if no CI exists yet), non-blocking-warning
initially, and record how a failure is handled. Also note (not implement)
vendoring as a follow-on decision.

**Blocked by:** —

**Status:** ready-for-agent

- [ ] govulncheck runs (CI workflow or documented Makefile/script target).
- [ ] Failure-handling convention recorded in the doc touched.
- [ ] Baseline result captured (clean, or known-accepted findings listed).

## Comments

- From security-review.md gap 9. Finding at docs/security-review.md §7.
- Small by design; pairs naturally with any CI setup the repo gains.
