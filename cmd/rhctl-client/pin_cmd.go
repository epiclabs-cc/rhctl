package main

// pin_cmd.go is ticket 24: offline pin-store management for certificate
// rotation recovery. Until now the only rotation mechanism was deleting
// pins.json wholesale, which drops pins for every server the user talks
// to; `rhctl-client pin list|forget ADDR` touches one pin at a time.

import (
	"fmt"

	"rhctl/internal/transport"
)

// resolvePinPath picks the pin-store location: an explicit -pinfile wins;
// otherwise the conventional path (RHCTL_HOME-aware) applies.
func resolvePinPath(pinfile string) string {
	if pinfile != "" {
		return pinfile
	}
	return transport.DefaultPinPath()
}

// runPinCmd executes `pin list` / `pin forget ADDR` against the store at
// path, printing human-readable output. It returns the output and an error;
// main turns the error into an exit status. Unknown addresses fail cleanly
// (no silent no-ops).
func runPinCmd(args []string, path string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("usage: rhctl-client pin list | pin forget ADDRESS")
	}
	sub, rest := args[0], args[1:]
	pins, err := transport.LoadPins(path)
	if err != nil {
		return "", fmt.Errorf("loading pin store %s: %w", path, err)
	}
	switch sub {
	case "list":
		out := fmt.Sprintf("pin store: %s\n", path)
		// Sorted iteration comes free from ranging the underlying map only
		// via PinFor; dump via ListPins to keep ordering deterministic.
		entries, err := transport.ListPins(path)
		if err != nil {
			return "", err
		}
		if len(entries) == 0 {
			out += "(no pins)\n"
		}
		for _, e := range entries {
			out += fmt.Sprintf("  %s  %s\n", e.Addr, e.Fingerprint)
		}
		return out, nil
	case "forget":
		if len(rest) != 1 {
			return "", fmt.Errorf("usage: rhctl-client pin forget ADDRESS")
		}
		addr := rest[0]
		if _, ok := pins.PinFor(addr); !ok {
			return "", fmt.Errorf("no pin for %s in %s", addr, path)
		}
		if err := pins.Forget(addr); err != nil {
			return "", fmt.Errorf("forgetting %s: %w", addr, err)
		}
		return fmt.Sprintf("forgot pin for %s (next connect will TOFU re-pin)\n", addr), nil
	default:
		return "", fmt.Errorf("unknown pin subcommand %q (want list or forget)", sub)
	}
}

// PinEntry is one address/fingerprint pair for listing.
type PinEntry = transport.PinEntry
