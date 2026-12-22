package format

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The queries that answer what a tag can be, each in the order its rows are
// read.
const (
	dimensionsQuery = `SELECT dimension_id, description, when_missing FROM dimensions ORDER BY dimension_id`
	valuesQuery     = `SELECT tag_id, dimension_id, description FROM tags ORDER BY tag_id`
	impliesQuery    = `SELECT tag_id, related_tag_id FROM tag_relations ORDER BY tag_id, related_tag_id`
	ruleFileQuery   = `SELECT generate_subscripts(rule_file_dimensions, 1) AS n, unnest(rule_file_dimensions) AS dimension_id FROM rulebook ORDER BY n`
)

// readVocabulary is the dimensions, the tags with what each implies, and the
// dimensions that name a rule's file.
func readVocabulary(ctx context.Context, rb port.Rulebook) (model.Vocabulary, error) {
	var v model.Vocabulary
	rows, err := ask(ctx, rb, "dimensions", dimensionsQuery, "dimension_id", "description", "when_missing")
	if err != nil {
		return v, err
	}
	for _, r := range rows {
		v.Dimensions = append(v.Dimensions, model.Dimension{ID: r[0], Description: r[1], WhenMissing: r[2]})
	}
	rows, err = ask(ctx, rb, "tags", valuesQuery, "tag_id", "dimension_id", "description")
	if err != nil {
		return v, err
	}
	at := map[string]int{}
	for _, r := range rows {
		at[r[0]] = len(v.Tags)
		v.Tags = append(v.Tags, model.VocabularyTag{ID: r[0], Dimension: r[1], Description: r[2]})
	}
	rows, err = ask(ctx, rb, "tag_relations", impliesQuery, "tag_id", "related_tag_id")
	if err != nil {
		return v, err
	}
	for _, r := range rows {
		i, known := at[r[0]]
		if _, to := at[r[1]]; !known || !to {
			return v, fmt.Errorf("%w: tag_relations has %q imply %q, and the tags table lacks one of them", ErrBadTables, r[0], r[1])
		}
		v.Tags[i].Implies = append(v.Tags[i].Implies, r[1])
	}
	v.RuleFileDimensions, err = readRuleFileDimensions(ctx, rb)
	return v, err
}

func readRuleFileDimensions(ctx context.Context, rb port.Rulebook) ([]string, error) {
	got, err := rb.Select(ctx, ruleFileQuery)
	if err != nil {
		return nil, fmt.Errorf("reading the dimensions of a rule's file: %w", err)
	}
	if want := []string{"n", "dimension_id"}; !slices.Equal(got.Columns, want) {
		return nil, fmt.Errorf("%w: the dimensions of a rule's file answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	var out []string
	for i, r := range got.Rows {
		id, ok := r[1].(string)
		if !ok {
			return nil, fmt.Errorf("%w: the dimensions of a rule's file, row %d, is %T, want text", ErrBadTables, i+1, r[1])
		}
		out = append(out, id)
	}
	return out, nil
}
