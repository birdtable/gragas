package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/exit"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestPresetUnderAListThatCannotBeReadSaysWhatValidateSays: preset ends such a
// run with validate's words, and offers its own help as validate does. It does
// not offer validate, which stops at the same list.
//
// Risk: a person is sent to a command that cannot run either.
func TestPresetUnderAListThatCannotBeReadSaysWhatValidateSays(t *testing.T) {
	t.Parallel()
	cfg, project, _, _ := tablesProject(t)
	book, at := testenv.TempDir(t), testenv.TempDir(t)
	if err := os.CopyFS(book, os.DirFS("../../internal/host/assets/fixture/base")); err != nil {
		t.Fatal(err)
	}
	writeIn(t, at, "names", "(zorb\n")
	for where, dir := range map[string]string{"a rulebook": book, "a project": project} {
		for what, list := range map[string]string{"a line that is no pattern": filepath.Join(at, "names"), "a folder": at} {
			cfg.NamesFile = list
			run := func(args ...string) (int, string) {
				code, out, diag := ranApart(t.Context(), t, cfg, dir, runStores{plain: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)}, args...)
				return code, out + diag
			}
			code, want := run("validate")
			if code != exit.NotReady || !strings.Contains(want, "the names file") || !strings.Contains(want, "gragas help validate\n") {
				t.Fatalf("control: validate in %s with %s: exit %d:\n%s", where, what, code, want)
			}
			want = strings.ReplaceAll(want, "gragas help validate", "gragas help preset")
			for _, args := range [][]string{{"preset"}, {"preset", "--check"}, {"preset", "--apply"}} {
				if code, got := run(args...); code != exit.NotReady || got != want {
					t.Errorf("%q in %s with %s: exit %d:\n%s\nwant %d:\n%s", args, where, what, code, got, exit.NotReady, want)
				}
			}
		}
	}
}
