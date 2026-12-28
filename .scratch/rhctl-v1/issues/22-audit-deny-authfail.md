# 22: Audit consent denies + auth failures

**What to build:** the audit trail records what the review claims it does.
Two security-relevant paths still go unaudited: the client's **deny**
decision (the whole product is consent — denials are outcomes worth the
trail), and the server's **"authentication unavailable"** path (DB errors
during agent auth, server.go — currently silent). Also audit
duplicate-connection rejections and answers to unknown/expired sessions,
which currently vanish (answers to expired sessions are dropped at
broker.go). Extend the store's event vocabulary minimally (deny may ride the
existing agent_request event as an outcome field, or be its own event —
decide in implementation and record the choice in the ticket).

**Blocked by:** —

**Status:** ready-for-agent

- [ ] Client deny produces an audit event tying session id, agent, and decision.
- [ ] Authentication-unavailable path produces an audited error event.
- [ ] Duplicate-connection and expired-session-answer paths audited.
- [ ] Harness tests assert the new events fire in each scenario.

## Comments

- From security-review.md gap 4. Finding at docs/security-review.md §5.
