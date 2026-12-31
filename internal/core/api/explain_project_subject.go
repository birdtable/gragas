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
// an answer with no rules. Its words, and those of its error, are those the
// names list lets be shown; a list that cannot be read is the error before
// anything asked is judged.
func ExplainProject(ctx context.Context, p port.Ports, start, pinFile string, asked []string, ask ProjectAsk) (model.ProjectExplained, error) {
	ask.further = true
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return model.ProjectExplained{}, err
	}
	out, err := explainedProject(ctx, p, start, pinFile, asked, listedAsk{ask, names})
	if err != nil {
		return model.ProjectExplained{}, maskedOut(err, names)
	}
	out = maskedExplained(out, names)
	out.Unreleased = triedRun(p, ask.NamesFile, ask.Unreleased, projectAt{start: start, pinFile: pinFile}, names)
	return out, nil
}

// explainedProject is ExplainProject before its words are masked.
func explainedProject(ctx context.Context, p port.Ports, start, pinFile string, asked []string, ask listedAsk) (model.ProjectExplained, error) {
	if err := noAddress(asked...); err != nil {
		return model.ProjectExplained{}, err
	}
	r, err := readForRule(ctx, p, start, pinFile, asked, ask)
	if err != nil {
		return model.ProjectExplained{}, err
	}
	out := model.ProjectExplained{Asked: strings.Join(asked, " "), Release: r.l.Pin.Version, Observations: []model.ObservedEntry{}, Rules: []model.PathRule{}}
	subject, rule, rows, wanted, tools, err := r.subjectOf(ctx, asked)
	if err != nil {
		return model.ProjectExplained{}, err
	}
	out.Subject, out.Rule, out.NoProject = subject, rule, r.noProject
	if r.l.Unasked {
		out.SourceUnasked = sourceUnasked
	}
	out.Undecided, out.Layers = r.undecided, r.layers
	if out.Unit, err = r.unitsFor(ctx, subject, asked); err != nil {
		return model.ProjectExplained{}, err
	}
	if err := r.addRules(ctx, &out, subject, rows); err != nil {
		return model.ProjectExplained{}, err
	}
	var read []model.ProjectTool
	for _, tool := range tools {
		row := r.toolRow(ctx, tool, r.unit)
		if row.Unknown != "" {
			out.NotRead = append(out.NotRead, model.NotRead{Tool: tool, Why: row.Unknown})
			continue
		}
		read = append(read, row)
		for _, o := range row.Observations {
			if slices.Contains(wanted[tool], o.Key) {
				out.Observations = append(out.Observations, o)
			}
		}
	}
	if err := r.addHeld(ctx, &out); err != nil {
		return model.ProjectExplained{}, err
	}
	r.addPlaces(ctx, &out)
	if out.Subject == model.SubjectEntry && len(out.Observations) == 0 && len(out.NotRead) == 0 {
		out.Observations = append(out.Observations, r.unobserved(asked[0], asked[1]))
	}
	r.addElsewhere(ctx, read, out.Observations)
	return out, r.addWaysOut(ctx, out.Observations)
}

// unobserved is the entry key of tool that was looked for and is in no
// observation. A rule that binds it does so only where the tool's plugin serves
// no target (targetsOf): the entry has no word then, and the text says why. A
// line neither the release nor the config holds is one no rule explains.
func (r *projectRead) unobserved(tool, key string) model.ObservedEntry {
	out := model.ObservedEntry{Tool: tool, Key: key, Word: model.ObservedUnmapped, Rules: []model.RuleID{}, Text: "unmapped: no rule explains this entry (" + tool + ")"}
	var at []string
	for _, b := range r.idx.Preset {
		if b.Tool == tool && b.Key == key && !b.Excluded {
			out.Rules, at = addNew(out.Rules, []model.RuleID{model.RuleID(b.Rule)}), addNew(at, []string{b.Target})
		}
	}
	if len(at) > 0 {
		out.Word = ""
		out.Text = "no release ships this entry (" + tool + "): it is bound only where the tool's plugin does not serve it, at " + strings.Join(at, ", ")
		out.Page, out.Explorer = pageLink(r.idx.DocsURL, out.Rules[0]), model.ExplorerLink(r.idx.ExplorerURL, out.Rules[0])
	}
	return out
}

// addRules puts into out what it says of the rules of rows: each rule a path
// answers with, or the one rule asked, in the project's words where it has some.
func (r *projectRead) addRules(ctx context.Context, out *model.ProjectExplained, subject model.ExplainSubject, rows []project.IndexRow) error {
	if subject == model.SubjectPath {
		out.Rules = pathRules(r.shippedRows(ctx, rows))
	}
	if subject == model.SubjectRule {
		says, err := r.heldRuleText(ctx, r.shippedRows(ctx, rows)[0])
		if err != nil {
			return err
		}
		out.Says = &says
	}
	return r.addWords(ctx, out)
}

