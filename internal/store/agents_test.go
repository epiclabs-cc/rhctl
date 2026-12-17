package store

import (
	"path/filepath"
	"testing"
)

// openTemp opens a Store on a per-test temp database.
func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// Ticket 03: agent account creation writes name + hash; lookup returns it.
func TestAgentCreateAndLookup(t *testing.T) {
	s := openTemp(t)

	if err := s.CreateAgent("ada", []byte("hash-one")); err != nil {
		t.Fatalf("create: %v", err)
	}

	agent, ok, err := s.LookupAgent("ada")
	if err != nil || !ok {
		t.Fatalf("lookup: ok=%v err=%v", ok, err)
	}
	if agent.SecretHash == nil || string(agent.SecretHash) != "hash-one" {
		t.Fatalf("want stored hash, got %+v", agent)
	}
}

// Ticket 03: duplicate agent names are refused.
func TestAgentDuplicateNameRefused(t *testing.T) {
	s := openTemp(t)

	if err := s.CreateAgent("grace", []byte("h1")); err != nil {
		t.Fatalf("create 1: %v", err)
	}
	if err := s.CreateAgent("grace", []byte("h2")); err == nil {
		t.Fatalf("want error for duplicate name")
	}
}

// Ticket 03: unknown agents are not found.
func TestAgentUnknownNotFound(t *testing.T) {
	s := openTemp(t)

	_, ok, err := s.LookupAgent("nobody")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if ok {
		t.Fatalf("want ok=false for unknown agent")
	}
}
