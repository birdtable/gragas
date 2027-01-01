package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// configFloor is the level a read of the config named name runs at, which the
// engine chooses and the plugin cannot lower: a
// config that is JSON or YAML, of any case of its extension, is data and runs
// isolated; every other name may be code the tool loads, and runs only
// sandboxed. A read with no config (name "", the tool on its defaults) is the
// one other that runs isolated: its scratch folder holds no file of the
// repository, so there is nothing the tool could load as code, and release 1
// has no sandboxed adapter to run it at.
// What it does not stop: a tool that searches its working folder and every
// parent for its config can see one in the cache folder's parents, as an a.json
// read can. Those parents belong to the user and the system, never to the
// repository, and host/sandbox refuses a cache folder or a parent that another
// account can write.
// A data config can still load code: a plugins key, say. The engine reads no
// tool's keys, so the plugin says so instead. A manifest whose
// config_loads_code is true (loadsCode) raises every config of the tool to
// sandboxed, whatever its extension. Left out, it is read as true: only a
// manifest that says false gets the floor above. A read with no config stays
// isolated even then, as its scratch folder holds no file the tool could load.
// The name is the repository's, so the extension is read as the
// file system gives it and nothing is trusted but the last dot.
func configFloor(name string, loadsCode bool) (plugin.Level, model.Level) {
	if name == "" {
		return plugin.LevelIsolated, model.Isolated // no config: nothing to load
	}
	if loadsCode {
		return plugin.LevelSandboxed, model.Sandboxed
	}
	if dataConfig(name) {
		return plugin.LevelIsolated, model.Isolated
	}
	return plugin.LevelSandboxed, model.Sandboxed
}

// dataConfig reports whether name's extension is that of a data file.
func dataConfig(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".json", ".yml", ".yaml":
		return true
	}
	return false
}

// loadsCode is the manifest's config_loads_code, true when it is left out.
func loadsCode(m plugin.Tool) bool {
	return m.ConfigLoadsCode == nil || *m.ConfigLoadsCode
}

// unstated adds to a refusal for a missing sandboxed level why the level was
// asked, where only the manifest's silence asked it: every config of configs is
// a data file and the manifest names no dependency folder. A scratch folder that
// reached it, as reached says, has another reason to report, left as it is.
func unstated(m plugin.Tool, configs []string, reached model.Level, err error) error {
	missing := errors.Is(err, port.ErrStepNotReady) || errors.Is(err, port.ErrUnavailable) || errors.Is(err, plugins.ErrNotReady)
	if !missing || reached == model.Sandboxed || m.ConfigLoadsCode != nil || linksDeps(m) || len(configs) == 0 ||
		slices.ContainsFunc(configs, func(c string) bool { return !dataConfig(c) }) {
		return err
	}
	return fmt.Errorf("%w. The plugin does not state whether its config can load code: its manifest leaves config_loads_code out, so the config is read at the sandboxed level, which the settings key sandbox turns on. A newer version of the plugin may state it", err)
}

// configsFloor is the highest floor configFloor gives over names: the one level
// a call that reads several configs at once runs at, so a record and an entries
// call hold the same rule. No name is the floor of no config.
// loadsCode is the manifest's, passed to configFloor for each name, so a record
// of a plugin whose configs load code is held to the floor its entries call is.
func configsFloor(names []string, loadsCode bool) (plugin.Level, model.Level) {
	floor, level := configFloor("", loadsCode)
	for _, n := range names {
		if f, l := configFloor(n, loadsCode); f == plugin.LevelSandboxed {
			// the first that loads code decides: no later name lowers it
			floor, level = f, l
		}
	}
	return floor, level
}

