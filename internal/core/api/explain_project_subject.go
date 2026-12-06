package coreapi

// The subjects of explain in a project and the listing of tools in one, over
// the reads of explain_project.go.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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
// an alias it had, else a path of the project, which names the rules scoped to
// it. It reads the explain index and the config cache and writes them when
// they no longer hold; it writes nothing else. A rule or path that is not
// there is an *UnknownRule.
func ExplainProject(ctx context.Context, p port.Ports, start, pinFile string, asked []string, ask ProjectAsk) (model.ProjectExplained, error) {
	r, err := readProject(ctx, p, start, pinFile, ask)
	if err != nil {
		return model.ProjectExplained{}, err
	}
	out := model.ProjectExplained{Asked: strings.Join(asked, " "), Release: r.l.Pin.Version, Observations: []model.ObservedEntry{}}
	subject, rule, wanted, tools, err := r.subjectOf(asked)
	if err != nil {
		return model.ProjectExplained{}, err
	}
	out.Subject, out.Rule = subject, rule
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
	if out.Subject == model.SubjectEntry && len(out.Observations) == 0 && len(out.NotRead) == 0 {
		// a line neither the release nor the config holds: no rule explains it
		out.Observations = append(out.Observations, model.ObservedEntry{Tool: asked[0], Key: asked[1], Word: model.ObservedUnmapped, Rules: []model.RuleID{},
			Text: "unmapped: no rule explains this entry (" + asked[0] + ")"})
	}
	return out, nil
}

// subjectOf is what asked names: with two words a tool and an entry key; with
// one a rule, else a path. It answers the entry keys wanted of each tool, and
// the tools in the order they were found. A rule or path that is not there is
// an *UnknownRule.
func (r *projectRead) subjectOf(asked []string) (subject model.ExplainSubject, rule model.RuleID, wanted map[string][]string, tools []string, err error) {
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
		return model.SubjectEntry, "", wanted, tools, nil
	case 1:
		subject, rule, rows, err := r.ruleOrPath(asked[0])
		if err != nil {
			return "", "", nil, nil, err
		}
		for _, row := range rows {
			for _, e := range row.Entries {
				tool, key, _ := strings.Cut(e, ":")
				add(tool, key)
			}
		}
		return subject, rule, wanted, tools, nil
	}
	return "", "", nil, nil, &UnknownRule{Asked: strings.Join(asked, " ")}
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

// rowsAt are the index rows scoped to a folder that holds the path asked, and
// whether the project has such a path at all.
func (r *projectRead) rowsAt(asked string) (rows []project.IndexRow, found bool, err error) {
	// a path is typed from the working folder, and the tree is read from the root
	rel := path.Join(r.here, asked)
	if rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(asked) {
		return nil, false, nil // outside the project: no such path in it
	}
	entry, err := r.p.Tree.Stat(r.l.Root, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("look for %s: %w", rel, err)
	}
	dir := path.Dir(rel)
	if entry.Dir {
		dir = rel
	}
	if dir == "." {
		dir = ""
	}
	for _, row := range r.idx.Rows {
		for _, g := range row.Scope {
			if folderGlob(g, dir) {
				rows = append(rows, row)
				break
			}
		}
	}
	return rows, true, nil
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
