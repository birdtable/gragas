package project

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// AgentAsk is what the files of one harness are planned from.
type AgentAsk struct {
	// Plugin is the harness plugin's name, and Harness what it says.
	Plugin  string
	Harness plugin.HarnessSpec
	// Written is the whole list of what gragas wrote, of every plugin.
	Written []model.WrittenFile
	// Fresh are the files the project is to have, none where the harness is
	// opted out.
	Fresh []model.AgentFile
	// Held is the digest of each file that is there now, of the paths of
	// Written and of Fresh.
	Held map[string]model.Digest
}

// PlanAgentFiles is what writes the fresh files of a harness and removes those
// that are no longer wanted. It touches no file outside the harness's folder,
// whatever the list or a name says, and it is the one place that says which
// files are gragas's own: those of the list. The list alone picks none: a
// listed file is rewritten or removed only while it has the listed bytes, and
// one no longer wanted only by a name gragas writes.
func PlanAgentFiles(ask AgentAsk) (model.AgentPlan, error) {
	var out model.AgentPlan
	mine, others, err := ownFiles(ask)
	if err != nil {
		return out, err
	}
	// each fresh file's path by its lower case
	names := map[string]string{}
	for _, f := range ask.Fresh {
		if err := freshName(ask.Harness, f.Path); err != nil {
			return out, err
		}
		if names[strings.ToLower(f.Path)] != "" {
			return out, fmt.Errorf("two files would be %s, on a disk that reads names without regard to case", f.Path)
		}
		names[strings.ToLower(f.Path)] = f.Path
		if other, ok := others[strings.ToLower(f.Path)]; ok {
			return out, fmt.Errorf("%s was written through the plugin %s, and %s would write it too", f.Path, other.Plugin, ask.Plugin)
		}
		data := []byte(f.Text)
		sum := model.Digest(digest.Prefixed(data))
		on, there := ask.Held[f.Path]
		was, held := mine[f.Path]
		delete(mine, f.Path)
		out.Written = append(out.Written, model.WrittenFile{Path: f.Path, Digest: sum, Plugin: ask.Plugin})
		switch {
		case there && !held:
			out.Asked = append(out.Asked, f.Path)
		case there && on == sum:
			continue
		case there && on != was.Digest:
			out.Edited = append(out.Edited, f.Path)
			out.Written[len(out.Written)-1] = was
			continue
		}
		out.Targets = append(out.Targets, model.Target{Path: f.Path, Before: on, Data: data})
	}
	planDropped(ask, mine, names, &out)
	for _, w := range others {
		out.Written = append(out.Written, w)
	}
	slices.SortFunc(out.Written, func(a, b model.WrittenFile) int { return cmp.Compare(a.Path, b.Path) })
	return out, nil
}

// planDropped adds to out what becomes of each file of mine that no fresh file
// is, in the list's order. names are the fresh paths by their lower case.
func planDropped(ask AgentAsk, mine map[string]model.WrittenFile, names map[string]string, out *model.AgentPlan) {
	for _, w := range ask.Written {
		p := w.Path
		was, dropped := mine[p]
		on, there := ask.Held[p]
		if !dropped || !there {
			continue
		}
		// A name apart from a fresh one in case only leaves the list.
		if names[strings.ToLower(p)] != "" {
			out.Cased = append(out.Cased, p)
			continue
		}
		switch {
		case on != was.Digest:
			out.Edited = append(out.Edited, p)
			out.Written = append(out.Written, was)
			continue
		case !gives(ask.Harness, p):
			out.Left = append(out.Left, p)
			out.Written = append(out.Written, was)
			continue
		}
		out.Targets = append(out.Targets, model.Target{Path: p, Before: on, Delete: true})
	}
}

// ownFiles splits the list into the entries of the harness's plugin, each
// held to the harness's folder, by path, and those of the other plugins, by
// path in lower case, as a disk may read two cases as one.
func ownFiles(ask AgentAsk) (mine, others map[string]model.WrittenFile, err error) {
	// Every file written or removed is right in the folder.
	if ofGragasOrGit(ask.Harness.Folder) {
		return nil, nil, fmt.Errorf("the folder %s lies in .gragas or .git, where no plugin's file is written", ask.Harness.Folder)
	}
	mine, others = map[string]model.WrittenFile{}, map[string]model.WrittenFile{}
	for _, w := range ask.Written {
		if w.Plugin != ask.Plugin {
			others[strings.ToLower(w.Path)] = w
			continue
		}
		if !inFolder(ask.Harness, w.Path) {
			return nil, nil, fmt.Errorf("the list of written files names %q, which is no file of the folder %s", w.Path, ask.Harness.Folder)
		}
		mine[w.Path] = w
	}
	return mine, others, nil
}

// inFolder is whether p is a file right in the harness's folder.
func inFolder(harness plugin.HarnessSpec, p string) bool {
	name, ok := strings.CutPrefix(p, path.Join(harness.Folder)+"/")
	return ok && name != "" && name != "." && name != ".." && !strings.Contains(name, "/")
}

// ruleName is whether name is of the letters of a rule file's name.
func ruleName(name string) bool {
	return strings.Trim(name, "abcdefghijklmnopqrstuvwxyz0123456789._+-") == ""
}

// freshName refuses a path gragas may not write: a rule file's name holds
// lower-case letters, digits and "._+-" alone, since a rulebook's part and tags
// make it. The index's name is the harness's own.
func freshName(harness plugin.HarnessSpec, p string) error {
	name := path.Base(p)
	odd := name != harness.Index && !ruleName(name)
	if !inFolder(harness, p) || odd {
		return fmt.Errorf("%q is no name gragas writes a file of the folder %s by", p, harness.Folder)
	}
	return nil
}
