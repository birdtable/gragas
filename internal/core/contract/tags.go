package contract

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// EncodeTags is the canonical bytes of the document bare tags answers with.
// Every list is there, empty where it holds nothing.
func EncodeTags(t model.TagSuggestions) ([]byte, error) {
	doc := mc.TagsDocument{
		Units: []mc.TagsDocumentUnits{}, Unseen: []mc.TagsDocumentUnseen{},
		Unread: []mc.TagsDocumentUnread{}, LeftOut: []mc.Text{}, Signs: t.Signs,
	}
	for _, u := range t.Units {
		unit := mc.TagsDocumentUnits{Dir: mc.Text(u.Dir), Suggested: []mc.TagsDocumentUnitsSuggested{}}
		for _, s := range u.Suggested {
			row := mc.TagsDocumentUnitsSuggested{Tag: mc.Text(s.Tag), File: mc.Text(s.File), Rules: s.Rules, Add: mc.TextOrEmpty(s.Add)}
			// a member with nothing to say stays out of the document
			if s.Dependency != "" {
				dependency := mc.Text(s.Dependency)
				row.Dependency = &dependency
			}
			if s.More > 0 {
				row.More = &s.More
			}
			unit.Suggested = append(unit.Suggested, row)
		}
		doc.Units = append(doc.Units, unit)
	}
	for _, g := range t.Unseen {
		doc.Unseen = append(doc.Unseen, mc.TagsDocumentUnseen{Tag: mc.Text(g.Tag), Remove: mc.TextOrEmpty(g.Remove)})
	}
	for _, u := range t.Unread {
		doc.Unread = append(doc.Unread, mc.TagsDocumentUnread{Path: mc.Text(u.Path), Why: mc.Text(u.Why)})
	}
	for _, dir := range t.LeftOut {
		doc.LeftOut = append(doc.LeftOut, mc.Text(dir))
	}
	out, err := Encode(Tags, doc)
	if err != nil {
		return nil, fmt.Errorf("encode the suggested tags: %w", err)
	}
	return out, nil
}
