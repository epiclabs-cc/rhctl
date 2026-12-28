package main

// token.go is ticket 25: token input hardening. A `-token` on the command
// line is visible to every local user via ps; -tokenfile (permission-
// enforced) and `-token -` (stdin) keep the secret out of argv. Precedence:
// -token arg > -tokenfile > stdin dash > RHCTL_TOKEN env.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// resolveToken applies the precedence order and validates tokenfile
// permissions (0600 only; anything looser is a loud error rather than a
// silent accept). stdinReader supplies the reader for `-token -` (os.Stdin
// in production; swapped in tests).
func resolveToken(flagTok, tokenFilePath string, stdinDash bool, stdin io.Reader) (string, error) {
	switch {
	case flagTok != "":
		return flagTok, nil
	case tokenFilePath != "":
		return readTokenFile(tokenFilePath)
	case stdinDash:
		return readTokenFrom(stdin)
	}
	if tok := os.Getenv("RHCTL_TOKEN"); tok != "" {
		return tok, nil
	}
	return "", errors.New("no enrollment token: use -token, -tokenfile, -token - (stdin), or RHCTL_TOKEN")
}

// readTokenFile reads a one-line token from path, refusing files readable
// beyond the owner (mode & 0o077 != 0) — a tokenfile meant to be secret
// must not be readable by group or others.
func readTokenFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("tokenfile %s: %w", path, err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("tokenfile %s is readable by group/others (mode %o); chmod 600 it", path, info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading tokenfile %s: %w", path, err)
	}
	tok := strings.TrimSpace(string(data))
	if tok == "" {
		return "", fmt.Errorf("tokenfile %s is empty", path)
	}
	return tok, nil
}

// readTokenFrom reads a one-line token from r (os.Stdin for `-token -`).
func readTokenFrom(r io.Reader) (string, error) {
	if r == nil {
		return "", errors.New("no stdin available for -token -")
	}
	data, err := io.ReadAll(io.LimitReader(r, 4096))
	if err != nil {
		return "", fmt.Errorf("reading token from stdin: %w", err)
	}
	tok := strings.TrimSpace(string(data))
	if tok == "" {
		return "", errors.New("no token on stdin")
	}
	return tok, nil
}
