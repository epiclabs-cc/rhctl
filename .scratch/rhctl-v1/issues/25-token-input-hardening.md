# 25: Token input hardening (-token ps exposure)

**What to build:** a manual-run client no longer puts the enrollment token in
argv where `ps` shows it. Add a `-tokenfile PATH` flag (0600 file, error if
group/world-readable) and accept the token on stdin when `-token -` is given;
precedence: `-token` arg > `-tokenfile` > stdin dash > `RHCTL_TOKEN` env.
Document that `-token` remains available but is ps-visible, and update
quickstart/setup examples to prefer env or tokenfile.

**Design stance:** keep `-token` working (scripts depend on it); this is an
additive hardening, not a deprecation. Validation should refuse world-
readable tokenfiles loudly rather than silently accept.

**Blocked by:** —

**Status:** ready-for-human

- [x] `-tokenfile` reads a 0600 token file; overly-open file is a loud error.
- [x] `-token -` reads one line from stdin.
- [x] Precedence order implemented and tested.
- [x] Docs updated (quickstart, setup, security-review gap note closed).

## Comments

- From security-review.md gap 7. Finding at docs/security-review.md §2.
- Done 2026-12-28 (cmd/rhctl-client/token.go): resolveToken implements precedence -token > -tokenfile > stdin-dash > RHCTL_TOKEN. tokenfile rejected unless owner-only (perm&0077==0) — loud error, no silent accept; empty file also rejected. `-token -` reads one line from stdin (4KiB cap). main wires it; setup.md table + precedence note added; security-review gap 7 marked closed. -token remains supported (scripts depend on it) — additive hardening per design stance.
