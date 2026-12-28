package plugintest

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
)

// kase is a case that read: its request and its saved response, typed by the
// operation the folder names. A case that does not read is C6's and C8's to
// say, so it holds no evidence here.
type kase struct {
	name string
	req  any
	resp plugin.Response
}

// read answers the cases of op that read.
func read(b Bundle, op plugin.Op) []kase {
	var out []kase
	for _, c := range b.Cases {
		if OpOf(c.Name) != string(op) || c.Missing != "" {
			continue
		}
		rv, err := canon.Decode(c.Request)
		if err != nil {
			continue
		}
		var r plugin.Request
		if r.FromCanon(rv) != nil || r.Op != op {
			continue
		}
		body := requestBody(op)
		if body.FromCanon(r.Body) != nil {
			continue
		}
		pv, err := canon.Decode(c.Response)
		if err != nil {
			continue
		}
		var resp plugin.Response
		if resp.FromCanon(pv) != nil {
			continue
		}
		out = append(out, kase{c.Name, body, resp})
	}
	return out
}

// evidence is C18 to C23, each over the operation it names; one a plugin does
// not provide asks for nothing.
func evidence(ctx context.Context, b Bundle, o canon.Object) []model.PluginCheck {
	if o == nil {
		var out []model.PluginCheck
		for n := 18; n <= 23; n++ {
			out = append(out, skipped(n, unread))
		}
		return out
	}
	has := func(op plugin.Op) bool { return slices.Contains(list(o["provides"]), string(op)) }
	run := func(n int, op plugin.Op, f func() []string) model.PluginCheck {
		if !has(op) {
			return notAsked(n, string(op)+" is not in provides")
		}
		return result(n, f())
	}
	return []model.PluginCheck{
		run(18, plugin.OpEntries, func() []string { return recordings(b, read(b, plugin.OpEntries)) }),
		run(19, plugin.OpFindings, func() []string {
			return findings(read(b, plugin.OpFindings), slices.Contains(list(o["needs"]), plugin.FeatureFilesRead))
		}),
		run(20, plugin.OpPlan, func() []string { return plans(read(b, plugin.OpPlan)) }),
		run(21, plugin.OpBuild, func() []string { return builds(read(b, plugin.OpBuild), buildMarked(o)) }),
		run(22, plugin.OpRank, func() []string { return ranks(read(b, plugin.OpRank)) }),
		roundTrip(ctx, b, o),
	}
}

// recordings is C18: every tool version an entries case asks for has a
// recording folder with a file in it.
func recordings(b Bundle, cases []kase) []string {
	if len(cases) == 0 {
		return []string{"entries is provided and testdata/cases holds no entries case"}
	}
	var what []string
	seen := map[string]bool{}
	for _, c := range cases {
		req, ok := c.req.(*plugin.EntriesRequest)
		if !ok {
			continue
		}
		v := req.ToolVersion
		if seen[v] {
			continue
		}
		seen[v] = true
		i := slices.IndexFunc(b.Recordings, func(r Recording) bool { return r.Version == v })
		if i < 0 || len(b.Recordings[i].Files) == 0 {
			what = append(what, fmt.Sprintf("tool version %s is tested by case %s and testdata/recordings/%s holds no recording", v, c.name, v))
		}
	}
	return what
}

// leavesOut is whether the case's answer ran, holds read, and names not every
// fixture of its request.
func leavesOut(c kase, r plugin.FindingsResponse) bool {
	q, ok := c.req.(*plugin.FindingsRequest)
	if !ok || !r.Ran || r.Read == nil {
		return false
	}
	return slices.ContainsFunc(q.Fixtures, func(f string) bool { return !slices.Contains(r.Read, f) })
}

// findings is C19: a case whose output holds a finding, one whose output is
// clean, and one where the tool did not run; and of a plugin that says which
// files its tool read, one where read leaves a fixture out, so a plugin that
// writes the request's list back as read does not pass.
func findings(cases []kase, saysRead bool) []string {
	var planted, clean, failed bool
	passedOver := !saysRead
	for _, c := range cases {
		if c.resp.Ok == nil {
			continue
		}
		var r plugin.FindingsResponse
		if r.FromCanon(c.resp.Ok) != nil {
			continue
		}
		passedOver = passedOver || leavesOut(c, r)
		switch {
		case !r.Ran:
			failed = failed || r.Why != nil
		case len(r.Findings) > 0:
			planted = true
		default:
			clean = true
		}
	}
	var what []string
	for _, w := range []struct {
		ok   bool
		said string
	}{
		{planted, "no findings case whose planted output answers a finding"},
		{clean, "no findings case whose clean control answers none"},
		{failed, "no findings case where the tool failed and the answer says ran false and why"},
		{passedOver, "no findings case where read leaves out a fixture the tool passed over"},
	} {
		if !w.ok {
			what = append(what, w.said)
		}
	}
	return what
}

