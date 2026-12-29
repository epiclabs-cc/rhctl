package main

// tls_mode.go is ticket 29: the client-side WebPKI mode (ADR-0001). Modes:
//
//   - tofu   (default) — current behavior: TOFU pinning to the pin store;
//     -insecure-skip-verify skips chain verification but the pin check
//     still applies (ticket 13 invariant).
//   - webpki — standard CA verification with hostname match; the pin store
//     is inert (no reads, no writes). Certificate rotation at the TLS-
//     terminating load balancer becomes transparent. -insecure-skip-verify
//     is rejected in this mode: verification IS the mode.

import (
	"crypto/x509"
	"errors"
	"fmt"
	"os"
)

// parseTLSMode validates the -tls-mode flag value. Empty means the
// default (tofu). Case-sensitive, matching -mode's strictness.
func parseTLSMode(s string) (string, error) {
	switch s {
	case "", "tofu":
		return "tofu", nil
	case "webpki":
		return "webpki", nil
	default:
		return "", fmt.Errorf("unknown -tls-mode %q (want tofu or webpki)", s)
	}
}

// loadRootPool returns the verification roots for webpki mode: nil (system
// roots) when caFile is empty, otherwise the PEM file's contents. A
// missing or garbage file is a loud error — silently trusting nothing
// (or everything) would hide a misconfiguration.
func loadRootPool(caFile string) (*x509.CertPool, error) {
	if caFile == "" {
		return nil, nil // nil pool = system roots
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("reading -tls-ca %s: %w", caFile, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("-tls-ca %s contains no certificates", caFile)
	}
	return pool, nil
}

// checkModeCompatibility rejects flag combinations that contradict a
// mode's meaning, before any dial happens.
func checkModeCompatibility(tlsMode string, insecure bool) error {
	switch tlsMode {
	case "webpki":
		if insecure {
			return errors.New("-insecure-skip-verify is meaningless in webpki mode (verification is the point); drop it or use tofu mode")
		}
	}
	return nil
}

// extraCA describes a custom -tls-ca for the startup log line.
func extraCA(caFile string) string {
	if caFile == "" {
		return " (system roots)"
	}
	return " (roots: " + caFile + ")"
}
