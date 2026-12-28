package ordered

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// FuzzLook holds look to the parser, at limits small enough to reach: a
// document the parser reads whose nodes lie deeper than twice the level limit
// is refused, and so is one with more tag lines than their limit. Twice, since
// a list at its key's column opens no column of its own.
func FuzzLook(f *testing.F) {
	const levels, tagLines = 3, 2
	open := strings.Repeat("[", 8)
	shut := strings.Repeat("]", 8)
	tags := "%TAG !a! x:\n%TAG !b! x:\n%TAG !c! x:\n--- 1\n"
	for _, seed := range []string{
		"a: [&x," + open + shut + "]",
		"a: [w\n  \"," + open + shut + "]",
		":k: |\n \"\nb: " + open + shut,
		"a: [?\"w\n \"," + open + shut + "]",
		"--- |\n---\na: " + open + shut,
		"a # c\n" + tags,
		tags,
		"a: b\n" + strings.ReplaceAll(tags, "x:", "x/"),
		"a:\n  []: w\n  b: " + open + shut,
		"a:\n  []: |\n   w\n  b: " + open + shut,
	} {
		f.Add([]byte(seed))
	}
	// eight mappings, each a column deeper, under keys written each way
	for _, key := range []string{"&x k", "!!str k", "[]", "{}", "&x ", "!!null ", "{a: b}", "[a: b]", "[? a]", "[? a, b]", "&x {a: b}"} {
		var seed strings.Builder
		for i := range 8 {
			seed.WriteString(strings.Repeat(" ", i) + key + ":\n")
		}
		f.Add([]byte(seed.String()))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			return
		}
		deep, ok := parsed(data)
		if !ok {
			return
		}
		refused := lookWithin(data, levels, tagLines) != nil
		if deep > 2*levels && !refused {
			t.Errorf("%q: nodes %d deep are let by", data, deep)
		}
		if n := directives(data); n > tagLines && !refused {
			t.Errorf("%q: %d tag lines are let by", data, n)
		}
	})
}

// parsed is how deep the lists and mappings of data lie, and whether the
// parser reads every document of it.
func parsed(data []byte) (int, bool) {
	var depth func(*yaml.Node) int
	depth = func(n *yaml.Node) int {
		under := 0
		for _, c := range n.Content {
			under = max(under, depth(c))
		}
		if n.Kind == yaml.SequenceNode || n.Kind == yaml.MappingNode {
			under++
		}
		return under
	}
	d, deep := yaml.NewDecoder(bytes.NewReader(data)), 0
	for {
		var n yaml.Node
		switch err := d.Decode(&n); {
		case errors.Is(err, io.EOF):
			return deep, true
		case err != nil:
			return 0, false
		}
		deep = max(deep, depth(&n))
	}
}

// directives counts the lines the parser reads as tag lines: said twice, such
// a line is refused as a second one of its handle.
func directives(data []byte) int {
	n := 0
	for rest := data; len(rest) > 0; {
		at := len(data) - len(rest)
		var line string
		line, rest = cutLine(rest)
		if !strings.HasPrefix(line, "%TAG") {
			continue
		}
		twice := string(data[:at]) + line + "\n" + string(data[at:])
		d := yaml.NewDecoder(strings.NewReader(twice))
		for {
			var node yaml.Node
			if err := d.Decode(&node); err != nil {
				if strings.Contains(err.Error(), "duplicate %TAG") {
					n++
				}
				break
			}
		}
	}
	return n
}
