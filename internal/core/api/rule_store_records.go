package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The records a rule stands on beside its own line: a source it cites and a
// decision a step is taken on. Each is one line of its table and one entry of
// history.jsonl.

const (
	sourcesFile   = "sources.jsonl"
	decisionsFile = "decisions.jsonl"
	toolsFile     = "tools.jsonl"
)

// sourceRow is a new line of sources.jsonl.
type sourceRow struct {
	ID          string           `json:"source_id"`
	Kind        model.SourceKind `json:"kind"`
	Title       string           `json:"title"`
	Locator     string           `json:"locator"`
	Attribution string           `json:"attribution,omitempty"`
}

// decisionRow is a new line of decisions.jsonl. It cites nothing yet, and each
// of those lists is written empty.
type decisionRow struct {
	ID       string   `json:"decision_id"`
	Title    string   `json:"title"`
	Text     string   `json:"text"`
	Rejected []string `json:"rejected"`
	Sources  []string `json:"cited_sources"`
	Rules    []string `json:"cited_rules"`
	Bindings []string `json:"cited_bindings"`
	Who      string   `json:"who"`
	Day      string   `json:"decided_on"`
}

// PlanSourceNew plans a source the rulebook does not hold yet.
func PlanSourceNew(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.NewSource) (*model.RuleStorePlan, error) {
	if err := isRecordSlug("source", req.Slug); err != nil {
		return nil, err
	}
	kinds := model.SourceKinds()
	if !slices.Contains(kinds, req.Kind) {
		words := make([]string, len(kinds))
		for i, k := range kinds {
			words[i] = string(k)
		}
		return nil, &model.RuleRefused{Msg: fmt.Sprintf("the kind %q is not one a source has", req.Kind), Hint: "give --source-kind " + strings.Join(words, ", ")}
	}
	if err := eachOneLine([]optionWord{{"--title", req.Title}, {"--locator", req.Locator}}); err != nil {
		return nil, err
	}
	if strings.ContainsAny(req.Attribution, "\r\n") {
		return nil, &model.RuleRefused{Msg: "the attribution is on one line", Hint: "give it as --attribution"}
	}
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	argv := []string{"gragas", "source", "new", "--slug", req.Slug, "--source-kind", string(req.Kind), "--title", req.Title, "--locator", req.Locator}
	if req.Attribution != "" {
		argv = append(argv, "--attribution", req.Attribution)
	}
	row := sourceRow{ID: req.Slug, Kind: req.Kind, Title: req.Title, Locator: req.Locator, Attribution: req.Attribution}
	return b.record1(ctx, p, newRecord{entity: "source", slug: req.Slug, file: sourcesFile, key: "source_id", row: row, argv: argv})
}

// PlanDecisionNew plans a decision, made today by who, with the options it
// rejected.
func PlanDecisionNew(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.NewDecisionRecord) (*model.RuleStorePlan, error) {
	if err := isRecordSlug("decision", req.Slug); err != nil {
		return nil, err
	}
	if err := eachOneLine([]optionWord{{"--title", req.Title}, {"--text", req.Text}}); err != nil {
		return nil, err
	}
	if len(req.Rejected) == 0 {
		return nil, &model.RuleRefused{Msg: "a decision names an option it did not take", Hint: "give it, with why, as --rejected"}
	}
	for _, r := range req.Rejected {
		if err := eachOneLine([]optionWord{{"--rejected", r}}); err != nil {
			return nil, err
		}
	}
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	argv := []string{"gragas", "decision", "new", "--slug", req.Slug, "--title", req.Title, "--text", req.Text}
	for _, r := range req.Rejected {
		argv = append(argv, "--rejected", r)
	}
	row := decisionRow{
		ID: req.Slug, Title: req.Title, Text: req.Text, Rejected: req.Rejected,
		Sources: []string{}, Rules: []string{}, Bindings: []string{},
		Who: nameAlone(who), Day: p.Clock.Now().UTC().Format("2006-01-02"),
	}
	return b.record1(ctx, p, newRecord{entity: "decision", slug: req.Slug, file: decisionsFile, key: "decision_id", row: row, argv: argv})
}

func isRecordSlug(what, slug string) error {
	if isRuleSlug(slug) {
		return nil
	}
	return &model.RuleRefused{Msg: fmt.Sprintf("%q is not a slug", slug), Hint: "give the " + what + " a slug of lower-case words joined by hyphens, as --slug"}
}

// optionWord is a word of a command and the flag that gave it.
type optionWord struct{ flag, word string }

// eachOneLine refuses a word that is empty or runs past one line.
func eachOneLine(words []optionWord) error {
	for _, w := range words {
		if strings.TrimSpace(w.word) == "" || strings.ContainsAny(w.word, "\r\n") {
			return &model.RuleRefused{Msg: w.flag + " is needed, on one line", Hint: "give it as " + w.flag}
		}
	}
	return nil
}

// newRecord is a record before its plan is made: its entity kind and slug, the
// table file its line goes to, the column that holds the slug, the row and the
// command's words.
type newRecord struct {
	entity, slug, file, key string
	row                     any
	argv                    []string
}

