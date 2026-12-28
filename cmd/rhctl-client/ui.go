package main

import (
	"net"
	"net/http"
	"strings"

	"rhctl/internal/hostctl"
)

// ui.go is the web view: a thin renderer and form router over the
// hostctl.State consent machine. All connection and consent logic lives in
// internal/hostctl.

// htmlEscape escapes a string for safe interpolation into HTML text and
// attribute values. Agent-controlled data (names, session ids) passes
// through here before reaching the page.
func htmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&#34;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sameOriginGuard returns middleware refusing requests that did not
// originate in the owner's own browsing context. Two vectors, two checks:
// a spoofed/rebound Host means the request reached us through a name the
// user never typed (DNS rebinding) — accept only loopback forms of the
// host we were told to bind; a cross-site Origin on a POST means a
// foreign page submitted the form (form posts skip CORS preflight).
// Requests without an Origin pass: non-browser clients (curl, systemd
// tooling) legitimately have none, and the Host check already gates them.
func sameOriginGuard() func(http.Handler) http.Handler {
	loopback := func(host string) bool {
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host == "localhost" {
			return true
		}
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !loopback(r.Host) {
				http.Error(w, "refusing non-loopback Host", http.StatusForbidden)
				return
			}
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
				http.Error(w, "refusing cross-site request", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func serveUI(addr string, s *hostctl.State) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		status := "disconnected"
		button := "Connect"
		action := "/connect"
		if s.Connected() {
			status = "connected"
			button = "Disconnect"
			action = "/disconnect"
		}
		// Note: no external assets; rendered inline on purpose.
		html := `<!doctype html><html><body style="font-family:sans-serif;text-align:center;margin-top:10vh">
<h1>rhctl</h1><p>Connection status: ` + status + `</p>
<form method="post" action="` + action + `"><button style="font-size:1.2em;padding:.5em 2em">` + button + `</button></form>`
		if reqs := s.Pending(); len(reqs) > 0 {
			if s.Overflow() {
				html += `<p style="color:orange"><b>Request overflow: some earlier requests were elided.</b></p>`
			}
			for _, p := range reqs {
				agent, session := htmlEscape(p.Agent), htmlEscape(p.Session)
				html += `<p><b>Support agent ` + agent + ` requests a shell.</b></p>
<form method="post" action="/answer" style="display:inline"><input type="hidden" name="session" value="` + session + `"><input type="hidden" name="decision" value="accept"><button style="font-size:1.2em;padding:.5em 2em;color:green">Approve</button></form>
<form method="post" action="/answer" style="display:inline"><input type="hidden" name="session" value="` + session + `"><input type="hidden" name="decision" value="deny"><button style="font-size:1.2em;padding:.5em 2em;color:red">Deny</button></form>`
			}
		}
		html += `</body></html>`
		w.Write([]byte(html))
	})
	mux.HandleFunc("/connect", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		go s.Connect() // non-blocking; UI reflects state on next render
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/disconnect", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		s.Disconnect()
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/answer", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if err := s.Answer(r.FormValue("session"), r.FormValue("decision") == "accept"); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	return http.ListenAndServe(addr, sameOriginGuard()(mux))
}
