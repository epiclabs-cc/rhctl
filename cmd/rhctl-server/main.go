// Command rhctl-server is the self-hosted rendezvous service: clients dial
// out to it, support agents connect from it, and it brokers shell sessions
// between them. All state lives in SQLite; all access is audited.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"

	"rhctl/internal/admin"
	"rhctl/internal/server"
	"rhctl/internal/store"
	"rhctl/internal/transport"
)

// version is stamped at build time (-X main.version=…) by build.sh; unset
// builds report "dev".
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-version", "--version":
			fmt.Println("rhctl-server " + version)
			return
		}
		if err := adminMain(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	runServer()
}

// adminMain dispatches operator subcommands: token issue/revoke and agent
// account creation.
func adminMain(args []string) error {
	usage := "usage: rhctl-server token issue | token revoke <client-id-or-token> | agent add <name>"
	if len(args) < 2 {
		return fmt.Errorf("%s", usage)
	}
	switch args[0] + " " + args[1] {
	case "token issue":
		st, closeDB, err := openStoreFlag(args[2:])
		if err != nil {
			return err
		}
		defer closeDB()
		_, err = admin.IssueToken(st, os.Stdout, os.Stderr)
		return err
	case "token revoke":
		arg, rest := firstPositional(args[2:])
		if arg == "" {
			return fmt.Errorf("token revoke requires a client id or token")
		}
		st, closeDB, err := openStoreFlag(rest)
		if err != nil {
			return err
		}
		defer closeDB()
		// Accept either the client id or the plaintext token.
		if id, err := strconv.ParseInt(arg, 10, 64); err == nil {
			return admin.RevokeToken(st, id, os.Stdout, os.Stderr)
		}
		return admin.RevokeTokenByToken(st, arg, os.Stdout, os.Stderr)
	case "agent add":
		arg, rest := firstPositional(args[2:])
		if arg == "" {
			return fmt.Errorf("agent add requires a name")
		}
		st, closeDB, err := openStoreFlag(rest)
		if err != nil {
			return err
		}
		defer closeDB()
		_, err = admin.AddAgent(st, arg, os.Stdout, os.Stderr)
		return err
	default:
		return fmt.Errorf("unknown command %q; commands: token issue, token revoke, agent add", args[0])
	}
}

// firstPositional returns the first non-flag argument and the remaining
// args with it removed (flags and their values kept).
func firstPositional(args []string) (arg string, rest []string) {
	for i, a := range args {
		if len(a) > 0 && a[0] != '-' {
			rest = append(args[:i:i], args[i+1:]...)
			return a, rest
		}
		if a == "-db" { // skip flag values so they aren't taken as positionals
			i++
		}
	}
	return "", args
}

// openStoreFlag opens the db named after -db (default rhctl.db) in args,
// ignoring the positional argument.
func openStoreFlag(args []string) (*store.Store, func(), error) {
	path := "rhctl.db"
	fs := flag.NewFlagSet("admin", flag.ContinueOnError)
	fs.StringVar(&path, "db", "rhctl.db", "SQLite database path")
	clean := []string{}
	for i := 0; i < len(args); i++ {
		if args[i] == "-db" {
			clean = append(clean, args[i])
			if i+1 < len(args) {
				i++
				clean = append(clean, args[i])
			}
			continue
		}
		if len(args[i]) > 0 && args[i][0] == '-' {
			clean = append(clean, args[i])
		}
	}
	if err := fs.Parse(clean); err != nil {
		return nil, nil, err
	}
	st, err := store.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return st, func() { st.Close() }, nil
}

func runServer() {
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
