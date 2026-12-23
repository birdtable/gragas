package coreapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// What a rule command's entry records of a rule: the lifecycle fields, the
// owner among them, and the words by their digests.

const (
	ruleStoreRuleTags = "rule_tags.jsonl"
	ruleStoreTags     = "tags.jsonl"
	// ownerDimension is the dimension whose tag says who answers for a rule,
	// and ownerTag what that tag's name starts with.
	ownerDimension = format.OwnerDimension
	ownerTag       = ownerDimension + "."
)

// lifecycleOfRow is the whole lifecycle of a rule as its row and its owner
// give it.
func lifecycleOfRow(r model.StoredRule, owner string) model.Lifecycle {
	l := model.Lifecycle{Status: r.Status, Owner: owner}
	if r.ReviewBy != nil {
		l.ReviewBy = *r.ReviewBy
	}
	if r.ZeroBy != nil {
		l.ZeroBy = *r.ZeroBy
	}
	if r.ReplacedBy != nil {
		l.ReplacedBy = *r.ReplacedBy
	}
	return l
}

// changedWords are the words of a rule that moved, in the order of their names.
func changedWords(was, now model.StoredRule) []model.FieldChange {
	var out []model.FieldChange
	of := func(v string) model.Digest {
		if v == "" {
			return ""
		}
		return model.Digest(digest.Prefixed([]byte(v)))
	}
	for _, f := range []struct{ field, was, now string }{
		{"statement", was.Statement, now.Statement},
		{"strength", string(was.Strength), string(now.Strength)},
	} {
		if f.was != f.now {
			out = append(out, model.FieldChange{Field: f.field, Before: of(f.was), After: of(f.now)})
		}
	}
	return out
}

type ruleTagRow struct {
	RuleID model.RuleID `json:"rule_id"`
	TagID  string       `json:"tag_id"`
}

// tagsOf are the ids of the tags of a dimension.
func (b *ruleStoreBook) tagsOf(dimension string) (map[string]bool, error) {
	out := map[string]bool{}
	r := jsonl.NewReader(bytes.NewReader(b.files[ruleStoreTags]))
	for {
		row := map[string]any{}
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ruleStoreTags, err)
		}
		if id, ok := row["tag_id"].(string); ok && row["dimension_id"] == dimension {
			out[id] = true
		}
	}
}

// ownerOf is who answers for the rule: the name in its owner tag, "" when it
// has none, the names joined by commas when it has several.
func (b *ruleStoreBook) ownerOf(id model.RuleID) (string, error) {
	owners, err := b.tagsOf(ownerDimension)
	if err != nil {
		return "", err
	}
	var names []string
	r := jsonl.NewReader(bytes.NewReader(b.files[ruleStoreRuleTags]))
	for {
		var row ruleTagRow
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			slices.Sort(names)
			return strings.Join(names, ","), nil
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w", ruleStoreRuleTags, err)
		}
		if row.RuleID == id && owners[row.TagID] {
			names = append(names, strings.TrimPrefix(row.TagID, ownerTag))
		}
	}
}

// retag is rule_tags.jsonl with the rule's owner tags replaced by the tag of
// name, or taken away when name is "". The tag itself is a row a person writes.
func (b *ruleStoreBook) retag(id model.RuleID, name string) (model.RuleWrite, []movedLine, error) {
	owners, err := b.tagsOf(ownerDimension)
	if err != nil {
		return model.RuleWrite{}, nil, err
	}
	if name != "" && !owners[ownerTag+name] {
		return model.RuleWrite{}, nil, &model.RuleRefused{Msg: fmt.Sprintf("there is no owner tag %s%s", ownerTag, name), Hint: "add it to tags.jsonl with dimension_id owner, then run this again"}
	}
	var fresh []byte
	if name != "" {
		if fresh, err = jsonl.Marshal(ruleTagRow{id, ownerTag + name}); err != nil {
			return model.RuleWrite{}, nil, fmt.Errorf("write the owner's line: %w", err)
		}
	}
	was := b.files[ruleStoreRuleTags]
	var out []byte
	var moved []movedLine
	added := fresh
	for i, line := range bytes.SplitAfter(was, []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 {
			var row ruleTagRow
			if err := jsonl.NewReader(bytes.NewReader(line)).Next(&row); err != nil {
				return model.RuleWrite{}, nil, fmt.Errorf("%s line %d: %w", ruleStoreRuleTags, i+1, err)
			}
			if row.RuleID == id && owners[row.TagID] {
				moved = append(moved, movedLine{file: ruleStoreRuleTags, was: line})
				out, fresh = append(out, fresh...), nil // the new tag takes the old one's place
				continue
			}
		}
		out = append(out, line...)
	}
	if len(fresh) > 0 && len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	if added != nil {
		moved = append(moved, movedLine{file: ruleStoreRuleTags, is: added})
	}
	return model.RuleWrite{Path: below(b.dir, ruleStoreRuleTags), Data: append(out, fresh...), Before: digestOrNone(was)}, moved, nil
}

