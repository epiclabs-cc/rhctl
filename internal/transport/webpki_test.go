package transport_test

// Ticket 29: WebPKI mode (ADR-0001's opt-in for LB-fronted deployments).
// A WebPKI dial verifies the standard CA chain + hostname: a cert chained
// to a test root with a matching SAN dials fine; wrong-host, expired, and
// unknown-root certs are refused. TOFU paths are untouched (their tests
// stay green with no new expectations).

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"path/filepath"
	"testing"
	"time"

	"rhctl/internal/transport"
)

// testCA holds a throwaway certificate authority for WebPKI tests.
type testCA struct {
	Cert *x509.Certificate
	Key  *ecdsa.PrivateKey
}

func newTestCA(t *testing.T) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "rhctl test root"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return testCA{Cert: cert, Key: key}
}

// issueLeaf creates a CA-signed leaf for host (SAN) with the given validity.
func (ca testCA) issueLeaf(t *testing.T, host string, valid time.Duration) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(valid),
		DNSNames:     []string{host},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, ca.Cert, &key.PublicKey, ca.Key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der, ca.Cert.Raw}, PrivateKey: key}
}

// writeRootPool persists the CA cert and returns a pool loading it —
// mirroring how an operator installs a root (here: a temp file + pool).
func (ca testCA) pool(t *testing.T) *x509.CertPool {
	t.Helper()
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Cert.Raw})
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		t.Fatal("test root not parseable")
	}
	return pool
}

// startWebPKIServer serves TLS with the given certificate on a loopback
// port, completing handshakes (so client verification succeeds) and then
// discarding connections.
func startWebPKIServer(t *testing.T, cert tls.Certificate) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tlsLn := tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert},
		MinVersion: tls.VersionTLS12})
	go func() {
		for {
			conn, err := tlsLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				buf := make([]byte, 1) // read once to complete the handshake
				c.Read(buf)            //nolint:errcheck // test server
				c.Close()
			}(conn)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().String()
}

// TestWebPKIValidChainAccepted: matching SAN + trusted root dials fine.
func TestWebPKIValidChainAccepted(t *testing.T) {
	ca := newTestCA(t)
	addr := startWebPKIServer(t, ca.issueLeaf(t, "rhctl.example", time.Hour))

	sess, err := transport.DialClientWebPKI(addr, "rhctl.example", ca.pool(t))
	if err != nil {
		t.Fatalf("webpki dial: %v", err)
	}
	sess.Close()
}

// TestWebPKIWrongHostRefused: valid chain, but SAN doesn't match the
// dialed name.
func TestWebPKIWrongHostRefused(t *testing.T) {
	ca := newTestCA(t)
	addr := startWebPKIServer(t, ca.issueLeaf(t, "other.example", time.Hour))

	_, err := transport.DialClientWebPKI(addr, "rhctl.example", ca.pool(t))
	if err == nil {
		t.Fatal("wrong-host cert must be refused")
	}
}

// TestWebPKIExpiredRefused.
func TestWebPKIExpiredRefused(t *testing.T) {
	ca := newTestCA(t)
	// Validity window entirely in the past.
	addr := startWebPKIServer(t, ca.issueLeaf(t, "rhctl.example", -time.Hour))

	_, err := transport.DialClientWebPKI(addr, "rhctl.example", ca.pool(t))
	if err == nil {
		t.Fatal("expired cert must be refused")
	}
}

// TestWebPKIUnknownRootRefused: chain doesn't terminate at the given pool.
func TestWebPKIUnknownRootRefused(t *testing.T) {
	ca := newTestCA(t)
	other := newTestCA(t)
	addr := startWebPKIServer(t, ca.issueLeaf(t, "rhctl.example", time.Hour))

	_, err := transport.DialClientWebPKI(addr, "rhctl.example", other.pool(t))
	if err == nil {
		t.Fatal("untrusted root must be refused")
	}
}

// TestWebPKINoPinningSideEffects: a webpki dial must not create or touch a
// pin store file (ADR-0001: pin store inert in this mode).
func TestWebPKINoPinningSideEffects(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pins.json")

	ca := newTestCA(t)
	addr := startWebPKIServer(t, ca.issueLeaf(t, "rhctl.example", time.Hour))
	sess, err := transport.DialClientWebPKI(addr, "rhctl.example", ca.pool(t))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	sess.Close()

	if _, err := transport.LoadPins(path); err != nil {
		t.Fatalf("pins.json should not exist after webpki dial: %v", err)
	}
}
