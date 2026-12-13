package contract

import (
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// ReadChangelog reads data, the changelog.json of a release folder, into the
// model's changelog, its releases in the order the document holds them. It is
// the inverse of EncodeChangelog and reads in the order ReadGrid does: the
// size cap, canon's decode, the contract version and its schema, then the
// decode into the model type. It ends the same ways: a changelog in a newer
// major, or in a newer minor of this major, is *NotReady naming both versions,
// and anything else wrong is *Refused. The next release's changelog is this
// one with the next release put first, so nothing in it is dropped on the way
// back in.
func ReadChangelog(data []byte, s Schemas) (model.Changelog, error) {
	var doc mc.ChangelogDocument
	obj, ver, findings, err := read(Changelog, data, s)
	cur := Current()
	switch {
	case err != nil:
		return model.Changelog{}, err
	case ver.Major == cur.Major && ver.Minor > cur.Minor:
		return model.Changelog{}, &NotReady{Kind: Changelog, Found: ver, Reads: cur}
	case len(findings) > 0:
		return model.Changelog{}, &Refused{Kind: Changelog, Why: "it fails its contract", Findings: findings}
	}
	if err := strict(Changelog, obj, &doc); err != nil {
		return model.Changelog{}, err
	}
	out := model.Changelog{Rulebook: string(doc.Rulebook)}
	for _, r := range doc.Releases {
		rel := model.ChangelogRelease{Version: string(r.Version), Date: string(r.Date), Note: string(r.ReleaseNote)}
		if r.Bump != nil {
			rel.Bump = string(*r.Bump)
		}
		for _, e := range r.Entries {
			x := model.ChangelogEntry{
				Release: string(e.Release), Entity: string(e.Entity), Change: model.ChangeKind(e.Change),
				Sentence: string(e.Sentence), ConsumerAction: string(e.ConsumerAction), Remedy: string(e.Remedy),
			}
			if e.Diff != nil {
				x.Diff = string(*e.Diff)
			}
			rel.Entries = append(rel.Entries, x)
		}
		out.Releases = append(out.Releases, rel)
	}
	return out, nil
}
