package coreapi_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// cappedEntries is a stand-in whose entries request is held to the codec's caps, as
// the host's adapter holds it, and which leaves the size of the largest in
// *size.
func cappedEntries(install func(*porttest.World, model.Root) *porttest.StandinPlugin, size *int) func(*porttest.World, model.Root) *porttest.StandinPlugin {
	return func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := install(w, root)
		entries := p.OnEntries
		codec := wire.New(w.Ports().FileNames)
		p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			b, err := codec.EncodeRequest(wire.NewRequest(plugin.OpEntries, in.ToCanon().(canon.Object)))
			if err != nil {
				return plugin.EntriesResponse{}, err
			}
			*size = max(*size, len(b))
			return entries(in)
		}
		return p
	}
}

// TestCheckSaysNotCheckedWhereTheEntriesRequestIsOverItsCap: the whole request
// for a config's entries is held to 256 KiB, whichever the tool, and what a read
// gave is in it. A request at the cap is read; one byte past it, the entries are
// not checked, with the size as the reason, and no rule is said to be lost.
// Planted: the cap raised by one byte (the two rows past it red).
func TestCheckSaysNotCheckedWhereTheEntriesRequestIsOverItsCap(t *testing.T) {
	t.Parallel()
	// with runs check where the project's settings or the file at the root hold
	// pad bytes more, and gives what was said and the largest request.
	with := func(t *testing.T, atRoot bool, pad int) (string, []model.GateFinding, int) {
		t.Helper()
		own, file := "d on\n#\n", "{}"
		if atRoot {
			file += strings.Repeat(" ", pad)
		} else {
			own = "d on\n#" + strings.Repeat("x", pad) + "\n"
		}
		files := map[string]string{"package.json": file}
		size := 0
		got, _, err := placedProject{
			own:     own,
			files:   files,
			install: cappedEntries(readsProjectFile("package.json", `"knip"`, files), &size),
			bundle:  boundStandin(t),
			wrap:    readsScratch,
		}.check(t)
		if err != nil {
			t.Fatal(err)
		}
		return placedSaid(got), got.Findings, size
	}
	for name, atRoot := range map[string]bool{"the config": false, "a file at the project's root": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			said, _, base := with(t, atRoot, 0)
			if said != "" || base == 0 {
				t.Fatalf("a small request of %d bytes: check said %q", base, said)
			}
			room := wire.MaxEntriesInput - base
			if said, _, size := with(t, atRoot, room); said != "" || size != wire.MaxEntriesInput {
				t.Errorf("a request of %d bytes: check said %q, want nothing", size, said)
			}
			said, findings, _ := with(t, atRoot, room+1)
			want := "over its limit of entries: " + strconv.Itoa(wire.MaxEntriesInput+1) + " bytes, over " + strconv.Itoa(wire.MaxEntriesInput)
			if !strings.Contains(said, "not checked ") || !strings.Contains(said, want) {
				t.Errorf("check said %q, want a not checked row with %q", said, want)
			}
			for _, f := range findings {
				if f.Kind == model.GateToolConfig {
					t.Errorf("a finding %v, want none", f)
				}
			}
		})
	}
}
