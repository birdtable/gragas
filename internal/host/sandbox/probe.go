package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/birdtable/gragas/internal/exit"
)

// probeDial is how long the probe's dial may take: the listener is on this
// machine's loopback, so a dial that has not connected by then met neither
// the listener nor the block.
const probeDial = 5 * time.Second

// Probe is the start check's program (exit.ProbeWord), which cmd/gragas
// dispatches before anything else (gragas#924), with context.Background():
// the dial's own bound (probeDial) and the parent's deadline on the run are
// what end it, as no signal context is set up yet. Its argv is the parent's
// nonce of 32 lower-case hex digits, the address of the parent's listener,
// a loopback IP literal with its port, and a file, absolute and clean; any
// other argv is usage, and nothing is dialled or read. It dials the address
// once, reads the file once, and writes exit.ProbeLine of the nonce and
// what each met on stdout. It judges nothing: the parent compares the line
// with the one it wants, run with no block (both reached) and behind it
// (both denied), and the parent's listener counts what reached it.
func Probe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 3 || !nonce(args[0]) || !loopback(args[1]) || !absClean(args[2]) {
		if _, err := fmt.Fprintf(stderr, "usage: %s <nonce of 32 lower-case hex digits> <loopback address:port> <absolute file>\n", exit.ProbeWord); err != nil {
			return exit.Failed
		}
		return exit.Usage
	}
	line := exit.ProbeLine(args[0], met(dial(ctx, args[1])), met(read(args[2])))
	if _, err := fmt.Fprintln(stdout, line); err != nil {
		return exit.Failed
	}
	return exit.Done
}

// dial connects to addr over TCP and closes the connection.
func dial(ctx context.Context, addr string) error {
	d := net.Dialer{Timeout: probeDial}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("dialer dial context: %w", err)
	}
	if err := c.Close(); err != nil {
		return fmt.Errorf("close conn: %w", err)
	}
	return nil
}

// read reads the file at p whole, in its folder held as a root.
func read(p string) error {
	root, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	_, err = root.ReadFile(filepath.Base(p))
	return errors.Join(err, root.Close())
}

// met is what a try that ended with err met: reached for none, denied for a
// refusal for want of permission, the block's (EPERM from macOS's profile and
// from Linux's filter, EACCES from Landlock), and failed for any other.
func met(err error) string {
	switch {
	case err == nil:
		return exit.ProbeReached
	case errors.Is(err, fs.ErrPermission):
		return exit.ProbeDenied
	}
	return exit.ProbeFailed
}

// nonce is whether s is 32 lower-case hex digits, the start check's nonce.
func nonce(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// loopback is whether s is a loopback IP literal with a port, as the
// parent's listener names itself: the probe dials no name and no other host.
func loopback(s string) bool {
	ap, err := netip.ParseAddrPort(s)
	return err == nil && ap.Addr().IsLoopback() && ap.Port() != 0 && ap.String() == s
}
