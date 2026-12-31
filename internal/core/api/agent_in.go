package coreapi

// The opt-in of a harness (S17, S67): a plugin of the project that is approved
// here, and the files planned from the rules of the lock's release.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// harnessHere is one harness plugin as this machine can open it: its entry of
// the lock, what it says, and the digest of the bundle that was approved.
type harnessHere struct {
	entry model.LockPlugin
	spec  plugin.HarnessSpec
	read  model.Digest
}

// unasked is a plugin that could not be asked after: the list of those
// installed, or of this machine's approvals, was not read.
type unasked struct{ error }

func (u unasked) Unwrap() error { return u.error }

// harnessAt opens the harness plugin name of the project in root as from has it:
// the newest version its lock names. One that is not there, is a tool's, names
// an index that does not end in .md or .mdc, or is not approved on this machine
// is refused, each said as what it is. No module is run.
func harnessAt(ctx context.Context, trust port.Trust, from harnessesFrom, root model.Root, name string) (harnessHere, error) {
	refs, err := from.bundles.List(ctx, string(root))
	if err != nil {
		return harnessHere{}, unasked{fmt.Errorf("the plugins installed under %s could not be listed: %w", root, err)}
	}
	if !slices.ContainsFunc(refs, func(r model.PluginRef) bool { return r.Name == name }) {
		return harnessHere{}, from.missing(ctx, root, name)
	}
	ref, err := newestOf(refs, name)
	if err != nil {
		return harnessHere{}, err
	}
	b, err := from.bundles.Read(ctx, string(root), ref)
	if errors.Is(err, port.ErrNotInstalled) {
		return harnessHere{}, from.missing(ctx, root, name)
	}
	if err != nil {
		return harnessHere{}, fmt.Errorf("the plugin %s: %w", name, err)
	}
	m, err := pluginbundle.Installable(ref, b)
	if err != nil {
		return harnessHere{}, fmt.Errorf("the plugin %s: %w", name, err)
	}
	if m.Harness == nil {
		return harnessHere{}, &apply.RefusedError{Reason: name + " is a tool's plugin, not a harness's", Hint: "gragas plugin list"}
	}
	// the rule files take the index's ending, so no file of another kind is written
	if index := m.Harness.Harness.Index; !project.Markdown(index) {
		end := path.Ext(index)
		if end == "" {
			end = "no ending"
		}
		return harnessHere{}, &apply.RefusedError{Reason: "the harness plugin " + name + " names an index with " + end + ": the index and the rule files end in .md or .mdc and nothing else", Hint: "gragas plugin list"}
	}
	approved, err := trust.Approved(ctx, b.Read)
	if err != nil {
		return harnessHere{}, unasked{fmt.Errorf("the approvals of this machine: %w", err)}
	}
	if !approved {
		return harnessHere{}, &apply.NotReadyError{Reason: "the harness plugin " + name + " " + ref.Version + " is not approved on this machine", Hint: from.approve(name, ref.Version)}
	}
	return harnessHere{entry: model.LockPlugin{Name: name, Version: ref.Version, Digest: string(b.Read)}, spec: m.Harness.Harness, read: b.Read}, nil
}

// AgentsIn opts the project in root in to the harness plugins names, or brings
// the files of one already in up to the lock's release: it writes those files
// and the lock's entry and list, and nothing else of the project. Each plugin
// is opened before anything is planned. The plan names a file gragas did not
// write that it would replace, and one edited since it was written. The change
// is made by the function answered, from the command's two lines, the run id
// and the engine's version.
func AgentsIn(ctx context.Context, p port.Ports, root model.Root, names []string, ask ProjectAsk) func(l Lines, run, engine string) *Change {
	o := openHarnesses(ctx, p.Trust, harnessesFrom{bundles: p.Bundles, line: ask.Line}, root, slices.Compact(slices.Sorted(slices.Values(names))))
	return func(l Lines, run, engine string) *Change { return pinFirst(o.change(p, root, ask, l, run, engine)) }
}

// opened are the harnesses of an opt-in as they were opened: the names, where
// from, those that could be, the first refusal, and the files a change of them
// may write.
type opened struct {
	names, scope []string
	open         []harnessHere
	refused      error
	from         harnessesFrom
}

func openHarnesses(ctx context.Context, trust port.Trust, from harnessesFrom, root model.Root, names []string) opened {
	o := opened{from: from, names: names, scope: []string{projectLockPath, format.ProjectHistoryFile}}
	for _, name := range names {
		h, err := harnessAt(ctx, trust, from, root, name)
		if err != nil {
			o.refused = err
			break
		}
		o.open = append(o.open, h)
		o.scope = append(o.scope, path.Join(h.spec.Folder, "*"))
	}
	return o
}

// again opens each harness of o once more, as the run writes: an approval
// withdrawn since the plan, or another bundle under the name, writes nothing.
func (o opened) again(ctx context.Context, trust port.Trust, root model.Root) error {
	for _, was := range o.open {
		now, err := harnessAt(ctx, trust, o.from, root, was.entry.Name)
		if err != nil {
			return err
		}
		if now.read != was.read {
			return &apply.RefusedError{Reason: "the harness plugin " + was.entry.Name + " changed since the plan was shown: nothing is written", Hint: "gragas plugin list"}
		}
	}
	return nil
}

