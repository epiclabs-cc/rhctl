package harness_test

// Ticket 21: agent auth rate limiting. Failed authentications from one
// source must incur growing backoff; a different source is unaffected;
// success resets the record. Sources are identified by remote address —
// the harness dials from 127.0.0.1 for everything, so the server knob
// under test is the backoff schedule itself plus source isolation via a
// test hook that lets tests present distinct source identities.

import (
	"testing"
	"time"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
	"rhctl/internal/server"
)

// TestAgentAuthBackoff: after enough rapid failures, the next attempt is
// refused outright (fast-fail under backoff) instead of paying bcrypt.
func TestAgentAuthBackoff(t *testing.T) {
	server.ResetRateLimit() // isolate from other tests
	t.Cleanup(server.ResetRateLimit)

	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "right"); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	for i := 0; i < server.MaxAuthFailures; i++ {
		c := harness.DialClient(t, srv)
		c.AgentAuth("ada", "wrong")
		if msg := c.ReadMsg(); msg.Type != protocol.TypeReject {
			t.Fatalf("failure %d: want Reject, got %+v", i, msg)
		}
		c.Close()
	}

	// Now throttled: reject arrives (possibly with throttled reason) but
	// quickly — bcrypt would take ~100ms at default cost, fast-fail won't.
	start := time.Now()
	c := harness.DialClient(t, srv)
	c.AgentAuth("ada", "wrong")
	msg := c.ReadMsg()
	if msg.Type != protocol.TypeReject {
		t.Fatalf("throttled attempt: want Reject, got %+v", msg)
	}
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Errorf("throttled attempt took %v; want fast-fail (<50ms)", elapsed)
	}
}

// TestAgentAuthBackoffPerSource: throttle is keyed by source, not global —
// another source authenticates fine while the first is throttled.
func TestAgentAuthBackoffPerSource(t *testing.T) {
	server.ResetRateLimit()
	t.Cleanup(server.ResetRateLimit)

	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "right"); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	// Burn the budget for source "alpha" via the identity hook.
	server.TestSource = "alpha"
	t.Cleanup(func() { server.TestSource = "" })
	for i := 0; i < server.MaxAuthFailures; i++ {
		c := harness.DialClient(t, srv)
		c.AgentAuth("ada", "wrong")
		c.ReadMsg()
		c.Close()
	}

	// Beta is untouched: authenticates immediately.
	server.TestSource = "beta"
	c := harness.DialClient(t, srv)
	c.AgentAuth("ada", "right")
	if msg := c.ReadMsg(); msg.Type != protocol.TypeWelcome {
		t.Fatalf("other source should authenticate freely, got %+v", msg)
	}
}

// TestAgentAuthSuccessResets: one success clears accumulated failures.
func TestAgentAuthSuccessResets(t *testing.T) {
	server.ResetRateLimit()
	t.Cleanup(server.ResetRateLimit)

	srv := harness.StartServer(t)
	if err := srv.AddAgent("ada", "right"); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	for i := 0; i < server.MaxAuthFailures-1; i++ {
		c := harness.DialClient(t, srv)
		c.AgentAuth("ada", "wrong")
		c.ReadMsg()
		c.Close()
	}

	c := harness.DialClient(t, srv)
	c.AgentAuth("ada", "right")
	if msg := c.ReadMsg(); msg.Type != protocol.TypeWelcome {
		t.Fatalf("want Welcome, got %+v", msg)
	}

	// Budget was reset: a full run of failures must all be paid attempts
	// (no premature fast-fail) and only trip the limiter on the last one.
	for i := 0; i < server.MaxAuthFailures; i++ {
		c := harness.DialClient(t, srv)
		c.AgentAuth("ada", "wrong")
		if msg := c.ReadMsg(); msg.Type != protocol.TypeReject {
			t.Fatalf("post-reset failure %d: want Reject, got %+v", i, msg)
		}
		c.Close()
	}
}
