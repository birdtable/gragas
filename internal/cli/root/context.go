package root

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Place is what the working folder is to gragas: a rulebook's repository, a
// project, both at once, or neither (spec 15.1, S19). It decides which group
// the bare menu leads with. It is not the Context of a command, which is where
// a command may run.
type Place string

// The four places.
const (
	PlaceRulebook Place = "rulebook"
	PlaceProject  Place = "project"
	PlaceBoth     Place = "both"
	PlaceNeither  Place = "neither"
)

// What marks each place, relative to the working folder: a rulebook has its
// identity file, as a table or as YAML, in the folder or in its rulebook/ folder,
// where check finds it; a project has its pin. The parts file of the old layout
// is no mark: no command reads a rulebook by it.
func rulebookMarks() []string {
	out := rulebookFiles()
	for _, name := range rulebookFiles() {
		out = append(out, "rulebook/"+name)
	}
	return out
}

// rulebookFiles are the names of a rulebook's identity file, in every form one
// has had.
func rulebookFiles() []string {
	return []string{"rulebook.json", "rulebook.jsonl", "rulebook.yaml"}
}
func projectMarks() []string { return []string{pinPath} }

// placeOf reads the working folder through the Tree port. A folder that cannot
// be opened or read is neither: the menu then leads with init.
func placeOf(tree port.Tree) Place {
	root, err := tree.Open("")
	if err != nil {
		return PlaceNeither
	}
	rb, pr := holdsOne(tree, root, rulebookMarks()...), holdsOne(tree, root, projectMarks()...)
	switch {
	case rb && pr:
		return PlaceBoth
	case rb:
		return PlaceRulebook
	case pr:
		return PlaceProject
	}
	return PlaceNeither
}

// holdsOne is whether root holds one of names. A name that cannot be asked for
// counts as one that is not there.
func holdsOne(tree port.Tree, root model.Root, names ...string) bool {
	for _, name := range names {
		if _, err := tree.Stat(root, name); err == nil {
			return true
		}
	}
	return false
}

// place is what the working folder is to help and to the menu: the commands they
// offer follow it. A pin above the folder makes it a project's too, as it does to
// the project's commands; one that cannot be looked for counts as none.
func (s *session) place(ctx context.Context) Place {
	if s.p.stands != nil {
		return *s.p.stands
	}
	here := placeOf(s.p.World.Tree)
	if here == PlaceProject || here == PlaceBoth {
		return here
	}
	pinned, err := kitSession{s}.HoldsPin(ctx)
	switch {
	case err != nil || !pinned:
		return here
	case here == PlaceRulebook:
		return PlaceBoth
	}
	return PlaceProject
}

// oldLayout is the parts file of a rulebook in the old layout, format 2, in the
// working folder's rulebook/ folder or in the folder itself, and "" where there
// is none. In the folder itself parts.yaml is a name any repository may use, so
// it counts only with another file of that layout beside it.
func oldLayout(tree port.Tree) string {
	root, err := tree.Open("")
	switch {
	case err != nil:
		return ""
	case holdsOne(tree, root, "rulebook/parts.yaml"):
		return "rulebook/parts.yaml"
	case holdsOne(tree, root, "parts.yaml") && holdsOne(tree, root, "sources.yaml", "tools.yaml"):
		return "parts.yaml"
	}
	return ""
}
