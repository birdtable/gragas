package git_test

import (
	"errors"
	"io"
	"io/fs"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
)

// lateThen listens on the loopback and answers nothing while late is true;
// after that it passes each connection to the port to.
func lateThen(t *testing.T, to string, late *atomic.Bool) string {
	t.Helper()
	ln := loopback(t)
	var wg sync.WaitGroup
	done := make(chan struct{})
	t.Cleanup(func() {
		close(done)
		_ = ln.Close()
		wg.Wait()
	})
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			silent := late.Load()
			wg.Go(func() {
				defer func() { _ = conn.Close() }()
				if silent {
					<-done
					return
				}
				host, err := (&net.Dialer{}).DialContext(t.Context(), "tcp4", "127.0.0.1:"+to)
				if err != nil {
					return
				}
				wg.Go(func() {
					_, _ = io.Copy(host, conn)
					_ = host.Close()
				})
				_, _ = io.Copy(conn, host)
			})
		}
	})
	_, p, _ := net.SplitHostPort(ln.Addr().String())
	return p
}

// lateLeft is every file the releases cache holds outside its
// repositories.
func lateLeft(t *testing.T, rels string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(rels, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && strings.HasSuffix(p, ".git"):
			return fs.SkipDir
		case !d.IsDir() && !strings.HasSuffix(p, ".lock"):
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestALateFetchLeavesNoReleaseAndGoesThroughNextTime: a fetch ended at its
// deadline leaves no file of the release in the releases cache and nothing
// that reads as fetched, and the same call goes through once the host answers.
// Risk: a late run leaves part of a release that a later run takes for whole,
// or a leftover that stops every later run.
func TestALateFetchLeavesNoReleaseAndGoesThroughNextTime(t *testing.T) {
	t.Parallel()
	ssh := program(t, "ssh")
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	story(t, w.home, w.src, "tag", "v1.0.0")
	s := serveSSH(t, w.src, nil)
	var late atomic.Bool
	late.Store(true)
	p := lateThen(t, s.port, &late)
	writeFile(t, filepath.Join(w.home, ".ssh", "known_hosts"), knownLineOf(s.host, p))
	g := git.WithWait(w.hostAdapter(t, func(cfg *git.Config) { cfg.SSH = ssh }), 2*time.Second)
	from := "ssh://127.0.0.1:" + p + sourcePath

	if _, err := g.Release(t.Context(), from, "1.0.0"); !errors.Is(err, model.ErrFetchLate) {
		t.Fatalf("Release of a silent host = %v, want model.ErrFetchLate", err)
	}
	if left := lateLeft(t, w.rels); len(left) != 0 {
		t.Errorf("a late fetch left %q", left)
	}
	late.Store(false)
	// a person's second run: a new adapter on the same cache, with its usual wait
	got, err := w.hostAdapter(t, func(cfg *git.Config) { cfg.SSH = ssh }).Release(t.Context(), from, "1.0.0")
	if err != nil {
		t.Fatalf("Release once the host answers: %v", err)
	}
	if len(lateLeft(t, w.rels)) == 0 || got.Root == "" {
		t.Errorf("Release once the host answers = %q and no file of it", got.Root)
	}
}
