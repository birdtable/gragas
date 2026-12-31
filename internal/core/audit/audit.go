// Package audit is the project-facing read of gragas check: it reads the
// tool configs a repository owns and reports each applicable rule whose
// binding the config does not implement. It never runs a tool and never
// writes a file; what needs a tool's own reading of its config, the entries
// it holds, arrives through the Entries seam as the tool's plugin answers it,
// and what needs a TOML parser arrives as a TOML
// function, both from the layer above.
//
// A tool joins the check by a row of the readers data (Source: the tool, the
// files its config may be in, and the kind of read) and, only when its config
// is of a new kind, one file here for that kind. No tool is named in this
// package: the tools and their files are data the layer above hands in.
package audit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// Binding is one rule's binding to a tool key, as the rulebook's bindings say
// it: the rule, the tool and the key the tool's config must carry.
type Binding struct {
	Rule, Tool, Key string
	// Off says the rule binds the entry off, with Reason the why: the entry
	// on is then the finding, and the entry absent or off holds.
	Off    bool
	Reason string
	// Owner is the place the rulebook lets a project name for the binding's
	// ban, model.PlaceFile or model.PlaceFolder, "" for none.
	Owner string
	// Soft says the rule fails no run: a should, a may or a trial one.
	Soft bool
	// Plugin is the manifest of the tool's plugin: Weigh and Against take no
	// binding of the book at a target it does not serve. Nil where it is not
	// known, which takes each.
	Plugin *plugin.Tool
}

// Finding is one rule the repository's config does not implement.
type Finding struct {
	Rule    string `json:"rule"`
	Tool    string `json:"tool"`
	Key     string `json:"key"`
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Missing string `json:"missing"`
}

// String is the finding as a person reads it, in the shape of the rulebook's
// findings: "file: rule (tool key): what is missing".
func (f Finding) String() string {
	return f.where() + ": " + f.Rule + " (" + strings.TrimSpace(f.Tool+" "+f.Key) + "): " + f.Missing
}

// where is the file, and the line after a colon when the finding has one.
func (f Finding) where() string {
	if f.Line > 0 {
		return f.File + ":" + strconv.Itoa(f.Line)
	}
	return f.File
}

// Exempt is a finding that a row of gate/exemptions.json waives until Until.
type Exempt struct {
	Finding
	Until string `json:"until"`
}

// String is the waived finding with its expiry.
func (e Exempt) String() string { return e.Finding.String() + " (exempt until " + e.Until + ")" }

// NotChecked says a tool's rules were not judged, and why. It is not a
// finding and not a pass.
type NotChecked struct {
	Tool string `json:"tool"`
	Why  string `json:"why"`
	// Partial says the tool was judged and one part of it was not.
	Partial bool `json:"partial,omitempty"`
	// Unrun says the tool's plugin was not run, since its module did not
	// compile at its first call, and Refused that the module is refused.
	Unrun   bool `json:"-"`
	Refused bool `json:"-"`
	// Uninstalled says the packages the tool loads are in no folder of the
	// project.
	Uninstalled bool `json:"-"`
	// At is the config an Uninstalled row is of, nil where the caller read one
	// config of the tool alone.
	At *model.ConfigAt `json:"-"`
	// Untracked is the file git does not track that the row is about, as a
	// word of a command line.
	Untracked string `json:"-"`
	// Base says the merge base failed to be read, so that the run is not ready.
	Base bool `json:"-"`
	// Rule is the one rule of the tier contract a Partial row leaves unjudged,
	// "" for a row about anything else.
	Rule string `json:"-"`
}

// NotRun is whether err is a plugin whose module did not compile at its first
// call, and whether the module is refused.
func NotRun(err error) (unrun, refused bool) {
	unrun = errors.Is(err, port.ErrNotCompiled)
	return unrun, unrun && errors.Is(err, port.ErrModule)
}

// String is the tool and the reason.
func (n NotChecked) String() string {
	if n.Partial {
		return n.Tool + ": " + n.Why
	}
	return n.Tool + " rules were not checked: " + n.Why
}

