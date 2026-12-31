package coreapi

import (
	"errors"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// holdChangeWords takes out of log every word a person wrote of a change: they
// are free text of a private rulebook, which may say any rule. What changed
// stays, by rule number, and two changes that then read the same are said once.
func holdChangeWords(log *model.Changelog) {
	if log == nil {
		return
	}
	for i := range log.Releases {
		said := map[model.ChangelogEntry]bool{}
		var kept []model.ChangelogEntry
		for _, e := range log.Releases[i].Entries {
			e.Sentence, e.ConsumerAction, e.Remedy, e.Diff = "", "", "", ""
			e.Entity = heldEntity(e.Entity)
			if !said[e] {
				said[e] = true
				kept = append(kept, e)
			}
		}
		log.Releases[i].Entries = kept
	}
}

// heldEntity is what a private rulebook's changelog entity may say: a rule's id,
// or one with the tool and target of a binding of it. A binding's key is left
// out whatever it is, since at the last rung it is the review question, which
// may be one word, and no entry says its rung. An entity of any other shape is
// free text of the publisher's.
func heldEntity(entity string) string {
	id, rest, bound := strings.Cut(entity, ": ")
	if !isRuleID(id) {
		return model.HeldText
	}
	if !bound {
		return id
	}
	f := strings.SplitN(rest, " ", 3)
	if len(f) == 3 && model.PlainName(f[0]) && slices.Contains(model.TargetTypes(), model.TargetType(f[1])) {
		return id + ": " + f[0] + " " + f[1]
	}
	return model.HeldText
}

// isRuleID is whether s is a rule's id, part.concern.number, with the name a
// join writes before it or without.
func isRuleID(s string) bool {
	book, local, _ := model.RuleID(s).Booked()
	parts := strings.Split(string(local), ".")
	word := func(w string) bool {
		return w != "" && strings.Trim(w, "abcdefghijklmnopqrstuvwxyz0123456789-_") == ""
	}
	return model.PlainName(book) && len(parts) == 3 && word(parts[0]) && word(parts[1]) && parts[2] != "" && strings.Trim(parts[2], "0123456789") == ""
}

// changelog is the changelog of the release to, nil when it ships none, which
// its plan says. One in a newer contract than this build reads is not ready, and
// one that is no changelog is refused: a plan made without it would leave out
// what the move asks of the project.
func (r upgradeRead) changelog(to pinnedRelease) (*model.Changelog, error) {
	if listedDigest(to.held, FolderChangelog) == "" {
		return nil, nil
	}
	data, err := listedFile(r.p.Tree, to.held, FolderChangelog, "what it asks of a project is not known")
	if err != nil {
		return nil, refusedOver(err, toType("gragas upgrade"), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	log, err := contract.ReadChangelog(data, contract.Schemas{Check: r.ask.Releases.Contracts, Files: r.p.Assets})
	if _, newer := errors.AsType[*contract.NotReady](err); newer {
		return nil, notReadyUpgrade(advise("install a gragas that reads this release "+againLine), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	if err != nil {
		return nil, refusedUpgrade(advise(r.maintainer("to mend release "+to.pin.version)), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	return &log, nil
}
