# 14: Move HashHex out of the production store package

**What to build:** internal/store/store.go's HashHex exists only so tests can compare the stored token hash; the shipping binary carries dead test support. Relocate it: either inline the 4-line hex-sha256 comparison in the two test call sites (internal/admin/admin_test.go, internal/harness/enrollment_test.go) or use an export_test.go pattern if duplication feels worse than indirection. No behaviour change; delete HashHex from the package.

**Blocked by:** —

**Status:** ready-for-human

- [x] HashHex no longer exists in internal/store (production surface).
- [x] Both test call sites compare equivalently (tests still assert hash-of-plaintext equals stored row).
- [x] go build/vet/test green.

## Notes

- Chosen relocation: `enroll.HashHex` (next to `enroll.Hash`, the
  production function it renders) rather than inlining or export_test —
  the concept belongs to the token package, and a hex render is plausibly
  useful to admin output later. Store loses its crypto/sha256 import.
- Also fixed a stale doc comment on enroll.Hash that referenced a
  nonexistent Verify function.
- Minor deviance from the ticket text: the call sites now compare via
  enroll.HashHex instead of inlining — equivalent assertion strength.

## Comments

- Lowest-value item on the debt list; batch it with whatever touches store next rather than spending a session on it alone.
