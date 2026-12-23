package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestAProjectClonedWithCRLFEndsIsReadOnceItsRecordsAreCheckedOutAgain: a
// project written out with core.autocrlf true, as a clone made so is, is
// refused by check, and with autocrlf off and its committed records deleted and
// checked out again it is read as it was before.
func TestAProjectClonedWithCRLFEndsIsReadOnceItsRecordsAreCheckedOutAgain(t *testing.T) {
	t.Parallel()
	cfg, dir, _ := pinnedProject(t)
	check := func() (int, string) {
		_, code, said := loadsOf(t, cfg, dir, "check")
		return code, said
	}
	// a project of an earlier release holds no attributes of its records
	if err := os.Remove(filepath.Join(dir, ".gragas", ".gitattributes")); err != nil {
		t.Fatal(err)
	}
	commitAsWritten(t, dir)
	wantCode, wantSaid := check()

	crlfCheckout(t, dir)
	code, said := check()
	t.Logf("with autocrlf false: exit %d\n%s\nwith CR LF: exit %d\n%s", wantCode, wantSaid, code, said)
	if code == wantCode || !strings.Contains(said, "ends its lines in CR LF") {
		t.Fatalf("a checkout with CR LF ends: exit %d, not refused for them\n%s", code, said)
	}

	configtest.MustGit(t, dir, nil, "config", "core.autocrlf", "false")
	// The single files are named, so that no edit of another file is lost.
	records := []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl"}
	for _, record := range records {
		if err := os.Remove(filepath.Join(dir, record)); err != nil {
			t.Fatal(err)
		}
	}
	configtest.MustGit(t, dir, nil, append([]string{"checkout", "--"}, records...)...)
	if code, said := check(); code != wantCode {
		t.Errorf("after the records are checked out again: exit %d, want %d\n%s", code, wantCode, said)
	}
}

// commitAsWritten commits every file of dir with no line end changed.
func commitAsWritten(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"config", "core.autocrlf", "false"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "as written"},
	} {
		configtest.MustGit(t, dir, nil, args...)
	}
}