// pluginRead is the ports a read of one config through an opened plugin is made
// with: a scratch folder holding the config, the plan's rounds run by the
// host's step runner bound to the manifest's grants, and the one entries call.
type pluginRead struct {
	// folder is AuditPlugins.folder.
	folder string
	// follows is AuditPlugins.follows.
	follows *releaseAt
	sandbox port.Sandbox
	steps   port.Steps
	note    func(ctx context.Context, n plugin.Noted) error
	root    model.Root
	// asked is the folder the plugins were asked at, which a project in a
	// folder has its tool-paths and its grants' own places under.
	asked model.Root
	// tree and writer mirror the files a read step matches into the scratch
	// folder; a read with neither mirrors nothing.
	tree   port.Tree
	writer port.Writer
	// history opens what lists the tracked files a mirror takes.
	history func() (port.History, error)
	// found, when set, is told the tool the read's steps bound to.
	found func(model.Found)
	// reads, when set, orders this read among the command's others.
	reads *Reads
	// project says the read is of the project's files too, not of the config
	// alone: they are mirrored with or without a config, the read runs at the
	// sandboxed level, and a link among them is not passed over.
	project bool
	// printed, when set, takes what the read's steps printed.
	printed *[]plugin.Result
	// more are the configs a print reads beside the one named, each in that
	// one's folder or below it.
	more []plugin.Config
	// placed are the files gragas placed for the tool, paths of the root.
	placed []string
	// released is AuditPlugins.released.
	released bool
	// untracked is given the first file a step of the read named in full that
	// git does not track.
	untracked *error
}

// release gives back a read's scratch folder. The mirror opened it through
// the writer, and a folder held open is not removed; a read with no writer
// mirrors nothing, so it holds nothing.
func (r pluginRead) release(made model.Scratch) error {
	var held error
	if r.writer != nil {
		held = r.writer.LetGo(made.Dir)
	}
	return errors.Join(held, r.sandbox.Release(made))
}

// placedNames is name and the other configs placed with it: every one decides
// the level, not the one named alone.
func (r pluginRead) placedNames(name string) []string {
	names := []string{name}
	for _, c := range r.more {
		names = append(names, c.Path)
	}
	return names
}

// namedConfig is what the scratch folder and the request hold of the config
// named name, nothing where name is "". keep is the folder it keeps where the
// scratch folder has the project's shape; the others keep it too.
func namedConfig(name, dir, under, at string, data []byte) (keep string, files []model.File, cfg []plugin.Config) {
	if name == "" {
		return "", nil, []plugin.Config{}
	}
	if at != path.Base(name) {
		keep = dir
	}
	text := string(data)
	return keep, []model.File{{Path: path.Join(under, at), Data: data}}, []plugin.Config{{Path: at, Data: &plugin.Bytes{Text: &text}}}
}

