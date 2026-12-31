package format

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// MaxTableFile is the most bytes one file of the rulebook's tables holds;
// the Tree refuses a bigger one before it is read.
const MaxTableFile = 4 << 20

// MaxTableFiles is the most files the rulebook's tables are listed in. The
// published rulebook's data holds 1,141 rules in 165 files, about seven rules
// to a file; the ten thousand rules the spec sizes for (section 10) would be
// about 1,450 files, and this is room for under three times that. A bigger
// listing is refused before any file is read.
const MaxTableFiles = 4096

// ErrBadTables is what LoadTables' error matches when the store's answer does
// not make a book: a row for a rule the rules table lacks, a rule with no
// standing or with two, a relation of an unknown kind, or a cell of the wrong
// kind. Nothing is loaded then.
var ErrBadTables = errors.New("the rulebook's tables do not make a book")

// The queries LoadTables asks, each in the order a book is built from it.
const (
	rulesQuery     = `SELECT rule_id, statement, strength, status, origin, replaced_by_rule_id, review_by, zero_by, from_rulebook, level FROM rules ORDER BY rule_id`
	filesQuery     = `SELECT rule_id, generate_subscripts(files, 1) AS n, unnest(files) AS file FROM rules ORDER BY rule_id, n`
	reasoningQuery = `SELECT rule_id, definition, decision FROM rule_reasoning ORDER BY rule_id`
	prosQuery      = `SELECT rule_id, generate_subscripts(pros, 1) AS n, unnest(pros) AS pro FROM rule_reasoning ORDER BY rule_id, n`
	consQuery      = `SELECT rule_id, generate_subscripts(cons, 1) AS n, unnest(cons) AS con FROM rule_reasoning ORDER BY rule_id, n`
	tagsQuery      = `SELECT rt.rule_id, rt.tag_id, t.dimension_id FROM rule_tags AS rt JOIN tags AS t ON t.tag_id = rt.tag_id ORDER BY rt.rule_id, t.dimension_id, rt.tag_id`
	relationsQuery = `SELECT rule_id, related_rule_id, relation FROM rule_relations ORDER BY rule_id, relation, related_rule_id`
	aliasesQuery   = `SELECT rule_id, alias FROM rule_aliases ORDER BY rule_id, alias`
	sourcesQuery   = `SELECT rule_id, source_id, backs, location, says FROM rule_sources ORDER BY rule_id, n`
	// rule_standing is the link context's view; a rule's standing is read from
	// it and never computed here.
	standingQuery = `SELECT rule_id, standing FROM rule_standing ORDER BY rule_id`
)

// StoreLoad hands the files of the rulebook's tables to the Store port with
// the tables and checks the contract context gives, which only the contract
// context names (arch.ports.6), and the named SELECTs kept over them. A
// caller binds it as
//
//	func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
//		return store.Load(ctx, contract.Tables(), contract.TableChecks(), definitions, files)
//	}
type StoreLoad func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error)

// replaced is a finding for each file or folder beside the tables that the
// loader of the old form read and the tables stand in for: an edit to one
// reaches no release. The rule files are those of the parts the tags give. The
// other YAML files a rulebook keeps are none of them.
func (r reader) replaced(s model.Structure) error {
	r.dropped(IdentityFile, StructureFile, TermsFile, SourcesFile, DecisionsFile, ExclusionsFile, ProposalsDir, BindingsDir, TranslationsDir)
	for _, layer := range s.Layers {
		for _, part := range layer.Parts {
			folder := join(r.dir, layer.Slug+"/"+part.Slug+"/rules")
			if !r.exists(folder) {
				continue
			}
			entries, err := r.tree.List(r.root, folder, model.Every)
			if err != nil {
				return fmt.Errorf("listing %s: %w", folder, err)
			}
			for _, e := range entries {
				if !e.Dir && path.Ext(e.Path) == ".yaml" {
					r.add(e.Path, 0, droppedByTheNextRelease)
				}
			}
		}
	}
	return nil
}

// JSONDecoder is the value of a JSON text, a whole number as an int64 and any
// other as a float64. The format context reads no JSON of its own, so its
// caller gives this.
type JSONDecoder func(text string) (any, error)

