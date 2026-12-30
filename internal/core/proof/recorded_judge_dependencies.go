package proof

import (
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/model"
)

// OwnName is the name a go.mod or a package.json gives itself, empty where it gives none.
type OwnName struct {
	Ecosystem model.Ecosystem
	Name      string
}

// RecordedManifest is one go.mod or package.json of the project, as git holds it at HEAD.
type RecordedManifest struct {
	File RecordedFile
	Says model.DependencyManifest
}

// The age past which nothing new of a dependency is a finding, in months.
const (
	goMonths  = 24
	npmMonths = 12
)

// monthsBack is the day n months before another; where that month lacks the day, its last one.
func monthsBack(day time.Time, n int) time.Time {
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -n, 0)
	last := first.AddDate(0, 1, -1)
	return first.AddDate(0, 0, min(day.Day(), last.Day())-1)
}

// fetchedName is the name a run asks the public hosts for.
func fetchedName(r model.Requirement) string {
	if r.InPlace != "" {
		return r.InPlace
	}
	return r.Name
}

// private is whether the project's list passes over the requirement: a replaced module by either name, a package by
// the one that is fetched, for its alias is a word of the project's.
func (b *bench) private(m RecordedManifest, r model.Requirement) bool {
	return b.facts.Private.Under(fetchedName(r)) || m.Says.Ecosystem == model.EcosystemGo && b.facts.Private.Under(r.Name)
}

// anothers is whether another manifest of the same ecosystem gives itself the name, one of the project's or a
// neighbour's. A run asks no public host for such a name, as it can be private.
func (b *bench) anothers(m RecordedManifest, name string) bool {
	return slices.Contains(b.facts.Neighbours, OwnName{m.Says.Ecosystem, name}) || slices.ContainsFunc(b.facts.Manifests, func(o RecordedManifest) bool {
		return o.File.Path != m.File.Path && o.Says.Ecosystem == m.Says.Ecosystem && o.Says.Name == name
	})
}

// passedOver is how many direct dependencies of the project's manifests no run has an item for, by why: their names are
// private, another manifest gives itself the name, they lie in the project, or an address brings them.
type passedOver struct{ private, own, near, address int64 }

// asked is the names of a manifest's direct dependencies that a run has an item for. It adds to over each it passes
// over, one that stands in several tables once. A private module that another replaces says nothing of that other's own
// row: it is asked after wherever it stands.
func (b *bench) asked(m RecordedManifest, over *passedOver) map[string]bool {
	type row struct {
		name, inPlace string
		from          model.RequirementSource
	}
	names, seen := map[string]bool{}, map[row]bool{}
	for _, r := range m.Says.Requires {
		this := row{r.Name, r.InPlace, r.From}
		if r.Indirect || seen[this] {
			continue
		}
		seen[this] = true
		name := fetchedName(r)
		switch r.From {
		case model.FromFolder, model.FromWorkspace:
			over.near++
		case model.FromAddress:
			over.address++
		case model.FromRegistry:
			switch {
			case b.private(m, r):
				over.private++
			case b.anothers(m, name):
				over.own++
			default:
				names[name] = true
			}
		}
	}
	return names
}

// manifestAt is the project's manifest at a path, and false where HEAD has none there.
func (b *bench) manifestAt(p string) (RecordedManifest, bool) {
	at := slices.IndexFunc(b.facts.Manifests, func(m RecordedManifest) bool { return m.File.Path == p })
	if at < 0 {
		return RecordedManifest{}, false
	}
	return b.facts.Manifests[at], true
}

// manifests holds the record's manifests to the project's: the same files, each as git holds it.
func (b *bench) manifests(items []RecordItem) {
	seen := map[string]bool{}
	for _, it := range items {
		p := it.Values.Text("path")
		seen[p] = true
		m, ok := b.manifestAt(p)
		b.ran(ok, it, labelled("path", p), "no manifest of the project")
		b.ran(!ok || it.Values.Text("file") == m.File.Digest, it, labelled("path", p), "not the file git holds")
	}
	for _, m := range b.facts.Manifests {
		if !seen[m.File.Path] {
			b.say(RecordPart{Answer: RecordRefused, Why: "a manifest has no item", Item: "manifest", Labels: labelled("path", m.File.Path)})
		}
	}
}

