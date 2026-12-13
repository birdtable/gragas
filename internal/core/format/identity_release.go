package format

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// IdentityAtRelease is the write of rulebook.yaml at a release's yes: the
// value of the version line becomes version and, when tested is not nil, the
// tested block is replaced whole by it, or added at the end where the file
// has none. Every other line, comments and order included, is kept as the
// file holds it, and the same file and values give the same bytes.
func IdentityAtRelease(tree port.Tree, root model.Root, l Loaded, version string, tested *model.Tested) (model.Target, error) {
	file := join(l.Dir, IdentityFile)
	old, err := tree.Read(root, file)
	if err != nil {
		return model.Target{}, err
	}
	lines := strings.SplitAfter(string(old), "\n")
	at := topKey(lines, "version")
	if at < 0 {
		return model.Target{}, fmt.Errorf("%s: names no version for the release to write", file)
	}
	lines[at] = "version: " + scalar(version) + "\n"
	if tested != nil {
		block := testedLines(*tested)
		if at := topKey(lines, "tested"); at >= 0 {
			lines = slices.Concat(lines[:at], block, lines[blockEnd(lines, at):])
		} else {
			if n := len(lines); n > 0 && lines[n-1] != "" && !strings.HasSuffix(lines[n-1], "\n") {
				lines[n-1] += "\n"
			}
			lines = append(lines, block...)
		}
	}
	return model.Target{Path: file, Before: digestOf(old), Data: []byte(strings.Join(lines, ""))}, nil
}

// topKey is the index of the line that opens key at the top level of a
// YAML mapping, -1 for none.
func topKey(lines []string, key string) int {
	return slices.IndexFunc(lines, func(s string) bool {
		rest, ok := strings.CutPrefix(s, key+":")
		return ok && (rest == "" || rest[0] == ' ' || rest[0] == '\n' || rest[0] == '\r')
	})
}

// blockEnd is the index past the block the top-level key at line at opens:
// the next line at the left margin, with the blank lines before it left to
// it.
func blockEnd(lines []string, at int) int {
	end := len(lines)
	for i := at + 1; i < len(lines); i++ {
		if s := lines[i]; s != "" && s[0] != ' ' && s[0] != '\t' && strings.TrimSpace(s) != "" {
			end = i
			break
		}
	}
	for end > at+1 && strings.TrimSpace(lines[end-1]) == "" && lines[end-1] != "" {
		end--
	}
	return end
}

// testedLines is t as rulebook.yaml's tested block: each list that holds a
// version, one flow mapping an item, then the oldest engine.
func testedLines(t model.Tested) []string {
	out := []string{"tested:\n"}
	for _, l := range []struct {
		key string
		vs  []model.Version
	}{{"tools", t.Tools}, {"plugins", t.Plugins}, {"kits", t.Kits}, {"adapters", t.Adapters}} {
		if len(l.vs) == 0 {
			continue
		}
		out = append(out, "  "+l.key+":\n")
		for _, v := range l.vs {
			out = append(out, fmt.Sprintf("    - {name: %s, version: %s}\n", scalar(v.Name), scalar(v.Version)))
		}
	}
	if t.MinEngine != "" {
		out = append(out, "  min_engine: "+scalar(t.MinEngine)+"\n")
	}
	if len(out) == 1 {
		return []string{"tested: {}\n"}
	}
	return out
}

// scalar is s as a YAML scalar both YAML readings give back as s.
func scalar(s string) string { return strings.TrimSuffix(ordered.YAML(s), "\n") }
