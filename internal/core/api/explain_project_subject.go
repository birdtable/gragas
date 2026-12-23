package coreapi

// The subjects of explain in a project and the listing of tools in one, over
// the reads of explain_project.go.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ExplainProject is what the project around start says of the subject asked
// for, against the release its lock names: with two words a tool and one of its
// entry keys (a config line, named by its key); with one, a rule by its id or
// an alias it had, else a path of the project, which names every rule that
// applies to it by the pin's parts and kinds, enforced or not; the path need
// not exist. A rule is answered with what the release says of it and one of its
// example pairs, whether a tool holds it or not. It reads the explain index and
// the config cache and writes them when they no longer hold, and fetches the
// pinned release into the releases cache when a rule's id is asked and the cache
// has no copy (readForRule); it writes nothing else. A rule that is not there
// and a path outside the project are an *UnknownRule; a path no part covers is
// an answer with no rules.
func ExplainProject(ctx context.Context, p port.Ports, start, pinFile string, asked []string, ask ProjectAsk) (model.ProjectExplained, error) {
	if err := noAddress(asked...); err != nil {
		return model.ProjectExplained{}, err
	}
	r, err := readForRule(ctx, p, start, pinFile, asked, ask)
	if err != nil {
		return model.ProjectExplained{}, err
	}
	out := model.ProjectExplained{Asked: strings.Join(asked, " "), Release: r.l.Pin.Version, Observations: []model.ObservedEntry{}, Rules: []model.PathRule{}}
	subject, rule, rows, wanted, tools, err := r.subjectOf(asked)
	if err != nil {
		return model.ProjectExplained{}, err
	}
	out.Subject, out.Rule, out.NoProject = subject, rule, r.noProject
	if subject == model.SubjectPath {
		out.Rules = pathRules(rows)
	}
	if subject == model.SubjectRule {
		// the example pair is read of the release as it was walked
		held, refused := heldRulebook(r.p, r.l)
		unheld := r.p
		r.p = held
		says, err := r.ruleText(ctx, rows[0])
		r.p = unheld
		if x := refused(); x != nil {
			return model.ProjectExplained{}, x
		}
		if err != nil {
			return model.ProjectExplained{}, err
		}
		out.Says = &says
	}
	for _, tool := range tools {
		row := r.toolRow(ctx, tool)
		if row.Unknown != "" {
			out.NotRead = append(out.NotRead, model.NotRead{Tool: tool, Why: row.Unknown})
			continue
		}
		for _, o := range row.Observations {
			if slices.Contains(wanted[tool], o.Key) {
				out.Observations = append(out.Observations, o)
			}
		}
	}
	if err := r.addHeld(ctx, &out); err != nil {
		return model.ProjectExplained{}, err
	}
	if out.Subject == model.SubjectEntry && len(out.Observations) == 0 && len(out.NotRead) == 0 {
		// a line neither the release nor the config holds: no rule explains it
		out.Observations = append(out.Observations, model.ObservedEntry{Tool: asked[0], Key: asked[1], Word: model.ObservedUnmapped, Rules: []model.RuleID{},
			Text: "unmapped: no rule explains this entry (" + asked[0] + ")"})
	}
	return out, nil
}

// subjectOf is what asked names: with two words a tool and an entry key; with
// one a rule, else a path. It answers the entry keys wanted of each tool, and
// the tools in the order they were found, and for a path the rules that apply
// to it. A rule that is not there, and a path outside the project, are an
// *UnknownRule.
func (r *projectRead) subjectOf(asked []string) (subject model.ExplainSubject, rule model.RuleID, rows []project.IndexRow, wanted map[string][]string, tools []string, err error) {
	wanted = map[string][]string{}
	add := func(tool, key string) {
		if !slices.Contains(tools, tool) {
			tools = append(tools, tool)
		}
		if !slices.Contains(wanted[tool], key) {
			wanted[tool] = append(wanted[tool], key)
		}
	}
	switch len(asked) {
	case 2:
		add(asked[0], asked[1])
		return model.SubjectEntry, "", nil, wanted, tools, nil
	case 1:
		subject, rule, rows, err := r.ruleOrPath(asked[0])
		if err != nil {
			return "", "", nil, nil, nil, err
		}
		for _, row := range rows {
			for _, e := range row.Entries {
				tool, key, _ := strings.Cut(e, ":")
				add(tool, key)
			}
		}
		return subject, rule, rows, wanted, tools, nil
	}
	return "", "", nil, nil, nil, &UnknownRule{Asked: strings.Join(asked, " ")}
}

// ruleOrPath is the rows of the one word asked: a rule by its id or an alias
// (rule is then its id now, where asked was an alias), else the rules scoped to
// a path of the project. Neither is an *UnknownRule.
func (r *projectRead) ruleOrPath(asked string) (subject model.ExplainSubject, rule model.RuleID, rows []project.IndexRow, err error) {
	if rows = r.rowsOf(asked); len(rows) > 0 {
		if rows[0].ID != asked {
			rule = model.RuleID(rows[0].ID)
		}
		return model.SubjectRule, rule, rows, nil
	}
	rows, found, err := r.rowsAt(asked)
	if err != nil {
		return "", "", nil, err
	}
	if !found {
		return "", "", nil, &UnknownRule{Asked: asked}
	}
	return model.SubjectPath, "", rows, nil
}

// rowsOf are the index rows whose id or alias is asked.
func (r *projectRead) rowsOf(asked string) []project.IndexRow {
	for _, row := range r.idx.Rows {
		if row.ID == asked || slices.Contains(row.Aliases, asked) {
			return []project.IndexRow{row}
		}
	}
	return nil
}