// TableStore is what LoadTables reads the tables with.
type TableStore struct {
	Load  StoreLoad
	Value JSONDecoder
	// Schema judges the rule maps, which no table holds. Nil where OfRelease is
	// not, since a release's rule maps are its own and read by none here.
	Schema port.Schema
	// OfRelease, when not nil, says the folder is a release's, which may hold
	// these tables besides a rulebook's, and files that are not tables.
	OfRelease []string
}

// LoadTables builds the format context's view of the rulebook at root from its
// tables. dir is the rulebook's folder under root (FindTables). It lists the
// folder through the Tree, reads each table file once, judged, and hands their
// bytes to the Store by store.Load. The answer holds the folder and the files
// read. The book holds its
// identity, its vocabulary, terms, sources and decisions, and each rule with its tag rows
// and its standing. Its layers, parts, concerns and kinds are those its tags
// give (structureOfTags); nothing is read from a path.
//
// maxBytes is the most bytes the files hold in all. The caller passes the
// contract context's contract.MaxDocument, the most a document read from
// outside may hold, which this context cannot import. Each read is bounded by
// what is left of it, so no more is ever held.
func LoadTables(ctx context.Context, tree port.Tree, root model.Root, dir string, store TableStore, maxBytes int64) (out Loaded, err error) {
	if maxBytes < 0 {
		return Loaded{}, fmt.Errorf("the rulebook's tables were given a byte cap of %d, which is below zero", maxBytes)
	}
	reads := seeing(tree)
	tree = reads
	files, err := tableFiles(tree, root, dir, store.OfRelease, maxBytes)
	if err != nil {
		return Loaded{}, err
	}
	rb, err := store.Load(ctx, files)
	if err != nil {
		return Loaded{}, fmt.Errorf("loading the rulebook's tables: %w", err)
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	rules, err := readRules(ctx, rb)
	if err != nil {
		return Loaded{}, err
	}
	for _, step := range []func(context.Context, port.Rulebook, *ruleIndex) error{readReasoning, readFiles, readPros, readCons, readTags, readAliases, readRelations, readSources, readPairs, readStanding, readScopes} {
		if err := step(ctx, rb, rules); err != nil {
			return Loaded{}, err
		}
	}
	if err := readBindings(ctx, rb, rules, store.Value); err != nil {
		return Loaded{}, err
	}
	if err := readReplaces(files, rules); err != nil {
		return Loaded{}, err
	}
	id, err := identityOver(ctx, rb, rules.list)
	if err != nil {
		return Loaded{}, err
	}
	book := model.Book{Identity: id, Rules: rules.list}
	if err := readEntities(ctx, rb, &book); err != nil {
		return Loaded{}, err
	}
	if book.Vocabulary, err = readVocabulary(ctx, rb); err != nil {
		return Loaded{}, err
	}
	if book.ToolParts, err = readToolParts(ctx, rb); err != nil {
		return Loaded{}, err
	}
	if book.Signs, err = readSigns(ctx, rb); err != nil {
		return Loaded{}, err
	}
	book.Structure = structureOfTags(book.Vocabulary)
	checkers, err := readCheckers(ctx, rb)
	if err != nil {
		return Loaded{}, err
	}
	markTaken(book, checkers)
	out = Loaded{Dir: dir, Book: book, Checkers: checkers, Findings: owners(join(dir, "tags.jsonl"), book.Rules)}
	out.Findings = append(out.Findings, placed(join(dir, "tags.jsonl"), book.Rules, book.Vocabulary)...)
	out.Findings = append(out.Findings, unread(join(dir, "places.jsonl"), book.Vocabulary.Places)...)
	// A release's rulemap/ holds the maps it computed, a form of their own.
	if store.OfRelease == nil {
		if err := tableRuleMaps(tree, store.Schema, root, dir, &out); err != nil {
			return Loaded{}, err
		}
	}
	for _, f := range reads.read() {
		out.Files = append(out.Files, f.Path)
	}
	if err := (reader{tree: tree, root: root, dir: dir, out: &out}).replaced(book.Structure); err != nil {
		return Loaded{}, err
	}
	return out, nil
}

// BookFiles are the paths under root of the files of the rulebook folder dir
// that a load reads, in path order: what a release holds of the book.
func BookFiles(tree port.Tree, root model.Root, dir string) ([]string, error) {
	return bookFiles(tree, root, dir, nil)
}

// ReleaseBookFiles is BookFiles over a release's folder, which may hold the
// files and folders release names beside the book.
func ReleaseBookFiles(tree port.Tree, root model.Root, release []string) ([]string, error) {
	return bookFiles(tree, root, "", release)
}

func bookFiles(tree port.Tree, root model.Root, dir string, release []string) ([]string, error) {
	entries, all, _, err := bookEntries(tree, root, dir)
	if err != nil {
		return nil, err
	}
	if err := listed(dir, all, release); err != nil {
		return nil, err
	}
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.Path
	}
	slices.Sort(paths)
	return paths, nil
}