// Result is what the check found, in the order of the bindings. Halt is
// each reason the check cannot vouch for a tool it was to ask, which ends
// the check red and is never "not checked": today a run held to a memory
// limit this system neither holds nor reads (port.ErrNotHeld).
// It is nil when none was met.
type Result struct {
	Findings   []Finding    `json:"findings"`
	Exempt     []Exempt     `json:"exempt"`
	NotChecked []NotChecked `json:"not_checked"`
	// Unjudged are the settings no word is given to, which is no finding and
	// no pass. Unmatched are the exceptions that would be a finding or have no
	// word, and reach no tracked file today.
	Unjudged  []Finding `json:"unjudged"`
	Unmatched []Finding `json:"unmatched"`
	// Given are the exceptions held because they lie inside the named owner.
	Given []Finding `json:"given,omitempty"`
	// Judged is what was found of each binding a tool's plugin judged.
	Judged []Judged `json:"-"`
	Halt   error    `json:"-"`
	// unrun, refused and uninstalled are the next row's, set by its read.
	unrun, refused, uninstalled bool
}

// Judged is what one read found of one binding: Why is why it does not hold,
// "" for one that does. A binding with no Judged was judged by nothing.
type Judged struct {
	Rule, Tool, Key, Why string
}

// EntriesCall asks a tool's plugin for the entries of a config: the plan
// rounds and the one entries call, in the shape of link's
// EntriesCall, which this context does not import (arch.ports.8). An error
// means the answer could not be had, and the tool's rules are then not
// checked, unless it matches port.ErrNotHeld: that is the check's Halt. A
// request that names no target is asked at the one the plugin serves first:
// whoever opens the plugin knows it, and the audit reads no manifest.
type EntriesCall func(ctx context.Context, in plugin.PlanRequest) (plugin.EntriesResponse, error)

// Entries is the seam to a tool's plugin: the entries call of the tool, the
// tool version its plan is asked for, and the reason there is none, "" when
// there is one. The operations wire it (internal/core/api); the tests give
// the stand-in.
type Entries func(tool string) (call EntriesCall, toolVersion, why string)

// TOML reads a TOML document into maps, lists and scalars. The core links no
// TOML library: the one that reads .gitleaks.toml sits in an adapter.
type TOML func(data []byte) (map[string]any, error)

// The kinds of read a Source names.
const (
	// KindEntries reads a key as an entry of the tool's config that must be
	// on, the entries being the tool's plugin's answer.
	KindEntries = "entries"
	// KindTOMLKeys reads a key of a TOML document.
	KindTOMLKeys = "toml-keys"
	// KindTaskNames reads a key as a task the file must define.
	KindTaskNames = "task-names"
	// KindYAMLKeys reads a key of a release tool's YAML config; with no file
	// there is nothing to hold, and no key is a finding.
	KindYAMLKeys = "yaml-keys"
	// KindOSFiles reads the repository's Go files for those that name an
	// operating system outside the host layer, the folders the config's row
	// at the Source's Host key spares (arch.ports.24); its one key is its own
	// name, and its exemption rows are read by path, never by rule.
	KindOSFiles = "os-files"
	// KindOSBoundary reads the Go files of the units a platform library's rule
	// is judged in for what differs between systems at the library's API: a
	// package not built for a system of the list, an identifier of a system's
	// file with no definition for another, and an exported identifier whose
	// type is a system's. Its one key is its own name, and its exemption rows
	// are read by path, as os-files' are.
	KindOSBoundary = "os-boundary"
	// KindNoConfig is a tool that takes no config file: there is nothing to
	// compare its bindings with, so they are never held, only not checked.
	KindNoConfig = "no-config"
)

