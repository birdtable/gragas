package coreapi

// The package explain in a project answers for: each tool's config is read as
// check reads it there, and a package where an entry stands otherwise is named.

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// unitsFor sets the folders that hold a manifest, the pin's folder first, and
// the one asked is answered for: that of the path asked, else of the working
// folder. The pin's folder is "". It answers how that one is named, "" in a
// project of one package.
func (r *projectRead) unitsFor(ctx context.Context, subject model.ExplainSubject, asked []string) (string, error) {
	manifest := project.Names(r.ask.Files).Manifest
	if manifest == "" {
		return "", nil
	}
	repo, err := r.p.Tree.FS(r.l.Root)
	if err != nil {
		return "", fmt.Errorf("open the repository: %w", err)
	}
	dirs, _, nested, _, err := manifestDirs(ctx, r.p, repo, r.l, manifest, r.ask)
	if err != nil {
		return "", projectNotReady(err)
	}
	r.l.Packages = nested.Pins
	if len(dirs) == 0 {
		return "", nil
	}
	r.units = append([]string{""}, dirs...)
	at := r.here
	if subject == model.SubjectPath {
		at = folderOfPath(r.p.Tree, r.l.Root, path.Join(r.here, asked[0]))
	}
	for _, dir := range dirs {
		if (at == dir || strings.HasPrefix(at, dir+"/")) && len(dir) > len(r.unit) {
			r.unit = dir
		}
	}
	return r.unitSaid(r.unit), nil
}

// unitSaid is how the folder of a unit is named.
func (r *projectRead) unitSaid(dir string) string {
	if dir == "" && r.l.Folder == "" {
		return "the root"
	}
	if dir == "" {
		return copyPath(r.l.Folder)
	}
	return copyPath(dir)
}

// addElsewhere gives each entry of out the other packages where it stands
// otherwise than in the one answered for, each with the config read there.
// rows are the tools' rows as read for that one.
func (r *projectRead) addElsewhere(ctx context.Context, rows []model.ProjectTool, out []model.ObservedEntry) {
	for _, row := range rows {
		r.elsewhereOf(ctx, row, out)
	}
}

// elsewhereOf is addElsewhere for the entries of row's tool.
func (r *projectRead) elsewhereOf(ctx context.Context, row model.ProjectTool, out []model.ObservedEntry) {
	read := map[string]model.ProjectTool{strings.Join(row.Files, "\x00"): row}
	for _, dir := range r.units {
		if dir == r.unit {
			continue
		}
		there := r.otherRow(ctx, row.Tool, dir, read)
		for i := range out {
			if o := &out[i]; o.Tool == row.Tool {
				if said := r.otherwise(*o, dir, there); said != "" {
					o.Elsewhere = append(o.Elsewhere, said)
				}
			}
		}
	}
}

// otherRow is tool's row in the unit at dir, read once for each set of files.
func (r *projectRead) otherRow(ctx context.Context, tool, dir string, read map[string]model.ProjectTool) model.ProjectTool {
	files, err := r.configOf(ctx, tool, dir)
	if err != nil {
		return model.ProjectTool{Tool: tool, Unknown: err.Error()}
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Path
	}
	key := strings.Join(names, "\x00")
	if _, ok := read[key]; !ok {
		read[key] = r.toolRow(ctx, tool, dir)
	}
	return read[key]
}

// otherwise says how o stands in the unit at dir, whose row is there; "" where
// it stands the same.
func (r *projectRead) otherwise(o model.ObservedEntry, dir string, there model.ProjectTool) string {
	where := "in " + r.unitSaid(dir)
	if dir == "" && r.l.Folder == "" {
		where = "at " + r.unitSaid(dir)
	}
	if there.Unknown != "" {
		return "not read " + where + ": " + there.Unknown
	}
	i := slices.IndexFunc(there.Observations, func(t model.ObservedEntry) bool {
		return t.Key == o.Key && (o.Target == "" || t.Target == o.Target)
	})
	word := "not set"
	if i >= 0 {
		word = string(there.Observations[i].Word)
	}
	// an entry that is not here and not there stands the same
	if word == string(o.Word) || i < 0 && o.Target == "" {
		return ""
	}
	if word == "" {
		word = "no word"
	}
	files := make([]string, len(there.Files))
	for i, f := range there.Files {
		files[i] = copyPath(f)
	}
	return fmt.Sprintf("%s %s (%s)", word, where, strings.Join(files, ", "))
}
