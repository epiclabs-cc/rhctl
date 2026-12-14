// Command rhctl-server is the self-hosted rendezvous service: clients dial
// out to it, support agents connect from it, and it brokers shell sessions
// between them. All state lives in SQLite; all access is audited.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"flag"
	"log"
	"math/big"
	"net"
	"time"

	"rhctl/internal/protocol"
	"rhctl/internal/store"
	"rhctl/internal/transport"

	"github.com/hashicorp/yamux"
)

func main() {
	addr := flag.String("addr", ":7781", "listen address for client connections")
	dbPath := flag.String("db", "rhctl.db", "SQLite database path")
	flag.Parse()

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	cert, err := selfSignedCert()
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("rhctl-server listening on %s", *addr)
	sessions, err := transport.ServeServer(ln, cert)
	if err != nil {
		log.Fatal(err)
	}
	for sess := range sessions {
		go handleClient(st, sess)
	}
}

// handleClient runs the server side of one client connection: read the
// Hello, register the client as online, then broker agent requests until the
// session dies. Agent approval always comes from the client — the server
// never grants access on its own.
func handleClient(st *store.Store, sess *yamux.Session) {
	ctrl, err := transport.ControlStream(sess, false)
	if err != nil {
		sess.Close()
		return
	}
	buf := make([]byte, 4096)
	n, err := ctrl.Read(buf)
	if err != nil {
		sess.Close()
		return
	}
	msg, err := protocol.Decode(buf[:n])
	if err != nil || msg.Type != protocol.TypeHello {
		sess.Close()
		return
	}
	log.Printf("client hello: host=%s user=%s", msg.Host, msg.User)
	st.Audit("connect", 0, msg.Host+"@"+msg.User)

	// v1: the control loop logs and waits; agent brokering lands with the
	// agent CLI/web UI (follow-on ticket). The session ends when the client
	// disconnects.
	for {
		if _, err := ctrl.Read(buf); err != nil {
			break
		}
	}
	st.Audit("disconnect", 0, msg.Host)
	sess.Close()
}

// selfSignedCert generates an ephemeral TLS certificate. A stable,
// operator-supplied certificate is a follow-up; this is sufficient for
// token-authenticated v1 links.
func selfSignedCert() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "rhctl-server"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		DNSNames:     []string{"rhctl-server"},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
