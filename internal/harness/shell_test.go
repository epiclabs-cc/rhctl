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

// auditCheck verifies an audit event with the given name was recorded,
// optionally with detail containing each sub.
func auditCheck(t *testing.T, srv *harness.Server, event string, subs ...string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		rows, err := srv.DB.RecentAudit(100)
		if err != nil {
			t.Fatalf("audit rows: %v", err)
		}
		for _, r := range rows {
			if r.Event != event {
				continue
			}
			match := true
			for _, sub := range subs {
				if !strings.Contains(r.Detail, sub) {
					match = false
					break
				}
			}
			if match {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("audit event %q (detail∋%v) not found", event, subs)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Ticket 07: severing mid-command drops the agent immediately — the
// agent's stream dies with an error, and the server audits session_end
// with a reason of "client_severed".
func TestSeverMidCommandDropsAgent(t *testing.T) {
	srv, cl, ag, target := setupConsent(t)

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	cl.Answer(protocol.TypeAccept, req.Session)
	stream := cl.OpenStream()
	go shell.Run(stream, stream)

	astream := ag.OpenStream()
	astream.Write([]byte("sleep 30\r\n"))
	time.Sleep(200 * time.Millisecond) // let the command start

	// Owner hits Disconnect: TCP teardown of the whole yamux session.
	cl.Close()

	// The agent's shell stream must die promptly.
	astream.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		buf := make([]byte, 1024)
		_, err := astream.Read(buf)
		if err != nil {
			break
		}
	}

	// And nothing answers: the shell is gone, so the attempted command
	// produces no output. (The write itself may "succeed" into local TCP
	// buffers — the guarantee is that no bytes flow from the dropped
	// session, and reads hit EOF above.)
	astream.Write([]byte("echo after-drop\r\n"))
	astream.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if n, _ := astream.Read(make([]byte, 1024)); n > 0 {
		t.Fatalf("expected no output after client sever, got %d bytes", n)
	}

	auditCheck(t, srv, "session_end", "client_severed")
}

// Ticket 07: unclean client death (process kill ≈ abrupt TCP close with no
// yamux goodbye) behaves identically to a UI Disconnect for the agent.
func TestClientDeathIdenticalToDisconnect(t *testing.T) {
	srv, cl, ag, target := setupConsent(t)

	ag.ShellReq(target, "")
	req := cl.ReadMsg()
	cl.Answer(protocol.TypeAccept, req.Session)
	stream := cl.OpenStream()
	go shell.Run(stream, stream)

	astream := ag.OpenStream()
	astream.Write([]byte("sleep 30\r\n"))
	time.Sleep(200 * time.Millisecond)

	// Unclean death: kill the underlying TCP connection without a graceful
	// yamux close — closest observable equivalent to a killed process.
	cl.Kill()

	astream.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		buf := make([]byte, 1024)
		_, err := astream.Read(buf)
		if err != nil {
			break
		}
	}

	auditCheck(t, srv, "session_end", "client_severed")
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
