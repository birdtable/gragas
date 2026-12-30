package ordered

import "go.yaml.in/yaml/v3"

// ParseTaskfile reads a Taskfile: it is ParseAliased with a merge key (<<)
// taken where go-task takes one, which is a mapping it decodes into a struct:
// the file, a task, a command. A key written in the mapping wins, and of a
// list of merges the first. Under tasks, includes, vars, env and matrix
// go-task reads << as a name, so there it is refused, and so is a value of
// vars or env that holds the key <<, which go-task does not take.
func ParseTaskfile(data []byte) (any, error) { return parseTaskfile(data, false) }

// ParseTaskfileTextKeys is ParseTaskfile with a key that is no string read as
// its text, as ParseAliasedTextKeys reads it.
func ParseTaskfileTextKeys(data []byte) (any, error) { return parseTaskfile(data, true) }

func parseTaskfile(data []byte, textKeys bool) (any, error) {
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, err
	}
	if err := walk(n, 0, true, true); err != nil {
		return nil, err
	}
	if err := unmerged(n, "", map[usedAt]bool{}); err != nil {
		return nil, err
	}
	c := &converter{merges: true, textKeys: textKeys, budget: max(aliasFloor, aliasBudget*len(data))}
	c.left = c.budget
	return c.convert(n, 0)
}

// usedAt is a node and the key it is used under, "" for one of no meaning here.
type usedAt struct {
	n     *yaml.Node
	under string
}

// unmerged refuses a merge key in n, or in a mapping below it, that go-task
// would read as a name. under is the key n is used at. go-task decodes an alias
// where it is used, so the node it stands for is walked whole under that key,
// whatever key it is written under. seen has each pair walked: a node is walked
// once for each key, so an anchor inside itself ends.
func unmerged(n *yaml.Node, under string, seen map[usedAt]bool) error {
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if !named(under) {
		under = ""
	}
	at := usedAt{n, under}
	if seen[at] {
		return nil
	}
	seen[at] = true
	if err := namesOnly(n, under); err != nil {
		return err
	}
	for i, c := range n.Content {
		key := ""
		if n.Kind == yaml.MappingNode && i%2 != 0 && under == "" {
			key = n.Content[i-1].Value
		}
		if err := unmerged(c, key, seen); err != nil {
			return err
		}
	}
	return nil
}

// named says the keys of the mapping under the key under are names the project
// gave, whatever they say, and so none is a merge to go-task.
func named(under string) bool {
	return under == "tasks" || under == "includes" || under == "matrix" || under == "vars" || under == "env"
}

// namesOnly refuses << among the keys of n where named(under), and in a value
// of vars or env.
func namesOnly(n *yaml.Node, under string) error {
	if !named(under) || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		if k.Tag == "!!merge" {
			return syntaxAt(k.Line, "go-task does not merge << under %s; write the keys out", under)
		}
		if (under == "vars" || under == "env") && holdsMerge(n.Content[i+1]) {
			return syntaxAt(k.Line, "go-task does not take << in a value of %s; write the keys out", under)
		}
	}
	return nil
}

// holdsMerge says the mapping n, or the one it stands for, has the key <<, in
// quotes or not.
func holdsMerge(n *yaml.Node) bool {
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == "<<" {
			return true
		}
	}
	return false
}

// merge lays into m each key of the merged value v that m does not have, at
// the line it is written at.
func merge(m *Map, v any, line int) error {
	from, ok := v.([]any)
	if !ok {
		from = []any{v}
	}
	for _, f := range from {
		src, ok := f.(*Map)
		if !ok {
			return syntaxAt(line, "<< takes a mapping or a list of mappings; write the keys out")
		}
		for _, k := range src.Keys() {
			if _, has := m.Get(k); !has {
				v, _ := src.Get(k)
				m.Set(k, v, src.KeyLine(k))
			}
		}
	}
	return nil
}