// bookEntries are the listed files of dir that a load reads, and which of them
// are written whole; all is every entry of dir, for listed to judge.
func bookEntries(tree port.Tree, root model.Root, dir string) (read, all []model.Entry, whole func(string) bool, err error) {
	entries, err := tree.List(root, dir, model.Every)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("listing the rulebook's tables: %w", err)
	}
	all = slices.Clone(entries)
	written := written(dir, entries)
	return slices.DeleteFunc(entries, func(e model.Entry) bool {
		top := e.Path == join(dir, path.Base(e.Path)) && path.Base(e.Path) != HistoryFile
		table := path.Ext(e.Path) == ".jsonl" && (top || ruleFile(dir, e.Path))
		return e.Dir || !written(e.Path) && !table
	}), all, written, nil
}

// tableLimit is how much of the table file e is read, after total bytes of the
// maxBytes the tables hold in all. A file listed over what is left is refused.
func tableLimit(e model.Entry, total, maxBytes int64) (int64, error) {
	limit := min(int64(MaxTableFile), maxBytes-total)
	if limit < MaxTableFile && e.Size > limit {
		return 0, fmt.Errorf("the rulebook's table file %s is %d bytes, over the %d left of the %d the tables hold in all, and was not read", e.Path, e.Size, limit, maxBytes)
	}
	return limit, nil
}

// tableFiles is each table file of the folder dir under root, in name order, each read
// once and judged by the Tree: one name, no link, and no bigger than
// MaxTableFile. A table file is a .jsonl file at the folder's top that is not
// the history; listed has refused one that no table names, and the folder's
// other files (checker code, presets, guides) are not tables.
func tableFiles(tree port.Tree, root model.Root, dir string, release []string, maxBytes int64) ([]model.StoreFile, error) {
	entries, all, written, err := bookEntries(tree, root, dir)
	if err != nil {
		return nil, err
	}
	if err := judgeListing(dir, entries, all, release); err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b model.Entry) int { return strings.Compare(a.Path, b.Path) })
	files := make([]model.StoreFile, 0, len(entries))
	var lines, guides model.StoreFile
	var total int64
	for _, e := range entries {
		limit, err := tableLimit(e, total, maxBytes)
		if err != nil {
			return nil, err
		}
		// A file that grew past its listed size is refused by the read
		// itself, which says so.
		data, err := tree.ReadWithin(root, e.Path, limit, port.SoleName)
		if err != nil {
			return nil, fmt.Errorf("reading the rulebook's table file %s: %w", e.Path, err)
		}
		total += int64(len(data))
		if written(e.Path) {
			file, line, err := writtenLine(dir, e.Path, data)
			if err != nil {
				return nil, err
			}
			below, _ := Below(dir, e.Path)
			files, guides = withWritten(files, guides, model.StoreFile{Name: file, Data: line, From: []model.FileLines{{Path: below, Lines: 1}}})
			continue
		}
		if ruleFile(dir, e.Path) {
			// every rule file is one table's, so their lines are one file
			below, _ := Below(dir, e.Path)
			lines = joined(lines, below, data)
			continue
		}
		files = append(files, model.StoreFile{Name: path.Base(e.Path), Data: data})
	}
	return gathered(files, lines, guides), nil
}

// withWritten adds the row of a file written whole: a guide's to guides, any
// other as a table file of its own.
func withWritten(files []model.StoreFile, guides, row model.StoreFile) ([]model.StoreFile, model.StoreFile) {
	if row.Name == guideFilesFile {
		guides.Data = append(guides.Data, row.Data...)
		guides.From = append(guides.From, row.From...)
		return files, guides
	}
	return append(files, row), guides
}

