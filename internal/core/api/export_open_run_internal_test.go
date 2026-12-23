package coreapi

import (
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnExportNamesAnOpenRunWithoutItsLogin: an export of the docs and one of
// the explorer, over a run left open that cannot be rolled back, name that run
// and say in words that its command holds a login.
//
// Risk: a password typed once is said by an export.
func TestAnExportNamesAnOpenRunWithoutItsLogin(t *testing.T) {
	t.Parallel()
	const command = "gragas waive go.style.9 --reason 'see someone:zq12pw@host.example/r' --apply"
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	for name, export := range map[string]func(w *porttest.World) (model.Word, string, error){
		"docs": func(w *porttest.World) (model.Word, string, error) {
			got, err := writeDocs(t.Context(), w.Ports(), docsAsk{Out: "/out", Engine: "t", Run: "r2", line: line}, docsWanted{profile: "p"})
			return got.Word, got.Why + got.Hint, err
		},
		"explorer": func(w *porttest.World) (model.Word, string, error) {
			got, err := writeExplorer(t.Context(), w.Ports(), model.ExplorerRequest{Out: "/out", Engine: "t", Run: "r2"}, docsWanted{profile: "p"}, line)
			return got.Word, got.Why + got.Hint, err
		},
	} {
		w := porttest.NewWorld(t)
		w.Instant(time.Unix(1_800_000_000, 0))
		root := w.Seed("/out", map[string]string{"a.txt": "old"})
		extra, err := ExtraBytes(model.RunExtra{Command: command, Plan: "sha256:" + strings.Repeat("a", 64), Engine: "t"})
		if err != nil {
			t.Fatal(err)
		}
		ch, err := w.Ports().FileJournal.Begin(root, "r1", extra)
		if err != nil {
			t.Fatal(err)
		}
		if err := ch.Replace("a.txt", []byte("half"), ""); err != nil {
			t.Fatal(err)
		}
		w.Kill(root)
		w.Seed("/out", map[string]string{"a.txt": "changed"}) // since, so it can't be rolled back
		word, said, err := export(w)
		if err != nil || word != model.Failed || !strings.Contains(said, "run r1 ("+loginCommand+")") {
			t.Errorf("%s: ended %q, %v, and says %q, want the run named with its command in words", name, word, err, said)
		}
		if strings.Contains(said, "zq12pw") || strings.Contains(said, "go.style.9") {
			t.Errorf("%s says a part of the command: %q", name, said)
		}
	}
}