// plans is C20: a case that ends in one round, and a refusal naming a path
// where the plan refuses a config. The refusal must be of a config's content
// before any step: a request for config at round 0 that gives the config's
// data, answered refused at that data or under it. A
// config that reaches beyond its one file is the plan's to refuse, as only the
// plugin knows what its tool's reader takes for extends, plugins or an import,
// and what an escape reads as; a plugin that has no such case has shown it
// refuses none. Which content a case refuses is the plugin's review: no check
// here knows the tool's format.
func plans(cases []kase) []string {
	var one, refused, byContent bool
	for _, c := range cases {
		req, ok := c.req.(*plugin.PlanRequest)
		if !ok {
			continue
		}
		if c.resp.Error != nil {
			if c.resp.Error.Code == plugin.CodeRefused && c.resp.Error.Path != nil && req.For == plugin.ForConfig {
				refused = true
				byContent = byContent || refusesContent(req, *c.resp.Error.Path)
			}
			continue
		}
		var r plugin.PlanResponse
		if r.FromCanon(c.resp.Ok) == nil && r.Final && req.Round == 0 {
			one = true
		}
	}
	var what []string
	if !one {
		what = append(what, "no plan case ends in one round: a request for round 0 answering final")
	}
	switch {
	case !refused:
		what = append(what, "no plan case refuses a config with a path: for config, answering refused with a path")
	case !byContent:
		what = append(what, "no plan case refuses a config by its content before any step: for config at round 0, a config given with its data, answering refused with a path at /config/<n>/data or under it")
	}
	return what
}

// refusesContent is whether at, the path of a refusal of req, points at the
// data of a config req gives, at round 0, so the plan refused what the config
// holds before any step ran.
func refusesContent(req *plugin.PlanRequest, at string) bool {
	if req.Round != 0 {
		return false
	}
	for i, c := range req.Config {
		data := fmt.Sprintf("/config/%d/data", i)
		if c.Data != nil && (at == data || strings.HasPrefix(at, data+"/")) {
			return true
		}
	}
	return false
}

// buildMarked is whether the manifest's build says its files carry the mark:
// false only where build.mark is the boolean false, so a manifest that says
// nothing is held to the mark.
func buildMarked(o canon.Object) bool {
	p, ok := o["build"].(canon.Object)
	if !ok {
		return true
	}
	m, ok := p["mark"].(canon.Bool)
	return !ok || bool(m)
}

// builds is C21: a golden, the mark on the first line of each file it builds
// where the manifest's build has mark true, and a refusal naming an option. A
// build with mark false (a file that cannot hold a comment) is held to its
// golden and its refusal, and no mark is read. A shown file is never loaded and
// is not held to the mark.
func builds(cases []kase, marked bool) []string {
	var golden, refused bool
	var what []string
	for _, c := range cases {
		req, ok := c.req.(*plugin.BuildRequest)
		if !ok {
			continue
		}
		if c.resp.Error != nil {
			refused = refused || c.resp.Error.Code == plugin.CodeRefused && c.resp.Error.Path != nil
			continue
		}
		var r plugin.BuildResponse
		if r.FromCanon(c.resp.Ok) != nil {
			continue
		}
		golden = true
		for _, f := range r.Files {
			first, _, _ := strings.Cut(f.Text, "\n")
			if marked && f.Role == plugin.RoleBuilt && (req.Mark == nil || !strings.Contains(first, *req.Mark)) {
				what = append(what, fmt.Sprintf("case %s: the first line of %s does not hold the mark", c.name, f.Path))
			}
		}
	}
	if !golden {
		what = append(what, "no build case holds a golden")
	}
	if !refused {
		what = append(what, "no build case refuses an option with a path")
	}
	return what
}

