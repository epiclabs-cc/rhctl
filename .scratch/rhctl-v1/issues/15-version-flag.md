# 15: Version flag on both binaries

**What to build:** the binaries currently report nothing about what's in them — an operator running a mix of versions can't tell. Add a version: a `var version = "dev"` package var in each main, stamped at build time via `-ldflags="-X main.version=…"`, and a `-version` flag on both rhctl-client and rhctl-server that prints the version and exits. build.sh stamps it (e.g. from `git describe --tags --always --dirty`). Decide the flag spelling: Go convention varies (`-version` vs `--version`); the ticket writer leaned `--version` but Go's flag package treats both identically — pick `-version` style docs but accept both spellings naturally (they are the same flag). Bump-worthy events (releases) aren't formalized yet; the stamped string just needs to be honest.

**Blocked by:** —

**Status:** ready-for-human

- [x] `-version` flag on both binaries prints the stamped version and exits.
- [x] build.sh stamps it from git (falls back to "dev" when git info is absent).
- [x] Untagged/dev builds still print something truthful (not empty).

## Notes

- Both spellings accepted (`-version` and `--version`); output is one
  line: `rhctl-client <ver>` / `rhctl-server <ver>`.
- Server handles it before admin-subcommand dispatch so
  `rhctl-server -version` doesn't fall into adminMain's usage error.
- Verified: build.sh output reports `07b689e-dirty`; bare `go run`
  (unstamped) reports `dev`.

## Comments

- From backlog 2026-12-27: "Need to be able to know the version of the binaries, like --version (or similar) flag."
