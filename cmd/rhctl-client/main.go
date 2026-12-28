// Command rhctl-client runs on the remote host: it serves the localhost web
// UI and, when the user opts in, maintains the outbound connection to the
// rhctl server.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"rhctl/internal/hostctl"
	"rhctl/internal/transport"
)

// version is stamped at build time (-X main.version=…) by build.sh; unset
// builds report "dev".
var version = "dev"

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "pin" {
		pinfile := ""
		args := os.Args[2:]
		filtered := args[:0]
		for i := 0; i < len(args); i++ {
			if args[i] == "-pinfile" && i+1 < len(args) {
				pinfile = args[i+1]
				i++
				continue
			}
			filtered = append(filtered, args[i])
		}
		out, err := runPinCmd(filtered, resolvePinPath(pinfile))
		if out != "" {
			fmt.Print(out)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && (os.Args[1] == "-version" || os.Args[1] == "--version") {
		fmt.Println("rhctl-client " + version)
		return
	}
	addr := flag.String("addr", "127.0.0.1:7780", "localhost address for the web UI")
	server := flag.String("server", "", "rhctl server address (host:port)")
	token := flag.String("token", "", "enrollment token issued by the server (or set RHCTL_TOKEN; -token - reads stdin; -tokenfile avoids ps exposure)")
	tokenfile := flag.String("tokenfile", "", "file containing the enrollment token (must be mode 0600)")
	insecure := flag.Bool("insecure-skip-verify", false, "skip TLS verification of the server certificate (bootstrap only)")
	pinfile := flag.String("pinfile", transport.DefaultPinPath(), "TOFU pin store; pinning enabled by default, -no-pins disables")
	nopins := flag.Bool("no-pins", false, "disable TOFU certificate pinning (not recommended)")
	mode := flag.String("mode", "web", "UI mode: web (localhost browser) or tui (terminal)")
	flag.Parse()

	tok, terr := resolveToken(*token, *tokenfile, *token == "-", os.Stdin)
	if terr != nil {
		log.Fatal(terr)
	}
	switch {
	case *server == "":
		log.Fatal("-server is required")
	case tok == "":
		log.Fatal("-token, -tokenfile, -token -, or RHCTL_TOKEN is required")
	}

	ui := hostctl.New(*server, tok, *insecure)
	if !*nopins {
		pins, err := transport.LoadPins(*pinfile)
		if err != nil {
			log.Fatalf("loading pin store %s: %v", *pinfile, err)
		}
		ui.UsePins(pins)
		log.Printf("TOFU pinning active (%s)", *pinfile)
	}
	switch *mode {
	case "web":
		log.Printf("web UI listening on http://%s", *addr)
		if err := serveUI(*addr, ui); err != nil {
			log.Fatal(err)
		}
	case "tui":
		if err := runTUI(ui); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown -mode %q (want web or tui)", *mode)
	}
}
