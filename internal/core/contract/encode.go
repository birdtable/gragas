package contract

import (
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// Encode is the one encoder of every document (A20, cli.output.1): v, the
// model value of a document of kind k, in canon's Document layout, so the
// same value is always the same bytes. The contract field names the contract
// this engine writes: Encode fills it when it is empty and refuses a value
// that names another. v is the document's own generated type, or a pointer
// to one; any other value is refused.
func Encode(k Kind, v any) ([]byte, error) {
	if !k.known() {
		return nil, fmt.Errorf("%q is not a document of the contract", clip(string(k)))
	}
	tree, got := treeOf(v)
	if got != k {
		return nil, fmt.Errorf("encode a %s: the value is %s", k, describe(got))
	}
	obj, isObject := tree.(canon.Object)
	if !isObject {
		return nil, fmt.Errorf("encode the %s: the value is not a JSON object", k) // a nil pointer
	}
	cur := Current().String()
	holder := obj
	if k == SARIF {
		if _, top := obj["contract"]; top {
			return nil, fmt.Errorf("encode the %s: it names its contract at the top, where SARIF has no such member", k)
		}
		holder = propertiesOf(obj)
	}
	named, isString := holder["contract"].(canon.String)
	switch {
	case !isString || named == "":
		holder["contract"] = canon.String(cur)
	case named == canon.String(cur):
	default:
		return nil, fmt.Errorf("encode the %s: it names contract %q, and this engine writes contract %s", k, clip(string(named)), cur)
	}
	b, err := canon.Encode(obj, canon.Document)
	// Every other string had its bytes replaced on the way to the tree, so a
	// string that is not UTF-8 here is a path. Its detail names it escaped.
	if bad, ok := errors.AsType[*canon.Error](err); ok && bad.Kind == canon.BadUTF8 {
		name := strings.TrimPrefix(bad.Detail, "a string ")
		return nil, fmt.Errorf("the %s would name the file %s, which is not UTF-8; rename the file or leave it out: %w", k, name, err)
	}
	if err != nil {
		return nil, fmt.Errorf("encode the document: %w", err)
	}
	return b, nil
}

// propertiesOf is the property bag of obj, made when it has none.
func propertiesOf(obj canon.Object) canon.Object {
	p, ok := obj["properties"].(canon.Object)
	if !ok {
		p = canon.Object{}
		obj["properties"] = p
	}
	return p
}

// treeOf is v as canon's value tree, by its generated ToCanon, and the
// document v is the generated type of; "" for any other value. A nil pointer
// to a document's type is no tree.
func treeOf(v any) (canon.Value, Kind) {
	switch x := v.(type) {
	case mc.ChangelogDocument:
		return x.ToCanon(), Changelog
	case *mc.ChangelogDocument:
		return deref(x), Changelog
	case mc.SarifDocument:
		return x.ToCanon(), SARIF
	case *mc.SarifDocument:
		return deref(x), SARIF
	case mc.PlanDocument:
		return x.ToCanon(), Plan
	case *mc.PlanDocument:
		return deref(x), Plan
	case mc.ProposalDocument:
		return x.ToCanon(), Proposal
	case *mc.ProposalDocument:
		return deref(x), Proposal
	case mc.GridDocument:
		return x.ToCanon(), Grid
	case *mc.GridDocument:
		return deref(x), Grid
	case mc.RenderingManifestDocument:
		return x.ToCanon(), RenderingManifest
	case *mc.RenderingManifestDocument:
		return deref(x), RenderingManifest
	case mc.RulesDocument:
		return x.ToCanon(), Rules
	case *mc.RulesDocument:
		return deref(x), Rules
	case mc.TagsDocument:
		return x.ToCanon(), Tags
	case *mc.TagsDocument:
		return deref(x), Tags
	case mc.HoldsDocument:
		return x.ToCanon(), Holds
	case *mc.HoldsDocument:
		return deref(x), Holds
	}
	return nil, ""
}

// deref is ToCanon of *p, and no tree for a nil p.
func deref[T interface{ ToCanon() canon.Value }](p *T) canon.Value {
	if p == nil {
		return nil
	}
	return (*p).ToCanon()
}

func describe(k Kind) string {
	if k == "" {
		return "not a document of the contract"
	}
	return "a " + string(k)
}

// EncodeProposal is Encode of a proposal document (S65): the bytes propose
// prints and a rulebook's proposals file carries. Its evidence holds only a
// kind and a text, so a project's evidence has no field that names a
// project (spec 16.1).
func EncodeProposal(d mc.ProposalDocument) ([]byte, error) { return Encode(Proposal, d) }

// EncodeChangelog is Encode of the changelog document (S11, S75): one release
// after another, newest first, each with its bump, note and entries. A release
// that carries no bump writes none, which reads as null.
func EncodeChangelog(c model.Changelog) ([]byte, error) {
	doc := mc.ChangelogDocument{Rulebook: mc.Slug(c.Rulebook), Releases: []mc.ChangelogDocumentReleases{}}
	for _, r := range c.Releases {
		out := mc.ChangelogDocumentReleases{
			Version: mc.Semver(r.Version), Date: mc.Date(r.Date), ReleaseNote: mc.TextOrEmpty(r.Note),
			Entries: []mc.ChangelogEntry{},
			OnTrial: mapped(r.OnTrial, func(id model.RuleID) mc.ID { return mc.ID(id) }),
			CheckerCode: mapped(r.Code, func(c model.ListedChecker) mc.CheckerCode {
				return mc.CheckerCode{
					Name: mc.Slug(c.Name), Publisher: mc.Text(c.Publisher), Tool: mc.Text(c.Tool), Licence: mc.TextOrEmpty(c.Licence),
					Digest: mc.Digest(c.Digest), TestsPresent: c.TestsPresent, ByReference: c.ByReference,
				}
			}),
		}
		var bump *mc.Bump
		if r.Bump != "" {
			b := mc.Bump(r.Bump)
			bump = &b
		}
		out.Bump = bump
		for _, e := range r.Entries {
			x := mc.ChangelogEntry{
				Release: mc.Semver(e.Release), Entity: mc.Text(e.Entity), Change: mc.ChangelogEntryChange(e.Change),
				Bump: bump, Sentence: mc.TextOrEmpty(e.Sentence), ConsumerAction: mc.TextOrEmpty(e.ConsumerAction),
				Remedy: mc.TextOrEmpty(e.Remedy),
			}
			if r.Date != "" {
				d := mc.Date(r.Date)
				x.Date = &d
			}
			if e.Diff != "" {
				u := mc.URL(e.Diff)
				x.Diff = &u
			}
			out.Entries = append(out.Entries, x)
		}
		doc.Releases = append(doc.Releases, out)
	}
	return Encode(Changelog, doc)
}
