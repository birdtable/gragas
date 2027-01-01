package coreapi

import (
	"context"
	"fmt"
	"io/fs"
	"reflect"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ListsAt is a report whose upstream lists lie at the paths given, for the test
// of where preset may write.
func ListsAt(paths ...string) PresetReport {
	var rep PresetReport
	for _, at := range paths {
		rep.lists = append(rep.lists, PresetFile{Tool: "lint-a", Path: at, Data: []byte("{}\n")})
	}
	return rep
}

// MaxRead is the most a repository run reads of one tracked file, for the
// tests of the capped read.
const MaxRead = maxRead

// MaxPackageFile is the longest package.json prove reads.
const MaxPackageFile = maxPackageFile

// RuleMapCompare is ruleMapCompare for the golden of the fixture's map; no
// operation publishes a map yet, and none carries a domain's type.
func RuleMapCompare(rank func(tool string) link.Rank) release.Compare {
	return ruleMapCompare(rank)
}

// LiveRowsAt is the per-file lookup of the exemptions file's live rows, which
// gragas check's os-files reader waives by.
func LiveRowsAt(src fs.ReadFileFS, today string) func(rule, file string) (string, bool) {
	return liveRowsNamed(src, today)
}

// LiveRowsOfFolder is the lookup of the rows that clear a folder a config
// leaves out.
func LiveRowsOfFolder(src fs.ReadFileFS, today string) func(rule, folder string) (string, bool) {
	return liveRowsOfFolder(src, today)
}

// PartsIn is the part names of a parts file's text, for the test of its separators.
func PartsIn(raw string) []string { return partsIn(raw) }

// ReadFSOf is src as the repository checks of the project check are handed
// it (check_project_repo.go): the view wrapped in readFS.
func ReadFSOf(src fs.FS) fs.ReadFileFS { return readFS{src} }

// PluginAuditEntries is the check's audit.Entries over a, for the tests of the
// plugin read.
func PluginAuditEntries(a AuditPlugins, tested *model.Tested) audit.Entries {
	return a.entries(tested, nil)
}

// ReadRevTree reads each of paths, in order, through the Tree of root at rev
// that the guard judges a commit by, for the test of how it reads the history.
func ReadRevTree(ctx context.Context, tree port.Tree, h port.History, root model.Root, rev string, paths []string) ([][]byte, error) {
	t, err := newRevTree(ctx, tree, h, root, rev, false)
	if err != nil {
		return nil, err
	}
	out := make([][]byte, 0, len(paths))
	for _, p := range paths {
		b, err := t.Read(root, p)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// RowsAt is the rows an explain of a path asks, from the working folder here
// below root, over rows, for the tests of the path's reading.
func RowsAt(p port.Ports, root model.Root, here string, parts []string, rows []project.IndexRow, asked string) ([]project.IndexRow, bool, error) {
	r := &projectRead{p: p, l: project.Loaded{Root: root, PinPath: ".gragas/pin.json", Pin: model.Pin{Tags: model.DeclaredTags(parts, nil)}}, here: here, idx: project.Index{Rows: rows},
		ask: ProjectAsk{Files: ProjectNames{Manifest: ".gragas/manifest.json"}}}
	return r.rowsAt(context.Background(), asked)
}

// NoProjectAt is what an explain of the path asked, from the root, says of a
// folder above it whose pin makes no project.
func NoProjectAt(p port.Ports, root model.Root, asked string) (string, error) {
	r := &projectRead{p: p, l: project.Loaded{Root: root, PinPath: ".gragas/pin.json"}, ask: ProjectAsk{Files: ProjectNames{Manifest: "gragas.package.yaml"}}}
	_, _, err := r.rowsAt(context.Background(), asked)
	return r.noProject, err
}

// PluginsInstalled is the key part a config set takes from the plugins
// installed under a's root.
func PluginsInstalled(ctx context.Context, a AuditPlugins) (string, error) { return a.installed(ctx) }

// RevTreeOver is the Tree of root at rev that a replay is handed, over tree,
// for the tests of what it answers itself and what it passes to tree.
func RevTreeOver(ctx context.Context, tree port.Tree, h port.History, root model.Root, rev string) (port.Tree, error) {
	return newRevTree(ctx, tree, h, root, rev, false)
}

// ErrNotAtRev is what a rev tree's root refuses a call it has no answer to
// with: a host path's place in it, a root below it, its walk as an fs.FS.
var ErrNotAtRev = errNotAtRev

// RuleByDigest is ruleByDigest, for the test of which finding takes which rule.
func RuleByDigest(found []model.GateFinding, rules map[string]string) { ruleByDigest(found, rules) }

// HeldToLock is the check AtLock makes of a cached release against lock's
// file digests, for the tests of what it refuses.
func HeldToLock(tree port.Tree, lock *model.LockRecord, book model.Root, sum model.TreeSum) error {
	return heldToLock(tree, lock)(book, sum)
}

// BookAtLock is the book explain and tools read for l, for the tests of where
// a release pin's book comes from.
func BookAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.Book, error) {
	return bookAtLock(ctx, p, l, ask)
}

// TowardBooks are the rulebooks the book's rule maps are made toward, for the
// tests of what it reads and refuses.
func TowardBooks(ctx context.Context, p port.Ports, rs Releases, b model.Book) ([]release.Toward, error) {
	return towardBooks(ctx, p, rs, b, nil)
}

// SuppressionLines is the suppression section of waive's plan, for the test
// of each tool's comment.
func SuppressionLines(ctx context.Context, plugins port.Plugins, root model.Root, g project.Waived) ([]string, error) {
	return SuppressionSaid(ctx, plugins, root, g, asIs)
}

// SuppressionSaid is SuppressionLines as say has them.
func SuppressionSaid(ctx context.Context, plugins port.Plugins, root model.Root, g project.Waived, say func(string) string) ([]string, error) {
	lines, err := suppressionLines(ctx, plugins, root, g, nil, say)
	return eachSaid(lines, say), err
}

// PathRules is the answer of an explain of a path from the rows that apply.
func PathRules(rows []project.IndexRow) []model.PathRule { return pathRules(rows) }

// PresetFolderOf is the preset files of a release folder of b, for the test
// that they are the ones its check judged.
func PresetFolderOf(ctx context.Context, p port.Ports, root model.Root, b model.Bundle) ([]model.File, error) {
	rep, err := LoadBook(ctx, p, root)
	if err != nil {
		return nil, err
	}
	files, _, err := presetFolder(ctx, p, root, b.Book, b.Chain, rep.Checkers)
	return files, err
}

// ProjectBook is the book check and status hold the project l to.
func ProjectBook(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (BookReport, error) {
	rep, _, err := projectBook(ctx, p, l, ask)
	return rep, err
}

// HeldRelease is the held copy of the release l pins.
func HeldRelease(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (release.Fetched, error) {
	got, _, err := releaseAtLock(ctx, p, l, ask)
	return got.held, err
}

// ReleaseGrid is the proof grid of a held release, and whether it holds one.
func ReleaseGrid(tree port.Tree, got release.Fetched, decode proof.Decode) (model.ProofGrid, bool, error) {
	return releaseGrid(tree, got, decode)
}

// Told is what a release of b is listed with and not refused over.
func Told(b model.Bundle) []string { return told(b, proofAge{}, release.Bumped{}, nil) }

// NoteSaid is a ready note of a plan as say lets it be said.
func NoteSaid(note string, say func(string) string) string { return byWords([]string{note})[0](say) }

// SaidLine is a line of a file as say lets it be said, cut and quoted.
func SaidLine(line string, say func(string) string) string { return saidLine(line, say) }

// NestedNamedAt is what an explain of the path asked, from the root, says with
// the names list at names.
func NestedNamedAt(p port.Ports, root model.Root, names, asked string) error {
	r := &projectRead{p: p, l: project.Loaded{Root: root, PinPath: ".gragas/pin.json"}, ask: ProjectAsk{Files: ProjectNames{Manifest: "gragas.package.yaml"}, NamesFile: names}}
	_, _, err := r.rowsAt(context.Background(), asked)
	return err
}

// ReadPinnedParent reads the parent release of version at from, from the cache
// folder alone, held to hash.
func ReadPinnedParent(ctx context.Context, p port.Ports, cache, from, version, hash string) error {
	_, err := readPinned(ctx, p, Releases{Cache: cache}, pinned{role: "parent", rulebook: "example", version: version, source: from, hash: hash, field: "content_hash"})
	return err
}

// ReadPinnedAnswer is what readPinned answers beside its error for the project
// pin of version at from, held to hash and fetched into cache: the release it
// holds, and whether every other field is empty.
func ReadPinnedAnswer(ctx context.Context, p port.Ports, cache string, pin model.Pin, hash string) (held release.Fetched, bare bool, err error) {
	got, err := readPinned(ctx, p, Releases{Cache: cache, Fetch: true}, sourceOf(pin, hash, contentHashFlag))
	held = got.held
	got.held = release.Fetched{}
	return held, reflect.ValueOf(got).IsZero(), err
}

// StatHeld asks for at of the release at root as a reader of a pinned release
// does, held to sum.
func StatHeld(tree port.Tree, root model.Root, sum map[string]string, at string) error {
	_, err := (&heldTree{Tree: tree, root: root, sum: sum}).Stat(root, at)
	return err
}

// ReadHeld reads at of the release at root as StatHeld asks for it, by a read
// of no more than limit bytes.
func ReadHeld(tree port.Tree, root model.Root, sum map[string]string, at string, limit int64) error {
	_, err := (&heldTree{Tree: tree, root: root, sum: sum}).ReadWithin(root, at, limit, port.AnyName)
	return err
}

// BookTrials is bookTrials, the count a query answers.
func BookTrials(ctx context.Context, p port.Ports, root model.Root, dir string, book model.Book) (model.Trials, error) {
	return bookTrials(ctx, p, root, dir, book)
}

// ExplainedSaid is the reason and the exceptions explain says of the entries at
// key, observed with reason, masked by names and with every tracked file known.
func ExplainedSaid(names *format.Names, reason, key string, tracked []string, entries []plugin.Entry) (string, []string) {
	r := &projectRead{names: names}
	seen := model.ObservedEntry{Reason: reason}
	r.sayMasked(&seen, audit.TrackedFiles{Known: true, Paths: tracked}, "", key, entries, nil)
	return seen.Reason, seen.Except
}

// MaskCall is maskCall.
func MaskCall(names *format.Names, err error) error { return maskCall(names, err) }

// WeighSaid is what weigh says of e against b.
func WeighSaid(book model.Book, show func(string) string, b audit.Binding, e plugin.Entry) string {
	said, _ := weigh(book, show, everyRule)(b, e)
	return said
}

// ChosenPlugins is chosenPlugins, for the tests of package coreapi_test.
func ChosenPlugins(ctx context.Context, p port.Plugins, root model.Root, tested *model.Tested) (map[string]port.Plugin, error) {
	return chosenPlugins(ctx, p, root, tested)
}

// UpgradeLines is upgradeLines as the plan holds them, for the tests of package
// coreapi_test.
func UpgradeLines(u plugins.UpgradePlan) ([]string, error) { return upgradeLines(u, asIs) }

// UpgradeLinesSaid is upgradeLines as say lets them be said, for the tests of
// package coreapi_test.
func UpgradeLinesSaid(u plugins.UpgradePlan, say func(string) string) ([]string, error) {
	return upgradeLines(u, say)
}

// NextLock is the lock an upgrade moves lock to with no harness opened.
func NextLock(lock model.LockRecord) model.LockRecord {
	w := upgradeWrite{r: upgradeRead{lock: &lock}}
	return w.nextLock(project.UpgradeInput{}, release.Fetched{})
}

// ReleaseTrialsOf is releaseTrials over a release at root whose list holds
// listed.
func ReleaseTrialsOf(p port.Ports, root model.Root, listed []release.Entry, rules []model.Rule) (model.Trials, error) {
	got := &pinnedRelease{held: release.Fetched{Root: root, List: release.List{Files: listed}}}
	return releaseTrials(p, got, p.Schema, rules)
}

// HookSetUp is hookSetUp, for the tests of the printed hook line.
func HookSetUp(hook plugin.Hook, line LineMaker) string { return hookSetUp(hook, line, asIs) }

// MaskedRefusal is the masking every refusal of a project reader is handed on
// through.
func MaskedRefusal(owned port.Owned, namesFile string, err error) error {
	return maskedRefusal(owned, namesFile, err)
}

// FetchSaid is fetchSaid, for the test.
func FetchSaid(owned port.Owned, namesFile string, err error) error {
	return fetchSaid(owned, namesFile, err)
}

// FetchShown is a fetch's answer as it is said.
func FetchShown(owned port.Owned, namesFile string, f model.Fetch) (model.Fetch, error) {
	return fetchShown(owned, namesFile, f, nil)
}

// AsWritten is asWritten.
func AsWritten(name string, data []byte) []byte { return asWritten(name, data) }

// OwnFiles is ownFiles with no names list, for the test.
func OwnFiles(p port.Ports, l project.Loaded, q model.QueryAsk, files []string) (own, notes []string, err error) {
	return ownFiles(p, l, q, files, nil)
}

// HoldsToo has b answer the rulebook of other beside the pin's own, as a pin that
// names two would.
func HoldsToo(b *PinnedBundles, other project.Loaded) {
	b.books = func(l project.Loaded, say func(string) string) []heldBook {
		return append(heldBooks(l, say), heldBooks(other, say)...)
	}
}

// FollowIn is followIn.
func FollowIn(tree port.Tree, root model.Root) func(string) (string, error) {
	return followIn(tree, root)
}

// ApprovalLines is what an approval takes of a tool's two lines and baseline.
func ApprovalLines(m plugin.Tool) []string {
	command, at, value := baselineShown(m)
	return []string{runShown(m), runAllShown(m), command, at, value}
}

// LinkLines is linkLines with nothing masked.
func LinkLines(old, now plugin.Tool) []string { return linkLines(old, now, asIs) }

// ReadExample is one side of a pair as a bind reads it.
func ReadExample(p port.Ports, side, typed string) ([]model.File, error) {
	return readExample(p, side, typed)
}

// PluginsInCheck is what a check of the project around start opens plugins by.
func PluginsInCheck(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) port.Plugins {
	_, ask = openedThrough(p, ask, checkReaders(ctx, p, start, pinFile, ask))
	return ask.Plugins.Plugins
}

// BareBuild names the second build of a built file for the tests.
type BareBuild = bareBuild

// AgentsBuiltWith builds the facts the agent files of the project at start are
// written from, with added for the pin to take. No harness is opened.
func AgentsBuiltWith(ctx context.Context, p port.Ports, start string, ask ProjectAsk, tables []model.StoreFile, added []model.Skip) error {
	root, err := p.Tree.Open(start)
	if err != nil {
		return err
	}
	ask.Today = func() string { return "2026-11-22" }
	ask.Files = ProjectNames{Lock: ".gragas/lock.json", Waivers: ".gragas/waivers.json", State: ".gragas/state.json", Manifest: ".gragas/manifest.json"}
	_, err = agentsFrom(ctx, p, agentSource{root: root, start: start, tables: tables, added: added, ask: ask})
	return err
}

// WeakerOf is weakerOf, for the rows on what a record may hold.
func WeakerOf(tool string, line plugin.CompareLine, files []plugin.File, root string) []project.WeakerLine {
	return weakerOf(tool, line, files, root)
}

// VerifyApart is the packages a verify plan of the project at start found to
// read their own config of each tool.
func VerifyApart(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (map[string]string, error) {
	planned, err := planVerify(ctx, p, start, pinFile, verifyAsk{ProjectAsk: ask, Say: func(s string) string { return s }})
	return planned.apart, err
}

// RevFoldersOver is a rev tree of rev that opens folders below its root.
func RevFoldersOver(ctx context.Context, tree port.Tree, h port.History, root model.Root, rev string) (port.Tree, error) {
	t, err := newRevTree(ctx, tree, h, root, rev, false)
	if err != nil {
		return nil, err
	}
	return newRevFolders(t), nil
}

// ListedAtLock is the bytes of the file at in what l holds at the lock.
func ListedAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, at string) ([]byte, error) {
	got, err := heldAtLock(ctx, p, l, ask)
	if err != nil {
		return nil, err
	}
	return listedFile(p.Tree, got.held, at, "")
}

// ReadBase is readBase: whether there is a base read, or why not.
func ReadBase(ctx context.Context, p port.Ports, rs Releases, b model.Book) (bool, error) {
	got, err := readBase(ctx, p, rs, b)
	return got != nil, err
}

// ValuedAt is tree as onBase hands it on where the base's value of the setting
// key of tool in rule can be fallen back to: at holds that value.
func ValuedAt(tree, at port.Tree, rule, tool, key string, value any) port.Tree {
	return baseValued{Tree: tree, at: at, values: map[baseSetting]any{{model.RuleID(rule), tool, key}: value}}
}

// Fallbacks are the values the kept rules fall back to, each as "rule tool
// key value", over the lines of a rulebook, diffs, and the rows of its base,
// each a rule's setting and the value it says it was proven at.
func Fallbacks(diffs []project.BaseDifference, rows []project.BaseDifference, proven []any, kept []model.Rule) []string {
	below := make([]differenceRow, len(rows))
	for i, r := range rows {
		below[i] = differenceRow{Kind: r.Kind, Rule: string(r.Rule), Tool: r.Tool, Key: r.Key, ProvenAt: proven[i]}
	}
	var out []string
	for _, d := range fallbacks(diffs, below, kept) {
		out = append(out, fmt.Sprintf("%s %s %s %v", d.Rule, d.Tool, d.Key, d.Is))
	}
	slices.Sort(out)
	return out
}

// Unhealed is the messages of named that stay once the failed cases, those of
// the rules of failed, of which held passed at the base's value, are counted.
func Unhealed(named []string, tool, version string, failed []model.RuleID, held []bool) []string {
	job := proof.Job{Tool: tool, Version: version}
	fails, at := map[model.CellKey]bool{}, map[model.CellKey]model.Cell{}
	for i, rule := range failed {
		c := proof.Case{Rule: rule, Binding: model.Binding{Tool: tool, Key: fmt.Sprint(i)}}
		job.Cases = append(job.Cases, c)
		key := cellKey(job, c)
		fails[key] = true
		if held[i] {
			at[key] = model.Cell{}
		}
	}
	var found []model.GateFinding
	for _, msg := range named {
		found = append(found, model.GateFinding{Msg: msg})
	}
	var out []string
	for _, f := range unhealed(found, []proof.Job{job}, fails, at) {
		out = append(out, f.Msg)
	}
	return out
}

// ProvenDifferences is differences.json of line, as the rows of a layer below
// and as those of the rulebook own, where the setting of its first was proven
// at value.
func ProvenDifferences(line []project.BaseDifference, own string, value any) (string, error) {
	rows := differenceRows(differenceRows(nil, "below", line), own, line)
	data, err := differencesFile(rows, own, map[baseSetting]any{{line[0].Rule, line[0].Tool, line[0].Key}: value})
	return string(data), err
}

// PinnedBook reads the rulebook at root for a project pinned to it: to the
// release of version, whose files sum names, or to the folder for "".
func PinnedBook(ctx context.Context, p port.Ports, root model.Root, version string, sum map[string]string) error {
	l := project.Loaded{Rulebook: root, Pin: model.Pin{Rulebook: "company", Version: version}, Sum: model.TreeSum{Files: sum}}
	_, err := pinnedBook(ctx, p, l, "")
	return err
}

// PairOfPin is pair n of the rule id as the agent files read it for the project
// at start.
func PairOfPin(ctx context.Context, p port.Ports, start string, ask ProjectAsk, id model.RuleID, n int) (*model.RulePair, error) {
	l, err := loadAtLock(ctx, p, start, ".gragas/pin.json", ask)
	if err != nil {
		return nil, err
	}
	return lockPairs(p, l, model.Book{})(id, n)
}
