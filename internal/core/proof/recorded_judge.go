package proof

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// RecordFacts is what the project says about itself, as plain values. The caller fills them; no judge opens a file,
// asks git or reads a setting.
type RecordFacts struct {
	// Tree is HEAD's, which HoldRecorded gives; empty in an example.
	Tree string
	// Floors is the lowest version of an engine the project allows, by the engine's label.
	Floors map[string]int64
	// Minimums is the least count a store's fixture holds, by the store's label.
	Minimums map[string]int64
	// Migrations is the project's set of migrations, their digests counted from the files.
	Migrations []RecordedFile
	// Queries is the digest of the project's file for each named query.
	Queries map[string]string
	// Workload is the project's workload file; nil where it names none.
	Workload *RecordedFile
	// Changed is what git counts as changed.
	Changed []string
	// Folder is the one folder a command may write in, as the run lists its files; empty where the project names none.
	Folder string
	// Systems is what a judge of a run's steps knows of the system the run was made on. No row of the project says it.
	Systems *RunSystems
	// LongestWaitMillis is the longest a client may wait before it connects again; 0 where the project names none.
	LongestWaitMillis int64
	// RequestBudgets is the most requests each page may send; empty where the project names none.
	RequestBudgets []model.RequestBudget
	// Design is the project's list of the design's parts; nil where it names none.
	Design *RecordedFile
	// Source, DaysOld and Factors are what the project asks of the figures of a page's speed: whose they are, how old
	// their data may be, and for which form factors.
	Source  string
	DaysOld int64
	Factors []string
	// Manifests is every manifest of the project, and Private the names no run asks a public host for, nil where the
	// project has no such list. Shared is the modules the project shares with others, nil where it names none.
	Manifests []RecordedManifest
	// Forbidden is the packages the own build of one part may not link, nil where the project names none.
	Forbidden *ModuleList
	Private   *ModuleList
	Shared    *ModuleList
	// Files is each file of the project that the record names a digest of (Record.CitedPaths), counted from the files.
	Files []RecordedFile
	// TooLarge says that the files the record names have over MaxCitedTotal bytes together, so that none was read.
	TooLarge bool
	// Neighbours is the name each manifest of the repository outside the project gives itself.
	Neighbours []OwnName
	// LeftOut is how many manifests are in neither list, for the folder they lie under.
	LeftOut int64
}

// MaxCitedTotal is the most bytes the files a record names have together.
const MaxCitedTotal = 64 << 20

// CitedTooLarge is whether files of sum bytes together are over MaxCitedTotal.
func CitedTooLarge(sum int64) bool { return sum > MaxCitedTotal }

// RecordedFile is a tracked file of the project. Digest is written as the record writes one, "sha256:<hex>".
type RecordedFile struct{ Path, Digest string }

// RecordAnswer is what a judge says. The answers are ordered: the answer for a rule is the greatest of its parts.
type RecordAnswer int

const (
	// RecordUnjudged is the zero value: nothing was judged. No judge answers it, and a caller has to read it as
	// refused.
	RecordUnjudged RecordAnswer = iota
	// RecordNothingFound is the answer of a record whose items all show their run and no fault.
	RecordNothingFound
	// RecordNotChecked is the answer where the record cannot show the rule: an item it needs is not there, it is of
	// another kind, or its engine is one the project names no floor for.
	RecordNotChecked
	// RecordFinding is the answer where the thing ran and shows the fault.
	RecordFinding
	// RecordRefused is the answer where the record does not show that the thing ran, or does not call itself passed.
	RecordRefused
)

// RecordLabel is a text out of the record or the project's line, under the form's own key for it, for a caller
// that says it through the masks.
type RecordLabel struct{ Key, Text string }

// RecordPart is one thing a judge has to say. Why holds words of the form alone.
type RecordPart struct {
	Answer RecordAnswer
	Why    string
	Item   string
	// Line is the record's line, 0 where an item is missing.
	Line   int
	Count  int64
	Labels []RecordLabel
}

// RecordVerdict is the answer of one judge over one record.
type RecordVerdict struct {
	Answer RecordAnswer
	Parts  []RecordPart
	// Own is each value that was taken on the run's own word, since the project names none.
	Own []RecordPart
	// Uncompared is said beside the answer and is no finding.
	Uncompared []RecordPart
}

