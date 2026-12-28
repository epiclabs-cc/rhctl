package transport_test

// Ticket 13: TOFU certificate pinning. First connection pins the server's
// leaf fingerprint; later connections must match or be refused; forgetting
// a pin allows re-pinning; a persisted store survives reload.

import (
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"rhctl/internal/server"
	"rhctl/internal/transport"

	"github.com/hashicorp/yamux"
)

// tlsServer is a throwaway yamux-over-TLS endpoint for pin tests.
type tlsServer struct {
	Addr string
	Cert []byte // DER of the serving leaf certificate
}

func startTLSServer(t *testing.T) *tlsServer {
	t.Helper()
	cert, err := server.BuildCert(time.Hour)
	if err != nil {
		t.Fatalf("cert: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	sessions, err := transport.ServeServer(ln, cert)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	go func() {
		for range sessions { // accept and discard; dials only need the handshake
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return &tlsServer{Addr: ln.Addr().String(), Cert: cert.Certificate[0]}
}

func loadTempPins(t *testing.T) *transport.Pins {
	t.Helper()
	pins, err := transport.LoadPins(filepath.Join(t.TempDir(), "pins.json"))
	if err != nil {
		t.Fatalf("load pins: %v", err)
	}
	return pins
}

func dialTOFU(t *testing.T, addr string, pins *transport.Pins) *yamux.Session {
	t.Helper()
	sess, err := transport.DialClientTOFU(addr, "rhctl-server", true, pins)
	if err != nil {
		t.Fatalf("TOFU dial: %v", err)
	}
	return sess
}

func fingerprintOfServer(t *testing.T, srv *tlsServer) string {
	t.Helper()
	return transport.Fingerprint(srv.Cert)
}

func TestTOFUFirstConnectPins(t *testing.T) {
	srv := startTLSServer(t)
	pins := loadTempPins(t)

	sess := dialTOFU(t, srv.Addr, pins)
	sess.Close()

	got, ok := pins.PinFor(srv.Addr)
	if !ok {
		t.Fatal("first connect did not pin")
	}
	want := fingerprintOfServer(t, srv)
	if got != want {
		t.Fatalf("pinned %q, want server fingerprint %q", got, want)
	}
}

func TestTOFUMatchingPinAccepted(t *testing.T) {
	srv := startTLSServer(t)
	pins := loadTempPins(t)
	dialTOFU(t, srv.Addr, pins).Close() // pin

	sess := dialTOFU(t, srv.Addr, pins) // second connect, same cert
	sess.Close()
}

func TestTOFUPinMismatchRefused(t *testing.T) {
	srv := startTLSServer(t)
	pins := loadTempPins(t)
	pins.Save(srv.Addr, "0000000000000000000000000000000000000000000000000000000000000000")

	_, err := transport.DialClientTOFU(srv.Addr, "rhctl-server", true, pins)
	if !errors.Is(err, transport.ErrPinMismatch) {
		t.Fatalf("want ErrPinMismatch, got %v", err)
	}
}

func TestTOFUForgetAllowsRepin(t *testing.T) {
	srv := startTLSServer(t)
	pins := loadTempPins(t)
	pins.Save(srv.Addr, "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")

	if err := pins.Forget(srv.Addr); err != nil {
		t.Fatalf("forget: %v", err)
	}
	sess := dialTOFU(t, srv.Addr, pins)
	sess.Close()
}

func TestTOFUPinsSurviveReload(t *testing.T) {
	srv := startTLSServer(t)
	path := filepath.Join(t.TempDir(), "pins.json")
	pins, err := transport.LoadPins(path)
	if err != nil {
		t.Fatal(err)
	}
	dialTOFU(t, srv.Addr, pins).Close()

	reloaded, err := transport.LoadPins(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	got, ok := reloaded.PinFor(srv.Addr)
	if !ok {
		t.Fatal("pin not persisted across reload")
	}
	if got != fingerprintOfServer(t, srv) {
		t.Fatalf("reloaded pin %q is not the server fingerprint", got)
	}
}
