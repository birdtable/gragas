package coreapi

// The tools of an upgrade whose first build waits for an approval: until it has
// run, no one can tell whether a file is placed for them.

import "github.com/birdtable/gragas/internal/core/project"

// heldTools are the tools the lock holds a placed file of.
func (w upgradeWrite) heldTools() map[string]bool {
	out := map[string]bool{}
	for _, f := range w.r.lock.Tools {
		out[project.PlacedTool(f.Path)] = true
	}
	return out
}

// firstBuilds are the tools of to whose files are built and of which the lock
// holds none, while a plugin of the release waits for its approval: whether one
// gets a file is its build's to say, so none of its lines is new yet. The notes of
// to say so of each that has a run line.
func (w upgradeWrite) firstBuilds(to *toPlace) map[string]bool {
	out := map[string]bool{}
	if len(w.brings.open) == 0 {
		return out
	}
	placed := w.heldTools()
	for _, tool := range to.builds {
		if placed[tool] {
			continue
		}
		out[tool] = true
		if wiring := to.manifests[tool].Wiring; wiring == nil || wiring.RunLine == nil {
			continue
		}
		said := func(say func(string) string) string {
			return "whether a file is placed for " + say(tool) + " is its first build's to say, after the approval: the lines that run it come then too"
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	return out
}
