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

* [ ] 2026-12-28 - Decision made: License rhctl as Apache2.0 and put project on GitHub under epiclabs-cc org.
* [ ] 2026-12-28 - Security gaps from ticket 18 self-review (docs/security-review.md §Backlog items, each with why):
  1. Web UI origin protection (Host/Origin check on POST routes) — drive-by approval + DNS-rebinding reads possible against 127.0.0.1:7780.
  2. Connection deadlines on server — deadline-free conns let unauthenticated peers hold goroutines/sockets forever.
  3. Agent auth rate limiting — unlimited online bcrypt brute force against :7781.
  4. Audit deny + auth-unavailable events — consent outcomes and auth failures are unaudited.
  5. Pending-request cap — server can flood client UI with unbounded agent_req entries.
  6. Pin-management CLI exposing Pins.Forget — rotation currently requires file deletion.
  7. -token ps exposure — document; optionally 0600 token file.
  8. Agent trust model — no agent binary in-tree; agent TLS verification undefined.
  9. govulncheck in CI — cheap check on the 5-dep surface.
* [x] 2026-12-27 - Need to be able to know the version of the binaries, like --version (or similar) flag. → ticket 15
* [x] 2026-12-27 - Option to install the client using a simple 'curl ... | bash' command. → ticket 16 (hosting: GitHub releases)
* [x] 2026-12-27 - Quickstart guide for end-users (client). → ticket 17 (combined docs pass)
* [x] 2026-12-27 - Docs review, including technical overview of the app, setup docs (server + client) and deployment. → ticket 17
* [x] 2026-12-27 - Full security review of the app. → ticket 18 (self-review vs threat model; tooling may follow)

## Questions

* [ ] 2026-12-28 - Are commands issued by an agent on a remote available to the remote/client owner through a log (similar to .bash_history) or did we skip that for v1?
* [x] 2026-12-27 - I get the concept of TOFU certificate pinning, but what does "TOFU" stand for? → answered: Trust On First Use.
* [x] 2026-12-27 - Is there a less interactive mode we can use for writing to files? Or some way to streamline and speed up the general developmnet process? → answered: about Lumo's own workflow, not rhctl; raise specifics in-session, no ticket.