// RecordedJudge is one row of the table: a judge's name and the items it needs. One that needs none reads no record,
// but the commands of the run itself.
type RecordedJudge struct {
	Name  string
	Needs []string
	judge func(*bench)
}

// RecordedJudges is every judge there is, a closed list.
func RecordedJudges() []RecordedJudge {
	all := append([]RecordedJudge{
		{"schema", []string{"empty", "migration", "replayed", "query"}, judgeSchema},
		{"atomic-write", []string{"contents", "crash", "failure", "race"}, judgeAtomicWrite},
		{"open-place", []string{"open"}, judgeOpenPlace},
		{"compare-write", []string{"seeded", "fresh", "stale", "missing"}, judgeCompareWrite},
		{"migration-lock", []string{"session", "blocked", "retried"}, judgeMigrationLock},
		{"store-port", []string{"engine", "writers", "retry", "order", "time", "width"}, judgeStorePort},
		{"crash-restart", []string{"workload", "kill", "planted-fault"}, judgeCrashRestart},
		{"restore", []string{"source", "restored"}, judgeRestore},
		{"origin-writes", []string{"probe"}, judgeOriginWrites},
		{"twice-delivered", []string{"before", "first", "second"}, judgeTwiceDelivered},
		{"selection", []string{"selection", "planted"}, judgeSelection},
		{"mistyped-next", []string{commandItem}, judgeMistypedNext},
		{"bare-help", []string{commandItem}, judgeBareHelp},
		{"banner-once", []string{commandItem}, judgeBannerOnce},
		{"narrow-lines", []string{commandItem}, judgeNarrowLines},
		{"help-pointer", []string{commandItem}, judgeHelpPointer},
		{"color-switches", []string{commandItem}, judgeColorSwitches},
		{"pager-fails", []string{commandItem}, judgePagerFails},
		{"no-color-words", []string{commandItem}, judgeNoColorWords},
		{"color-depth", []string{commandItem}, judgeColorDepth},
		{"line-width", []string{commandItem}, judgeLineWidth},
		{"ci-still", []string{commandItem}, judgeCIStill},
		{"piped-no-question", []string{commandItem}, judgePipedNoQuestion},
		{"stream-apart", []string{commandItem}, judgeStreamApart},
		{"accessible-still", []string{commandItem}, judgeAccessibleStill},
		{"piped-still", []string{commandItem}, judgePipedStill},
		{"error-streams", []string{commandItem}, judgeErrorStreams},
		{"usage-exits", []string{commandItem}, judgeUsageExits},
		{"version-agrees", []string{commandItem}, judgeVersionAgrees},
		{"drawn-line", []string{commandItem}, judgeDrawnLine},
		{"json-object", []string{commandItem}, judgeJSONObject},
	}, browserJudges()...)
	all = append(all, supplyJudges()...)
	all = append(all, selectJudges()...)
	all = append(all, contractJudges()...)
	all = append(all, mustJudges()...)
	all = append(all, liveJudges()...)
	all = append(all, daemonJudges()...)
	all = append(all, serviceJudges()...)
	all = append(all, engineJudges()...)
	all = append(all, shownJudges()...)
	all = append(all, faultJudges()...)
	all = append(all, answerJudges()...)
	all = append(all, plantedJudges()...)
	all = append(all, refusedJudges()...)
	all = append(all, slices.Concat(landJudges(), workJudges(), provenJudges(), landedJudges())...)
	all = append(all, slices.Concat(changedJudges(), measuredJudges(), corpusJudges())...)
	all = append(all, slices.Concat(ownJudges(), boundJudges(), agentJudges(), wordJudges(), pageJudges())...)
	for _, j := range stepJudges() {
		all = append(all, RecordedJudge{Name: j.name})
	}
	return all
}

// JudgeRecorded holds the record against the judge of that name; false where none of that name reads a record.
func JudgeRecorded(judge string, r *Record, facts RecordFacts) (RecordVerdict, bool) {
	all := RecordedJudges()
	at := slices.IndexFunc(all, func(j RecordedJudge) bool { return j.Name == judge })
	if at < 0 || all[at].judge == nil {
		return RecordVerdict{}, false
	}
	b := &bench{record: r, facts: facts, verdict: RecordVerdict{Answer: RecordNothingFound}}
	switch kinds := kindsRead(judge); {
	case !slices.Contains(kinds, r.Kind):
		b.say(RecordPart{
			Answer: RecordNotChecked, Why: "a record of another kind than " + strings.Join(kinds, " or ") + " is not judged", Line: 1,
		})
	case r.Result != "pass":
		b.say(RecordPart{Answer: RecordRefused, Why: "the run does not call itself passed", Line: 1})
	default:
		all[at].judge(b)
	}
	return b.verdict, true
}