// joined adds the file at p, whose bytes are data, to the lines of f.
func joined(f model.StoreFile, p string, data []byte) model.StoreFile {
	n := bytes.Count(data, []byte("\n"))
	f.Data = append(f.Data, data...)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		f.Data = append(f.Data, '\n')
		n++
	}
	f.From = append(f.From, model.FileLines{Path: p, Lines: n})
	return f
}

// gathered adds to files the two the store reads that are made of many: the
// rule files' lines and the guides.
func gathered(files []model.StoreFile, lines, guides model.StoreFile) []model.StoreFile {
	if len(lines.Data) > 0 {
		lines.Name = ruleLinesFile
		files = append(files, lines)
	}
	if len(guides.Data) > 0 {
		guides.Name = guideFilesFile
		files = append(files, guides)
	}
	return files
}

// judgeListing refuses a listing of too many files to read, and then one with
// a file that has no place in the folder.
func judgeListing(dir string, read, all []model.Entry, release []string) error {
	if len(read) > MaxTableFiles {
		return fmt.Errorf("the rulebook's tables are in %d files, over the %d they may be in", len(read), MaxTableFiles)
	}
	return listed(dir, all, release)
}

// ruleLinesFile is the file the store reads the rule lines from, and
// ruleFile says whether p is one of the files that hold them:
// <layer>/<part>/rules/<concern>.jsonl under dir.
const ruleLinesFile = "rule_lines.jsonl"

func ruleFile(dir, p string) bool {
	steps := ruleSteps(dir, p)
	if steps == nil {
		return false
	}
	concern := strings.TrimSuffix(steps[3], ".jsonl")
	return !slices.ContainsFunc([]string{steps[0], steps[1], concern}, func(s string) bool { return !ruleSlug.MatchString(s) })
}

// ruleSlug is the form of the layer, the part and the concern a rule file's
// path names, so that the path reads as one word wherever it is printed.
var ruleSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// ruleSteps are the four steps of p under dir where it lies where a rule file
// does, whatever its names, and nil elsewhere.
func ruleSteps(dir, p string) []string {
	if dir != "" && dir != "." {
		rest, under := strings.CutPrefix(p, dir+"/")
		if !under {
			return nil
		}
		p = rest
	}
	steps := strings.Split(p, "/")
	if len(steps) != 4 || steps[2] != "rules" || path.Ext(steps[3]) != ".jsonl" {
		return nil
	}
	return steps
}

// ruleIndex is the rules read so far, in id order, and where each is.
type ruleIndex struct {
	list []model.Rule
	at   map[model.RuleID]int
}

func (x *ruleIndex) rule(id string, table string) (*model.Rule, error) {
	i, ok := x.at[model.RuleID(id)]
	if !ok {
		return nil, fmt.Errorf("%w: %s has a row for the rule %q, which the rules table lacks", ErrBadTables, table, id)
	}
	return &x.list[i], nil
}

// ask runs query and gives each row's cells as text, refusing an answer whose
// columns are not want, in that order, or a cell that is not text or NULL
// (NULL is ""). The port gives every row a cell for each column.
func ask(ctx context.Context, rb port.Rulebook, table, query string, want ...string) ([][]string, error) {
	got, err := rb.Select(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", table, err)
	}
	if !slices.Equal(got.Columns, want) {
		return nil, fmt.Errorf("%w: %s answered the columns %v, want %v", ErrBadTables, table, got.Columns, want)
	}
	rows := make([][]string, len(got.Rows))
	for i, r := range got.Rows {
		if len(r) != len(want) {
			return nil, fmt.Errorf("%w: %s row %d has %d cells, want %d", ErrBadTables, table, i+1, len(r), len(want))
		}
		rows[i] = make([]string, len(want))
		for j, name := range want {
			switch v := r[j].(type) {
			case nil:
			case string:
				rows[i][j] = v
			default:
				return nil, fmt.Errorf("%w: %s row %d has %T in %s, want text", ErrBadTables, table, i+1, v, name)
			}
		}
	}
	return rows, nil
}