// ranks is C22: each word of tighter, weaker and same is answered, and a pair
// swapped answers the swapped word.
func ranks(cases []kase) []string {
	type key struct {
		key    string
		aspect plugin.Aspect
		a, b   string
	}
	answers := map[key]plugin.Word{}
	seen := map[plugin.Word]bool{}
	var what []string
	for _, c := range cases {
		req, ok := c.req.(*plugin.RankRequest)
		if !ok {
			continue
		}
		var r plugin.RankResponse
		if c.resp.Ok == nil || r.FromCanon(c.resp.Ok) != nil {
			continue
		}
		if len(r.Words) != len(req.Pairs) {
			what = append(what, fmt.Sprintf("case %s: %d words answer %d pairs", c.name, len(r.Words), len(req.Pairs)))
			continue
		}
		for i, p := range req.Pairs {
			answers[key{p.Key, p.Aspect, enc(p.Preset), enc(p.Found)}] = r.Words[i]
			seen[r.Words[i]] = true
		}
	}
	for _, w := range []plugin.Word{plugin.WordTighter, plugin.WordWeaker, plugin.WordSame} {
		if !seen[w] {
			what = append(what, fmt.Sprintf("no rank pair is answered %s", w))
		}
	}
	swap := map[plugin.Word]plugin.Word{plugin.WordTighter: plugin.WordWeaker, plugin.WordWeaker: plugin.WordTighter, plugin.WordSame: plugin.WordSame}
	var lines []string
	for k, w := range answers {
		want, ok := swap[w]
		if !ok {
			continue
		}
		got, found := answers[key{k.key, k.aspect, k.b, k.a}]
		switch {
		case !found:
			lines = append(lines, fmt.Sprintf("the pair for %s (%s) answered %s has no swapped pair", k.key, k.aspect, w))
		case got != want:
			lines = append(lines, fmt.Sprintf("the pair for %s (%s) answered %s, swapped it answers %s, not %s", k.key, k.aspect, w, got, want))
		}
	}
	sort.Strings(lines)
	return append(what, lines...)
}

// roundTrip is C23: the entries of each package of a build golden, built and
// read back by the plugin, are the same entries. A golden that holds a left
// out, levelled, changed or shown value, or a file of the project's own, is not
// read back: its files are not the entries as they are asked.
func roundTrip(ctx context.Context, b Bundle, o canon.Object) model.PluginCheck {
	for _, op := range []plugin.Op{plugin.OpEntries, plugin.OpBuild} {
		if !slices.Contains(list(o["provides"]), string(op)) {
			return notAsked(23, string(op)+" is not in provides")
		}
	}
	if b.Plugin == nil {
		return skipped(23, unopened(b))
	}
	rule := readbackOf(o)
	var what, said []string
	golden := 0
	differ := false
	for _, c := range read(b, plugin.OpBuild) {
		var r plugin.BuildResponse
		if c.resp.Ok == nil || r.FromCanon(c.resp.Ok) != nil {
			continue
		}
		req, ok := c.req.(*plugin.BuildRequest)
		if !ok || !plain(req) {
			continue
		}
		golden++
		differ = differ || keysDiffer(req)
		have, reads, found := recordedHave(b, req.ToolVersion)
		if !found {
			return skipped(23, fmt.Sprintf("no entries case for tool version %s holds a recorded run (have) to read %s back with", req.ToolVersion, c.name))
		}
		if _, _, ok := readPlace(have); reads && !ok {
			return skipped(23, fmt.Sprintf("the recorded runs for tool version %s end at round 2 step 15, where no step is left to hand the files of %s over in", req.ToolVersion, c.name))
		}
		red, lines := rule.reader()(ctx, b.Plugin, c.name, req, recording{have, reads}, r)
		what, said = append(what, red...), append(said, lines...)
	}
	if rule.repository && !differ {
		what = append(what, "no build golden has two packages that ask for different keys, which a manifest whose readback scope is repository needs")
	} else if golden == 0 {
		return skipped(23, "testdata/cases holds no build golden to read back")
	}
	out := result(23, what)
	// what was not compared is said after what is wrong, and fails nothing
	out.What = append(out.What, said...)
	return out
}

// reader is how a build golden is read back: package by package, or once for
// the repository.
func (rb readbackRule) reader() func(context.Context, Caller, string, *plugin.BuildRequest, recording, plugin.BuildResponse) ([]string, []string) {
	if rb.repository {
		return rb.readRepository
	}
	return rb.readBack
}

// plain is whether the files req asks for are its entries and nothing else.
func plain(req *plugin.BuildRequest) bool {
	return len(req.LeftOut) == 0 && len(req.Level) == 0 && len(req.Changed) == 0 && len(req.Shown) == 0 && len(req.Own) == 0
}

