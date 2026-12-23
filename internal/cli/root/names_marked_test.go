package root

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/config"
	porttest "github.com/birdtable/gragas/internal/port/testing"

	"github.com/spf13/cobra"
)

// commandPaths are the words of every command below c.
func commandPaths(c *cobra.Command, above []string) [][]string {
	var paths [][]string
	for _, sub := range c.Commands() {
		words := append(slices.Clone(above), sub.Name())
		paths = append(append(paths, words), commandPaths(sub, words)...)
	}
	return paths
}

// quiet is a world's reporter that lets a call with nothing seeded pass: the
// command then ends in a refusal, which is an answer as any other.
type quiet struct{}

func (quiet) Helper()               {}
func (quiet) Errorf(string, ...any) {}

// TestEveryJSONAnswerSaysTheNamesListHidesInIt: every command's --json answer
// says names_hidden with a names list, whatever the list found, and not with
// none or an empty one.
//
// Risk: a reader takes a masked document for one as it was written. Planted: a
// command that writes its answer round the mask.
func TestEveryJSONAnswerSaysTheNamesListHidesInIt(t *testing.T) {
	t.Parallel()
	tree := newJournal(t, nil, "version")
	var paths [][]string
	executeBuilt(t.Context(), tree.p, func(c *cobra.Command) { paths = commandPaths(c, nil) })
	if len(paths) < 30 {
		t.Fatalf("%d commands read from the tree", len(paths))
	}
	docs := 0
	for how, tc := range map[string]struct {
		list   string
		marked bool
	}{
		"a list":        {list: "zorbquux\n", marked: true},
		"an empty list": {list: "# none\n"},
		"no list":       {},
	} {
		list, marked := tc.list, tc.marked
		for _, words := range paths {
			for _, more := range [][]string{{"--json"}, {"--help", "--json"}} {
				args := append(slices.Clone(words), more...)
				w := porttest.NewWorld(quiet{})
				w.SeedTerminal(porttest.Term{})
				w.Seed(".", nil)
				w.Instant(time.Unix(clock, 0))
				p, _ := process(t, world(t), args...)
				p.Config.Settings, p.World = config.Defaults(), w.Ports()
				p.Diagnostics = p.World.Terminal
				if list != "" {
					w.SeedOutside(namesAt(), list)
					p.Config.NamesFile = namesAt()
				}
				var out strings.Builder
				p.Stdout = &out
				Execute(t.Context(), p)
				if out.Len() == 0 {
					continue // the command gives no document
				}
				docs++
				var doc map[string]any
				if err := json.Unmarshal([]byte(out.String()), &doc); err != nil {
					t.Errorf("%s, %v: not one object: %.60q", how, args, out.String())
					continue
				}
				if _, has := doc["names_hidden"]; has != marked {
					t.Errorf("%s, %v: names_hidden there %v, want %v: %.60q", how, args, has, marked, out.String())
				}
			}
		}
	}
	if docs < 100 {
		t.Errorf("%d documents read: the guard sees too few", docs)
	}
}