// editRow puts the words and dates an edit asks for on the rule's row, and
// refuses one no row can hold. The owner is not a field of the row.
func editRow(r *model.StoredRule, req *model.EditStoredRule) error {
	if req.Statement != nil {
		if strings.TrimSpace(*req.Statement) == "" || strings.ContainsAny(*req.Statement, "\r\n") {
			return &model.RuleRefused{Msg: "the statement is one sentence on one line", Hint: "give it as --statement"}
		}
		r.Statement = *req.Statement
	}
	if req.Strength != nil {
		if !validStrength(*req.Strength) {
			return &model.RuleRefused{Msg: fmt.Sprintf("the strength %q is not must, should or may", *req.Strength), Hint: "give --strength must, should or may"}
		}
		r.Strength = *req.Strength
	}
	return editDates(r, req)
}

// editDates puts the two dates an edit asks for on the rule's row.
func editDates(r *model.StoredRule, req *model.EditStoredRule) error {
	for _, d := range []struct {
		flag     string
		give, to **string
	}{{"--review-by", &req.ReviewBy, &r.ReviewBy}, {"--zero-by", &req.ZeroBy, &r.ZeroBy}} {
		if *d.give == nil {
			continue
		}
		v := **d.give
		if v == "" {
			*d.to = nil
			continue
		}
		if _, err := time.Parse(time.DateOnly, v); err != nil {
			return &model.RuleRefused{Msg: fmt.Sprintf("%q is not a day", v), Hint: "give " + d.flag + " as YYYY-MM-DD, or empty to take the date away"}
		}
		*d.to = &v
	}
	return nil
}

// shown is a plan's rows as a person is shown them, each name of the list
// hidden: each table line that moves, before and after, and the entry.
func (b *ruleStoreBook) shown(moved []movedLine, entry []byte) ([]string, error) {
	type row struct {
		file, says string
		line       []byte
	}
	var rows []row
	for _, m := range moved {
		switch {
		case m.was == nil:
			rows = append(rows, row{m.file, " adds: ", m.is})
		case m.is == nil:
			rows = append(rows, row{m.file, " takes away: ", m.was})
		default:
			rows = append(rows, row{m.file, " before: ", m.was}, row{m.file, " after:  ", m.is})
		}
	}
	rows = append(rows, row{ruleStoreHistory, " adds: ", entry})
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		// A line of the ids file is an id and no row of a table.
		line := textSaid(b.names, strings.TrimSpace(string(r.line)))
		if r.file != format.LockFile {
			var err error
			if line, err = maskRow(b.names, r.line); err != nil {
				return nil, maskErr(b.names, fmt.Errorf("show the row of %s: %w", r.file, err))
			}
		}
		out = append(out, r.file+r.says+line)
	}
	return out, nil
}

// hasPart refuses a part that none of the rulebook's part tags names.
func (b *ruleStoreBook) hasPart(part string) error {
	tags, err := b.tagsOf(format.PartDimension)
	if err != nil {
		return err
	}
	parts := slices.Sorted(maps.Keys(tags))
	if _, none := format.NoPart(model.RuleID(part), parts); !none {
		return nil
	}
	return &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("the rulebook has no part %q", part)), Hint: b.names.Mask("give --concern a part of tags.jsonl: " + sayNoLogin(strings.Join(parts, ", ")))}
}
