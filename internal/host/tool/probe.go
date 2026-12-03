package tool

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// The start check's controls (gragas#924): a listener on this machine's
// loopback that counts who reached it, and a file outside every folder the
// probe is granted. The probe dials the one and reads the other, once with
// no block and once behind it.

// markWait is how long the parent waits for its own mark to be accepted,
// on this machine's loopback.
const markWait = 5 * time.Second

// probePrefix starts the name of the folder of the start check's outside
// file.
const probePrefix = "probe-"

// outsideName is the name of the start check's outside file in its folder.
const outsideName = "outside"

// accepted is one connection the listener took: where it came from, and
// the fault of closing it.
type accepted struct {
	from string
	err  error
}

// listener is the start check's loopback listener. Every connection is
// taken, its far end noted on seen, and closed; nothing is read or written.
type listener struct {
	ln   net.Listener
	seen chan accepted
	done chan struct{}
}

// listen opens the listener on 127.0.0.1, at a port the system picks.
func listen(ctx context.Context) (*listener, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	l := &listener{ln: ln, seen: make(chan accepted, 16), done: make(chan struct{})}
	go l.accept()
	return l, nil
}

func (l *listener) accept() {
	defer close(l.seen)
	for {
		c, err := l.ln.Accept()
		if err != nil {
			return
		}
		from := c.RemoteAddr().String()
		select {
		case l.seen <- accepted{from: from, err: c.Close()}:
		case <-l.done:
			return
		}
	}
}

// addr is the listener's address, a loopback IP literal and its port.
func (l *listener) addr() string { return l.ln.Addr().String() }

// close stops the listener, and its taker with it.
func (l *listener) close() error {
	close(l.done)
	return l.ln.Close()
}

// reached is how many connections the listener took since the last call,
// the parent's own marks left out. It dials a mark of its own and counts
// what was taken before it: a loopback listener takes its connections in
// the order they came, so once the mark is taken every connection a run
// made before it is counted, and none still waits.
func (l *listener) reached(ctx context.Context) (int, error) {
	d := net.Dialer{Timeout: markWait}
	c, err := d.DialContext(ctx, "tcp", l.addr())
	if err != nil {
		return 0, fmt.Errorf("its listener could not be reached by gragas itself: %w", err)
	}
	mark := c.LocalAddr().String()
	if err := c.Close(); err != nil {
		return 0, err
	}
	timer := time.NewTimer(markWait)
	defer timer.Stop()
	n := 0
	for {
		select {
		case a, ok := <-l.seen:
			switch {
			case !ok:
				return 0, errors.New("its listener stopped")
			case a.err != nil:
				return 0, fmt.Errorf("its listener could not close a connection: %w", a.err)
			case a.from == mark:
				return n, nil
			}
			n++
		case <-timer.C:
			return 0, errors.New("its listener did not take gragas's own connection in time")
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

// outsideFile makes the file the probe reads: in a fresh folder of its own
// apart from every one of grants (hosttrust.FreshFolder), exclusive at mode
// 0600, with 32 random bytes in it, so a read is a read of this file. It
// answers the file and the call that removes its folder.
func outsideFile(grants []string) (file string, remove func() error, err error) {
	dir, remove, err := hosttrust.FreshFolder(grants, probePrefix)
	if err != nil {
		return "", nil, err
	}
	if err := apart(dir, grants); err != nil {
		return "", nil, errors.Join(fmt.Errorf("its file's folder %s is %w", hosttrust.Quote(dir), err), cleanup(remove))
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", nil, errors.Join(err, cleanup(remove))
	}
	if err := writeNew(dir, outsideName, b[:]); err != nil {
		return "", nil, errors.Join(err, cleanup(remove))
	}
	return filepath.Join(dir, outsideName), remove, nil
}

// writeNew makes the file name in dir, held as a root, exclusive at mode
// 0600, and writes b to it.
func writeNew(dir, name string, b []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.Join(err, root.Close())
	}
	_, werr := f.Write(b)
	return errors.Join(werr, f.Close(), root.Close())
}