// Source says where one tool's config is and how it is read: Files are the
// names it may have at the repository root, the first that exists is read,
// and Kind is one of the kinds above. Host is, for the os-files kind, the key
// of the config whose list of files spares the host layer. Slots are, for the
// os-files and os-boundary kinds, the keys of the config's lists of files
// that only a project of the kind SlotKind spares: each list holds "$all"
// alone in any other project, and something more in one of that kind.
type Source struct {
	Tool     string
	Files    []string
	Kind     string
	Host     string
	Slots    []string
	SlotKind string
	// RuleFiles, for the entries kind, says Files is a project config that
	// names the folders of the tool's rule files, and each rule is compared
	// with its binding (Input.Weigh), not only looked for.
	RuleFiles *model.RuleFiles
	// Project, for the entries kind, says the tool's plugin reads files of
	// the project beside the config, its policy rules: they are read with or
	// without a config, at the sandboxed level, and an entry is one of them.
	Project bool
	// Beside are files at the root that the tool may read for its config in
	// place of Files: with one there, the tool's rules are not checked.
	Beside []string
	// Target is what the plugin's read is told it reads, source when empty.
	Target string
}

// Takes is whether b is one of the source's bindings: one of its tool, and,
// for a kind whose one key is its own name, that key, so two rows of one
// tool each judge their own.
func (s Source) Takes(b Binding) bool {
	return b.Tool == s.Tool && (!byPath(s.Kind) || b.Key == s.Kind)
}

// byPath is whether a kind's one key is its own name and its finding names
// the files it lists, so a row of the exemptions file waives the file it
// names and never the rule as a whole.
func byPath(kind string) bool { return kind == KindOSFiles || kind == KindOSBoundary }

// WholeRepo is whether the source reads the whole repository from its root,
// so a unit below it has no config of its own: the os-files and os-boundary
// kinds.
func (s Source) WholeRepo() bool { return byPath(s.Kind) }

// Unit is what the book makes of a rule in the unit a file is in: the pin's
// folder or a package's (project.Scope.Applies).
type Unit int

// The units' verdicts. The zero value judges the file, so a file whose unit is
// not known is read.
const (
	// UnitJudged is a rule in scope in the file's unit.
	UnitJudged Unit = iota
	// UnitLifted is a rule an exemption of the book lifts in the file's unit,
	// by a kind it declares or a path.
	UnitLifted
	// UnitOutside is a rule whose part, scope or kinds the unit does not share.
	UnitOutside
)

// Input is what one run reads. Sources are the tools the check reads, in the
// order they are reported. Bindings are those of the applicable rules only;
// Exempt says whether a live exemption row of the rule clears the file at a
// slash path, or with file "" a finding that names no file, and until when.
// ExemptAt is the same of an os-files or os-boundary rule, whose rows name
// their files.
// A nil Entries or TOML means that kind's rules
// are not checked. Kinds are the kinds the project's units declare, the pin's
// and its packages'; KindsAt those the unit of the file at a slash path
// declares, and a nil KindsAt gives Kinds for every file, as one unit. UnitOf
// says what the book makes of a rule in the unit of the file at a slash path,
// and a nil UnitOf judges every file.
type Input struct {
	Repo fs.FS
	// Dir is the folder of the project Repo is rooted at, "" for the project's
	// own. An entries read is told it with the config's name, so a plugin reads
	// a package's config from the package's folder.
	Dir string
	// Packages says a package with no config of its own is held to Repo's.
	Packages bool
	Sources  []Source
	Bindings []Binding
	Exempt   func(rule, file string) (until string, ok bool)
	ExemptAt func(rule, file string) (until string, ok bool)
	// ExemptFolder is the same of a folder an exception leaves out, which only
	// a row naming it or one above it clears; nil clears none.
	ExemptFolder func(rule, folder string) (until string, ok bool)
	Entries      Entries
	TOML         TOML
	Kinds        []string
	KindsAt      func(file string) []string
	UnitOf       func(rule, file string) Unit
	// Skipped says a rule is skipped for the whole project, so no finding
	// says it; nil skips none.
	Skipped func(rule string) bool
	// SourceFiles are the patterns of the source files of a tool, as its
	// plugin's comments.files names them; nil or none narrows nothing.
	SourceFiles func(tool string) []string
	// Weigh compares a rule file's rule with its binding, and is asked only
	// by a Source with RuleFiles.
	Weigh Weigh
	// Against judges an entry's setting and its exceptions against a
	// binding; nil judges on and off alone. Tracked is what an exception's
	// paths are held to.
	Against Against
	Tracked TrackedFiles
	// Owners are the places the project names, as PlaceOwners holds them.
	Owners []Owned
	// Shown is text of the project as a finding quotes it, masked and
	// escaped; nil escapes alone.
	Shown func(string) string
	// notes is where a reader of entries puts what is more than one finding
	// of one binding.
	notes *Result
	// off takes the findings of the source being read that foldOff may make one.
	off *[]offRow
	// kept holds what reaches answered within one read of one config.
	kept map[reachKey]reachAnswer
	// Root is the repository Repo is the folder Dir of, set where Repo is a
	// package's folder: its project config may name folders above.
	Root fs.FS
	// Follow is where the folder at a path of the repository leads once every
	// link on the way to it is followed, an error for one that leads out. A nil
	// Follow follows none, and a rule folder behind a link is not read.
	Follow func(dir string) (string, error)
}

