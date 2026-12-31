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
	rulebookQuery       = `SELECT kind, name, version, language, min_engine, docs_url, explorer_url, docs_profile, contribution, checker_proof, licence_rules, licence_checker_code, licence_presets, statement_words, reasoning_words, trial_releases, review_days, agents_max_file_bytes, checker_second_reviewer, decision_required, presets_in_tree, private FROM rulebook`
	ownersQuery         = `SELECT owner_id, checker_publishers FROM rulebook_owners ORDER BY owner_id`
	baseQuery           = `SELECT other_rulebook, version, source, fingerprint FROM rulebook_base ORDER BY other_rulebook`
	basesQuery          = `SELECT other_rulebook, version, fingerprint FROM rulebook_bases ORDER BY other_rulebook`
	baseLocksQuery      = `SELECT other_rulebook, unnest(lock) AS entry FROM rulebook_bases ORDER BY other_rulebook, entry`
	baseRequireQuery    = `SELECT other_rulebook, unnest(require) AS field FROM rulebook_bases ORDER BY other_rulebook, field`
	baseRulesQuery      = `SELECT other_rulebook, unnest(require_rules) AS rule_id FROM rulebook_bases ORDER BY other_rulebook, rule_id`
	baseAllowsQuery     = `SELECT other_rulebook, rule_id, project, reason, until_day, owner, approved_by, review_by FROM rulebook_base_allows ORDER BY other_rulebook, rule_id, project`
	publishersQuery     = `SELECT unnest(publishers) AS publisher FROM rulebook_base ORDER BY publisher`
	testedToolsQuery    = `SELECT tool_id, version FROM tested_tools ORDER BY tool_id`
	testedPluginsQuery  = `SELECT name, version FROM tested_plugins ORDER BY name`
	testedAdaptersQuery = `SELECT name, version FROM tested_adapters ORDER BY name`
	requireQuery        = `SELECT generate_subscripts(require, 1) AS n, unnest(require) AS field FROM rulebook ORDER BY n`
	lockQuery           = `SELECT generate_subscripts(lock, 1) AS n, unnest(lock) AS entry FROM rulebook ORDER BY n`
	allowQuery          = `SELECT rule_id, project, reason, until_day, owner, approved_by, review_by FROM rulebook_allows ORDER BY rule_id, project`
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
		[]string{"checker_second_reviewer", "decision_required", "presets_in_tree", "private"}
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
	for _, step := range []func(context.Context, port.Rulebook, *model.RulebookIdentity) error{readOwners, readBase, readTested, readRequire, readLock} {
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
		Private:       flag["private"],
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
			// left out, the key stays left out, and a rulebook that does not
			// say it is private is public
			if c == nil && (name == "presets_in_tree" || name == "private") {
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

// readRequire reads the fields the rulebook asks of a project's lines, none
// where it names none.
func readRequire(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	got, err := rb.Select(ctx, requireQuery)
	if err != nil {
		return fmt.Errorf("reading rulebook's require: %w", err)
	}
	if want := []string{"n", "field"}; !slices.Equal(got.Columns, want) {
		return fmt.Errorf("%w: rulebook's require answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	for i, r := range got.Rows {
		field, ok := r[1].(string)
		if !ok {
			return fmt.Errorf("%w: rulebook's require row %d is %T, want text", ErrBadTables, i+1, r[1])
		}
		id.Require = append(id.Require, field)
	}
	return nil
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

func readBase(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	rows, err := ask(ctx, rb, "rulebook_base", baseQuery, "other_rulebook", "version", "source", "fingerprint")
	if err != nil || len(rows) == 0 {
		return err
	}
	r := rows[0]
	if err := hiddenRow("rulebook_base", 1, r[0], r[2]); err != nil {
		return err
	}
	id.Base = &model.Base{Name: r[0], Version: r[1], Source: r[2], Fingerprint: model.Digest(r[3])}
	said, err := ask(ctx, rb, "rulebook_base", publishersQuery, "publisher")
	if err != nil {
		return err
	}
	for _, p := range said {
		id.Base.Publishers = append(id.Base.Publishers, p[0])
	}
	below, err := ask(ctx, rb, "rulebook_bases", basesQuery, "other_rulebook", "version", "fingerprint")
	if err != nil {
		return err
	}
	for i, r := range below {
		if err := hiddenRow("rulebook_bases", i+1, r[0], ""); err != nil {
			return err
		}
		id.Bases = append(id.Bases, model.Base{Name: r[0], Version: r[1], Fingerprint: model.Digest(r[2])})
	}
	return readBaseLocks(ctx, rb, id)
}

// readBaseLocks reads what each layer below the rulebook locks, allows and
// requires.
func readBaseLocks(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	of := func(name string) *model.Base {
		for i := range id.Bases {
			if id.Bases[i].Name == name {
				return &id.Bases[i]
			}
		}
		return &model.Base{}
	}
	for _, list := range []struct {
		query, column string
		into          func(*model.Base, string)
	}{
		{baseLocksQuery, "entry", func(b *model.Base, v string) { b.Lock = append(b.Lock, v) }},
		{baseRequireQuery, "field", func(b *model.Base, v string) { b.Require = append(b.Require, v) }},
		{baseRulesQuery, "rule_id", func(b *model.Base, v string) { b.RequireRules = append(b.RequireRules, v) }},
	} {
		rows, err := ask(ctx, rb, "rulebook_bases", list.query, "other_rulebook", list.column)
		if err != nil {
			return err
		}
		for _, r := range rows {
			list.into(of(r[0]), r[1])
		}
	}
	rows, err := ask(ctx, rb, "rulebook_base_allows", baseAllowsQuery, "other_rulebook", "rule_id", "project", "reason", "until_day", "owner", "approved_by", "review_by")
	if err != nil {
		return err
	}
	for _, r := range rows {
		b := of(r[0])
		b.Allow = append(b.Allow, model.Allow{Rule: r[1], Project: r[2], Reason: r[3], Until: r[4], Owner: r[5], ApprovedBy: r[6], ReviewBy: r[7]})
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

// readLock reads the rulebook's locked rules and the lines that open one.
func readLock(ctx context.Context, rb port.Rulebook, id *model.RulebookIdentity) error {
	got, err := rb.Select(ctx, lockQuery)
	if err != nil {
		return fmt.Errorf("reading rulebook's lock: %w", err)
	}
	if want := []string{"n", "entry"}; !slices.Equal(got.Columns, want) {
		return fmt.Errorf("%w: rulebook's lock answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	for i, r := range got.Rows {
		entry, ok := r[1].(string)
		if !ok {
			return fmt.Errorf("%w: rulebook's lock row %d is %T, want text", ErrBadTables, i+1, r[1])
		}
		id.Lock = append(id.Lock, entry)
	}
	rows, err := ask(ctx, rb, "rulebook_allows", allowQuery, "rule_id", "project", "reason", "until_day", "owner", "approved_by", "review_by")
	if err != nil {
		return err
	}
	for _, r := range rows {
		id.Allow = append(id.Allow, model.Allow{Rule: r[0], Project: r[1], Reason: r[2], Until: r[3], Owner: r[4], ApprovedBy: r[5], ReviewBy: r[6]})
	}
	return nil
}