// rowsAt are the index rows of the rules that apply to the path asked: the
// pin's parts and kinds, narrowed by the nearest manifest, judged against each
// rule's own parts, kinds, paths and exemptions (project.Scope.Applies). The
// path is typed from the working folder and need not exist. found is false for
// a path outside the project.
func (r *projectRead) rowsAt(asked string) (rows []project.IndexRow, found bool, err error) {
	rel := path.Join(r.here, asked)
	isDir := strings.HasSuffix(asked, "/")
	if rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(asked) {
		return nil, false, nil
	}
	if rel == "." {
		rel = ""
	}
	if err := r.nestedAt(rel, isDir); err != nil {
		return nil, false, err
	}
	sc, err := scopeOf(r.p, r.ask.NamesFile, r.l, project.Names(r.ask.Files), rel)
	switch {
	case errors.Is(err, port.ErrOutside):
		return nil, false, nil // not below the pin's folder: no part is there
	case err != nil:
		return nil, false, fmt.Errorf("read what applies to %s: %w", rel, err)
	}
	if err := oldManifestAbove(r.p.Tree, r.l, r.ask.Files.Manifest, rel); err != nil {
		return nil, false, err
	}
	dirs, err := r.dirsOf(rel, isDir)
	if err != nil {
		return nil, false, err
	}
	for _, row := range r.idx.Rows {
		if row.Standing == string(model.Retired) {
			continue
		}
		lifted := dirs
		if len(dirs) > 1 { // a file: check matches an exemption against its package
			lifted = []string{packageDir(sc, r.ask.Files.Manifest, r.l.Folder)}
		}
		if appliesTo(sc, row, dirs, lifted) {
			rows = append(rows, row)
		}
	}
	return rows, true, nil
}

// packageDir is the folder of the package sc was read from, the pin's folder
// when no manifest below it applies: the dir check judges a file's unit at.
func packageDir(sc project.Scope, manifest, pinFolder string) string {
	if dir, ok := strings.CutSuffix(sc.Manifest, "/"+manifest); ok {
		return dir
	}
	return pinFolder
}

// nestedAt refuses a path of a nested project, as check leaves one out, with
// the line that answers it from there. A folder above the path whose pin makes
// no project is noted in r.noProject: the path is answered here.
func (r *projectRead) nestedAt(rel string, isDir bool) error {
	n := project.NestedAbove(r.p.Tree, r.p.FileNames, r.l, folderOfPath(r.p.Tree, r.l.Root, rel))
	if len(n.Projects) == 0 {
		if len(n.Refused) > 0 {
			last := n.Refused[len(n.Refused)-1]
			r.noProject = last.Path + ": " + last.Msg + "; it is no project of its own, so this project's pin answers"
		}
		return nil
	}
	folder := n.Projects[len(n.Projects)-1]
	in, err := maskNested(r.p.Owned, r.ask.NamesFile, &project.InNested{Path: rel, Folder: folder, Line: []string{"gragas", "explain", typedBelow(folder, rel, isDir)}})
	if err != nil {
		return err
	}
	return &loadNotReady{in}
}

// folderOfPath is the folder rel, a path below root, is asked about in: its own
// where it is a file.
func folderOfPath(tree port.Tree, root model.Root, rel string) string {
	if e, err := tree.Stat(root, rel); rel != "" && err == nil && !e.Dir {
		return path.Dir(rel)
	}
	return rel
}

// typedBelow is rel as it is typed in folder, the nested project it lies in.
func typedBelow(folder, rel string, isDir bool) string {
	below, ok := strings.CutPrefix(rel, folder+"/")
	if !ok {
		return "."
	}
	if isDir {
		below += "/"
	}
	// no file name is read back as a flag or a rule id
	return "./" + below
}

// ToolsProject is the tools of the project around start against the release
// its lock names: each tool the release binds, the config files it reads, and
// each entry's observation, the entries no rule explains among them.
func ToolsProject(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.ProjectTools, error) {
	r, err := readProject(ctx, p, start, pinFile, ask)
	if err != nil {
		return model.ProjectTools{}, err
	}
	out := model.ProjectTools{Release: r.l.Pin.Version, Tools: []model.ProjectTool{}}
	for _, tool := range r.toolsOf() {
		out.Tools = append(out.Tools, r.toolRow(ctx, tool))
	}
	return out, nil
}

// ProjectExplainDoc is a project's explain as the document under --json.
type ProjectExplainDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	model.ProjectExplained
}

// ProjectExplainDocument is e as the document.
func ProjectExplainDocument(e model.ProjectExplained) ProjectExplainDoc {
	if e.Observations == nil {
		e.Observations = []model.ObservedEntry{}
	}
	if e.Rules == nil {
		e.Rules = []model.PathRule{}
	}
	return ProjectExplainDoc{Schema: ExplainProjectSchema, Contract: model.ContractVersion, Command: "explain", Word: string(model.Done), ProjectExplained: e}
}

// ProjectToolsDoc is a project's tools as the document under --json.
type ProjectToolsDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	model.ProjectTools
}

// ProjectToolsDocument is t as the document.
func ProjectToolsDocument(t model.ProjectTools) ProjectToolsDoc {
	if t.Tools == nil {
		t.Tools = []model.ProjectTool{}
	}
	return ProjectToolsDoc{Schema: ToolsProjectSchema, Contract: model.ContractVersion, Command: "tools", Word: string(model.Done), ProjectTools: t}
}
