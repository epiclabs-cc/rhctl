// Package shell runs a PTY-backed interactive shell attached to a stream.
package shell

import (
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"
)

// Run attaches an interactive shell (/bin/bash, falling back to /bin/sh) to
// r/w. It blocks until the shell exits, then tears everything down. Used by
// the client binary to service an approved support session.
func Run(r io.ReadCloser, w io.WriteCloser) error {
	cmd := exec.Command("/bin/bash", "--norc", "-i")
	if _, err := os.Stat("/bin/bash"); err != nil {
		cmd = exec.Command("/bin/sh", "-i")
	}
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return err
	}
	defer func() {
		w.Close() // tell the other end the session is over
		ptmx.Close()
		cmd.Process.Kill()
		cmd.Wait()
	}()
	done := make(chan error, 1)
	go func() {
		io.Copy(ptmx, r) // agent input -> shell
		done <- nil
	}()
	io.Copy(w, ptmx) // shell output -> agent; unblocks when the shell exits
	return nil
}
