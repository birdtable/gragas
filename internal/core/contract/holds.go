package contract

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// ReadHolds reads data, a project's holds file, as ReadGrid reads a grid: a
// field the schema does not know is *Refused.
func ReadHolds(data []byte, s Schemas) (model.HoldsRecord, error) {
	var doc mc.HoldsDocument
	obj, err := readCurrent(Holds, data, s)
	if err != nil {
		return model.HoldsRecord{}, err
	}
	if err := strict(Holds, obj, &doc, s.say); err != nil {
		return model.HoldsRecord{}, err
	}
	return model.HoldsRecord{
		Format: doc.Format, Rulebook: string(doc.Pin.Rulebook), Version: string(doc.Pin.Version),
		LockDigest: string(doc.LockDigest),
		MadeOver: mapped(doc.MadeOver, func(m mc.HoldsDocumentMadeOver) model.JudgedBy {
			return model.JudgedBy{Path: string(m.Path), Digest: string(m.Digest)}
		}),
		Held: doc.Holds.Held, Half: doc.Holds.Half, Reader: doc.Holds.Reader,
		Open: mapped(doc.Holds.Open, func(o mc.HoldsDocumentHoldsOpen) model.OpenRuleRecord {
			return model.OpenRuleRecord{Rule: model.RuleID(o.Rule), Why: string(o.Why)}
		}),
		Waivers: mapped(doc.Waivers, func(w mc.HoldsDocumentWaivers) model.WaivedRule {
			return model.WaivedRule{Rule: string(w.Rule), Path: string(w.Path), Until: string(w.Until)}
		}),
		LeftOut: mapped(doc.LeftOut, func(r mc.HoldsDocumentLeftOut) model.LeftOutRule {
			return model.LeftOutRule{Rule: model.RuleID(r.Rule), Path: string(r.Path)}
		}),
		ReaderBy:       (*model.ReaderSplit)(doc.Holds.ReaderBy),
		Required:       requiredRead(doc.Holds.Required),
		OwnUnexplained: doc.OwnUnexplained,
		Suppressed:     readSuppressed(doc.Suppressed),
		Unjudged: mapped(doc.Unjudged, func(u mc.HoldsDocumentUnjudged) model.UnjudgedRulebook {
			// a count not known is 0 here, copied: nothing is decided by it
			return model.UnjudgedRulebook{Rulebook: string(u.Rulebook), As: string(u.As), Rules: *cmp.Or(u.Rules, new(0))}
		}),
		Places: mapped(doc.Places, func(p mc.HoldsDocumentPlaces) model.FilledPlace {
			return model.FilledPlace{Place: string(p.Place), Values: mapped(p.Values, func(v mc.Text) string { return string(v) })}
		}),
	}, nil
}

// requiredRead and requiredWritten are the counts of the required rules as the
// record and the document hold them, nil for nil.
func requiredRead(r *mc.HoldsDocumentHoldsRequired) *model.RequiredHolds {
	if r == nil {
		return nil
	}
	out := &model.RequiredHolds{ReaderBy: (*model.ReaderSplit)(r.ReaderBy)}
	out.CanFail, out.NoCheck, out.OnlyWarns, out.NoPlugin = r.CanFail, r.NoCheck, r.OnlyWarns, r.NoPlugin
	out.NotProven, out.Reader, out.NotHeld, out.Waived, out.NotCompared = r.NotProven, r.Reader, r.NotHeld, r.Waived, r.NotCompared
	return out
}

func requiredWritten(r *model.RequiredHolds) *mc.HoldsDocumentHoldsRequired {
	if r == nil {
		return nil
	}
	return &mc.HoldsDocumentHoldsRequired{
		CanFail: r.CanFail, NoCheck: r.NoCheck, OnlyWarns: r.OnlyWarns, NoPlugin: r.NoPlugin, NotProven: r.NotProven,
		Reader: r.Reader, ReaderBy: (*mc.HoldsDocumentHoldsRequiredReaderBy)(r.ReaderBy), NotHeld: r.NotHeld, Waived: r.Waived, NotCompared: r.NotCompared,
	}
}

// readSuppressed is the rows of s, nil where the file says they were not
// counted.
func readSuppressed(s *[]mc.HoldsDocumentSuppressed) []model.SuppressedRule {
	if s == nil {
		return nil
	}
	out := []model.SuppressedRule{}
	for _, r := range *s {
		out = append(out, model.SuppressedRule{Rule: model.RuleID(r.Rule), Count: r.Count, Uncited: r.Uncited})
	}
	return out
}

