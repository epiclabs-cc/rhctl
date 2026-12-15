# 02: Integration test harness (loopback server+client)

**What to build:** a reusable test fixture that boots the real server and real client binaries on ephemeral loopback ports (including an HTTPS client-side bootstrap flag so the self-signed cert doesn't block tests) and exposes helpers to drive the client web UI and the agent side, asserting only on externally observable outcomes. This is the wire seam every later ticket's acceptance tests go through; it lands before anything depends on it.

**Blocked by:** None (can start immediately).

**Status:** ready-for-human

- [x] Fixture boots server + client in-process (or as built binaries) on ephemeral ports with cleanup on test end.
- [x] Fixture can click Connect/Disconnect via HTTP and observe resulting UI state.
- [x] A happy-path test (client connects, server registers) passes using only this fixture.
- [x] No test inspects internal call graphs; assertions are on HTTP responses, DB rows, and wire outcomes.