// asked is the entries of a package as the read-back compares them.
func asked(entries []plugin.BuildEntry) []plugin.PresetEntry {
	out := make([]plugin.PresetEntry, len(entries))
	for i, e := range entries {
		out[i] = plugin.PresetEntry{Key: e.Key, Target: e.Target, Severity: e.Severity, Off: e.Off, Value: e.Value, Options: e.Options, Trial: e.Trial, Rules: e.Rules}
	}
	return out
}

// readbackRule is what the manifest's build.readback lets C23 leave out of the
// comparison: whether a severity is compared, and which keys the tool turns on
// by default.
type readbackRule struct {
	severity bool
	defaults map[string]bool
	// except is whether the manifest needs entry-except, and so says except
	// in every entry.
	except bool
	// fromFile is whether the request hands the plugin a settings file among
	// its inputs; diff's caller sets it.
	fromFile bool
	// repository is whether the tool has one config for the whole repository.
	repository bool
}

// readbackOf reads the declaration from the manifest; a manifest with none
// compares severity and excuses no default.
func readbackOf(o canon.Object) readbackRule {
	rule := readbackRule{severity: true, except: slices.Contains(list(o["needs"]), plugin.FeatureEntryExcept)}
	p, ok := o["build"].(canon.Object)
	if !ok || p["readback"] == nil {
		return rule
	}
	var r plugin.PresetReadback
	if r.FromCanon(p["readback"]) != nil {
		return rule
	}
	rule.repository = r.Scope != nil
	if r.Severity != nil {
		rule.severity = *r.Severity
	}
	if len(r.Defaults) > 0 {
		rule.defaults = map[string]bool{}
		for _, k := range r.Defaults {
			rule.defaults[k] = true
		}
	}
	return rule
}

// recordedHave is the run's results the first entries case of a tool version
// holds in its have: the recording that stands in for the tool's run, which a
// plugin whose entries come from the tool's own output reads. Only the results
// of running the tool are kept: a read result is the recording's
// read of other files, which a plugin that reads files would read in place of
// the preset's, so a recording of reads alone gives the read-back no result.
// reads is whether that have held a read result: the plugin reads files, so the
// read-back hands it the preset's files as a read; a plugin whose
// recording holds none reads no files, and is given the preset in its config
// alone, once, as a check would, so the preset is not counted twice against the
// entries cap. found is false where no case of that version holds a have.
func recordedHave(b Bundle, version string) (have []plugin.Result, reads, found bool) {
	for _, c := range read(b, plugin.OpEntries) {
		if req, ok := c.req.(*plugin.EntriesRequest); ok && req.ToolVersion == version && len(req.Have) > 0 {
			for _, r := range req.Have {
				switch r.Kind {
				case plugin.KindRun:
					have = append(have, r)
				case plugin.KindRead:
					reads = true
				}
			}
			return have, reads, true
		}
	}
	return nil, false, false
}

// readPlace is where the read of the preset's files stands among the recorded
// results, inside the contract's bounds (a round is 0 to 2, a step 0 to 15): in
// the last recorded round at the step after its last one while that is at most
// 15, else at the start of the next round while that is at most 2. ok is false
// where no step is left.
func readPlace(have []plugin.Result) (round, step int, ok bool) {
	const lastRound, lastStep = 2, 15
	if len(have) == 0 {
		return 0, 0, true
	}
	for _, h := range have {
		if h.Round > round || (h.Round == round && h.Step > step) {
			round, step = h.Round, h.Step
		}
	}
	if step < lastStep {
		return round, step + 1, true
	}
	if round < lastRound {
		return round + 1, 0, true
	}
	return 0, 0, false
}

// recording is what the first entries case of a tool version holds of a run:
// the run results of its have, and whether it also held a read.
type recording struct {
	have  []plugin.Result
	reads bool
}

