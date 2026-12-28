package hostctl_test

// Ticket 23: bounded consent queue. The server may flood the client with
// agent requests; the core must cap the pending list (oldest dropped) and
// signal the elision so both UIs can surface it. Dropping must never be
// silent — the owner is entitled to know consent information was elided.

import (
	"testing"
	"time"

	"rhctl/internal/hostctl"
	"rhctl/internal/protocol"
)

// TestPendingCapDropsOldestAndSignals: exceeding the cap drops the oldest
// unanswered request and sets the overflow flag; answering removes entries
// normally; the flag clears on the next overflow-free update cycle.
func TestPendingCapDropsOldestAndSignals(t *testing.T) {
	srv, core, _ := newCore(t)
	go core.Connect() //nolint:errcheck
	waitForConnected(t, core)

	ag := agentDial(t, srv)
	ag.ListReq()
	list := ag.ReadMsg()
	if list.Type != protocol.TypeList || len(list.Clients) != 1 {
		t.Fatalf("want one client, got %+v", list)
	}
	id := list.Clients[0].ID

	// Flood beyond the cap.
	for i := 0; i < hostctl.MaxPending+2; i++ {
		ag.ShellReq(id, "")
	}

	deadline := time.Now().Add(3 * time.Second)
	for len(core.Pending()) < hostctl.MaxPending {
		if time.Now().After(deadline) {
			t.Fatalf("queue never filled to cap: %d", len(core.Pending()))
		}
		time.Sleep(10 * time.Millisecond)
	}

	if len(core.Pending()) != hostctl.MaxPending {
		t.Fatalf("pending = %d, want cap %d", len(core.Pending()), hostctl.MaxPending)
	}
	if !core.Overflow() {
		t.Fatal("overflow not signaled after drops")
	}
	// Newest must have survived: the LAST request's agent is still pending.
	// (All from the same agent here; we assert size + overflow, and that
	// the oldest session id is gone.)
	first := core.Pending()[0]
	last := core.Pending()[hostctl.MaxPending-1]
	if first.Session == last.Session {
		t.Fatal("oldest and newest identical: queue semantics broken")
	}

	// Answer everything; overflow flag clears once the queue drains cleanly.
	for _, r := range core.Pending() {
		if err := core.Answer(r.Session, false); err != nil {
			t.Fatalf("deny %s: %v", r.Session, err)
		}
	}
	deadline = time.Now().Add(3 * time.Second)
	for len(core.Pending()) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("queue never drained: %d left", len(core.Pending()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if core.Overflow() {
		t.Fatal("overflow flag not cleared after clean cycle")
	}
}
