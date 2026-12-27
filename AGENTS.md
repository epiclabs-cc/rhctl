# AGENTS.md

rhctl (Remote Host Control) is a consent-driven remote-support tool: a
self-contained Go binary on a remote Linux host serves a localhost web UI the
machine's owner uses to opt in to support sessions; a central server links
consenting clients with support agents, who reach the client through a reverse
tunnel. Default posture is closed; the client can sever access at any moment.

The full picture — intent, roles, and every settled design decision — is in
[`docs/project-brief.md`](docs/project-brief.md). Read it before making
architectural changes.

## Commands

Scaffolding in progress; this section will grow as the build is wired up.

## Agent skills

### Issue tracker

Local markdown: issues live as files under `.scratch/<feature-slug>/`. See `docs/agents/issue-tracker.md`. (Intends to migrate to GitLab/GitHub later.)

Raw ideas and next-ups land in `.scratch/rhctl-v1/backlog.md` first; at the start of each work session, sweep that file into proper tickets (or ask) before picking up new work.

### Triage labels

Default vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`), recorded on the `Status:` line of each issue file. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` + `docs/adr/` at the repo root, plus `docs/project-brief.md` for intent and settled decisions. See `docs/agents/domain.md`.
