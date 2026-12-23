package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestAProjectClonedWithCRLFEndsIsReadOnceItsRecordsAreCheckedOutAgain: a
// clone made with core.autocrlf true is refused by check, and with autocrlf
// off and its committed records deleted and checked out again it is read as a
// clone made with autocrlf off is.
func TestAProjectClonedWithCRLFEndsIsReadOnceItsRecordsAreCheckedOutAgain(t *testing.T) {
	t.Parallel()
	cfg, dir, _ := pinnedProject(t)
	for _, args := range [][]string{
		{"config", "core.autocrlf", "false"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "project"},
	} {
		configtest.MustGit(t, dir, nil, args...)
	}
	clone := func(autocrlf string) string {
		to := filepath.Join(t.TempDir(), "clone")
		configtest.MustGit(t, dir, nil, "clone", "-q", "-c", "core.autocrlf="+autocrlf, "-c", "gc.auto=0", "-c", "maintenance.auto=false", dir, to)
		return to
	}
	check := func(in string) (int, string) {
		_, code, said := loadsOf(t, cfg, in, "check")
		return code, said
	}
	wantCode, wantSaid := check(clone("false"))

	there := clone("true")
	code, said := check(there)
	t.Logf("with autocrlf false: exit %d\n%s\nwith CR LF: exit %d\n%s", wantCode, wantSaid, code, said)
	if code == wantCode || !strings.Contains(said, "carriage return") {
		t.Fatalf("a clone with CR LF ends: exit %d, not refused for them\n%s", code, said)
	}

	configtest.MustGit(t, there, nil, "config", "core.autocrlf", "false")
	// The single files are named, so that no edit of another file is lost.
	records := []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl"}
	for _, record := range records {
		if err := os.Remove(filepath.Join(there, record)); err != nil {
			t.Fatal(err)
		}
	}
	configtest.MustGit(t, there, nil, append([]string{"checkout", "--"}, records...)...)
	if code, said := check(there); code != wantCode {
		t.Errorf("after the records are checked out again: exit %d, want %d\n%s", code, wantCode, said)
	}
}
