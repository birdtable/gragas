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
	// tool is the manifest's tool, and names what the answer's one entry names.
	tool, names string
}

func (p countedPlugin) Manifest() plugin.Tool { return plugin.Tool{Wasm: "sha256:a", Tool: p.tool} }

func (p countedPlugin) Entries(context.Context, plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	*p.calls++
	entries := []plugin.Entry{}
	if p.names != "" {
		entries = []plugin.Entry{{Key: p.names, Except: []plugin.Except{}}}
	}
	return plugin.EntriesResponse{Entries: entries}, p.err
}

func TestTheSameRequestIsAskedOnce(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

func TestAnotherManifestOrTargetIsAskedAgain(t *testing.T) {
	t.Parallel()
	calls := 0
	reads := NewReads(nil)
	for i, c := range []struct {
		tool   string
		target plugin.Target
		want   int
	}{{"a", plugin.TargetSource, 1}, {"a", plugin.TargetSource, 1}, {"b", plugin.TargetSource, 2}, {"b", plugin.TargetConfig, 3}} {
		p := reads.once(countedPlugin{calls: &calls, tool: c.tool})
		if _, err := p.Entries(t.Context(), plugin.EntriesRequest{Target: c.target}); err != nil {
			t.Fatal(err)
		}
		if calls != c.want {
			t.Fatalf("ask %d: %d calls, want %d", i, calls, c.want)
		}
	}
}

func TestAnAnswerThatNamesTheScratchFolderIsNotKept(t *testing.T) {
	t.Parallel()
	calls := 0
	made := "/scratch/one"
	inside := made + "/d"
	for i, c := range []struct{ scratch, names, made string }{
		{made, made + "/a", ""},
		{inside, made + "/a", made},
	} {
		p := madeIn(NewReads(nil).once(countedPlugin{calls: &calls, names: c.names}), c.made)
		for range 2 {
			if _, err := p.Entries(t.Context(), plugin.EntriesRequest{Scratch: &c.scratch}); err != nil {
				t.Fatal(err)
			}
		}
		if calls != 2*(i+1) {
			t.Fatalf("case %d: %d calls, want %d", i, calls, 2*(i+1))
		}
	}
}
