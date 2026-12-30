package format

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The queries that answer what a tag can be, each in the order its rows are
// read.
const (
	placesQuery     = `SELECT place_id, shape, line, CAST(example AS VARCHAR) AS example, CAST(exempts AS VARCHAR) AS exempts, CAST("one" AS VARCHAR) AS "one", CAST(own_groups AS VARCHAR) AS own_groups FROM places ORDER BY place_id`
	dimensionsQuery = `SELECT dimension_id, description, when_missing FROM dimensions ORDER BY dimension_id`
	valuesQuery     = `SELECT tag_id, dimension_id, description, name FROM tags ORDER BY position NULLS LAST, tag_id`
	impliesQuery    = `SELECT tag_id, related_tag_id FROM tag_relations ORDER BY tag_id, related_tag_id`
	ruleFileQuery   = `SELECT generate_subscripts(rule_file_dimensions, 1) AS n, unnest(rule_file_dimensions) AS dimension_id FROM rulebook ORDER BY n`
)

// structureOfTags is the layers, parts, concerns and kinds the tags give, each
// list in the vocabulary's order: a part is under the layer it implies, a
// concern under the part it alone implies and its id begins with, and a kind's
// slug is its id after "kind.". A tag with no such place is left out here; the
// bundle refuses it by name.
func structureOfTags(v model.Vocabulary) model.Structure {
	s := model.Structure{Format: model.FormatVersion}
	of := map[string][]model.VocabularyTag{}
	for _, t := range v.Tags {
		of[t.Dimension] = append(of[t.Dimension], t)
	}
	for _, l := range of["layer"] {
		layer := model.Layer{Slug: l.ID, Name: l.Title()}
		for _, p := range of["part"] {
			if slices.Contains(p.Implies, l.ID) {
				layer.Parts = append(layer.Parts, model.Part{Slug: p.ID, Name: p.Title(), Concerns: concernsOfTags(p.ID, of["concern"])})
			}
		}
		s.Layers = append(s.Layers, layer)
	}
	for _, k := range of["kind"] {
		if slug, ok := strings.CutPrefix(k.ID, "kind."); ok {
			s.Kinds = append(s.Kinds, model.ProgramKind{Slug: slug, Name: k.Title(), Description: k.Description})
		}
	}
	return s
}

func concernsOfTags(part string, concerns []model.VocabularyTag) []model.Concern {
	var out []model.Concern
	for _, c := range concerns {
		if slug, ok := strings.CutPrefix(c.ID, part+"."); ok && slices.Equal(c.Implies, []string{part}) {
			out = append(out, model.Concern{Slug: slug, Name: c.Title()})
		}
	}
	return out
}

// Implied is the tags of a loaded rulebook with what each implies, and nothing
// else of its vocabulary.
func Implied(ctx context.Context, rb port.Rulebook) (model.Vocabulary, error) {
	var v model.Vocabulary
	rows, err := ask(ctx, rb, "tags", valuesQuery, "tag_id", "dimension_id", "description", "name")
	if err != nil {
		return v, err
	}
	at := map[string]int{}
	for _, r := range rows {
		at[r[0]] = len(v.Tags)
		v.Tags = append(v.Tags, model.VocabularyTag{ID: r[0], Dimension: r[1], Description: r[2], Name: r[3]})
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
	return v, nil
}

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
	implied, err := Implied(ctx, rb)
	if err != nil {
		return v, err
	}
	v.Tags = implied.Tags
	if err := oneNameATag(v.Tags); err != nil {
		return v, err
	}
	if v.RuleFileDimensions, err = readRuleFileDimensions(ctx, rb); err != nil {
		return v, err
	}
	v.Places, err = readPlaces(ctx, rb)
	return v, err
}

// oneNameATag refuses two tags of one dimension that a pin writes the same, as
// go and language.go of language are: a pin could not say which it means.
func oneNameATag(tags []model.VocabularyTag) error {
	written := map[string]string{}
	for _, t := range tags {
		name := model.TagName(t.Dimension, t.ID)
		if first, taken := written[name]; taken {
			return fmt.Errorf("%w: the tags %q and %q are both written %s", ErrBadTables, first, t.ID, name)
		}
		written[name] = t.ID
	}
	return nil
}

func readPlaces(ctx context.Context, rb port.Rulebook) ([]model.Place, error) {
	rows, err := ask(ctx, rb, "places", placesQuery, "place_id", "shape", "line", "example", "exempts", "one", "own_groups")
	if err != nil {
		return nil, err
	}
	var out []model.Place
	for _, r := range rows {
		// the tables hold a truth as a number or as a word, by their dialect
		truth := func(cell string) bool { return cell == "true" || cell == "1" }
		out = append(out, model.Place{ID: r[0], Shape: r[1], Line: r[2], Example: r[3], Exempts: truth(r[4]), One: truth(r[5]), OwnGroups: truth(r[6])})
	}
	return out, nil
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