// bench is what a judge works on: the record, the facts and the verdict so far.
type bench struct {
	record  *Record
	facts   RecordFacts
	verdict RecordVerdict
	// taken is the words of each output that a judge has asked for.
	taken map[string]map[string]bool
}

func (b *bench) say(p RecordPart) {
	b.verdict.Answer = max(b.verdict.Answer, p.Answer)
	b.verdict.Parts = append(b.verdict.Parts, p)
}

// each is every item of a name, in the record's order.
func (b *bench) each(name string) []RecordItem {
	var out []RecordItem
	for _, it := range b.record.Items {
		if it.Name == name {
			out = append(out, it)
		}
	}
	return out
}

// held is the item of a name that a record holds once, and says nothing where it is not there.
func (b *bench) held(name string) (RecordItem, bool) {
	all := b.each(name)
	if len(all) == 0 {
		return RecordItem{}, false
	}
	return all[0], true
}

// one is the item of a name that a record holds once. Where it is not there, the rule is not checked.
func (b *bench) one(name string) (RecordItem, bool) {
	it, ok := b.held(name)
	if !ok {
		b.missing(name, nil, "")
	}
	return it, ok
}

// labelled is one label out of the record.
func labelled(key, text string) []RecordLabel { return []RecordLabel{{key, text}} }

// missing says a needed item that is not there; which is a word of the form that says which one, or empty.
func (b *bench) missing(item string, labels []RecordLabel, which string) {
	why := "a needed item is missing"
	if which != "" {
		why += ": " + which
	}
	b.say(RecordPart{Answer: RecordNotChecked, Why: why, Item: item, Labels: labels})
}

// ran refuses an item that does not show that the thing ran.
func (b *bench) ran(holds bool, it RecordItem, labels []RecordLabel, why string) {
	if !holds {
		b.say(RecordPart{Answer: RecordRefused, Why: why, Item: it.Name, Line: it.Line, Labels: labels})
	}
}

// finds says the fault an item shows.
func (b *bench) finds(fault bool, it RecordItem, labels []RecordLabel, why string, count int64) {
	if fault {
		b.say(RecordPart{Answer: RecordFinding, Why: why, Item: it.Name, Line: it.Line, Count: count, Labels: labels})
	}
}

// group is the items of one label, by the item's name.
type group struct {
	labels []RecordLabel
	items  map[string]RecordItem
}

// groups gathers the items of names by the value of key, in the record's order, and says of each group what it lacks.
func (b *bench) groups(key string, names ...string) []group {
	var out []group
	for _, it := range b.record.Items {
		if !slices.Contains(names, it.Name) {
			continue
		}
		label := it.Values.Text(key)
		at := slices.IndexFunc(out, func(g group) bool { return g.labels[0].Text == label })
		if at < 0 {
			at = len(out)
			out = append(out, group{labels: labelled(key, label), items: map[string]RecordItem{}})
		}
		out[at].items[it.Name] = it
	}
	if len(out) == 0 {
		b.missing(names[0], nil, "")
	}
	for _, g := range out {
		for _, name := range names {
			if _, ok := g.items[name]; !ok {
				b.missing(name, g.labels, "")
			}
		}
	}
	return out
}

func whole(it RecordItem, key string) int64 { n, _ := it.Values.Whole(key); return n }

func yes(it RecordItem, key string) bool { v, _ := it.Values.Flag(key); return v }

// own says that a value was taken from the item, since the project names none.
func (b *bench) own(it RecordItem, labels []RecordLabel, what string) {
	b.verdict.Own = append(b.verdict.Own, RecordPart{Why: what, Item: it.Name, Line: it.Line, Labels: labels})
}

// bound is the project's value of a label where it names one, and else the item's own.
func (b *bench) bound(named map[string]int64, it RecordItem, labels []RecordLabel, key string) int64 {
	if n, ok := named[labels[0].Text]; ok {
		return n
	}
	b.own(it, labels, key)
	return whole(it, key)
}