// beside says a number beside the answer, and nothing where it is 0.
func (b *bench) beside(why string, n int64) {
	if n > 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{Why: why, Item: "dependency", Count: n})
	}
}

// leftOut says how many manifests no run is held to for the folder they lie under, and never where.
func (b *bench) leftOut() {
	if n := b.facts.LeftOut; n > 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
			Why: "passed over, for they lie under a folder named testdata, vendor or node_modules", Item: "manifest", Count: n,
		})
	}
}

// judgeDependencyHealth holds each direct dependency of the project's manifests to what a run fetched of it: that it is
// not archived, and that something of it is new enough. No refusal says a dependency's name.
func judgeDependencyHealth(b *bench) {
	manifests, items := b.each("manifest"), b.each("dependency")
	if len(manifests)+len(items) == 0 {
		b.missing("manifest", nil, "")
		return
	}
	b.manifests(manifests)
	asked := map[string]map[string]bool{}
	var over passedOver
	for _, m := range b.facts.Manifests {
		asked[m.File.Path] = b.asked(m, &over)
	}
	today, dated := b.began()
	for _, it := range items {
		p, name := it.Values.Text("path"), it.Values.Text("name")
		at := labelled("path", p)
		m, ok := b.manifestAt(p)
		switch {
		case !ok:
			b.ran(false, it, at, "no manifest of the project")
			continue
		case (it.Values.Text("ecosystem") == "go") != (m.Says.Ecosystem == model.EcosystemGo):
			b.ran(false, it, at, "not the ecosystem of its manifest")
			continue
		case b.facts.Private.Under(name):
			b.ran(false, it, at, "a name the project calls private")
			continue
		case !asked[p][name]:
			b.ran(false, it, at, "no dependency its manifest has a run ask after, or one that has an item already")
			continue
		}
		delete(asked[p], name)
		if dated {
			b.alive(it, at, today)
		}
	}
	for _, m := range b.facts.Manifests {
		if n := len(asked[m.File.Path]); n > 0 {
			b.say(RecordPart{
				Answer: RecordRefused, Why: "a dependency has no item", Item: "dependency", Count: int64(n),
				Labels: labelled("path", m.File.Path),
			})
		}
	}
	if b.facts.Private == nil {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{Why: "the project names no private list", Item: "dependency"})
	}
	b.beside("passed over, for the project calls their names private", over.private)
	b.beside("passed over, for another manifest of the repository has their name", over.own)
	b.beside("passed over, for they lie in the project's own folders", over.near)
	b.beside("passed over, for an address brings them and no registry", over.address)
	b.leftOut()
}

// alive holds one dependency to its age on the day the run began.
func (b *bench) alive(it RecordItem, at []RecordLabel, today time.Time) {
	released, isReleased := dayOf(it, "released")
	pushed, isPushed := dayOf(it, "pushed")
	b.ran(!released.After(today), it, at, "released is after the day the run began")
	b.ran(!pushed.After(today), it, at, "pushed is after the day the run began")
	if it.Values.Text("ecosystem") != "go" {
		b.ran(isReleased, it, at, "no day of a release")
		b.finds(isReleased && released.Before(monthsBack(today, npmMonths)), it, at, "no release in 12 months", 0)
		return
	}
	b.finds(yes(it, "archived"), it, at, "archived", 0)
	b.ran(isReleased || isPushed, it, at, "no day of a release and none of a push")
	oldest := monthsBack(today, goMonths)
	fresh := isReleased && !released.Before(oldest) || isPushed && !pushed.Before(oldest)
	b.finds((isReleased || isPushed) && !fresh, it, at, "no release and no push in 24 months", 0)
}
