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

// The start check's controls: a listener on this machine's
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

// listener is the start check's loopback listener. It starts nothing of its
// own (an adapter starts no goroutine or timer): a
// connection waits in the system's queue until reached takes it, and each
// one taken is noted by its far end and closed; nothing is read or written.
type listener struct {
	ln *net.TCPListener
}

// listen opens the listener on 127.0.0.1, at a port the system picks.
func listen(ctx context.Context) (*listener, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen config listen: %w", err)
	}
	tcp, ok := ln.(*net.TCPListener)
	if !ok {
		return nil, errors.Join(fmt.Errorf("its listener is a %T, not a TCP listener", ln), ln.Close())
	}
	return &listener{ln: tcp}, nil
}

// addr is the listener's address, a loopback IP literal and its port.
func (l *listener) addr() string { return l.ln.Addr().String() }

// close stops the listener.
func (l *listener) close() error {
	if err := l.ln.Close(); err != nil {
		return fmt.Errorf("close listener: %w", err)
	}
	return nil
}

// reached is how many connections the listener took since the last call,
// the parent's own marks left out. It dials a mark of its own and takes
// what waits before it: a loopback listener queues its connections in the
// order they came, so once the mark is taken every connection a run made
// before it is counted, and none still waits. The takes block on the
// listener's deadline, markWait from the mark or the caller's own deadline
// if that is sooner; the caller's cancel is seen between takes.
func (l *listener) reached(ctx context.Context) (int, error) {
	wait, cancel := context.WithTimeout(ctx, markWait)
	defer cancel()
	d := net.Dialer{Timeout: markWait}
	c, err := d.DialContext(wait, "tcp", l.addr())
	if err != nil {
		return 0, fmt.Errorf("its listener could not be reached by gragas itself: %w", err)
	}
	mark := c.LocalAddr().String()
	if err := c.Close(); err != nil {
		return 0, fmt.Errorf("conn close: %w", err)
	}
	by, _ := wait.Deadline()
	if err := l.ln.SetDeadline(by); err != nil {
		return 0, fmt.Errorf("its listener could not be given a deadline: %w", err)
	}
	n := 0
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		a, err := l.ln.Accept()
		switch {
		case err != nil && ctx.Err() != nil:
			return 0, ctx.Err()
		case errors.Is(err, os.ErrDeadlineExceeded):
			return 0, errors.New("its listener did not take gragas's own connection in time")
		case err != nil:
			return 0, fmt.Errorf("its listener stopped: %w", err)
		}
		from := a.RemoteAddr().String()
		if err := a.Close(); err != nil {
			return 0, fmt.Errorf("its listener could not close a connection: %w", err)
		}
		if from == mark {
			return n, nil
		}
		n++
	}
}

// outsideFile makes the file the probe reads: in a fresh folder of its own
// apart from every one of grants (hosttrust.FreshFolder), exclusive at mode
// 0600, with 32 random bytes in it, so a read is a read of this file. It
// answers the file and the call that removes its folder.
func outsideFile(mounts, grants []string) (file string, remove func() error, err error) {
	dir, remove, err := hosttrust.FreshFolder(granted(grants), mounts, probePrefix)
	if err != nil {
		return "", nil, fmt.Errorf("trust fresh folder: %w", err)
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
		return fmt.Errorf("open root: %w", err)
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.Join(err, root.Close())
	}
	_, werr := f.Write(b)
	return errors.Join(werr, f.Close(), root.Close())
}
