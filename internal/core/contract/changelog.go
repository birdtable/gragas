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
	obj, err := readCurrent(Changelog, data, s)
	if err != nil {
		return model.Changelog{}, err
	}
	if err := strict(Changelog, obj, &doc, s.say); err != nil {
		return model.Changelog{}, err
	}
	return model.Changelog{Rulebook: string(doc.Rulebook), Releases: mapped(doc.Releases, changelogRelease)}, nil
}

// changelogRelease is one release of a changelog document as the model holds
// it: a copy of the entries the next changelog carries forward. Of these an
// upgrade's plan decides on the version alone.
func changelogRelease(r mc.ChangelogDocumentReleases) model.ChangelogRelease {
	return model.ChangelogRelease{Version: string(r.Version), Date: string(r.Date), Note: string(r.ReleaseNote), Bump: textOf(r.Bump),
		OnTrial: mapped(r.OnTrial, func(id mc.ID) model.RuleID { return model.RuleID(id) }),
		Code: mapped(r.CheckerCode, func(c mc.CheckerCode) model.ListedChecker {
			return model.ListedChecker{
				Name: string(c.Name), Publisher: string(c.Publisher), Tool: string(c.Tool), Licence: string(c.Licence),
				Digest: string(c.Digest), TestsPresent: c.TestsPresent,
				ByReference: c.ByReference,
			}
		}),
		Entries: mapped(r.Entries, func(e mc.ChangelogEntry) model.ChangelogEntry {
			return model.ChangelogEntry{
				Release: string(e.Release), Entity: string(e.Entity), Change: model.ChangeKind(e.Change),
				Sentence: string(e.Sentence), ConsumerAction: string(e.ConsumerAction), Remedy: string(e.Remedy),
				Diff: textOf(e.Diff),
			}
		}),
	}
}
