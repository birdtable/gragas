package root

// What an upgrade says below its plan of the lines a person changes in the
// project's own files.

import (
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// movedLines is the lines that differ between the releases of an upgrade, said
// once and never beside a document. The names in them are hidden already.
func (s *session) movedLines() []string {
	if s.moved == nil || s.json || s.cutBy != nil {
		return nil
	}
	m := s.moved()
	s.moved = nil
	return movedBlock(m)
}

// movedBlock is the lines said for m: the new ones, then each changed one over
// what it was, then those to take out.
func movedBlock(m coreapi.AskedLines) []string {
	var out []string
	if len(m.New) > 0 {
		head := "Release " + m.To + " asks for lines that " + m.From + " did not. Add these, which upgrade prints and does not write:"
		if m.Unknown != "" {
			head = "What changed is not known, since " + m.Unknown + ". Release " + m.To + " asks for these, which upgrade prints and does not write:"
		}
		out = append(append(out, head), linesSaid(m.New)...)
	}
	if m.CIStep != "" {
		out = append(out, "Release "+m.To+" is the first here with a tool that runs as node. In your CI, "+m.CIStep)
	}
	if len(m.Changed) > 0 {
		out = append(out, "These lines changed. Put the new one in place of the old:")
	}
	for _, c := range m.Changed {
		out = append(out, linesSaid([]model.WiringLine{c})...)
		was := linesPlaced([]model.WiringLine{*c.Was}, "    in ")
		was[0] = "    was" + was[0]
		out = append(out, was...)
	}
	if len(m.Gone) > 0 {
		out = append(out, "Release "+m.To+" asks for these no more. Take out what the project does not use itself; a file under .gragas that a setting names goes with this upgrade:")
		out = append(out, linesPlaced(m.Gone, "was for ")...)
	}
	return out
}