// split is what a read-back of target t hands the plugin: the preset's files
// as the config and the have. A plugin whose recording held no read gets the
// preset in its config alone, once. One whose recording held a read is asked
// for its plan, with the preset as the config, and the files its read globs
// match are handed over as a read result, in the first place after the
// recorded runs. A file a read takes is left out of the config, as the
// engine leaves it out (rounds.go unread), so it counts once
// against the entries cap; the plan is asked with the whole preset as the
// config. The declarative SDK reads its rule files from
// the read and from nowhere else. A plan that asks for no read, or fails, gets no read.
func (rec recording) split(ctx context.Context, p Caller, version string, t plugin.Target, built []plugin.BuiltFile) ([]plugin.Config, []plugin.Result) {
	all := make([]plugin.Config, 0, len(built))
	for _, f := range built {
		tx := f.Text
		all = append(all, plugin.Config{Path: f.Path, Data: &plugin.Bytes{Text: &tx}})
	}
	if !rec.reads {
		return all, rec.have
	}
	round, step, _ := readPlace(rec.have)
	globs := rec.globs(ctx, p, version, t, all, round)
	if globs == nil {
		return all, rec.have
	}
	var files []plugin.File
	read := map[string]bool{}
	for _, f := range built {
		if matches(globs, f.Path) {
			tx := f.Text
			files = append(files, plugin.File{Path: f.Path, Data: plugin.Bytes{Text: &tx}})
			read[f.Path] = true
		}
	}
	// A file the read took is left out of the config, as the engine leaves it out (rounds.go unread).
	all = slices.DeleteFunc(all, func(c plugin.Config) bool { return read[c.Path] })
	return all, append(slices.Clone(rec.have), plugin.Result{Round: round, Step: step, Kind: plugin.KindRead, Files: files})
}

// globs is the read globs the plugin's plan asks for target t, in the round the
// read stands in, with the preset as the config and, as the engine asks round
// r's plan, only the recorded runs of the rounds before r as the have: the
// steps of a round are planned together, so round 0 sees none. It is nil where
// the plan fails or asks for none, as no glob is then to match.
func (rec recording) globs(ctx context.Context, p Caller, version string, t plugin.Target, cfg []plugin.Config, round int) []pathglob.Glob {
	before := slices.DeleteFunc(slices.Clone(rec.have), func(h plugin.Result) bool { return h.Round >= round })
	plan, err := p.Plan(ctx, plugin.PlanRequest{ToolVersion: version, Config: cfg, Have: before, For: plugin.ForConfig, Target: t, Round: round})
	if err != nil {
		return nil
	}
	var out []pathglob.Glob
	for _, s := range plan.Steps {
		if s.Read == nil || s.Read.Names != nil && *s.Read.Names {
			continue // a read of names takes no file's content
		}
		if g, err := pathglob.Parse(s.Read.Glob); err == nil {
			out = append(out, g)
		}
	}
	return out
}

// matches is whether any of the globs matches path.
func matches(globs []pathglob.Glob, path string) bool {
	return slices.ContainsFunc(globs, func(g pathglob.Glob) bool { return g.Match(path) })
}

// readBack writes the files of each package of a build golden as config, has
// the plugin read them for each target, and says where the entries differ from
// the package's.
func (rb readbackRule) readBack(ctx context.Context, p Caller, name string, req *plugin.BuildRequest, rec recording, r plugin.BuildResponse) ([]string, []string) {
	var what, said []string
	for _, pkg := range req.Packages {
		var built []plugin.BuiltFile
		for _, f := range r.Files {
			if f.Role == plugin.RoleBuilt && f.Folder == pkg.Folder {
				built = append(built, f)
			}
		}
		byTarget, trial := entriesByTarget(pkg.Entries)
		for t, want := range byTarget {
			cfg, have := rec.split(ctx, p, req.ToolVersion, t, built)
			got, err := p.Entries(ctx, plugin.EntriesRequest{ToolVersion: req.ToolVersion, Config: cfg, Have: have, Target: t})
			if err != nil {
				what = append(what, fmt.Sprintf("case %s: reading the built files back for %s failed: %v", name, t, err))
				continue
			}
			held := rb
			held.fromFile = len(req.Inputs) > 0
			red, lines := diff(name, t, want, got.Entries, trial[t], held)
			what, said = append(what, red...), append(said, lines...)
		}
	}
	return what, said
}

// entriesByTarget is the entries a package asks for by target, and apart from
// them the keys of those on trial.
func entriesByTarget(entries []plugin.BuildEntry) (map[plugin.Target][]plugin.PresetEntry, map[plugin.Target]map[string]bool) {
	byTarget := map[plugin.Target][]plugin.PresetEntry{}
	trial := map[plugin.Target]map[string]bool{}
	for _, e := range asked(entries) {
		if !e.Trial {
			byTarget[e.Target] = append(byTarget[e.Target], e)
			continue
		}
		if trial[e.Target] == nil {
			trial[e.Target] = map[string]bool{}
		}
		trial[e.Target][e.Key] = true
	}
	return byTarget, trial
}

