package coreapi

// The release switched to, and what judges it.

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
)

// switchedTo is the target the reading's pin names, held to hash, with the yes
// to its checks. Its source is asked first what it lists and withdraws, and
// before that a hash that holds nothing is refused.
func (r upgradeRead) switchedTo(ctx context.Context, hash string) (upgradeGot, error) {
	to := pinned{role: "target", rulebook: r.l.Pin.Rulebook, version: r.l.Pin.Version, source: r.l.Pin.Source,
		hash: hash, field: "the switch's content hash", engine: &r.ask.Engine, say: r.say, marked: r.l.Pin.Private}
	if refused := to.formRefused(""); refused != nil {
		return upgradeGot{}, heldOr(refused, to)
	}
	src, err := r.source(ctx)
	if err != nil {
		return upgradeGot{}, err
	}
	other := advise("name another release to switch to")
	if w, out := release.Listed(src.list, to.version); out {
		return upgradeGot{}, refusedUpgrade(other, "%s", withdrawnTarget(to.version, w.Date, "the one the switch names", r.said.say(w.Reason)))
	}
	if !slices.Contains(src.versions, to.version) {
		return upgradeGot{}, refusedUpgrade(other, "the source of %s lists no release %s", to.rulebook, to.version)
	}
	got, err := r.fetched(ctx, to, holdHint(to), readPinned)
	if err != nil {
		return upgradeGot{}, err
	}
	if err := heldAs(got.book().Identity.Name, to); err != nil {
		return upgradeGot{}, err
	}
	// one of several rulebooks judges the project with the others, once joined
	if r.several == nil {
		if err := r.judgedBy(got); err != nil {
			return upgradeGot{}, err
		}
	}
	code, err := answerCode(to.rulebook, to.version, project.CodeAsk{Given: r.publishers, Code: codeOf(got.code)}, r.say)
	return upgradeGot{code: code, src: src, to: got, one: got}, err
}

// judgedBy is nil when the target to can judge the project, as check asks it of
// the rulebook a pin names, and a stop that is not ready otherwise.
func (r upgradeRead) judgedBy(to pinnedRelease) error {
	l, what := r.l, "release "+to.pin.version+" of "+to.pin.rulebook
	l.Tried = what
	err := bookReady(BookReport{Book: to.book(), say: r.say}, l)
	if err == nil {
		return nil
	}
	way := r.maintainer("to mend release " + to.pin.version)
	if len(partsLacking(to.book(), l.Pin.Parts()))+len(kindsLacking(to.book(), l.Pin.Kinds()))+len(tagsLacking(to.book(), l.Pin.Tags)) > 0 {
		way = "name in " + l.PinPath + " only parts, kinds and tags both rulebooks have, " + r.again()
	}
	return notReadyUpgrade(advise(way), "%s cannot judge the project: %v", what, err)
}

// judgedJoined is judgedBy of the releases of a pin of several joined, for the
// pin as the switch names it.
func (r upgradeRead) judgedJoined(to pinnedRelease) error {
	whole := r.several.whole
	r.l.Pin, r.l.Packages = pinWith(whole.Pin, r.several.at, r.moved()), whole.Packages
	return r.judgedBy(to)
}
