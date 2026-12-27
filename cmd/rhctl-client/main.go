// Command rhctl-client runs on the remote host: it serves the localhost web
// UI and, when the user opts in, maintains the outbound connection to the
// rhctl server.
package main

import (
	"flag"
	"log"
	"os"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:7780", "localhost address for the web UI")
	server := flag.String("server", "", "rhctl server address (host:port)")
	token := flag.String("token", "", "enrollment token issued by the server (or set RHCTL_TOKEN)")
	insecure := flag.Bool("insecure-skip-verify", false, "skip TLS verification of the server certificate (bootstrap only)")
	flag.Parse()

	if *token == "" {
		*token = os.Getenv("RHCTL_TOKEN")
	}
	switch {
	case *server == "":
		log.Fatal("-server is required")
	case *token == "":
		log.Fatal("-token or RHCTL_TOKEN is required")
	}

	ui := newUIState(*server, *token, *insecure)
	log.Printf("web UI listening on http://%s", *addr)
	if err := serveUI(*addr, ui); err != nil {
		log.Fatal(err)
	}
}
