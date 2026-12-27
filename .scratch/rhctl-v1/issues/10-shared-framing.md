# 10: Shared protocol framing (dedup + frame-size guard)

**What to build:** the newline-JSON control-message read loop exists in three places (internal/server/server.go client loop, internal/server/server.go agent loop, cmd/rhctl-client/ui.go control loop); the harness has a fourth copy that is allowed to lag. Extract a single framing reader/writer into internal/protocol (e.g. conn.go: NewReader / Next() (Msg, error) / write helper), and use it from all three sites. While consolidating, add an oversized-frame guard (bounded line length via bufio.Reader + LimitReader or a max-size cap) so a malicious peer cannot force unbounded allocation with a multi-GB line before \n. This precedes the TUI work (ticket 12) so the third consumer of the seam is born clean.

**Blocked by:** —

**Status:** ready-for-human

- [x] Single framing implementation in internal/protocol; server client-loop, server agent-loop, and client UI loop all use it (no ReadString('\n') protocol loops remain in those files).
- [x] Oversized-frame guard: a control line exceeding a sane cap (e.g. 1 MiB) yields a protocol error and connection close, not unbounded memory growth. Harness test: peer sending a >cap line without newline is disconnected/rejected.
- [x] All existing tests pass unchanged (behaviour-preserving refactor apart from the guard).
- [x] go build/vet/test green.

## Notes

- `protocol.Conn` (NewConn for read+write, Writer for send-only) owns all
  newline-JSON framing; Next() enforces the 1 MiB cap incrementally —
  memory is bounded at ~1 MiB even for a multi-GB attack line, and the
  oversized line is drained to its newline so framing stays aligned.
- `replyOk` (broker) now wraps `protocol.Writer(ctrl).Send` — no raw
  `ctrl.Write(append(line,'\n'))` framing left in server or client
  (harness retains its copy by design).
- Review-fixes applied: client control loop on Next()-error now tears
  down the yamux session (previously half-closed while UI still showed
  connected); decode errors distinguishable from transport death in
  tests; server ReplyOk consolidated.
- Boundary tests: exactly-maxLine accepted; 2 MiB rejected; alignment
  preserved after rejection; malformed line → decode error ≠ ErrTooLarge.

## Comments

- Sequencing decided 2026-12-27: framing first (protective, cheapest), then TUI, then last_seen, then TOFU pinning, then HashHex cleanup.
- The oversize guard is free once framing is unified — one place to enforce it. Doing it separately would mean touching the same three sites twice.
