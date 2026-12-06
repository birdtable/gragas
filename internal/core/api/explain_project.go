package coreapi

// explain and tools in a project: how the project's effective config stands
// against the release its lock names. The release's preset is the explain
// index's (project.Index.Preset), the effective config is each tool's plugin's
// answer as the config cache keeps it, and the words are link.Observe's. A
// warm run reads the index and the cache and parses no bundle; only a cold one
// reads the book, and a tool's plugin is started only for a config set the
// cache does not hold.
//
// Everything is against the lock's release (S14): a pin bumped past it changes
// nothing said here until the lock follows it.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ExplainProjectSchema is the schema number of ProjectExplainDoc.
const ExplainProjectSchema = 1

// ToolsProjectSchema is the schema number of ProjectToolsDoc.
const ToolsProjectSchema = 1

// projectRead is what one explain or tools in a project reads: the project,
// its explain index, and the config cache, with the book read only when a
// cold read needs it.
type projectRead struct {
	p     port.Ports
	l     project.Loaded
	ask   ProjectAsk
	idx   project.Index
	cache project.Cache
	kept  bool
	book  func() (model.Book, error)
}

// readProject loads the project at start with the pin at pinFile and its
// explain index: the kept one where it still holds, else one built from the
// book the pin names, and kept. A pin or a book that is not ready is
// ErrNotReady.
func readProject(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (*projectRead, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l, err := project.Load(ctx, p.Tree, p.FileNames, p.Remote, start, pinFile)
	if err != nil {
		return nil, projectNotReady(err)
	}
	r := &projectRead{p: p, l: l, ask: ask}
	var held *model.Book
	r.book = func() (model.Book, error) {
		if held != nil {
			return *held, nil
		}
		rep, err := pinnedBook(ctx, p, l, ask.NamesFile)
		if err != nil {
			return model.Book{}, err
		}
		held = &rep.Book
		return rep.Book, nil
	}
	var failed error // what the cold build said, kept apart from the cache's own
	build := func() (project.Index, error) {
		b, err := r.book()
		if err == nil {
			var idx project.Index
			if idx, err = builtIndex(ctx, p, l, ask, b); err == nil {
				return idx, nil
			}
		}
		failed = err
		return project.Index{}, err
	}
	c, ok, err := ask.Kept.cache(p)
	if err != nil {
		return nil, err
	}
	key, keyed := project.BookKey(l)
	if !ok || !keyed {
		r.idx, err = build() // a folder book or a machine with no cache keeps none
		return r, err
	}
	r.cache, r.kept = c, true
	if r.idx, _, err = c.Explain(l, project.Names(ask.Files).Lock, key, build); err != nil {
		if failed != nil {
			return nil, failed
		}
		// the index could not be kept: build it for this run
		if r.idx, err = build(); err != nil {
			return nil, err
		}
		r.kept = false
	}
	return r, nil
}

// targetsOf are the targets the release's preset binds tool at, in its order.
func (r *projectRead) targetsOf(tool string) []model.TargetType {
	var out []model.TargetType
	for _, b := range r.idx.Preset {
		if t := model.TargetType(b.Target); b.Tool == tool && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// toolsOf are the tools the release's preset binds, in its order.
func (r *projectRead) toolsOf() []string {
	var out []string
	for _, b := range r.idx.Preset {
		if !slices.Contains(out, b.Tool) {
			out = append(out, b.Tool)
		}
	}
	return out
}

// configOf is the config files of tool at the project's root: the nearest of
// the names its reader gives, none when the project has none.
func (r *projectRead) configOf(tool string) ([]project.ConfigFile, error) {
	for _, rd := range r.ask.Readers.Rows {
		if rd.Tool == tool && len(rd.Files) > 0 {
			files, err := project.ConfigSet(r.p.Tree, r.l, []project.ToolFiles{{Tool: tool, Files: rd.Files}}, "")
			if err != nil {
				return nil, fmt.Errorf("find the config of %s: %w", tool, err)
			}
			return files, nil
		}
	}
	return nil, nil
}

// entriesOf are the entries of tool's effective config at target: the kept
// ones where the config set is the one they were read for, else its plugin's
// answer, kept.
func (r *projectRead) entriesOf(ctx context.Context, tool string, target model.TargetType, files []project.ConfigFile) ([]plugin.Entry, error) {
	_, version, _ := r.ask.Plugins.entries(nil)(tool)
	read := func() ([]plugin.Entry, error) { return r.readEntries(ctx, tool, target, files) }
	if !r.kept {
		return read()
	}
	set, err := project.ConfigSetDigest(r.p.Tree, r.l, tool+"/"+string(target), version, files)
	if err != nil {
		return nil, fmt.Errorf("digest the config of %s: %w", tool, err)
	}
	got, _, err := r.cache.Config(r.l, set, read)
	if err != nil {
		return nil, fmt.Errorf("read the config of %s: %w", tool, err)
	}
	return got, nil
}

// readEntries asks tool's installed plugin for the entries of the config in
// files, as the check asks it. A tool with no plugin is the refusal the check
// gives.
func (r *projectRead) readEntries(ctx context.Context, tool string, target model.TargetType, files []project.ConfigFile) ([]plugin.Entry, error) {
	book, err := r.book()
	if err != nil {
		return nil, err
	}
	call, version, why := r.ask.Plugins.entries(book.Identity.Tested)(tool)
	if why != "" {
		return nil, errors.New(why)
	}
	req := plugin.PlanRequest{ToolVersion: version, Config: []plugin.Config{}, Have: []plugin.Result{}, For: plugin.ForConfig, Target: plugin.Target(target)}
	if len(files) > 0 {
		data, err := r.p.Tree.Read(r.l.Root, files[0].Path)
		if err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", files[0].Path, err)
		}
		text := string(data)
		if strings.ToValidUTF8(text, "") != text {
			return nil, fmt.Errorf("%s is not UTF-8 text, so it is not given to the plugin", files[0].Path)
		}
		req.Config = []plugin.Config{{Path: files[0].Path, Data: &plugin.Bytes{Text: &text}}}
	}
	got, err := call(ctx, req)
	if err != nil {
		return nil, err
	}
	return got.Entries, nil
}

// toolRow is tool's row: its config files and the observation of each entry,
// at each target the release binds it at.
func (r *projectRead) toolRow(ctx context.Context, tool string) model.ProjectTool {
	row := model.ProjectTool{Tool: tool, Files: []string{}, Observations: []model.ObservedEntry{}}
	if r.ask.Readers.Refused != "" {
		row.Unknown = "the tool configs were not read: " + r.ask.Readers.Refused
		return row
	}
	files, err := r.configOf(tool)
	if err != nil {
		row.Unknown = err.Error()
		return row
	}
	for _, f := range files {
		row.Files = append(row.Files, f.Path)
	}
	preset := r.idx.PresetEntries()
	for _, target := range r.targetsOf(tool) {
		entries, err := r.entriesOf(ctx, tool, target, files)
		if err != nil {
			row.Unknown = err.Error()
			row.Observations = nil
			return row
		}
		for _, o := range link.Observe(tool, target, entries, preset).Entries {
			row.Observations = append(row.Observations, r.observed(tool, target, o))
		}
	}
	return row
}

// observed is o as the row says it: with the rules that hold the entry, the
// sentence of an unmapped or an excluded one, and the links of its first rule.
func (r *projectRead) observed(tool string, target model.TargetType, o model.Observation) model.ObservedEntry {
	out := model.ObservedEntry{Tool: tool, Target: target, Key: o.Key, Word: o.Word, Reason: o.Reason, Rules: []model.RuleID{}, Provenance: o.Provenance}
	var dropped []project.IndexBinding
	for _, b := range r.idx.Preset {
		if b.Tool != tool || model.TargetType(b.Target) != target || b.Key != o.Key {
			continue
		}
		if id := model.RuleID(b.Rule); !slices.Contains(out.Rules, id) {
			out.Rules = append(out.Rules, id)
		}
		if b.Excluded {
			dropped = append(dropped, b)
		}
	}
	switch {
	case o.Word == model.ObservedExcluded:
		out.Text = "excluded: " + droppedText(dropped) + "; the effective config does not hold the entry"
	case o.Word == model.ObservedUnmapped && len(dropped) > 0:
		out.Text = "unmapped: no rule explains this entry (" + tool + "); " + droppedText(dropped)
	case o.Word == model.ObservedUnmapped:
		out.Text = "unmapped: no rule explains this entry (" + tool + ")"
	}
	if len(out.Rules) > 0 {
		out.Page, out.Explorer = pageLink(r.idx.DocsURL, out.Rules[0]), pageLink(r.idx.ExplorerURL, out.Rules[0])
	}
	return out
}

// droppedText names the overlay and the decision that dropped each rule.
func droppedText(dropped []project.IndexBinding) string {
	var parts []string
	for _, b := range dropped {
		parts = append(parts, fmt.Sprintf("rule %s was dropped by the overlay %s, decision %s", b.Rule, b.Overlay, b.Dropped))
	}
	return strings.Join(parts, "; ")
}

// pageLink is the address of the rule below base, "" where the identity gives
// none: an address is never guessed (S72).
func pageLink(base string, id model.RuleID) string {
	if base == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", strings.TrimRight(base, "/"), id)
}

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
	rel := path.Clean(strings.TrimPrefix(asked, "./"))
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
