package ordered

import (
	"errors"

	"go.yaml.in/yaml/v3"
)

// ErrAliasKey is the refusal of a key written as an alias, which a tool of the
// project may read as another word than the one it stands for.
var ErrAliasKey = errors.New("a key is written as an alias (*name)")

// ParseStrict reads one YAML document from a source the engine does not
// control, such as an adapter document of a rulebook or a project. It is
// ParseYAML with every form that makes one place stand for another refused
// before anything is expanded: an anchor (&name), an alias (*name), a merge
// key (<<) and an explicit tag (!name or !!type). A key written twice in one
// mapping is refused too, with both lines, where ParseYAML keeps the last
// value. Each refusal is a SyntaxError that names the line. An empty document
// is nil.
//
// ParseYAML expands an alias where it stands, so a short document of aliases
// of aliases grows by a factor at every level; here none is ever followed.
func ParseStrict(data []byte) (any, error) {
	return parseChecked(data, false, false)
}

// ParseAliased reads one YAML document a project owns and a tool of its own
// reads with anchors, such as a Taskfile that shares a vars block between
// tasks. It is ParseStrict with the anchor allowed, and the alias where it is a
// value: a key written as an alias is refused (ErrAliasKey), and a merge key,
// an explicit tag and a key written twice in one mapping are refused as there.
// An alias is expanded where it stands, within the budget ParseYAML holds it
// to (the larger of six nodes and scalar bytes for each byte of the document
// and 64 KiB), so a short document of aliases of aliases ends in a
// SyntaxError that names the line of the alias, never in a long parse or a
// large allocation. An empty document is nil.
func ParseAliased(data []byte) (any, error) {
	return parseChecked(data, true, false)
}

// ParseAliasedTextKeys is ParseAliased with the keys read as ParseTextKeys
// reads them, for a reader that may be given a workflow.
func ParseAliasedTextKeys(data []byte) (any, error) {
	return parseChecked(data, true, true)
}

func parseChecked(data []byte, aliases, textKeys bool) (any, error) {
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, err
	}
	if err := plain(n, 0, aliases); err != nil {
		return nil, err
	}
	c := &converter{textKeys: textKeys}
	if aliases {
		c.budget = max(aliasFloor, aliasBudget*len(data))
		c.left = c.budget
	}
	return c.convert(n, 0)
}

// plain refuses, below n, each node that names or reuses another (unless
// aliases allows the anchor and the alias), each key that is not written out
// as one word and each key written twice in one mapping. An alias is not followed: the node it stands for is checked where
// it is written.
func plain(n *yaml.Node, depth int, aliases bool) error {
	if depth > maxDepth {
		return syntaxAt(n.Line, "nesting deeper than %d", maxDepth)
	}
	switch {
	case n.Kind == yaml.AliasNode:
		if aliases {
			return nil
		}
		return syntaxAt(n.Line, "the alias *%s stands for a value written elsewhere; write the value out here", docWord(n.Value))
	case n.Anchor != "" && !aliases:
		return syntaxAt(n.Line, "the anchor &%s lets another place stand for this value; remove it", docWord(n.Anchor))
	case n.Tag == "!!merge":
		return syntaxAt(n.Line, "merge keys (<<) are not supported; write the keys out")
	case n.Style&yaml.TaggedStyle != 0:
		return syntaxAt(n.Line, "the tag %s is not read here; write the value without it", docWord(n.Tag))
	}
	seen := map[string]int{}
	for i, c := range n.Content {
		if n.Kind == yaml.MappingNode && i%2 == 0 {
			if err := writtenKey(c, aliases); err != nil {
				return err
			}
		}
		if err := plain(c, depth+1, aliases); err != nil {
			return err
		}
		if n.Kind != yaml.MappingNode || i%2 != 0 || c.Kind != yaml.ScalarNode {
			continue
		}
		if first, again := seen[c.Value]; again {
			return syntaxAt(c.Line, "the key %s is written again, first at line %d", docWord(c.Value), first)
		}
		seen[c.Value] = c.Line
	}
	return nil
}

// writtenKey refuses a mapping's key that is an alias, or that is a mapping or
// a list, before anything inside it is read or named.
func writtenKey(k *yaml.Node, aliases bool) error {
	if k.Kind == yaml.AliasNode && aliases {
		return syntaxAt(k.Line, "%w; write the key out", ErrAliasKey)
	}
	return keyKind(k)
}