// record1 plans the line and its entry, and refuses a slug the table holds.
func (b *ruleStoreBook) record1(ctx context.Context, p port.Ports, ch newRecord) (*model.RuleStorePlan, error) {
	held, err := b.slugs(ch.file, ch.key)
	if err != nil {
		return nil, err
	}
	if slices.Contains(held, ch.slug) {
		return nil, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("the rulebook holds the %s %s already", ch.entity, ch.slug)), Hint: "give another --slug"}
	}
	line, err := jsonl.Marshal(ch.row)
	if err != nil {
		return nil, fmt.Errorf("write the %s line: %w", ch.entity, err)
	}
	was, err := p.Tree.Read(b.root, below(b.dir, ch.file))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", ch.file, err)
	}
	return b.plan(ctx, p, ruleChange{
		argv:    ch.argv,
		summary: "add the " + ch.entity + " " + ch.slug,
		entry:   model.HistoryEntry{Kind: "new", Entity: ch.entity + ":" + ch.slug},
		writes:  []model.RuleWrite{{Path: below(b.dir, ch.file), Data: line, Append: true, Before: digestOrNone(was)}},
		moved:   []movedLine{{file: ch.file, is: line}},
	})
}

// toolRow is a new line of tools.jsonl.
type toolRow struct {
	ID          string `json:"tool_id"`
	Description string `json:"description"`
	HandWritten bool   `json:"hand_written_presets"`
}

// planWithTool plans ch, with the line of tool where the rulebook holds no row
// of it: a binding names a tool by its row, and no command of its own
// writes one.
func (b *ruleStoreBook) planWithTool(ctx context.Context, p port.Ports, tool string, ch ruleChange) (*model.RuleStorePlan, error) {
	held, err := b.slugs(toolsFile, "tool_id")
	if err != nil {
		return nil, err
	}
	if slices.Contains(held, tool) {
		return b.plan(ctx, p, ch)
	}
	line, err := jsonl.Marshal(toolRow{ID: tool, Description: "the tool " + tool})
	if err != nil {
		return nil, fmt.Errorf("write the tool line: %w", err)
	}
	was, err := p.Tree.Read(b.root, below(b.dir, toolsFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", toolsFile, err)
	}
	add := model.RuleWrite{Path: below(b.dir, toolsFile), Data: line, Append: true, Before: digestOrNone(was)}
	ch.writes, ch.moved = append(ch.writes, add), append(ch.moved, movedLine{file: toolsFile, is: line})
	return b.plan(ctx, p, ch)
}

// slugs are the values the column key has in the table the store loads under
// name, in the file's order.
func (b *ruleStoreBook) slugs(name, key string) ([]string, error) {
	var out []string
	r := jsonl.NewReader(bytes.NewReader(b.file(name)))
	for {
		row := map[string]any{}
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, maskErr(b.names, fmt.Errorf("%s: %w", name, err))
		}
		if slug, ok := row[key].(string); ok {
			out = append(out, slug)
		}
	}
}

// nameAlone is who without the address: the decisions table is published.
func nameAlone(who string) string {
	name, _, _ := strings.Cut(who, " <")
	return name
}

// newSource is the line that records a source, with the words a person fills in.
func newSource(slug string) string {
	return "gragas source new --slug " + slug + " --source-kind <kind> --title <title> --locator <locator> --apply"
}

// newDecision is the line that records a decision, with the words a person
// fills in.
const newDecision = "gragas decision new --slug <slug> --title <title> --text <why> --rejected <option> --apply"

// citing adds to r a source for its statement for each of refs it does not
// cite yet, and takes none away. A ref the rulebook does not hold is refused,
// with the held slugs near it.
func (b *ruleStoreBook) citing(r *ruleLine, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	held, err := b.slugs(sourcesFile, "source_id")
	if err != nil {
		return err
	}
	r.Sources = slices.Clone(r.Sources)
	for _, ref := range refs {
		if !slices.Contains(held, ref) {
			return b.noSource(ref, held)
		}
		if !slices.ContainsFunc(r.Sources, func(s lineSource) bool { return s.Ref == ref }) {
			r.Sources = append(r.Sources, lineSource{Ref: ref, Backs: "statement"})
		}
	}
	return nil
}

func (b *ruleStoreBook) noSource(ref string, held []string) error {
	var close []string
	for _, h := range held {
		if asking.Nearest([]asking.Query{{Name: h}}, ref) != "" {
			close = append(close, h)
		}
	}
	msg := fmt.Sprintf("the rulebook holds no source %q", ref)
	if len(close) > 0 {
		msg += "; near it: " + strings.Join(close, ", ")
	}
	slug := ref
	if !isRuleSlug(slug) {
		slug = "<slug>"
	}
	return &model.RuleRefused{Msg: textSaid(b.names, msg), Hint: "record it with " + textSaid(b.names, newSource(slug))}
}

// withRecord is files with w made to the file name, which is added where the
// book has none yet. The slice files shares is left as it was.
func withRecord(files []model.StoreFile, name string, w model.RuleWrite) []model.StoreFile {
	at := slices.IndexFunc(files, func(f model.StoreFile) bool { return f.Name == name })
	if at < 0 {
		return append(files, model.StoreFile{Name: name, Data: w.Data})
	}
	files = slices.Clone(files)
	files[at].Data = withWrite(files[at].Data, w)
	return files
}
