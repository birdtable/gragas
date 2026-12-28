package coreapi

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// spaceQuoted is a line maker: a word with a space is quoted, and none holds a line
// end.
func spaceQuoted(argv []string) (string, error) {
	words := slices.Clone(argv)
	for i, w := range words {
		if strings.ContainsRune(w, '\n') {
			return "", errors.New("no line carries a line end")
		}
		if strings.ContainsRune(w, ' ') {
			words[i] = "'" + w + "'"
		}
	}
	return strings.Join(words, " "), nil
}

// Risk: preset keeps a line, leaves the files for agents as they were and
// says nothing, so the next check calls them out of date; or a plugin's name
// from the lock is pasted into a shell as it stands.
func TestAKeptLineSaysToWriteTheAgentFilesAnew(t *testing.T) {
	t.Parallel()
	const may = "the files for agents may still name what you kept: "
	const each = may + "write them anew for each harness plugin the lock names"
	added := []model.Skip{{Rule: "a"}}
	asIs := func(s string) string { return s }
	hidden := func(string) string { return "***" }
	for _, c := range []struct {
		plugin, want string
		line         LineMaker
		say          func(string) string
	}{
		{"claude", may + "type gragas init --agents claude --apply", spaceQuoted, asIs},
		{"x; echo y", may + "type gragas init --agents 'x; echo y' --apply", spaceQuoted, asIs},
		{"x\necho y", each, spaceQuoted, asIs},
		{"claude", each, nil, asIs},
		{"claude", each, spaceQuoted, hidden},
	} {
		lock := model.LockRecord{Written: []model.WrittenFile{{Plugin: c.plugin}, {Plugin: c.plugin}}}
		if got := staleAgents(lock, added, c.line, c.say); !slices.Equal(got, []string{c.want}) {
			t.Errorf("plugin %q: said %q, want %q", c.plugin, got, c.want)
		}
	}
	lock := model.LockRecord{Written: []model.WrittenFile{{Plugin: "claude"}}}
	if got := append(staleAgents(lock, nil, spaceQuoted, asIs), staleAgents(model.LockRecord{}, added, spaceQuoted, asIs)...); len(got) != 0 {
		t.Errorf("nothing kept, or no harness: said %q", got)
	}
}
