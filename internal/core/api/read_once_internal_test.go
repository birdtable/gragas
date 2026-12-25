package coreapi

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

type countedPlugin struct {
	port.Plugin
	calls *int
	err   error
}

func (p countedPlugin) Manifest() plugin.Tool { return plugin.Tool{Wasm: "sha256:a"} }

func (p countedPlugin) Entries(context.Context, plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	*p.calls++
	return plugin.EntriesResponse{Entries: []plugin.Entry{}}, p.err
}

func TestTheSameRequestIsAskedOnce(t *testing.T) {
	calls := 0
	p := NewReads(nil).once(countedPlugin{calls: &calls})
	ask := func(version, scratch, data string, want int) {
		t.Helper()
		in := plugin.EntriesRequest{ToolVersion: version, Scratch: &scratch, Config: []plugin.Config{{Path: "c", Data: &plugin.Bytes{Text: &data}}}}
		if _, err := p.Entries(t.Context(), in); err != nil {
			t.Fatal(err)
		}
		if calls != want {
			t.Fatalf("%d calls, want %d", calls, want)
		}
	}
	ask("1", "/one", "x", 1)
	ask("1", "/two", "x", 1)
	ask("1", "/two", "y", 2)
	ask("2", "/two", "y", 3)
}

func TestAFailedCallIsAskedAgain(t *testing.T) {
	calls := 0
	p := NewReads(nil).once(countedPlugin{calls: &calls, err: errors.New("out of time")})
	for range 2 {
		if _, err := p.Entries(t.Context(), plugin.EntriesRequest{}); err == nil {
			t.Fatal("no error")
		}
	}
	if calls != 2 {
		t.Fatalf("%d calls, want 2", calls)
	}
}

func TestAFileEqualToTheReleasesIsNotRead(t *testing.T) {
	read := func(merged string) int {
		c := &placedCheck{from: toPlace{targets: map[string][]plugin.Target{"x": {plugin.TargetSource}}}}
		err := c.entries(t.Context(), project.PlaceFile{Tool: "x", Data: []byte("a")}, project.PlaceFile{Tool: "x", Own: "own", Data: []byte(merged)})
		n := len(c.out.Findings) + len(c.out.NotChecked)
		if err != nil {
			n++
		}
		return n
	}
	// The check holds no plugin, so each read it makes says it could not.
	if n := read("a"); n != 0 {
		t.Errorf("an equal file: %d rows", n)
	}
	if read("b") == 0 {
		t.Error("one changed byte: the file was not read")
	}
}
