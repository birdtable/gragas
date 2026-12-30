package format

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The queries that answer who the rulebook is, each in the order its rows are
// read.
const (
	rulebookQuery       = `SELECT kind, name, version, language, min_engine, docs_url, explorer_url, docs_profile, contribution, checker_proof, licence_rules, licence_checker_code, licence_presets, statement_words, reasoning_words, trial_releases, review_days, agents_max_file_bytes, checker_second_reviewer, decision_required, presets_in_tree FROM rulebook`
	ownersQuery         = `SELECT owner_id, checker_publishers FROM rulebook_owners ORDER BY owner_id`
	extendsQuery        = `SELECT other_rulebook, version, source, content_hash FROM rulebook_extends ORDER BY other_rulebook`
	importsQuery        = `SELECT other_rulebook, version, source, content_hash FROM rulebook_imports ORDER BY other_rulebook`
	takesQuery          = `SELECT other_rulebook, generate_subscripts(takes, 1) AS n, unnest(takes) AS take FROM rulebook_imports ORDER BY other_rulebook, n`
	testedToolsQuery    = `SELECT tool_id, version FROM tested_tools ORDER BY tool_id`
	testedPluginsQuery  = `SELECT name, version FROM tested_plugins ORDER BY name`
	testedAdaptersQuery = `SELECT name, version FROM tested_adapters ORDER BY name`
	handPresetToolQuery = `SELECT tool_id FROM tools WHERE hand_written_presets ORDER BY tool_id`
	toolPartsQuery      = `SELECT tool_id, unnest(parts) AS part FROM tools ORDER BY tool_id, part`
	// A path matcher alone makes a tag a file tag, which no pin declares, so it
	// is a sign for a part and a kind only.
	signsQuery = `SELECT t.dimension_id, m.tag_id, m.pattern, m.name FROM tag_matchers m JOIN tags t USING (tag_id) WHERE m.matcher_kind IN ('file_present', 'dependency') OR (m.matcher_kind = 'path' AND t.dimension_id IN ('part', 'kind')) ORDER BY t.dimension_id, m.tag_id, m.matcher_id`
)

// rulebookColumns is the columns of rulebookQuery's row, in the query's order:
// those that are text, then those that are numbers, then those that are true or
// false.
func rulebookColumns() (text, numbers, flags []string) {
	return []string{"kind", "name", "version", "language", "min_engine", "docs_url", "explorer_url", "docs_profile", "contribution", "checker_proof", "licence_rules", "licence_checker_code", "licence_presets"},
		[]string{"statement_words", "reasoning_words", "trial_releases", "review_days", "agents_max_file_bytes"},
		[]string{"checker_second_reviewer", "decision_required", "presets_in_tree"}
}

// saidFlag is the flag of that name, nil where its cell was left out.
func saidFlag(flags map[string]bool, name string) *bool {
	v, ok := flags[name]
	if !ok {
		return nil
	}
	return &v
}

// rulebookNullable are the text columns of the rulebook table that may be NULL,
// each read as "".
func rulebookNullable() []string {
	return []string{"min_engine", "docs_url", "explorer_url", "docs_profile", "checker_proof", "licence_checker_code", "licence_presets"}
}

// readIdentity is the rulebook's identity as its tables hold it. The rulebook
// table has exactly one row; none or two is ErrBadTables, and so is a language
// that is no language tag: nothing fills one in. The tables have no committed
// list, so the identity has none.
func readIdentity(ctx context.Context, rb port.Rulebook) (model.RulebookIdentity, error) {
	id, err := readRulebookRow(ctx, rb)
	if err != nil {
		return model.RulebookIdentity{}, err
	}
	for _, step := range []func(context.Context, port.Rulebook, *model.RulebookIdentity) error{readOwners, readExtends, readImports, readTested} {
		if err := step(ctx, rb, &id); err != nil {
			return model.RulebookIdentity{}, err
		}
	}
	// a rulebook that names no engine, tool or plugin was tested on nothing
	if t := id.Tested; t.MinEngine == "" && len(t.Tools) == 0 && len(t.Plugins) == 0 && len(t.Adapters) == 0 {
		id.Tested = nil
	}
	return id, nil
}