// planned are the files of the harnesses opened, and lock with them and with
// its rows.
func (o opened) planned(ctx context.Context, p port.Ports, root model.Root, ask ProjectAsk, lock model.LockRecord) (agentFiles, model.LockRecord, error) {
	files, err := agentsPlan(ctx, p, root, o.open, lock, ask)
	if err != nil {
		return files, lock, err
	}
	releases, err := eachShipped(ctx, o.from.bundles, root)
	if err != nil {
		return files, lock, err
	}
	lock.Rulebooks = slices.Clone(lock.Rulebooks)
	lock.Head().Plugins, lock.Written = files.plugins, files.written
	return files, lockRows(lock, releases, files.plugins), nil
}

// change is the change that writes the files of the harnesses opened.
func (o opened) change(p port.Ports, root model.Root, ask ProjectAsk, l Lines, run, engine string) *Change {
	var targets []model.Target
	var entries []format.Entry
	var lost, kept, hooks []string
	plan := func(ctx context.Context) (model.Plan, error) {
		who, err := recorded(l.Who)
		if err != nil {
			return model.Plan{}, err
		}
		say, err := planWords(p.Owned, ask.NamesFile)
		if err != nil {
			return model.Plan{}, err
		}
		lock, before, err := projectLockRecord(p.Tree, root)
		if err != nil {
			return model.Plan{}, err
		}
		if o.refused != nil {
			return model.Plan{}, saidRefused(o.refused, say)
		}
		if err := o.again(ctx, p.Trust, root); err != nil {
			return model.Plan{}, saidRefused(err, say)
		}
		was := lock.First().Plugins
		files, lock, err := o.planned(ctx, p, root, ask, lock)
		if err != nil {
			return model.Plan{}, saidRefused(err, say)
		}
		onCI, err := o.from.onCI(ctx, root, was, lock, say)
		if err != nil {
			return model.Plan{}, saidRefused(err, say)
		}
		data, err := project.WriteLockRecord(lock)
		if err != nil {
			return model.Plan{}, fmt.Errorf("the lock with %s: %w", strings.Join(o.names, ", "), err)
		}
		targets, entries, lost = files.targets, entries[:0], lostFiles("", files, say)
		if apply.DigestBytes(data) != before {
			targets = append(targets, model.Target{Path: projectLockPath, Before: before, Data: data})
		}
		for _, h := range o.open {
			entries = append(entries, format.Entry{Kind: "init", Entity: "plugin:" + h.entry.Name + "@" + h.entry.Version})
		}
		kept, hooks = keptLines(files, o.from.line, say, o.names...), hookLines(o.open, o.from.line, say)
		pl := agentsInPlan(o.open, targets, files, o.from.line, say)
		pl.Sections = append(pl.Sections, onCI...)
		pl.Inputs = append(files.inputs, model.Input{Path: projectLockPath, Digest: before})
		pl.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: l.Command}
		return pl, nil
	}
	record := func(y model.Yes) (model.Target, error) {
		return format.ProjectRecord(p.Tree, p.Schema, root, "", entries[0], entries[1:]...)(y)
	}
	ch := NewChange(p, root, Spec{
		Command: l.Command, Applies: l.Applies, Engine: engine, Run: run, Scope: o.scope,
		Plan:   plan,
		Render: func(model.Delta) ([]model.Target, error) { return targets, nil },
		Record: record,
	})
	// a run given --apply prints no plan, so its last words hold the hook lines
	ch.unchanged = func() string { return strings.Join(slices.Concat(kept, hooks), "; ") }
	ch.closing = func() (string, string) {
		return strings.TrimPrefix(alsoLeft(kept)+putBack(lost, ch.ran)+alsoLeft(hooks), "; "), ""
	}
	return ch
}

// saidRefused is err with the sentence of a refusal, or of what is not ready,
// said word by word as say has it. Its line to type stays: the ending leaves out
// one the names list would change. Another error is as it is.
func saidRefused(err error, say func(string) string) error {
	if r, ok := errors.AsType[*apply.RefusedError](err); ok {
		return &apply.RefusedError{Reason: saidSentence(r.Reason, say), Hint: r.Hint, Advice: r.Advice}
	}
	if r, ok := errors.AsType[*apply.NotReadyError](err); ok {
		return &apply.NotReadyError{Reason: saidSentence(r.Reason, say), Hint: r.Hint, Advice: r.Advice}
	}
	return err
}

// approveHint is the line that approves a harness. The name and the version are
// the lock's, so the line maker quotes them; with none the hint names neither.
func approveHint(line LineMaker, name, version string) string {
	if line != nil {
		if typed, err := line([]string{"gragas", "plugin", "approve", name + "@" + version}); err == nil {
			return typed
		}
	}
	return "gragas plugin list"
}

// staleAgents says which command writes each harness's files anew, after
// lines were kept: the plan writes the pin and leaves those files. The name is
// the lock's, so the line maker quotes it; where it makes no line, or say hides
// the name, the note holds no command.
func staleAgents(lock model.LockRecord, answers int, line LineMaker, say func(string) string) (out []string) {
	if answers == 0 {
		return nil
	}
	for _, name := range lockedIn(lock) {
		then := "write them anew for each harness plugin the lock names"
		if line != nil && say(name) == name {
			if typed, err := line([]string{"gragas", "init", "--agents", name, "--apply"}); err == nil {
				then = "type " + typed
			}
		}
		out = append(out, "the files for agents may still name what you kept: "+then)
	}
	return out
}
