package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestAProjectMadeByInitIsReadInACloneThatWritesCRLF: init writes the
// attributes of gragas's records, so a clone made with core.autocrlf true has
// their committed bytes and check reads it.
func TestAProjectMadeByInitIsReadInACloneThatWritesCRLF(t *testing.T) {
	t.Parallel()
	cfg, dir, _ := pinnedProject(t)
	crlfCheckout(t, dir)
	if _, code, said := loadsOf(t, cfg, dir, "check"); code != 0 {
		t.Errorf("check of a checkout that writes CR LF: exit %d\n%s", code, said)
	}
}

// TestTheCRLFRefusalHoldsForAProjectWithItsOwnAttributes: a .gitattributes
// that was there and lacks a record's line is left, the refusal names the
// line, and with it added and the record checked out again check reads the
// clone.
func TestTheCRLFRefusalHoldsForAProjectWithItsOwnAttributes(t *testing.T) {
	t.Parallel()
	cfg, dir, _ := pinnedProject(t)
	writeIn(t, filepath.Join(dir, ".gragas"), ".gitattributes", "/lock.json text eol=lf\n/history.jsonl text eol=lf\n")
	crlfCheckout(t, dir)
	const line = "/pin.json text eol=lf"
	_, code, said := loadsOf(t, cfg, dir, "check")
	if code == 0 || !strings.Contains(said, line) {
		t.Fatalf("check: exit %d, want a refusal that names %q\n%s", code, line, said)
	}
	// what the refusal says, in its order
	attributes := filepath.Join(dir, ".gragas", ".gitattributes")
	held, err := os.ReadFile(attributes)
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, filepath.Dir(attributes), ".gitattributes", string(held)+line+"\n")
	if err := os.Remove(filepath.Join(dir, ".gragas", "pin.json")); err != nil {
		t.Fatal(err)
	}
	configtest.MustGit(t, dir, nil, "config", "core.autocrlf", "false")
	configtest.MustGit(t, dir, nil, "checkout", "--", ".gragas/pin.json")
	if _, code, said := loadsOf(t, cfg, dir, "check"); code != 0 {
		t.Errorf("after the line and the checkout: exit %d\n%s", code, said)
	}
}

// TestUpgradeOfAProjectClonedWithCRLFIsRefusedWithTheRemedy: a clone that is
// there already, with no attributes of gragas's, is refused by upgrade with
// the remedy, before upgrade can write the file.
func TestUpgradeOfAProjectClonedWithCRLFIsRefusedWithTheRemedy(t *testing.T) {
	t.Parallel()
	cfg, dir, _ := pinnedProject(t)
	if err := os.Remove(filepath.Join(dir, ".gragas", ".gitattributes")); err != nil {
		t.Fatal(err)
	}
	crlfCheckout(t, dir)
	_, code, said := loadsOf(t, cfg, dir, "upgrade")
	if code == 0 || !strings.Contains(said, "ends its lines in CR LF") {
		t.Errorf("upgrade: exit %d, want a refusal for the CR LF ends\n%s", code, said)
	}
	if _, err := os.Stat(filepath.Join(dir, ".gragas", ".gitattributes")); err == nil {
		t.Error("a refused upgrade wrote the attributes")
	}
}

// crlfCheckout commits dir and has git write every tracked file of it anew
// with core.autocrlf true, the bytes a clone made so would hold.
func crlfCheckout(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"config", "core.autocrlf", "false"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "as written"},
		{"config", "core.autocrlf", "true"},
	} {
		configtest.MustGit(t, dir, nil, args...)
	}
	for file := range strings.SplitSeq(string(configtest.MustGit(t, dir, nil, "ls-files", "-z")), "\x00") {
		if file == "" {
			continue
		}
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
			t.Fatal(err)
		}
	}
	configtest.MustGit(t, dir, nil, "checkout", "--", ".")
}
