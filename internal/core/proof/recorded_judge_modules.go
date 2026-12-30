package proof

import (
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// moduleVersion is a Go module's version by its numbers, a pseudo-version by those it starts with, and false for a text
// that is no version.
func moduleVersion(text string) (model.ReleaseVersion, bool) {
	bare, ok := strings.CutPrefix(text, "v")
	if !ok || !model.VersionOrdered(bare) {
		return model.ReleaseVersion{}, false
	}
	v, err := model.ParseReleaseVersion(model.EngineRelease(text))
	return v, err == nil
}

// minorsBehind is how many minor versions required lies behind latest, as a record writes it, and false where their
// majors differ.
func minorsBehind(required, latest model.ReleaseVersion) (string, bool) {
	if required.Major != latest.Major {
		return "", false
	}
	return strconv.FormatUint(latest.Minor-min(required.Minor, latest.Minor), 10), true
}

// shared is the version each go.mod requires of each module of the project's shared list, by the go.mod's path and the
// digest of the module's, how many modules of the list any requires, and how many of those a replace applies to.
func (b *bench) shared() (required map[string]map[string]string, modules, replaced int64) {
	required = map[string]map[string]string{}
	seen, instead := map[string]bool{}, map[string]bool{}
	for _, m := range b.facts.Manifests {
		if m.Says.Ecosystem != model.EcosystemGo {
			continue
		}
		of := map[string]string{}
		for _, r := range m.Says.Requires {
			if b.facts.Shared.Has(r.Name) {
				of[digest.Prefixed([]byte(r.Name))] = r.Version
				seen[r.Name] = true
				if r.Replaced {
					instead[r.Name] = true
				}
			}
		}
		required[m.File.Path] = of
	}
	return required, int64(len(seen)), int64(len(instead))
}

// judgeModuleLag holds what a run says of each shared module to the go.mod that requires it. A report that has items
// and leaves such a module out is a finding, for each consumer's lag is reported; how far one lies behind is never one.
// No answer says a module's path, for it may be private.
func judgeModuleLag(b *bench) {
	if b.facts.Shared == nil {
		b.say(RecordPart{Answer: RecordRefused, Why: "the project names no shared list", Item: "module"})
		return
	}
	required, modules, replaced := b.shared()
	b.verdict.Uncompared = append(b.verdict.Uncompared,
		RecordPart{Why: "modules in the project's shared list", Item: "module", Count: int64(b.facts.Shared.Len())},
		RecordPart{Why: "modules of the list that a go.mod requires", Item: "module", Count: modules})
	if replaced > 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
			Why: "modules a replace applies to, judged by the version required and not by what is built", Item: "module", Count: replaced,
		})
	}
	b.leftOut()
	items := b.each("module")
	for _, it := range items {
		b.lag(it, required)
	}
	switch {
	case modules == 0:
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no go.mod of the project requires a module of the shared list", Item: "module"})
	case len(items) == 0:
		b.missing("module", nil, "")
	default:
		for _, m := range b.facts.Manifests {
			if n := len(required[m.File.Path]); n > 0 {
				b.say(RecordPart{
					Answer: RecordFinding, Why: "a shared module has no item", Item: "module", Count: int64(n),
					Labels: labelled("path", m.File.Path),
				})
			}
		}
	}
}

// lag holds one item to the go.mod it names, and takes its module off those that still need one.
func (b *bench) lag(it RecordItem, required map[string]map[string]string) {
	p, module := it.Values.Text("path"), it.Values.Text("module")
	at := labelled("path", p)
	version, ok := required[p][module]
	if !ok {
		b.ran(false, it, at, "no shared module its go.mod requires, or one that has an item already")
		return
	}
	delete(required[p], module)
	b.ran(it.Values.Text("required") == version, it, at, "required is not the go.mod's")
	if latest, ok := dayOf(it, "latest_date"); ok {
		if today, dated := b.began(); dated {
			b.ran(!latest.After(today), it, at, "latest_date is after the day the run began")
		}
	}
	has, isVersion := moduleVersion(it.Values.Text("required"))
	newest, isNewest := moduleVersion(it.Values.Text("latest"))
	b.ran(isVersion && isNewest, it, at, "required or latest is no version")
	if !isVersion || !isNewest {
		return
	}
	behind, comparable := minorsBehind(has, newest)
	if !comparable {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
			Why: "a major apart, so behind is not compared", Item: it.Name, Line: it.Line, Labels: at,
		})
		return
	}
	b.ran(strconv.FormatInt(whole(it, "behind"), 10) == behind, it, at, "behind is not the minors between required and latest")
}
