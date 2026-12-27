package main

import (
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
	return http.ListenAndServe(addr, mux)
}
