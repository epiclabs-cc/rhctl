# Backlog — ideas and next-ups awaiting triage

This file captures raw ideas, feature wishes, questions and open threads
between work sessions. It is **not** the issue tracker: items here are
unexamined. At the start of any new work session (once the current ticket
closes), the agent sweeps this file and turns each item into a proper
ticket under `issues/` — or asks about it if the intent is unclear.

## How to add an item

One bullet per idea, optionally grouped under a heading. Include:

- a one-line description of the idea or question;
- the *why* — what problem it solves or who asked for it;
- the date it was raised (YYYY-MM-DD).

Everything else (design, sizing, blocking edges) gets worked out during
triage — don't front-load it here.

Example:

```
- 2026-12-27 — admins keep re-enrolling tokens after staff turnover; add
  a `token list` subcommand showing id/host/created/revoked.
```

Long-form thoughts are fine too — just keep them under the item's bullet
so the sweep can lift the whole block into a ticket.

## Items

* [ ] 2026-12-27 - Need to be able to know the version of the binaries, like --version (or similar) flag.
* [ ] 2026-12-27 - Option to install the client using a simple 'curl ... | bash' command.
* [ ] 2026-12-27 - Quickstart guide for end-users (client).
* [ ] 2026-12-27 - Docs review, including technical overview of the app, setup docs (server + client) and deployment.
* [ ] 2026-12-27 - Full security review of the app.

## Questions

* [ ] 2026-12-27 - I get the concept of TOFU certificate pinning, but what does "TOFU" stand for? 
* [ ] 2026-12-27 - Is there a less interactive mode we can use for writing to files? Or some way to streamline and speed up the general developmnet process?