// EncodeHolds is the canonical bytes of h. Every list is written in one
// order, so the same project gives the same bytes.
func EncodeHolds(h model.HoldsRecord) ([]byte, error) {
	doc := mc.HoldsDocument{
		Format: h.Format, Pin: mc.HoldsDocumentPin{Rulebook: mc.Text(h.Rulebook), Version: mc.TextOrEmpty(h.Version)},
		LockDigest: mc.DigestOrEmpty(h.LockDigest), MadeOver: []mc.HoldsDocumentMadeOver{},
		Holds:    mc.HoldsDocumentHolds{Held: h.Held, Half: h.Half, Reader: h.Reader, Open: []mc.HoldsDocumentHoldsOpen{}},
		Waivers:  []mc.HoldsDocumentWaivers{},
		Unjudged: []mc.HoldsDocumentUnjudged{},
		LeftOut:  []mc.HoldsDocumentLeftOut{},

		OwnUnexplained: h.OwnUnexplained,
	}
	doc.Holds.ReaderBy = (*mc.HoldsDocumentHoldsReaderBy)(h.ReaderBy)
	doc.Holds.Required = requiredWritten(h.Required)
	if h.Suppressed != nil {
		rows := []mc.HoldsDocumentSuppressed{}
		for _, r := range slices.SortedFunc(slices.Values(h.Suppressed), func(a, b model.SuppressedRule) int { return cmp.Compare(a.Rule, b.Rule) }) {
			rows = append(rows, mc.HoldsDocumentSuppressed{Rule: mc.ProjectRule(r.Rule), Count: r.Count, Uncited: r.Uncited})
		}
		doc.Suppressed = &rows
	}
	for _, u := range h.Unjudged {
		row := mc.HoldsDocumentUnjudged{Rulebook: mc.Text(u.Rulebook), As: mc.HoldsDocumentUnjudgedAs(u.As)}
		if u.Rules > 0 {
			row.Rules = &u.Rules
		}
		doc.Unjudged = append(doc.Unjudged, row)
	}
	over := slices.SortedFunc(slices.Values(h.MadeOver), func(a, b model.JudgedBy) int { return cmp.Compare(a.Path, b.Path) })
	doc.MadeOver = append(doc.MadeOver, mapped(over, func(m model.JudgedBy) mc.HoldsDocumentMadeOver {
		return mc.HoldsDocumentMadeOver{Path: mc.Path(m.Path), Digest: mc.DigestOrEmpty(m.Digest)}
	})...)
	for _, o := range slices.SortedFunc(slices.Values(h.Open), func(a, b model.OpenRuleRecord) int { return cmp.Compare(a.Rule, b.Rule) }) {
		doc.Holds.Open = append(doc.Holds.Open, mc.HoldsDocumentHoldsOpen{Rule: mc.ProjectRule(o.Rule), Why: mc.Text(o.Why)})
	}
	for _, w := range slices.SortedFunc(slices.Values(h.Waivers), func(a, b model.WaivedRule) int {
		return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Until, b.Until))
	}) {
		doc.Waivers = append(doc.Waivers, mc.HoldsDocumentWaivers{Rule: mc.ProjectRule(w.Rule), Path: mc.TextOrEmpty(w.Path), Until: mc.Date(w.Until)})
	}
	for _, r := range slices.SortedFunc(slices.Values(h.LeftOut), func(a, b model.LeftOutRule) int {
		return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Path, b.Path))
	}) {
		doc.LeftOut = append(doc.LeftOut, mc.HoldsDocumentLeftOut{Rule: mc.ProjectRule(r.Rule), Path: mc.Text(r.Path)})
	}
	for _, p := range slices.SortedFunc(slices.Values(h.Places), func(a, b model.FilledPlace) int { return cmp.Compare(a.Place, b.Place) }) {
		doc.Places = append(doc.Places, mc.HoldsDocumentPlaces{Place: mc.Text(p.Place), Values: mapped(p.Values, func(v string) mc.Text { return mc.Text(v) })})
	}
	out, err := Encode(Holds, doc)
	if err != nil {
		return nil, fmt.Errorf("encode the holds file: %w", err)
	}
	return out, nil
}