// unitOf is what the book makes of rule in the unit of file: judged when in
// gives no UnitOf.
func unitOf(in Input, rule, file string) Unit {
	if in.UnitOf == nil {
		return UnitJudged
	}
	return in.UnitOf(rule, file)
}

// kindsAt is the kinds the unit of file declares: Kinds when in gives no
// KindsAt.
func kindsAt(in Input, file string) []string {
	if in.KindsAt == nil {
		return in.Kinds
	}
	return in.KindsAt(file)
}

// verdict is what a reader says of one binding: "" holds, else what is
// missing.
type verdict func(b Binding) string

// config is one tool's config as found: the Source, the file's name (the first
// of Files when none is there), its content and whether it is there.
type config struct {
	Source
	File    string
	Data    []byte
	Present bool
	// Unread is the reason a file that is there could not be read (a FIFO, a
	// folder, a device): the tool's rules are then not checked, not reported
	// as missing.
	Unread string
}

// reader reads a config once and returns a verdict per binding, the reason
// the tool's rules cannot be judged, or the halt that ends the check red
// (Result.Halt).
type reader func(ctx context.Context, in Input, c config) (verdict, string, error)

// readerOf is the reader of a kind of Source.
func readerOf(kind string) (reader, bool) {
	switch kind {
	case KindEntries:
		return readEntries, true
	case KindTOMLKeys:
		return neverHalts(readTOMLKeys), true
	case KindTaskNames:
		return neverHalts(readTaskNames), true
	case KindYAMLKeys:
		return neverHalts(readYAMLKeys), true
	case KindOSFiles:
		return neverHalts(readOSFiles), true
	case KindOSBoundary:
		return neverHalts(readOSBoundary), true
	}
	return nil, false
}

// neverHalts is a reader that runs no tool, so nothing it meets ends the
// check red.
func neverHalts(read func(ctx context.Context, in Input, c config) (verdict, string)) reader {
	return func(ctx context.Context, in Input, c config) (verdict, string, error) {
		judge, why := read(ctx, in, c)
		return judge, why, nil
	}
}

// Check judges each binding against the config its tool reads.
func Check(ctx context.Context, in Input) Result {
	res := Result{Findings: []Finding{}, Exempt: []Exempt{}, NotChecked: []NotChecked{}}
	for _, src := range in.Sources {
		var bs []Binding
		for _, b := range in.Bindings {
			if src.Takes(b) {
				bs = append(bs, b)
			}
		}
		if len(bs) > 0 {
			start := len(res.Findings)
			var off []offRow
			in.off = &off
			judgeSource(ctx, in, src, bs, &res)
			res.foldOff(off)
			res.LeaveSkipped(start, in.Skipped)
			res.foldAbsent(start, in, src, bs)
		}
	}
	for _, b := range in.Bindings {
		ofTool := slices.ContainsFunc(in.Sources, func(s Source) bool { return s.Tool == b.Tool })
		if ofTool && !ByContract(b) && !slices.ContainsFunc(in.Sources, func(s Source) bool { return s.Takes(b) }) {
			res.NotChecked = append(res.NotChecked, NotChecked{Tool: b.Tool, Why: "no reader of the tool holds the key " + b.Key})
		}
	}
	return res
}

