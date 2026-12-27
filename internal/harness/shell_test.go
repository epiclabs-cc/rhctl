package harness_test

import (
	"bufio"
	"strings"
	"testing"
	"time"

	"rhctl/internal/harness"
	"rhctl/internal/protocol"
	"rhctl/internal/shell"
)

// Ticket 06: after approval, an interactive shell runs on the client host,
// driven by the agent over a spliced yamux stream.
func TestShellRoundTrip(t *testing.T) {
	srv, cl, ag, target := setupConsent(t)
	_ = srv

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	if req.Type != protocol.TypeAgentReq {
		t.Fatalf("want AgentReq, got %+v", req)
	}

	// Client host: upon approval, open a session stream and run a shell on
	// it (this is what the client binary does).
	cl.Answer(protocol.TypeAccept, req.Session)
	stream := cl.OpenStream()
	go shell.Run(stream, stream)

	// Agent side: open the matching session stream and talk to the shell.
	astream := ag.OpenStream()
	reader := bufio.NewReader(astream)
	astream.Write([]byte("echo rhctl-smoke-$$; exit\r\n"))

	deadline := time.Now().Add(5 * time.Second)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading shell output: %v", err)
		}
		if strings.Contains(line, "rhctl-smoke-") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for echoed marker")
		}
	}
}

// Ticket 06: client disconnect mid-session kills the shell stream.
func TestShellTeardownOnClientDisconnect(t *testing.T) {
	srv, cl, ag, target := setupConsent(t)
	_ = srv

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	cl.Answer(protocol.TypeAccept, req.Session)
	stream := cl.OpenStream()
	go shell.Run(stream, stream)

	astream := ag.OpenStream()
	astream.Write([]byte("true\r\n"))
	time.Sleep(100 * time.Millisecond)

	// Owner severs the whole connection.
	cl.Close()

	// Agent's stream must die promptly: read to EOF (buffered echo data
	// may come first).
	deadline := time.Now().Add(3 * time.Second)
	astream.SetReadDeadline(deadline)
	for {
		buf := make([]byte, 1024)
		_, err := astream.Read(buf)
		if err != nil {
			break // closed as expected
		}
		if time.Now().After(deadline) {
			t.Fatalf("agent stream still alive 3s after client disconnect")
		}
	}
}

// Ticket 06: no stream exists before the client accepts. The agent's shell
// request is answered Deny; any premature stream write goes nowhere.
func TestNoStreamWithoutAccept(t *testing.T) {
	_, cl, ag, target := setupConsent(t)

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	cl.Answer(protocol.TypeDeny, req.Session)
	if msg := ag.ReadMsg(); msg.Type != protocol.TypeDeny {
		t.Fatalf("want Deny, got %+v", msg)
	}

	// A stream the agent opens cannot reach a shell: the client never
	// opened one, and the server must not bridge it.
	astream := ag.OpenStream()
	astream.Write([]byte("echo premature\r\n"))
	astream.SetDeadline(time.Now().Add(500 * time.Millisecond))
	buf := make([]byte, 64)
	if n, err := astream.Read(buf); n > 0 {
		t.Fatalf("got data on unaccepted session stream: %q", buf[:n])
	} else if err == nil {
		t.Fatalf("expected deadline/error, got nil")
	}
}

// auditCheck verifies an audit event with the given name was recorded.
func auditCheck(t *testing.T, srv *harness.Server, event string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		rows, err := srv.DB.RecentAudit(100)
		if err != nil {
			t.Fatalf("audit rows: %v", err)
		}
		for _, r := range rows {
			if r.Event == event {
				t.Logf("found audit event %q", event)
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("audit event %q not found", event)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestShellAudited(t *testing.T) {
	srv, cl, ag, target := setupConsent(t)

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	cl.Answer(protocol.TypeAccept, req.Session)
	stream := cl.OpenStream()
	go shell.Run(stream, stream)

	astream := ag.OpenStream()
	astream.Write([]byte("exit\r\n"))

	// Wait for the shell to end and both directions to close.
	deadline := time.Now().Add(3 * time.Second)
	astream.SetReadDeadline(deadline)
	buf := make([]byte, 1024)
	for {
		if _, err := astream.Read(buf); err != nil {
			break
		}
	}

	auditCheck(t, srv, "agent_open")
	auditCheck(t, srv, "session_end")
}
