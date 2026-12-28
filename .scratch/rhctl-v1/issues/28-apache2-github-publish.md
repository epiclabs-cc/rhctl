# 28: Publish to GitHub (epiclabs-cc) under Apache-2.0

**What to build:** the repo lands publicly as `epiclabs-cc/rhctl` under the
Apache-2.0 license — the decision recorded in the backlog 2026-12-28. Adds
LICENSE (Apache-2.0 text), README license badge/section, replaces the
OWNER placeholders in scripts/install.sh and docs (release URL becomes
concrete), and prepares tag/v1.x release notes so ticket 16's installer
one-liner works for real. Repository creation/upload and GitHub org admin
steps are the human's; this ticket prepares everything the agent can and
records the exact steps for the human remainder.

**Type:** mixed — agent prepares, human executes org/repo creation.

**Blocked by:** —

**Status:** ready-for-human

- [ ] LICENSE file (Apache-2.0 full text) added.
- [ ] README states license; NOTICE convention checked (Apache-2.0 §4(d)).
- [ ] OWNER placeholders in install.sh + docs replaced with epiclabs-cc/rhctl.
- [ ] Release/tag plan written (what tag, what assets build.sh must emit, SHA256SUMS).
- [ ] Human steps for repo creation documented (where: ticket comments or docs/).

## Comments

- From backlog 2026-12-28: "License rhctl as Apache2.0 and put project on GitHub under epiclabs-cc org."
- Ticket 16's installer hardcodes `github.com/OWNER/rhctl` pending this ticket — landing it unblocks the real install story.
