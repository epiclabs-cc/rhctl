package transport

// Pin store: trust-on-first-use persistence for the server certificate
// fingerprint. Ticket 13. The store is a small JSON file mapping server
// address to the hex SHA-256 of the leaf certificate first seen there.
// Nothing else is trusted; a server presenting a different cert than the
// pin is a hard refusal (see DialClientTOFU).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// ErrPinMismatch reports a server cert that differs from the pinned one.
var ErrPinMismatch = errors.New("server certificate does not match pinned fingerprint (possible MITM or server cert rotation)")

// Fingerprint is the hex SHA-256 of a leaf certificate's DER encoding.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// Pins maps server address → pinned cert fingerprint. The key is the
// address string exactly as dialed, so two spellings of one server
// (DNS name vs IP) produce two independent pins — each is its own TOFU
// identity; document the addr form operators standardize on.
type Pins struct {
	mu     sync.Mutex
	path   string
	byAddr map[string]string
}

// LoadPins reads the pin store at path; a missing file is an empty store.
func LoadPins(path string) (*Pins, error) {
	p := &Pins{path: path, byAddr: map[string]string{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &p.byAddr); err != nil {
		return nil, fmt.Errorf("parsing pin store %s: %w", path, err)
	}
	return p, nil
}

// DefaultPinPath returns the conventional pin-store location:
// $RHCTL_HOME/pins.json if set, else ~/.config/rhctl/pins.json.
func DefaultPinPath() string {
	if home := os.Getenv("RHCTL_HOME"); home != "" {
		return filepath.Join(home, "pins.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "pins.json"
	}
	return filepath.Join(home, ".config", "rhctl", "pins.json")
}

// PinFor returns the pinned fingerprint for addr, if any.
func (p *Pins) PinFor(addr string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fp, ok := p.byAddr[addr]
	return fp, ok
}

// Save records the fingerprint for addr and persists atomically
// (write-temp, rename). Concurrent callers serialize on the mutex.
func (p *Pins) Save(addr, fingerprint string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.byAddr[addr] = fingerprint
	return p.persist()
}

// Forget removes addr's pin (operator-run rotation recovery).
func (p *Pins) Forget(addr string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.byAddr, addr)
	return p.persist()
}

// PinEntry is one address/fingerprint pair for listing.
type PinEntry struct {
	Addr        string
	Fingerprint string
}

// ListPins returns all pins from the store at path, deterministically
// ordered by address. It exists so the pin-management CLI can render the
// store without exporting Pins internals.
func ListPins(path string) ([]PinEntry, error) {
	p, err := LoadPins(path)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	addrs := make([]string, 0, len(p.byAddr))
	for a := range p.byAddr {
		addrs = append(addrs, a)
	}
	sort.Strings(addrs)
	out := make([]PinEntry, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, PinEntry{Addr: a, Fingerprint: p.byAddr[a]})
	}
	return out, nil
}

// persist writes the current map atomically (temp file in the same
// directory, then rename); callers hold p.mu.
func (p *Pins) persist() error {
	data, err := json.MarshalIndent(p.byAddr, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(p.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating pin-store dir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".pins-*.tmp")
	if err != nil {
		return fmt.Errorf("creating pin-store temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing pin store: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod pin store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing pin store: %w", err)
	}
	if err := os.Rename(tmpName, p.path); err != nil {
		return fmt.Errorf("installing pin store %s: %w", p.path, err)
	}
	return nil
}
