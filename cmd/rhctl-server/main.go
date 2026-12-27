// Command rhctl-server is the self-hosted rendezvous service: clients dial
// out to it, support agents connect from it, and it brokers shell sessions
// between them. All state lives in SQLite; all access is audited.
package main

import (
	"flag"
	"log"
	"net"

	"rhctl/internal/server"
	"rhctl/internal/store"
	"rhctl/internal/transport"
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

	cert, err := server.SelfSignedCert()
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
	peers := server.NewPeers()
	for sess := range sessions {
		go server.Handler(peers, st, sess)
	}
}