// judgeSource reads one tool's config and adds what it says of the tool's
// bindings to res.
func judgeSource(ctx context.Context, in Input, src Source, bs []Binding, res *Result) {
	if src.Kind == KindNoConfig {
		res.NotChecked = append(res.NotChecked, NotChecked{Tool: src.Tool, Why: "it takes no config file, so there is nothing to compare them with; the flags it is run with are not read"})
		return
	}
	read, ok := readerOf(src.Kind)
	if !ok {
		res.NotChecked = append(res.NotChecked, NotChecked{Tool: src.Tool, Why: "no reader is known for the kind " + src.Kind})
		return
	}
	c := find(in.Repo, src)
	if c.Unread != "" {
		res.NotChecked = append(res.NotChecked, NotChecked{Tool: src.Tool, Why: c.Unread})
		return
	}
	if why := besideThere(in.Repo, src); why != "" {
		res.NotChecked = append(res.NotChecked, NotChecked{Tool: src.Tool, Why: why})
		return
	}
	if src.RuleFiles != nil {
		judgeRuleFiles(ctx, in, c, bs, res)
		return
	}
	in.notes = res
	judge, why, halt := read(ctx, in, c)
	if halt != nil {
		res.Halt = errors.Join(res.Halt, halt)
		return
	}
	if why != "" {
		res.NotChecked = append(res.NotChecked, NotChecked{Tool: src.Tool, Why: why, Unrun: res.unrun, Refused: res.refused, Uninstalled: res.uninstalled})
		res.unrun, res.refused, res.uninstalled = false, false, false
		return
	}
	slices.SortStableFunc(bs, func(x, y Binding) int { return strings.Compare(x.Rule, y.Rule) })
	for _, b := range bs {
		if b.Off && src.Kind != KindEntries {
			res.NotChecked = append(res.NotChecked, NotChecked{Tool: src.Tool, Why: b.Rule + " binds " + b.Key + " off, and only a plugin's entries tell an entry that is off"})
			continue
		}
		said := saidSoFar(res)
		missing := judge(b)
		res.Judged = append(res.Judged, judgedRow(in, src, b, rowRead{missing, c.File}, said, res))
		if missing == "" {
			continue
		}
		f := Finding{Rule: b.Rule, Tool: b.Tool, Key: b.Key, File: c.File, Missing: missing}
		// An os-files or os-boundary finding is files no row names: a row of
		// its rule for another file waives none of them.
		if until, ok := lookup(in, b.Rule, c.File); ok && !byPath(src.Kind) {
			res.Exempt = append(res.Exempt, Exempt{f, until})
			continue
		}
		res.Findings = append(res.Findings, f)
	}
}

// The reasons a binding does not hold. Each is a fixed sentence, since it is
// kept where nothing of the project is quoted.
const (
	WhyNotHeld    = "its tool config does not hold it"
	whyNotJudged  = "a setting of it was not judged"
	whyUncompared = "it could not be compared"
	WhyWaived     = "waived until "
)

// saidCounts is how much a result said at one moment.
type saidCounts struct{ findings, unjudged, exempt int }

// rowRead is what a reader says is missing of a binding, "" for nothing, and
// the file it read.
type rowRead struct{ missing, file string }

func saidSoFar(res *Result) saidCounts {
	return saidCounts{len(res.Findings), len(res.Unjudged), len(res.Exempt)}
}

// judgedRow is what a reader found of b: what it says is missing, else what
// was said of b while it was judged, a weaker or an unjudged setting or a
// waived one.
func judgedRow(in Input, src Source, b Binding, read rowRead, before saidCounts, res *Result) Judged {
	out := Judged{Rule: b.Rule, Tool: b.Tool, Key: b.Key}
	of := func(f Finding) bool { return f.Rule == b.Rule && f.Tool == b.Tool && f.Key == b.Key }
	switch {
	case read.missing != "":
		out.Why = WhyNotHeld
		if until, ok := lookup(in, b.Rule, read.file); ok && !byPath(src.Kind) {
			out.Why = WhyWaived + until
		}
	case slices.ContainsFunc(res.Findings[before.findings:], of):
		out.Why = WhyNotHeld
	case slices.ContainsFunc(res.Unjudged[before.unjudged:], of):
		out.Why = whyNotJudged
	default:
		if i := slices.IndexFunc(res.Exempt[before.exempt:], func(e Exempt) bool { return of(e.Finding) }); i >= 0 {
			out.Why = WhyWaived + res.Exempt[before.exempt+i].Until
		}
	}
	return out
}

