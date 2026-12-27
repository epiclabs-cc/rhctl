# 14: Move HashHex out of the production store package

**What to build:** internal/store/store.go's HashHex exists only so tests can compare the stored token hash; the shipping binary carries dead test support. Relocate it: either inline the 4-line hex-sha256 comparison in the two test call sites (internal/admin/admin_test.go, internal/harness/enrollment_test.go) or use an export_test.go pattern if duplication feels worse than indirection. No behaviour change; delete HashHex from the package.

**Blocked by:** —

**Status:** ready-for-agent

- [ ] HashHex no longer exists in internal/store (production surface).
- [ ] Both test call sites compare equivalently (tests still assert hash-of-plaintext equals stored row).
- [ ] go build/vet/test green.

## Comments

- Lowest-value item on the debt list; batch it with whatever touches store next rather than spending a session on it alone.