// heldRuleText is ruleText with the example pair read of the release as it was
// walked. A file that is no longer as walked is the error before any other.
func (r *projectRead) heldRuleText(ctx context.Context, row project.IndexRow) (model.RuleText, error) {
	held, refused := heldRulebook(r.p, r.l)
	unheld := r.p
	r.p = held
	says, err := r.ruleText(ctx, row)
	r.p = unheld
	if x := refused(); x != nil {
		return model.RuleText{}, x
	}
	return says, err
}

// subjectOf is what asked names: with two words a tool and an entry key; with
// one a rule, else a path. It answers the entry keys wanted of each tool, and
// the tools in the order they were found, and for a path the rules that apply
// to it. A rule that is not there, and a path outside the project, are an
// *UnknownRule.
func (r *projectRead) subjectOf(ctx context.Context, asked []string) (subject model.ExplainSubject, rule model.RuleID, rows []project.IndexRow, wanted map[string][]string, tools []string, err error) {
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
		subject, rule, rows, err := r.ruleOrPath(ctx, asked[0])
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
func (r *projectRead) ruleOrPath(ctx context.Context, asked string) (subject model.ExplainSubject, rule model.RuleID, rows []project.IndexRow, err error) {
	if rows = r.rowsOf(asked); len(rows) > 0 {
		if rows[0].ID != asked {
			rule = model.RuleID(rows[0].ID)
		}
		return model.SubjectRule, rule, rows, nil
	}
	rows, found, err := r.rowsAt(ctx, asked)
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
func (r *projectRead) rowsAt(ctx context.Context, asked string) (rows []project.IndexRow, found bool, err error) {
	rel := path.Join(r.here, asked)
	isDir := strings.HasSuffix(asked, "/")
	if rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(asked) {
		return nil, false, nil
	}
	if rel == "." {
		rel = ""
	}
	if err := r.nestedAt(ctx, rel, isDir); err != nil {
		return nil, false, err
	}
	if r.l, err = project.WithPackagesAbove(r.p.Tree, r.p.FileNames, r.l, rel); err != nil {
		return nil, false, projectNotReady(maskedRefusal(r.p.Owned, r.ask.NamesFile, err))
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
	sc = sc.Implying(r.idx.Implies).Under(r.l.Folder, project.TakeOf(r.l.Pin, namedRows(r.idx.Rows)), project.SkipsByRuleID(r.l.Pin.Skips, namedRows(r.idx.Rows)), dateOf(r.ask.Today))
	dirs, err := r.dirsOf(rel, isDir)
	if err != nil {
		return nil, false, err
	}
	file := ""
	if len(dirs) > 1 { // dirsOf answers a file with itself and its folder
		file = rel
	}
	for _, row := range r.idx.Rows {
		if row.Standing == string(model.Retired) {
			continue
		}
		if said := layerSaid(sc, row, rel); said != "" {
			r.layers = append(r.layers, loginsThen(r.names.Mask)(said))
		}
		if appliesTo(sc, row, r.l.Folder, file) && !leftOutAt(sc, row, rel) {
			rows = append(rows, row)
		}
		if undecidedFor(sc, row, r.l.Folder, file) {
			r.undecided = append(r.undecided, model.RuleID(row.ID))
		}
	}
	return rows, true, nil
}

// layerSaid names the package whose line decides the rule of row at the path
// rel, and what the line does; "" where no package's line does.
func layerSaid(sc project.Scope, row project.IndexRow, rel string) string {
	v, by, ok := sc.InForce(ruleOfIndexed(row), rel)
	if !ok || by.Package == "" {
		return ""
	}
	does := " takes " + row.ID
	switch {
	case by.Lift:
		does = " lifts the project's skip of " + row.ID
	case v == project.LeftOut:
		does = " leaves " + row.ID + " out"
	}
	if by.Reason != "" {
		does += ": " + by.Reason
	}
	return "package " + by.Package + does
}

// nestedAt refuses a path of a nested project, as check leaves one out, with
// the line that answers it from there. A folder above the path whose pin makes
// no project, or is new since the merge base, is noted in r.noProject: the path
// is answered here. A merge base that fails to be read ends the run not ready.
func (r *projectRead) nestedAt(ctx context.Context, rel string, isDir bool) error {
	n, err := nestedSinceBase(ctx, r.p, r.l, r.ask, project.NestedAbove(r.p.Tree, r.p.FileNames, r.l, folderOfPath(r.p.Tree, r.l.Root, rel)))
	if err != nil {
		return projectNotReady(err)
	}
	if len(n.Projects) == 0 {
		// the pins of the packages that hold the path
		packaged, err := n.Packaged(r.p.Tree, r.p.FileNames, r.l)
		if err != nil {
			return projectNotReady(err)
		}
		r.l = r.l.WithPackages(packaged.Pins)
		r.noProject = answeredHere(n, loginsThen(r.names.Mask))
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