// identityOver is the rulebook's identity, held to its rules. One that lists no
// base it was released over has no rule that says which rulebook it was written
// in, or how loud a base has it: only such a release writes either.
func identityOver(ctx context.Context, rb port.Rulebook, rules []model.Rule) (model.RulebookIdentity, error) {
	id, err := readIdentity(ctx, rb)
	if err != nil || len(id.Bases) > 0 {
		return id, err
	}
	for _, r := range rules {
		if r.From != "" || r.Level != "" {
			return id, fmt.Errorf("%w: the rule %s holds from or level, which a release over a base writes: take them off its line", ErrBadTables, model.Shown(string(r.ID)))
		}
	}
	return id, nil
}

func readRules(ctx context.Context, rb port.Rulebook) (*ruleIndex, error) {
	rows, err := ask(ctx, rb, "rules", rulesQuery, "rule_id", "statement", "strength", "status", "origin", "replaced_by_rule_id", "review_by", "zero_by", "from_rulebook", "level")
	if err != nil {
		return nil, err
	}
	// the rules are kept in id order whatever order the store gave them in
	slices.SortStableFunc(rows, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	x := &ruleIndex{at: make(map[model.RuleID]int, len(rows))}
	for _, r := range rows {
		id := model.RuleID(r[0])
		if _, twice := x.at[id]; twice || id == "" {
			return nil, fmt.Errorf("%w: rules holds the rule %q twice or with no id", ErrBadTables, id)
		}
		x.at[id] = len(x.list)
		x.list = append(x.list, model.Rule{
			ID: id, Statement: r[1], Strength: model.Strength(r[2]), Status: model.Status(r[3]),
			Origin: model.Origin(r[4]), ReplacedBy: model.RuleID(r[5]), ReviewBy: r[6], ZeroBy: r[7],
			From: r[8], Level: model.Loudness(r[9]),
		})
	}
	return x, nil
}

// ScopedRules is each rule of a loaded rulebook with its scope and its
// exemptions, and nothing else read: what project.Scope.Applies asks.
func ScopedRules(ctx context.Context, rb port.Rulebook) ([]model.Rule, error) {
	x, err := readRules(ctx, rb)
	if err != nil {
		return nil, err
	}
	if err := readScopes(ctx, rb, x); err != nil {
		return nil, err
	}
	if err := readAliases(ctx, rb, x); err != nil {
		return nil, err
	}
	return x.list, nil
}

// readFiles adds each pattern of the files a rule is about, in the order its
// line holds them; the n column only orders the rows.
func readFiles(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	got, err := rb.Select(ctx, filesQuery)
	if err != nil {
		return fmt.Errorf("reading the rules' files: %w", err)
	}
	if want := []string{"rule_id", "n", "file"}; !slices.Equal(got.Columns, want) {
		return fmt.Errorf("%w: the rules' files answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	for i, r := range got.Rows {
		id, isID := r[0].(string)
		file, isFile := r[2].(string)
		if !isID || !isFile {
			return fmt.Errorf("%w: the rules' files row %d holds %T and %T, want text", ErrBadTables, i+1, r[0], r[2])
		}
		rule, err := x.rule(id, "rules")
		if err != nil {
			return err
		}
		rule.Files = append(rule.Files, file)
	}
	return nil
}

func readReasoning(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "rule_reasoning", reasoningQuery, "rule_id", "definition", "decision")
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "rule_reasoning")
		if err != nil {
			return err
		}
		if rule.Reasoning != nil {
			return fmt.Errorf("%w: rule_reasoning holds the rule %q twice", ErrBadTables, r[0])
		}
		rule.Reasoning = &model.Reasoning{Definition: r[1], Decision: r[2]}
	}
	return nil
}

func readPros(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	return readReasons(ctx, rb, x, prosQuery, "pro", func(w *model.Reasoning) *[]string { return &w.Pros })
}

func readCons(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	return readReasons(ctx, rb, x, consQuery, "con", func(w *model.Reasoning) *[]string { return &w.Cons })
}

