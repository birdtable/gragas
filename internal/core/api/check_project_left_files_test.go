package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// excepting reads the entries of a file as reads does; a line "off <glob>",
// "outside <glob>" or "partial <at>" is an exception of every entry.
func excepting(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	p := reads(w, root)
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"standin.yml"}, Beside: []string{}}
	p.Facts.Needs = []string{"entry-except"}
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		var rest strings.Builder
		except := []plugin.Except{}
		off, partial := false, true
		for line := range strings.Lines(*in.Config[0].Data.Text) {
			word, at, _ := strings.Cut(strings.TrimSpace(line), " ")
			switch word {
			case "off":
				except = append(except, plugin.Except{Files: []string{at}, On: &off})
			case "outside":
				except = append(except, plugin.Except{Outside: []string{at}, On: &off})
			case "partial":
				except = append(except, plugin.Except{Partial: &partial, At: &at, On: &off})
			default:
				rest.WriteString(line)
			}
		}
		entries := entriesIn(rest.String())
		for i := range entries {
			entries[i].Except = except
		}
		return plugin.EntriesResponse{Entries: entries}, nil
	}
	return p
}

// TestFilesAConfigLeavesOutAreOneFinding: a stand-in tool's one config says
// that both its rules are off for some files, or that it was not read whole.
// Risk: a finding for each rule, or a finding where nothing is left out or
// nothing is known. Planted failure: the exception held as a difference of the
// entry.
func TestFilesAConfigLeavesOutAreOneFinding(t *testing.T) {
	t.Parallel()
	doc := twoStandinRules(t)
	const config = "a on\nb on {\"max\":3}\n"
	for name, c := range map[string]struct {
		line, skips        string
		want, not, unjudge []string
	}{
		"a full exception": {
			line: "off gen/**",
			want: []string{"2 rules are off for gen/x.go, which no standin.yml with them on names: go.errors.1, go.errors.2"},
			not:  []string{"differs"},
		},
		"one rule skipped": {
			line: "off gen/**", skips: `{"rule": "go.errors.1", "reason": "r"}`,
			want: []string{"1 rule is off for gen/x.go, which no standin.yml with it on names: go.errors.2"},
			not:  []string{"go.errors.1"},
		},
		"an exception no file reaches": {line: "off nowhere/**", not: []string{"is off", "differs"}},
		"a partial exception": {
			line:    "partial include in other.yml",
			not:     []string{"is off", "differs"},
			unjudge: []string{"a setting was not read whole, in standin.yml at include in other.yml, so what it leaves out is not judged for go.errors.1, go.errors.2"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var world *porttest.World
			files := map[string]string{"standin.yml": config + c.line + "\n", "gen/x.go": "package gen\n", "a.go": "package p\n"}
			got, _, err := (placedProject{
				held: presetKeys, manifest: append(ownConfig(), `"needs": []`, `"needs": ["entry-except"]`), skips: c.skips, files: files,
				bundle: func(string) string { return bookText(t, doc) },
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					world = w
					w.SeedRepo(root, porttest.Repo{Index: files})
					return excepting(w, root)
				},
				wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
					a.OpenHistory = func() (port.History, error) { return world.Ports().History, nil }
				},
			}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			var found, unjudged []string
			for _, f := range got.Findings {
				found = append(found, f.Msg)
			}
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "not judged") {
					t.Errorf("finding %q, want a row that fails no run", f.Msg)
				}
			}
			for _, n := range got.NotChecked {
				unjudged = append(unjudged, n.Msg)
			}
			said, rows := strings.Join(found, "\n"), strings.Join(unjudged, "\n")
			for _, want := range c.want {
				if strings.Count(said, want) != 1 {
					t.Errorf("findings:\n%s\nwant once: %s", said, want)
				}
			}
			for _, not := range c.not {
				if strings.Contains(said, not) {
					t.Errorf("findings:\n%s\nwant none with %q", said, not)
				}
			}
			for _, want := range c.unjudge {
				if strings.Count(rows, want) != 1 {
					t.Errorf("not checked:\n%s\nwant once: %s", rows, want)
				}
			}
		})
	}
}
