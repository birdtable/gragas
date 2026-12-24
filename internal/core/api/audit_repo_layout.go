package coreapi

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// The file sets of the project check: which sets are held, and how the
// tracked files answer them.

// layoutSets is the sets the pinned parts' rules are held to: those each
// rule's layout binding gives, then the project's own, which add to them and
// take none away. refused says each set that cannot be held, and idle each
// rule with no set and each rule of the project's file that is not in force.
// A file with more sets than may be judged has none of them held.
func layoutSets(b model.Book, parts []string, own *model.ProjectLayout) (sets []model.FolderSet, idle, refused []string) {
	h := &heldSets{inForce: map[string]bool{}}
	for _, r := range b.Rules {
		part, _, _ := strings.Cut(string(r.ID), ".")
		if (r.Status == model.Active || r.Status == model.Trial) && slices.Contains(parts, part) {
			h.bound(r)
		}
	}
	idle = h.own(own)
	for _, id := range slices.Compact(h.named) {
		// with the project's file refused whole, its sets are not known
		if !h.cut && !slices.ContainsFunc(h.sets, func(s model.FolderSet) bool { return s.Rule == id }) {
			idle = append(idle, id+" held nothing: it has no set")
		}
	}
	return h.sets, idle, h.refused
}

// heldSets gathers the sets of the rules in force; named are the rules with a
// layout binding.
type heldSets struct {
	inForce        map[string]bool
	named, refused []string
	sets           []model.FolderSet
	cut            bool
}

func (h *heldSets) hold(rule string, s model.FolderSet) {
	s.Rule = rule
	if err := audit.JudgedSet(s); err != nil {
		h.refused = append(h.refused, rule+": "+err.Error())
		return
	}
	h.sets = append(h.sets, s)
}

// own takes the sets of the project's file, and says each rule of them that is
// not in force.
func (h *heldSets) own(file *model.ProjectLayout) (idle []string) {
	if file == nil {
		return nil
	}
	// counted before any is judged, so a long file is one line and not one each
	if len(file.Sets) > audit.MaxFolderSets {
		h.refused = append(h.refused, fmt.Sprintf("the project's layout file has more than %d sets, so none of them was held", audit.MaxFolderSets))
		h.cut = true
		return nil
	}
	for _, s := range file.Sets {
		if !h.inForce[s.Rule] {
			idle = append(idle, setWord(s.Rule)+" of the project's layout file is no rule in force here, so its set was not held")
			continue
		}
		h.hold(s.Rule, s)
	}
	return idle
}

// bound takes the sets of the rule's own bindings.
func (h *heldSets) bound(r model.Rule) {
	id := string(r.ID)
	h.inForce[id] = true
	for _, bd := range r.Bindings {
		if bd.Rung != 0 || bd.Tool != audit.Program || bd.Key != audit.KeyLayout {
			continue
		}
		h.named = append(h.named, id)
		of, err := project.BoundSets(bd.Value)
		if err != nil {
			h.refused = append(h.refused, id+": "+err.Error())
		}
		for _, s := range of {
			h.hold(id, s)
		}
	}
}

// setShown is how a word of a file set is said: no login, no listed name, and
// no control character.
func setShown(l NameList, word string) string {
	return model.Shown(maskName(l, setWord(word)))
}

// setWord is a word of a file set without a login in it, as it is before a
// character that does not show is escaped.
func setWord(word string) string { return sayNoLogin(audit.Unlogged(word)) }

// layout judges the sets of a against the tracked files below the project's
// folder.
func (r *repoRun) layout(a RepoAudit, files []model.Entry) {
	if len(a.Sets) == 0 {
		return
	}
	show := func(n string) string { return setShown(a.Names, n) }
	got, err := audit.CheckFolders(a.Sets, a.standing(files), show)
	if err != nil {
		r.cannot(audit.KeyLayout, model.CauseConfig, err.Error())
		return
	}
	for i, res := range got {
		set := a.Sets[i].Rule + ": the set of " + show(a.Sets[i].In)
		r.judged = append(r.judged, model.FileSetRow{Rule: a.Sets[i].Rule, In: a.Sets[i].In, Folders: res.Folders})
		for _, f := range res.Findings {
			f.File = path.Join(a.Folder, f.File)
			r.Findings = append(r.Findings, f)
		}
		switch {
		case res.Folders == 0:
			// judged, and nothing to ask: the key is not left open
			r.Rows = append(r.Rows, repoRow{NotChecked: audit.Unjudged(audit.KeyLayout, set+" held nothing")})
		case res.Unjudged > 0:
			r.part(audit.KeyLayout, fmt.Sprintf("%s: %d of its %d folders hold a tracked file that is not in the work tree, or a folder not looked into", set, res.Unjudged, res.Folders))
		}
		if res.LeftOut > 0 {
			r.part(audit.KeyLayout, fmt.Sprintf("%s: %d more findings are left out", set, res.LeftOut))
		}
	}
}

// standing is the tracked files below the project's folder, by their paths
// from it. A file counts where git tracks it and it stands in the work tree; a
// link is present by its name and never followed.
func (a RepoAudit) standing(files []model.Entry) audit.Standing {
	var out audit.Standing
	dir := ""
	if a.Folder != "" && a.Folder != "." {
		dir = a.Folder + "/"
	}
	for _, f := range files {
		p, below := strings.CutPrefix(f.Path, dir)
		switch {
		case !below || (f.Dir && !f.Submodule):
		case f.Submodule || slices.Contains(a.Apart, p):
			out.Submodules = append(out.Submodules, p)
		case slices.ContainsFunc(a.Apart, func(n string) bool { return strings.HasPrefix(p, n+"/") }):
		case f.Link:
			out.Files = append(out.Files, p)
		default:
			if _, err := fs.Stat(a.Src, f.Path); err != nil {
				out.Unsure = append(out.Unsure, p)
				continue
			}
			out.Files = append(out.Files, p)
		}
	}
	return out
}

// hasSet is whether the layout binding b of the rule id has a set to hold: one
// of its own, or one the project's file gives the rule. A rule with none is
// held by nothing.
func hasSet(id string, b model.Binding, own *model.ProjectLayout) bool {
	sets, err := project.BoundSets(b.Value)
	return err == nil && len(sets) > 0 ||
		own != nil && slices.ContainsFunc(own.Sets, func(s model.FolderSet) bool { return s.Rule == id })
}