// entries is the entries call over the config named name, whose content is
// data, with the floor configFloor gives the name. The scratch folder holds that
// copy and nothing of the repository, and is released whatever happens; a
// folder that did not reach the level the name asks is refused by the step
// runner when a step asks to run.
func (r pluginRead) entries(ctx context.Context, p port.Plugin, tool string, target plugin.Target, name string, data []byte) (out plugin.EntriesResponse, err error) {
	names := r.placedNames(name)
	floor, level := configsFloor(names, loadsCode(p.Manifest()))
	var reached model.Level // none until a folder is made
	defer func() {
		if err != nil && name != "" && r.sandbox.Floor() != model.Sandboxed {
			err = unstated(p.Manifest(), names, reached, err)
		}
	}()
	dir := r.startsIn(name)
	var links depLinks
	// A dependency folder holds code the tool loads, so a read with one runs
	// at the sandboxed level only; below it the step runner refuses, naming
	// the levels.
	if name != "" {
		var ok bool
		if links, ok, err = linksFor(r.tree, p.Manifest(), r.root, dir); err != nil {
			return plugin.EntriesResponse{}, err
		} else if ok {
			floor, level = plugin.LevelSandboxed, model.Sandboxed
		}
	}
	floor, level = r.atLeast(floor, level)
	at, under, links, above := r.configIn(p.Manifest(), name, dir, links, level)
	keep, files, cfg := namedConfig(name, dir, under, at, data)
	if files, cfg, err = alsoPlaced(r.more, dir, keep, under, files, cfg); err != nil {
		return plugin.EntriesResponse{}, err
	}
	sent := placedUnder(r.placed, dir, keep)
	// given back after the folder's release, whose defer is below
	defer r.reads.apart(level)()
	sc, err := r.sandbox.Prepare(ctx, model.Prepare{Level: level, Seconds: lintersSeconds, Config: files, Resolve: links.resolve, Above: links.above})
	if err != nil {
		err = fmt.Errorf("the scratch folder for %s could not be made: %w", tool, links.unmade(err))
		if errors.Is(err, port.ErrUnavailable) && r.sandbox.Floor() == model.Sandboxed {
			err = fmt.Errorf("sandbox missing: %w", err)
		}
		return plugin.EntriesResponse{}, err
	}
	reached = sc.Level
	made := sc
	defer func() {
		if rerr := r.release(made); rerr != nil && err == nil {
			out, err = plugin.EntriesResponse{}, fmt.Errorf("the scratch folder for %s could not be released: %w", tool, rerr)
		}
	}()
	sc = links.within(made)
	p = madeIn(p, sc.Made)
	steps, err := bindSteps(ctx, r.steps, plugin.Scope{Manifest: p.Manifest(), Root: r.root, Folder: r.asked, Scratch: sc, Floor: floor, Note: r.note}, packagesOf{tree: r.tree, of: r.follows, from: dir})
	if err != nil {
		if errors.Is(err, port.ErrStepNotReady) {
			return plugin.EntriesResponse{}, fmt.Errorf("%s is not ready on this machine: %w", tool, err)
		}
		return plugin.EntriesResponse{}, fmt.Errorf("%s could not be started: %w", tool, err)
	}
	if r.found != nil {
		r.found(steps.Tool())
	}
	var untracked error
	r.untracked = &untracked
	runner := noting{together{r.mirrored(steps, p.Manifest(), name, dir, model.Root(sc.Dir), above), steps}, &runsSeen{}}
	got, ran, err := plugins.EntriesRun(ctx, p, runner, plugin.PlanRequest{
		ToolVersion: steps.Tool().Version,
		Scratch:     &sc.Dir,
		Config:      cfg,
		Target:      target,
	}, sent...)
	if err != nil {
		return plugin.EntriesResponse{}, runner.seen.blockMayBe(ctx, r.sandbox.Floor(), fmt.Errorf("%s could not read the config: %w%s", tool, links.saidOf(r.tree, r.root, untrackedOver(ctx, err, untracked)), steps.LeftOut()))
	}
	r.keep(ran)
	got.Held = heldOfRoot(r.placed, sent, got.Held)
	return got, nil
}

// keep hands what the read's steps printed to whoever asked for it.
func (r pluginRead) keep(ran []plugin.Result) {
	if r.printed != nil {
		*r.printed = ran
	}
}

// mirrored is steps with the files a read names copied into the scratch folder
// first: a read of a config, or of the project's own files.
func (r pluginRead) mirrored(steps port.StepRunner, m plugin.Tool, name, dir string, scratch model.Root, above *aboveConfig) plugins.Runner {
	if name == "" && !r.project {
		return steps
	}
	c := closing{StepRunner: steps, tree: r.tree, writer: r.writer, history: r.history, root: r.root, dir: dir, scratch: scratch, whole: r.project, above: above, untracked: r.untracked}
	if folder, placed := project.PlacedIn(name); placed && !r.project {
		c.beside = &besidePlaced{dir: folder, config: path.Base(name)}
	}
	if m.Config == nil || m.Config.Project == nil || !*m.Config.Project {
		own := path.Base(name)
		if above != nil {
			own = path.Join(dir, own)
		}
		// no level: a built file is judged by the lock and not by its kind
		judge := aboveFor(r.tree, r.root, m, model.Sandboxed)
		judge.in = r.folder
		c.own = &configOnly{tool: m.Tool, config: own, judge: judge}
	}
	return c
}

// atLeast raises a read of the project's files, and any read where the
// settings hold every program, to the sandboxed level.
func (r pluginRead) atLeast(floor plugin.Level, level model.Level) (plugin.Level, model.Level) {
	if r.project || r.sandbox.Floor() == model.Sandboxed {
		return plugin.LevelSandboxed, model.Sandboxed
	}
	return floor, level
}

// lintersSeconds is the deadline of a plugin's config read. It sets no memory
// limit: gragas sets none of its own, so a host that holds no run's memory runs
// it.
const lintersSeconds = 60

// onlyBehind is whether every read of a config of m's tool is at the sandboxed
// level, as configFloor and linksFor hold it: the config may load code, or
// the project's dependency folder is linked in with it.
func onlyBehind(m plugin.Tool) bool { return loadsCode(m) || linksDeps(m) }