// enc is a value's canonical text, "" for one that does not encode.
func enc(v canon.Value) string {
	if v == nil {
		v = canon.Null{}
	}
	out, err := canon.Encode(v, canon.Canonical)
	if err != nil {
		return ""
	}
	return string(out)
}

// severityNotPlaced names each entry read back on with a severity, which a plugin
// whose manifest says it places none cannot have placed.
func severityNotPlaced(name string, t plugin.Target, got []plugin.Entry) []string {
	var what []string
	for _, e := range got {
		if e.On && e.Severity != nil {
			what = append(what, fmt.Sprintf("case %s: %s of %s is read back with a severity, and the manifest's readback says the plugin places none", name, e.Key, t))
		}
	}
	return what
}

// diff says where the entries read back are not the preset's. A key in trial is
// one the preset request carries as a trial entry: the preset leaves it out of
// its files on purpose, so a tool that has it on is not an entry "read back and
// not in the preset". A trial key is excused on that side alone;
// it stays red if it is also a non-trial entry the preset does not read back.
//
// The declaration (build.readback) narrows the comparison and no
// more: with severity false no severity is compared, and one read back is red,
// since a plugin that says it places none cannot place one; a key in defaults
// is the tool's own default, excused on the "read back and not in the preset"
// side alone. An entry the preset holds and the plugin drops or changes is red
// whatever the declaration says. An entry bound off holds when it is read back
// off or not at all, and is red when it is read back on, as audit judges it.
//
// rb.fromFile is whether the request hands the plugin a settings file among its
// preset inputs. What that file says of a key is in the files written, so an
// entry the request gives no options may read back with some: said, not red.
// The golden response holds the written files byte for byte.
func diff(name string, t plugin.Target, want []plugin.PresetEntry, got []plugin.Entry, trial map[string]bool, rb readbackRule) (red, said []string) {
	sev := func(s *plugin.Severity) string {
		if s == nil || !rb.severity {
			return ""
		}
		return string(*s)
	}
	on := map[string]plugin.Entry{}
	for _, e := range got {
		if e.On {
			on[e.Key] = e
		}
	}
	var what []string
	if !rb.severity {
		what = severityNotPlaced(name, t, got)
	}
	what = append(what, exceptRead(name, t, got, rb.except)...)
	for _, w := range want {
		g, ok := on[w.Key]
		switch {
		case w.Off != nil && *w.Off && ok:
			what = append(what, fmt.Sprintf("case %s: %s of %s is bound off in the preset and read back on", name, w.Key, t))
		case w.Off != nil && *w.Off:
			// absent or off is what an entry bound off reads back as
		case !ok:
			what = append(what, fmt.Sprintf("case %s: %s of %s is in the preset and not read back", name, w.Key, t))
		case enc(g.Value) != enc(w.Value) || sev(g.Severity) != sev(w.Severity) ||
			enc(g.Options) != enc(w.Options) && (enc(w.Options) != enc(nil) || !rb.fromFile):
			what = append(what, fmt.Sprintf("case %s: %s of %s reads back with another value, options or severity", name, w.Key, t))
		case enc(g.Options) != enc(w.Options):
			said = append(said, fmt.Sprintf("case %s: %s of %s reads back with options the request does not give; a settings file is among its inputs: not compared", name, w.Key, t))
		}
		delete(on, w.Key)
	}
	for k := range on {
		if trial[k] || rb.defaults[k] {
			continue
		}
		what = append(what, fmt.Sprintf("case %s: %s of %s is read back and not in the preset", name, k, t))
	}
	sort.Strings(what)
	sort.Strings(said)
	return what, said
}

// exceptRead is what is wrong with the except members of entries read back
// from a preset, which holds everywhere: each says except where the manifest
// needs entry-except, as a read by check demands, and none names an exception.
func exceptRead(name string, t plugin.Target, got []plugin.Entry, needed bool) []string {
	var what []string
	for _, e := range got {
		why := ""
		switch {
		case needed && e.Except == nil:
			why = "says no except, which a manifest that needs entry-except says in every entry"
		case !needed && e.Except != nil:
			why = "says except, and the manifest's needs does not name entry-except"
		case len(e.Except) > 0:
			why = "reads back with an exception, and the preset holds everywhere"
		}
		if why != "" {
			what = append(what, fmt.Sprintf("case %s: %s of %s %s", name, plugin.Shown(e.Key), t, why))
		}
	}
	return what
}
