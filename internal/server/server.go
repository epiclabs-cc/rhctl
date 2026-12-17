// Package server implements the rhctl server's client-facing connection
// handler: enrollment verification, registration, and (in later tickets)
// agent brokering.
package server

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log"
	"math/big"
	"net"
	"time"

	"rhctl/internal/enroll"
	"rhctl/internal/protocol"
	"rhctl/internal/store"
	"rhctl/internal/transport"

	"github.com/hashicorp/yamux"
)

// Handler processes one client connection: read the Hello, verify the
// enrollment token, register the client, then run the control loop. Agent
// approval always comes from the client — the server never grants access on
// its own.
func Handler(st *store.Store, sess *yamux.Session) {
	ctrl, err := transport.ControlStream(sess, false)
	if err != nil {
		sess.Close()
		return
	}
	r := bufio.NewReader(ctrl)
	msg, err := readMsg(r)
	if err != nil || msg.Type != protocol.TypeHello {
		sess.Close()
		return
	}
	hash := enroll.Hash(msg.Token)
	client, ok, err := st.LookupToken(hash)
	if err != nil || !ok {
		log.Printf("rejected hello: bad token host=%s user=%s", msg.Host, msg.User)
		reply(ctrl, protocol.Msg{Type: protocol.TypeReject, Reason: "invalid or revoked token"})
		st.Audit("reject", 0, msg.Host+"@"+msg.User)
		sess.Close()
		return
	}
	if err := st.TouchClient(client.ID, msg.Host, msg.User); err != nil {
		log.Printf("touch client: %v", err)
	}
	log.Printf("client hello: id=%d host=%s user=%s", client.ID, msg.Host, msg.User)
	if err := st.Audit("connect", client.ID, msg.Host+"/"+msg.User); err != nil {
		log.Printf("audit: %v", err)
	}
	reply(ctrl, protocol.Msg{Type: protocol.TypeWelcome})

	// Control loop: log and wait. Agent brokering lands with the agent
	// side (follow-on ticket). The session ends when the client disconnects.
	buf := make([]byte, 4096)
	for {
		if _, err := ctrl.Read(buf); err != nil {
			break
		}
	}
	st.ClearPresence(client.ID)
	st.Audit("disconnect", client.ID, msg.Host)
	sess.Close()
}

func readMsg(r *bufio.Reader) (protocol.Msg, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return protocol.Msg{}, err
	}
	return protocol.Decode([]byte(line))
}

func reply(ctrl net.Conn, msg protocol.Msg) {
	line, err := msg.Encode()
	if err != nil {
		return
	}
	ctrl.Write(append(line, '\n'))
}

// SelfSignedCert generates an ephemeral TLS certificate. A stable,
// operator-supplied certificate is a follow-up; this is sufficient for
// token-authenticated v1 links.
func SelfSignedCert() (tls.Certificate, error) {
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