func lookup(in Input, rule, file string) (string, bool) {
	if in.Exempt == nil {
		return "", false
	}
	return in.Exempt(rule, file)
}

// find reads the tool's config from the repository root. The file is the first
// of its names that is there, or the first name when none is.
func find(repo fs.FS, src Source) config {
	for _, n := range src.Files {
		if !asWritten(repo, n) {
			continue
		}
		if b, err := fs.ReadFile(repo, n); err == nil {
			return config{Source: src, File: n, Data: b, Present: true}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return config{Source: src, File: n, Unread: fmt.Sprintf("%s is there and cannot be read inside the repository (%v), so what it allows is not checked", n, err)}
		}
	}
	name := ""
	if len(src.Files) > 0 {
		name = src.Files[0]
	}
	return config{Source: src, File: name}
}

// besideThere is why src's rules are not checked: a file the tool may read in
// place of the one the check reads is there, or one whose name differs
// from such a file's by case alone, which a disk that folds case gives the
// tool. "" where none is.
func besideThere(repo fs.FS, src Source) string {
	if len(src.Beside) == 0 {
		return ""
	}
	if names(repo) == nil {
		return "the root cannot be listed, so which config " + src.Tool + " reads is not known"
	}
	for _, n := range src.Beside {
		if asWritten(repo, n) {
			return n + " is there, which " + src.Tool + " may read for its config, and only " + src.Files[0] + " is read, so its rules are not checked"
		}
	}
	return inAnotherCase(repo, src)
}

// inAnotherCase is why src's rules are not checked where a path is a config's
// name of the tool in another case, at any of its steps. "" where none is.
func inAnotherCase(repo fs.FS, src Source) string {
	for _, want := range slices.Concat(src.Files, src.Beside) {
		for _, n := range inAnyCase(repo, ".", strings.Split(want, "/")) {
			if n != want {
				return n + " differs from " + want + " by case alone, and a disk that folds case gives it to " + src.Tool + ", so its rules are not checked"
			}
		}
	}
	return ""
}

// inAnyCase is each path below dir that a disk folding case gives for the path
// of steps.
func inAnyCase(repo fs.FS, dir string, steps []string) []string {
	listed, err := fs.ReadDir(repo, dir)
	if err != nil {
		return nil
	}
	var found []string
	for _, e := range listed {
		if !model.SameName(e.Name(), steps[0]) {
			continue
		}
		if at := path.Join(dir, e.Name()); len(steps) == 1 {
			found = append(found, at)
		} else {
			found = append(found, inAnyCase(repo, at, steps[1:])...)
		}
	}
	return found
}

// asWritten says the path name may be opened: each of its steps is there by
// its exact name, so a host that folds case reads the same file as one that
// keeps it. A folder that cannot be listed leaves it to the read to say.
func asWritten(repo fs.FS, name string) bool {
	dir := "."
	for step := range strings.SplitSeq(name, "/") {
		listed, err := fs.ReadDir(repo, dir)
		if err != nil {
			// a folder not there, or a file on the way, holds nothing
			info, serr := fs.Stat(repo, dir)
			return !errors.Is(err, fs.ErrNotExist) && (serr != nil || info.IsDir())
		}
		if !slices.ContainsFunc(listed, func(e fs.DirEntry) bool { return e.Name() == step }) {
			return false
		}
		dir = path.Join(dir, step)
	}
	return true
}

// names is the entries of the repository's root by their exact names, nil when
// the root cannot be listed. A file is opened only when its name is there as
// written, so a host that folds case reads the same file as one that keeps it.
func names(repo fs.FS) map[string]bool {
	es, err := fs.ReadDir(repo, ".")
	if err != nil {
		return nil
	}
	m := make(map[string]bool, len(es))
	for _, e := range es {
		m[e.Name()] = true
	}
	return m
}
