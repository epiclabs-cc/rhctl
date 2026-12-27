package main

import "testing"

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
