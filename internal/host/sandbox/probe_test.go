package sandbox_test

import (
	"bytes"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/sandbox"
)

const probeNonce = "0123456789abcdef0123456789abcdef"

// listening is a loopback listener that accepts and closes every
// connection until the test ends, and its address.
func listening(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
	})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}
	}()
	return ln.Addr().String()
}

// outsideFile is a file with something in it, absolute and clean.
func outsideFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(cache(t), "outside")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestTheProbeSaysWhatItsDialAndItsReadMet: with no block, a dial of a
// listener that answers and a read of a file that is there are both
// reached, a dial no listener answers and a file that is not there both
// failed, and the line carries the nonce first. Risk: a probe that reads a
// host's own refusal, or one that never tried, as the block's denial.
func TestTheProbeSaysWhatItsDialAndItsReadMet(t *testing.T) {
	t.Parallel()
	addr, file := listening(t), outsideFile(t)
	var lc net.ListenConfig
	closed, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := closed.Addr().String()
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		claim, addr, file, want string
	}{
		{"both there", addr, file, exit.ProbeLine(probeNonce, exit.ProbeReached, exit.ProbeReached)},
		{"no listener and no file", gone, file + "-gone", exit.ProbeLine(probeNonce, exit.ProbeFailed, exit.ProbeFailed)},
	} {
		var out, errb bytes.Buffer
		if code := sandbox.Probe(t.Context(), []string{probeNonce, row.addr, row.file}, &out, &errb); code != exit.Done || out.String() != row.want+"\n" {
			t.Errorf("%s: Probe = %d, %q (%s); want done and %q", row.claim, code, out.String(), errb.String(), row.want)
		}
	}
}

// TestTheProbeTakesOnlyTheArgvTheParentWrites: a missing or malformed
// nonce, an address that is not a loopback IP literal with a port, and a
// file that is not absolute and clean are each usage, with nothing on
// stdout. Risk: a probe started by hand that dials a name or another host.
func TestTheProbeTakesOnlyTheArgvTheParentWrites(t *testing.T) {
	t.Parallel()
	addr, file := listening(t), outsideFile(t)
	for name, args := range map[string][]string{
		"nothing":                 nil,
		"the nonce alone":         {probeNonce},
		"an upper-case nonce":     {strings.ToUpper(probeNonce), addr, file},
		"a short nonce":           {probeNonce[:31], addr, file},
		"a name for the address":  {probeNonce, "localhost:80", file},
		"another host":            {probeNonce, "192.0.2.1:80", file},
		"no port":                 {probeNonce, "127.0.0.1", file},
		"port zero":               {probeNonce, "127.0.0.1:0", file},
		"a relative file":         {probeNonce, addr, "outside"},
		"an unclean file":         {probeNonce, addr, file + string(filepath.Separator) + "."},
		"a word after the file":   {probeNonce, addr, file, "--"},
		"the held word's shape":   {"code", file, "--", file},
		"an address with a space": {probeNonce, " " + addr, file},
	} {
		var out, errb bytes.Buffer
		if code := sandbox.Probe(t.Context(), args, &out, &errb); code != exit.Usage || out.Len() != 0 || !strings.Contains(errb.String(), "usage") {
			t.Errorf("%s: Probe(%q) = %d, stdout %q, stderr %q; want usage and nothing on stdout", name, args, code, out.String(), errb.String())
		}
	}
}

// TestTheProbeReadsARefusalForWantOfPermissionAsDenied: a try that ended
// in a refusal for want of permission, as the path error of the read and the
// dial error of the dial carry it, is denied (the standard library reads
// EPERM, macOS's profile's and Linux's filter's, and EACCES, Landlock's, as
// fs.ErrPermission); any other fault is failed, and none is reached. Risk: the block's refusal read as failed, so a
// block that held reads as none, or a host's own fault read as the block's.
func TestTheProbeReadsARefusalForWantOfPermissionAsDenied(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		claim string
		err   error
		want  string
	}{
		{"none", nil, exit.ProbeReached},
		{"a read refused", &fs.PathError{Op: "open", Path: "/x", Err: fs.ErrPermission}, exit.ProbeDenied},
		{"a dial refused", &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", fs.ErrPermission)}, exit.ProbeDenied},
		{"not there", &fs.PathError{Op: "open", Path: "/x", Err: fs.ErrNotExist}, exit.ProbeFailed},
		{"a dial timed out", &net.OpError{Op: "dial", Net: "tcp", Err: os.ErrDeadlineExceeded}, exit.ProbeFailed},
		{"another", errors.New("a fault"), exit.ProbeFailed},
	} {
		if got := sandbox.Met(row.err); got != row.want {
			t.Errorf("%s: met = %q, want %q", row.claim, got, row.want)
		}
	}
}
