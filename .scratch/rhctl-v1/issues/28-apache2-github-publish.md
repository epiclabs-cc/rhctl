# 28: Publish to GitHub (epiclabs-cc) under Apache-2.0

**What to build:** the repo lands publicly as `epiclabs-cc/rhctl` under the
Apache-2.0 license — the decision recorded in the backlog 2026-12-28. Adds
LICENSE (Apache-2.0 text), README license badge/section, replaces the
OWNER placeholders in scripts/install.sh and docs (release URL becomes
concrete), and prepares tag/v1.x release notes so ticket 16's installer
one-liner works for real. Repository creation/upload and GitHub org admin
steps are the human's; this ticket prepares everything the agent can and
records the exact steps for the human remainder.

**Type:** mixed — agent prepares, human executes push/tag/release.

**Blocked by:** —

**Status:** ready-for-human (agent portion done; only push/tag/release left)

- [x] LICENSE file (Apache-2.0 full text) added.
- [x] README states license; NOTICE convention checked (Apache-2.0 §4(d)) — no NOTICE file shipped; copyright line lives in the license appendix. If a NOTICE is wanted later, add it then.
- [x] OWNER placeholders in install.sh + docs replaced with epiclabs-cc/rhctl (README, quickstart, install.sh BASE_URL default + latest-tag lookup; base URL still overridable via RHCTL_BASE_URL).
- [x] Release/tag plan written (below).
- [x] Human steps documented (below).

## Release plan (human steps)

1. `git remote add origin git@github.com:epiclabs-cc/rhctl.git` (or https) — remote is NOT yet configured locally.
2. `git push -u origin main` — first push publishes everything including LICENSE.
3. `git tag v1.0.0 && git push origin v1.0.0` — build.sh stamps `git describe` into both binaries; the tag makes that the released version string.
4. Release assets: run `./build.sh` on the tagged commit (any machine with Go 1.26.12+) — it emits exactly five files: the four binaries `rhctl-{client,server}-linux-{amd64,arm64}` and `SHA256SUMS`. Upload those five PLUS `scripts/install.sh` itself as asset `install.sh` (the quickstart's curl one-liner fetches it from the release). Attach all six to a GitHub release named `v1.0.0`.
5. Verify from a scratch box: `curl -fsSL https://github.com/epiclabs-cc/rhctl/releases/latest/download/install.sh | sh` and confirm checksum-verify + install path works.
6. Optional follow-ups: enable GitHub Actions with the vulncheck workflow (`sh scripts/vulncheck.sh` weekly + on push — see ticket 27), set repo description/topics.

## Comments

- From backlog 2026-12-28: "License rhctl as Apache2.0 and put project on GitHub under epiclabs-cc org."
- Ticket 16's installer hardcoded `github.com/OWNER/rhctl` pending this ticket — landing it unblocks the real install story.
- Repo confirmed live at github.com/epiclabs-cc/rhctl (HTTP 200) 2026-12-28. security-review.md backlog item 9 marked closed; agent trust model (item 8) remains as ticket 26.
