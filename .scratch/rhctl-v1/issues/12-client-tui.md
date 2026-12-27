# 12: Client TUI — consent UI for headless hosts

**What to build:** a terminal user interface for the client, for machines where opening a browser to 127.0.0.1:7780 is impractical (headless servers, SSH-only boxes). Same model as the web UI: connection status, pending consent requests in arrival order, per-request approve/deny, disconnect. Implementation plan: first extract the shared core out of cmd/rhctl-client/ui.go (connect/sever/answer/pending-state machine) into an internal package (e.g. internal/hostctl) so web and TUI are thin views over one state machine — this extraction is the real work and must be behaviour-preserving for the web UI; then build the TUI on Bubble Tea (charmbracelet/bubbletea — pure Go, preserves CGO-off static builds; dep cost: bubbletea + lipgloss + friends). Modes: rhctl-client -mode=web|tui (default web; consider -mode=auto detecting TTY later — don't guess now).

**Blocked by:** 10 (framing — the extracted core consumes the shared conn layer).

**Status:** ready-for-human

- [x] Core extracted: internal package owns connect/sever/pending/answer logic; cmd/rhctl-client web UI is a view over it. All existing web-UI behaviour and tests unchanged.
- [x] TUI renders: connection status, pending requests (arrival order, matching web-UI semantics), approve/deny keys, disconnect action.
- [x] Approve/deny through the TUI exercises the exact same consent path as the web UI (same state machine, same Answer call) — proven by a harness test driving the extracted core, not the TUI itself.
- [x] -mode flag selects web|tui; invalid mode errors clearly.
- [x] Static builds stay CGO-free (bubbletea is pure Go — verify build.sh output still builds for amd64+arm64).
- [x] README updated (headless/TUI section).

## Notes

- `internal/hostctl.State` is the extracted consent machine (Connect/
  Answer/Disconnect/Connected/Pending), verbatim from the old uiState
  including the ctrl!=nil pending-removal gate, the ctrl/sess guard, and
  the defer-reset semantics. Web UI (`ui.go`) is now purely an HTML view
  + form router; `tui.go` is a Bubble Tea view over the same State.
- TUI: alt-screen Bubble Tea program, 1s tick re-render (request arrival
  and connection drop show up), per-request cursor selection with
  up/down (or k/j), `a` approve / `n` deny on the selected request, `q`
  disconnects-then-quits. No lipgloss import (plain text per the
  decision); lipgloss appears in go.mod only as an indirect dep.
- Harness tests in `internal/hostctl/hostctl_test.go` drive the core
  against the real server: approve→agent gets a working shell, deny
  reaches the agent and clears pending, disconnect kills a mid-command
  shell. The exact Answer call a TUI keypress makes is what's tested.
- `-mode` defaults to web; invalid modes fail with a clear message
  (smoke-tested). build.sh output verified: amd64+arm64, statically
  linked, CGO-free with bubbletea aboard.
- Review-fixes applied: per-request selection added (was first-only);
  unused SetIdentity test hook removed; no-op shell-shape test dropped;
  request-wait sequence deduped into requestShell helper; htmlEscape
  table test added (ui_test.go); README headless/TUI section written.

## Comments

- Motivation: user runs rhctl on headless server machines where a browser on 127.0.0.1 means SSH tunnelling around.
- DECIDED (2026-12-27): TUI framework is Bubble Tea (charmbracelet/bubbletea). Rationale: consent UI must be rock-solid over SSH on arbitrary servers — exactly where hand-rolled terminal handling breaks (resize, input decoding, $TERM quirks); the Elm model-update-view loop maps cleanly onto our network-driven consent state machine (async arrivals = Cmds, approve/deny = Msgs). Dependency cost accepted (~20–30 pure-Go transitive deps; CGO-off static builds unaffected). Restraint rule: no lipgloss styling — plain text panels only, to keep the visual and dependency surface minimal.
- Ticket 14 recorded separately: HashHex cleanup, lowest priority, batch with next store-touching work.