// readReasons adds each item of a rule's pros or cons, one row an item, in
// the list's order; the n column only orders the rows.
func readReasons(ctx context.Context, rb port.Rulebook, x *ruleIndex, query, item string, to func(*model.Reasoning) *[]string) error {
	got, err := rb.Select(ctx, query)
	if err != nil {
		return fmt.Errorf("reading rule_reasoning's %ss: %w", item, err)
	}
	if want := []string{"rule_id", "n", item}; !slices.Equal(got.Columns, want) {
		return fmt.Errorf("%w: rule_reasoning's %ss answered the columns %v, want %v", ErrBadTables, item, got.Columns, want)
	}
	for i, r := range got.Rows {
		id, okID := r[0].(string)
		text, okText := r[2].(string)
		if _, okN := r[1].(int64); !okID || !okN || !okText {
			return fmt.Errorf("%w: rule_reasoning's %ss row %d is %T, %T, %T, want text, a number and text", ErrBadTables, item, i+1, r[0], r[1], r[2])
		}
		rule, err := x.rule(id, "rule_reasoning")
		if err != nil {
			return err
		}
		if rule.Reasoning == nil {
			return fmt.Errorf("%w: rule_reasoning gives the rule %q a %s but no row", ErrBadTables, id, item)
		}
		l := to(rule.Reasoning)
		*l = append(*l, text)
	}
	return nil
}

func readTags(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "rule_tags", tagsQuery, "rule_id", "tag_id", "dimension_id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "rule_tags")
		if err != nil {
			return err
		}
		rule.Tags = append(rule.Tags, model.RuleTag{Tag: r[1], Dimension: r[2]})
	}
	return nil
}

// OwnerDimension is the dimension whose tag says who answers for a rule, the
// tag owner.<name>.
const OwnerDimension = "owner"

// owners gives each rule the owner its tag of that dimension names, and a
// finding in file for each rule with more than one, which has no one owner.
func owners(file string, rules []model.Rule) []Finding {
	var out []Finding
	for i := range rules {
		var tags []string
		for _, t := range rules[i].Tags {
			if t.Dimension == OwnerDimension {
				tags = append(tags, t.Tag)
			}
		}
		switch {
		case len(tags) == 1:
			rules[i].Owner = strings.TrimPrefix(tags[0], OwnerDimension+".")
		case len(tags) > 1:
			out = append(out, Finding{of: rules[i].ID, File: file, Msg: fmt.Sprintf("rule %s has the owner tags %s: a rule has one owner, so keep one", rules[i].ID, strings.Join(tags, " and "))})
		}
	}
	return out
}

// readAliases adds each id a rule had before, in id order.
func readAliases(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "rule_aliases", aliasesQuery, "rule_id", "alias")
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "rule_aliases")
		if err != nil {
			return err
		}
		rule.Aliases = append(rule.Aliases, model.RuleID(r[1]))
	}
	return nil
}

func readRelations(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "rule_relations", relationsQuery, "rule_id", "related_rule_id", "relation")
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "rule_relations")
		if err != nil {
			return err
		}
		if rule.Relations == nil {
			rule.Relations = &model.Relations{}
		}
		to := map[string]*[]model.RuleID{
			"relates": &rule.Relations.Relates, "conflicts": &rule.Relations.Conflicts,
			"depends": &rule.Relations.Depends, "covers": &rule.Relations.Covers,
		}[r[2]]
		if to == nil {
			return fmt.Errorf("%w: rule_relations relates %q by %q, which is no kind of relation", ErrBadTables, r[0], r[2])
		}
		*to = append(*to, model.RuleID(r[1]))
	}
	return nil
}

func readSources(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "rule_sources", sourcesQuery, "rule_id", "source_id", "backs", "location", "says")
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "rule_sources")
		if err != nil {
			return err
		}
		if !slices.Contains(model.Backings(), model.Backing(r[2])) {
			return fmt.Errorf("%w: rule_sources has the rule %q backing %q, which is neither %v", ErrBadTables, r[0], r[2], model.Backings())
		}
		rule.Sources = append(rule.Sources, model.Citation{Ref: r[1], Backs: model.Backing(r[2]), Where: r[3], Says: r[4]})
	}
	return nil
}

func readStanding(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "rule_standing", standingQuery, "rule_id", "standing")
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "rule_standing")
		if err != nil {
			return err
		}
		if rule.Standing != "" || r[1] == "" {
			return fmt.Errorf("%w: rule_standing gives the rule %q a second standing or none", ErrBadTables, r[0])
		}
		rule.Standing = r[1]
	}
	for _, rule := range x.list {
		if rule.Standing == "" {
			return fmt.Errorf("%w: rule_standing gives the rule %q no standing", ErrBadTables, rule.ID)
		}
	}
	return nil
}