func readRulebookRow(ctx context.Context, rb port.Rulebook) (model.RulebookIdentity, error) {
	var none model.RulebookIdentity
	got, err := rb.Select(ctx, rulebookQuery)
	if err != nil {
		return none, fmt.Errorf("reading rulebook: %w", err)
	}
	texts, numbers, flags := rulebookColumns()
	want := slices.Concat(texts, numbers, flags)
	if !slices.Equal(got.Columns, want) {
		return none, fmt.Errorf("%w: rulebook answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	if len(got.Rows) != 1 {
		return none, fmt.Errorf("%w: rulebook has %d rows, want one", ErrBadTables, len(got.Rows))
	}
	text, number, flag, err := rulebookValues(got.Rows[0])
	if err != nil {
		return none, err
	}
	if !langRE.MatchString(text["language"]) {
		return none, fmt.Errorf("%w: rulebook has the language %q, which is not a language tag such as en", ErrBadTables, text["language"])
	}
	id := model.RulebookIdentity{
		Format: model.FormatVersion, Name: text["name"], Version: text["version"], Kind: model.IdentityKind(text["kind"]),
		Language: text["language"],
		DocsURL:  text["docs_url"], ExplorerURL: text["explorer_url"],
		DocsProfile: text["docs_profile"],
		Licences:    model.Licences{Rules: text["licence_rules"], CheckerCode: text["licence_checker_code"], Presets: text["licence_presets"]},
		Governance: model.Governance{
			Contribution: model.Contribution(text["contribution"]), CheckerProof: model.ProofLevel(text["checker_proof"]),
			CheckerSecondReviewer: flag["checker_second_reviewer"], DecisionRequired: flag["decision_required"],
			TrialReleases: number["trial_releases"], ReviewDays: number["review_days"],
		},
		Tested:        &model.Tested{MinEngine: text["min_engine"]},
		PresetsInTree: saidFlag(flag, "presets_in_tree"),
	}
	if n := number["agents_max_file_bytes"]; n != 0 {
		id.Settings = &model.AuthoredSettings{AgentsMaxFileBytes: n}
	}
	// 0 is the engine's own budget, which an identity without budgets takes
	if s, r := number["statement_words"], number["reasoning_words"]; s != 0 || r != 0 {
		id.Budgets = &model.Budgets{StatementWords: s, ReasoningWords: r}
	}
	return id, nil
}

// rulebookValues are the values of the rulebook's one row, by the column, in
// the three types rulebookColumns gives them.
func rulebookValues(row []any) (text map[string]string, number map[string]int, flag map[string]bool, err error) {
	texts, numbers, flags := rulebookColumns()
	want := slices.Concat(texts, numbers, flags)
	text, number, flag = map[string]string{}, map[string]int{}, map[string]bool{}
	for i, c := range row {
		var ok bool
		switch name := want[i]; {
		case i < len(texts):
			var v string
			v, ok = c.(string)
			ok = ok || c == nil && slices.Contains(rulebookNullable(), name)
			text[name] = v
		case i < len(texts)+len(numbers):
			var v int64
			v, ok = c.(int64)
			ok = ok || c == nil && name == "agents_max_file_bytes"
			number[name] = int(v)
		default:
			// left out, the key stays left out
			if c == nil && name == "presets_in_tree" {
				continue
			}
			flag[name], ok = c.(bool)
			// left out, the key is true
			if c == nil && name == "presets_in_tree" {
				flag[name], ok = true, true
			}
		}
		if !ok {
			return nil, nil, nil, fmt.Errorf("%w: rulebook has %T in %s", ErrBadTables, c, want[i])
		}
	}
	return text, number, flag, nil
}

func readOwners(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	got, err := rb.Select(ctx, ownersQuery)
	if err != nil {
		return fmt.Errorf("reading rulebook_owners: %w", err)
	}
	if want := []string{"owner_id", "checker_publishers"}; !slices.Equal(got.Columns, want) {
		return fmt.Errorf("%w: rulebook_owners answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	for i, r := range got.Rows {
		owner, okOwner := r[0].(string)
		publisher, okPublisher := r[1].(bool)
		if !okOwner || !okPublisher {
			return fmt.Errorf("%w: rulebook_owners row %d is %T, %T, want text and true or false", ErrBadTables, i+1, r[0], r[1])
		}
		id.Owners = append(id.Owners, owner)
		if publisher {
			id.Governance.CheckerPublishers = append(id.Governance.CheckerPublishers, owner)
		}
	}
	return nil
}

func readExtends(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	rows, err := ask(ctx, rb, "rulebook_extends", extendsQuery, "other_rulebook", "version", "source", "content_hash")
	if err != nil {
		return err
	}
	if len(rows) > 1 {
		return fmt.Errorf("%w: rulebook_extends has %d rows, want at most one", ErrBadTables, len(rows))
	}
	for i, r := range rows {
		if err := hiddenRow("rulebook_extends", i+1, r[0], r[2]); err != nil {
			return err
		}
		id.Extends = &model.Extends{Rulebook: r[0], Version: r[1], Source: r[2], ContentHash: model.Digest(r[3])}
	}
	return nil
}

// readImports reads each import and the tags it takes, which an import holds
// where the YAML one held its parts.
func readImports(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	rows, err := ask(ctx, rb, "rulebook_imports", importsQuery, "other_rulebook", "version", "source", "content_hash")
	if err != nil {
		return err
	}
	at := map[string]int{}
	for i, r := range rows {
		if err := hiddenRow("rulebook_imports", i+1, r[0], r[2]); err != nil {
			return err
		}
		at[r[0]] = len(id.Imports)
		id.Imports = append(id.Imports, model.Import{Rulebook: r[0], Version: r[1], Source: r[2], ContentHash: model.Digest(r[3])})
	}
	got, err := rb.Select(ctx, takesQuery)
	if err != nil {
		return fmt.Errorf("reading what rulebook_imports takes: %w", err)
	}
	if want := []string{"other_rulebook", "n", "take"}; !slices.Equal(got.Columns, want) {
		return fmt.Errorf("%w: what rulebook_imports takes answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	for i, r := range got.Rows {
		other, okOther := r[0].(string)
		take, okTake := r[2].(string)
		j, known := at[other]
		if !okOther || !okTake || !known {
			return fmt.Errorf("%w: what rulebook_imports takes, row %d, names no import or is not text", ErrBadTables, i+1)
		}
		// a take is written dimension:name, and a part is its name alone
		if dimension, _, ok := strings.Cut(take, ":"); ok && dimension != "part" {
			return fmt.Errorf("%w: rulebook_imports takes %q from %q, and only a part is taken", ErrBadTables, take, other)
		}
		id.Imports[j].Parts = append(id.Imports[j].Parts, strings.TrimPrefix(take, "part:"))
	}
	return nil
}

// readToolParts is, by tool, the parts the tools table says it is for.
func readToolParts(ctx context.Context, rb port.Rulebook) (map[string][]string, error) {
	rows, err := ask(ctx, rb, "tools", toolPartsQuery, "tool_id", "part")
	if err != nil {
		return nil, err
	}
	var out map[string][]string
	for _, r := range rows {
		if out == nil {
			out = map[string][]string{}
		}
		out[r[0]] = append(out[r[0]], r[1])
	}
	return out, nil
}

// readSigns are the files and dependencies the tag matchers say show a tag.
func readSigns(ctx context.Context, rb port.Rulebook) ([]model.Sign, error) {
	rows, err := ask(ctx, rb, "tag_matchers", signsQuery, "dimension_id", "tag_id", "pattern", "name")
	if err != nil {
		return nil, err
	}
	var out []model.Sign
	for _, r := range rows {
		out = append(out, model.Sign{Dimension: r[0], Tag: strings.TrimPrefix(r[1], r[0]+"."), Pattern: r[2], Dependency: r[3]})
	}
	return out, nil
}

func readTested(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	versions := func(table, query, name string) ([]model.Version, error) {
		rows, err := ask(ctx, rb, table, query, name, "version")
		if err != nil {
			return nil, err
		}
		var out []model.Version
		for _, r := range rows {
			out = append(out, model.Version{Name: r[0], Version: r[1]})
		}
		return out, nil
	}
	var err error
	if id.Tested.Tools, err = versions("tested_tools", testedToolsQuery, "tool_id"); err != nil {
		return err
	}
	if id.Tested.Plugins, err = versions("tested_plugins", testedPluginsQuery, "name"); err != nil {
		return err
	}
	if id.Tested.Adapters, err = versions("tested_adapters", testedAdaptersQuery, "name"); err != nil {
		return err
	}
	rows, err := ask(ctx, rb, "tools", handPresetToolQuery, "tool_id")
	if err != nil {
		return err
	}
	for _, r := range rows {
		id.HandWrittenPresets = append(id.HandWrittenPresets, r[0])
	}
	return nil
}

// ReadSigns are the files and dependencies rb says show a tag.
func ReadSigns(ctx context.Context, rb port.Rulebook) ([]model.Sign, error) {
	return readSigns(ctx, rb)
}
