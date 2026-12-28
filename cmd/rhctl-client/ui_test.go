package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Same-origin guard: requests that did not originate in the owner's own
// browsing context must be refused. Spoofed Host (DNS rebinding) and
// cross-site Origins (drive-by form posts skip CORS preflight) are the two
// vectors; both must 403. Legitimate same-origin traffic and non-browser
// clients (curl, systemd tooling — no Origin header) must still work.
func TestSameOriginGuard(t *testing.T) {
	guard := sameOriginGuard()
	req := func(host, origin string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7780/connect", nil)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	cases := []struct {
		name, host, origin string
		wantCode           int
	}{
		{"no origin, loopback host", "127.0.0.1:7780", "", http.StatusOK},
		{"no origin, [::1] host", "[::1]:7780", "", http.StatusOK},
		{"no origin, rebound host", "evil.example.com:7780", "", http.StatusForbidden},
		{"no origin, localhost name", "localhost:7780", "", http.StatusOK},
		{"own origin", "127.0.0.1:7780", "http://127.0.0.1:7780", http.StatusOK},
		{"cross-site origin", "127.0.0.1:7780", "http://evil.example.com", http.StatusForbidden},
		{"null origin", "127.0.0.1:7780", "null", http.StatusForbidden},
		{"scheme mismatch", "127.0.0.1:7780", "https://127.0.0.1:7780", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rw := httptest.NewRecorder()
			guard(http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))).ServeHTTP(rw, req(c.host, c.origin))
			if rw.Code != c.wantCode {
				t.Errorf("guard(host=%q, origin=%q) = %d, want %d", c.host, c.origin, rw.Code, c.wantCode)
			}
		})
	}
}

// htmlEscape guards agent-controlled strings (names, session ids) entering
// the page; the table pins the risky characters.
func TestHTMLEscape(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ada", "ada"},
		{"<script>", "&lt;script&gt;"},
		{"a&b", "a&amp;b"},
		{`say "hi"`, "say &#34;hi&#34;"},
		{"it's", "it&#39;s"},
		{"", ""},
	}
	for _, c := range cases {
		if got := htmlEscape(c.in); got != c.want {
			t.Errorf("htmlEscape(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
