package main

// Ticket 25: token input hardening. -token on the command line is visible
// to ps; add -tokenfile (0600-enforced) and `-token -` (stdin), with
// precedence: -token > -tokenfile > stdin dash > RHCTL_TOKEN.

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// writeMode writes content to a temp file with the given mode.
func writeMode(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tok")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestResolveTokenPrecedence(t *testing.T) {
	t.Setenv("RHCTL_TOKEN", "env-token")
	tokenFile := writeMode(t, "file-token\n", 0o600)
	stdinFile := writeMode(t, "stdin-token\n", 0o600)

	cases := []struct {
		name       string
		flagTok    string
		tokenFileP string
		stdinDash  bool
		want       string
	}{
		{"flag wins", "flag-token", tokenFile, false, "flag-token"},
		{"tokenfile beats env", "", tokenFile, false, "file-token"},
		{"env fallback", "", "", false, "env-token"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := resolveToken(c.flagTok, c.tokenFileP, false, &stdinReader{path: stdinFile})
			if err != nil {
				t.Fatalf("resolveToken: %v", err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestResolveTokenStdinDash(t *testing.T) {
	t.Setenv("RHCTL_TOKEN", "")
	stdinFile := writeMode(t, "stdin-token\n", 0o600)
	got, err := resolveToken("", "", true, &stdinReader{path: stdinFile})
	if err != nil {
		t.Fatalf("resolveToken: %v", err)
	}
	if got != "stdin-token" {
		t.Errorf("got %q, want %q", got, "stdin-token")
	}
}

func TestResolveTokenOverlyOpenFile(t *testing.T) {
	t.Setenv("RHCTL_TOKEN", "")
	open := writeMode(t, "leaky\n", 0o644)
	if _, err := resolveToken("", open, false, nil); err == nil {
		t.Error("world-readable tokenfile must be a loud error")
	}
	if _, err := resolveToken("", writeMode(t, "grp\n", 0o640), false, nil); err == nil {
		t.Error("group-readable tokenfile must be a loud error")
	}
}

func TestResolveTokenMissing(t *testing.T) {
	t.Setenv("RHCTL_TOKEN", "")
	if _, err := resolveToken("", "", false, nil); err == nil {
		t.Error("no token anywhere must error")
	}
	// Dash with a closed/absent reader errors too.
	if _, err := resolveToken("", "", true, &stdinReader{path: "/nonexistent-token-file"}); err == nil {
		t.Error("stdin dash with unreadable source must error")
	}
}

// stdinReader supplies a one-shot read of a file, standing in for os.Stdin
// in tests.
type stdinReader struct {
	path   string
	once   bool
	cached []byte
}

func (r *stdinReader) Read(p []byte) (int, error) {
	if !r.once {
		data, err := os.ReadFile(r.path)
		if err != nil {
			return 0, err
		}
		r.cached, r.once = data, true
	}
	if len(r.cached) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.cached)
	r.cached = r.cached[n:]
	return n, nil
}
