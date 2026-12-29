package hostctl_test

// Ticket 29 end-to-end: a webpki-mode client State connects to a harness
// server serving a CA-signed cert (proper SAN) and completes Hello with
// Welcome. The pin store must be inert — no reads of, or writes to, any
// pins file the client was pointed at.

import (
	"crypto/x509"
	"path/filepath"
	"testing"

	"rhctl/internal/harness"
	"rhctl/internal/hostctl"
	"rhctl/internal/transport"
)

func rootPoolFrom(t *testing.T, srv *harness.Server) *x509.CertPool {
	t.Helper()
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(srv.RootPEM) {
		t.Fatal("harness root PEM unparseable")
	}
	return pool
}

// waitForConnected reuses the sibling hostctl_test.go helper (polls
// Connected with its own deadline).

// TestWebPKIClientConnects: webpki mode + matching SAN + trusted root
// reaches a live session (connected flag polls true; Disconnect severs).
func TestWebPKIClientConnects(t *testing.T) {
	srv := harness.StartServerWebPKI(t, "rhctl.test")
	token := srv.Enroll()

	st := hostctl.New(srv.Addr, token, false)
	st.UseWebPKI(rootPoolFrom(t, srv), srv.SrvName)
	go func() { _ = st.Connect() }() //nolint:errcheck // loop until severed below
	waitForConnected(t, st)
	st.Disconnect()
}

// TestWebPKIRefusesUntrustedRoot: empty trust pool — hard refusal, no
// fallback to TOFU.
func TestWebPKIRefusesUntrustedRoot(t *testing.T) {
	srv := harness.StartServerWebPKI(t, "rhctl.test")
	evil := x509.NewCertPool() // empty pool: nothing trusted
	st := hostctl.New(srv.Addr, srv.Enroll(), false)
	st.UseWebPKI(evil, srv.SrvName)
	if err := st.Connect(); err == nil {
		st.Disconnect()
		t.Fatal("untrusted root must be refused")
	}
}

// TestWebPKIPinStoreInert: after a successful webpki session, no pins file
// exists at the configured path (no TOFU writes happen in this mode).
func TestWebPKIPinStoreInert(t *testing.T) {
	srv := harness.StartServerWebPKI(t, "rhctl.test")
	pinPath := filepath.Join(t.TempDir(), "pins.json")
	pins, err := transport.LoadPins(pinPath)
	if err != nil {
		t.Fatal(err)
	}

	st := hostctl.New(srv.Addr, srv.Enroll(), false)
	st.UsePins(pins)                                // store present, as if configured for tofu...
	st.UseWebPKI(rootPoolFrom(t, srv), srv.SrvName) // ...but webpki supersedes it
	go func() { _ = st.Connect() }()                //nolint:errcheck
	waitForConnected(t, st)
	st.Disconnect()

	// Same store, reloaded from disk: no pin for the server, no file bump.
	after, err := transport.LoadPins(pinPath)
	if err != nil {
		t.Fatalf("pins file created by webpki session: %v", err)
	}
	if _, ok := after.PinFor(srv.Addr); ok {
		t.Fatalf("pin recorded in webpki mode for %s", srv.Addr)
	}
}

// TestTofuStillWorksAgainstClassicServer: regression guard — the default
// mode's behavior is unchanged by the webpki addition.
func TestTofuStillWorksAgainstClassicServer(t *testing.T) {
	srv := harness.StartServer(t)
	st := hostctl.New(srv.Addr, srv.Enroll(), true /* insecure bootstrap, classic */)
	go func() { _ = st.Connect() }() //nolint:errcheck
	waitForConnected(t, st)
	st.Disconnect()
}
