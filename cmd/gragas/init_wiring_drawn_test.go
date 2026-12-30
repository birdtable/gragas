package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitDrawsTheLinesToAddWholeOffATerminal: the lines a person copies out
// of init's ending stand whole, at the margin and in their order, where the
// output is no terminal. Planted failure: the block drawn as a list, which is
// set in by two and broken at 96 columns.
//
// Risk: a command copied in two pieces is another command.
func TestInitDrawsTheLinesToAddWholeOffATerminal(t *testing.T) {
	t.Parallel()
	cfg, dir, bare, version := releasedBook(t)
	args := []string{"init", "--kind", "project", "--rulebook", "my-rules", "--from", bare, "--version", version, "--tags", "part:base"}
	stores := runStores{plain: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)}
	_, doc, diag := ranApart(t.Context(), t, cfg, dir, stores, append(args, "--json")...)
	var answer struct {
		Data model.ProjectWiring `json:"data"`
	}
	if err := json.Unmarshal([]byte(doc), &answer); err != nil || len(answer.Data.Lines) == 0 {
		t.Fatalf("no wiring in the document (%v):\n%s%s", err, doc, diag)
	}
	_, out, diag := ranApart(t.Context(), t, cfg, dir, stores, args...)
	lines := strings.Split(out, "\n")
	at := slices.Index(lines, "Add these to the project, which init prints and does not write:")
	if at < 0 {
		t.Fatalf("no head of the block at the margin:\n%s%s", out, diag)
	}
	long := false
	for _, l := range answer.Data.Lines {
		long = long || len(l.Text) > 96
		at++
		for at < len(lines) && strings.HasPrefix(lines[at], "  (") {
			at++
		}
		// the text ends its line, after the label, and where it goes is the next
		quoted, err := json.Marshal(l.Text)
		if err != nil {
			t.Fatal(err)
		}
		whole := at+1 < len(lines) && strings.HasPrefix(lines[at], "  "+string(l.Kind)) &&
			(strings.HasSuffix(lines[at], "  "+l.Text) || strings.HasSuffix(lines[at], "  "+string(quoted))) &&
			lines[at+1] == "    goes in "+l.Where
		if !whole {
			t.Fatalf("the %s line and its place are not whole at line %d:\n%s", l.Kind, at+1, out)
		}
		at++
	}
	if !long {
		t.Fatal("no line of the wiring is over 96 columns, so this proves nothing")
	}
}
