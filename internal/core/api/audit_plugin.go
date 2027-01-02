package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// AuditPlugins is the ports the check reads a tool's config through the tool's
// installed plugin with. A zero value, or one with no
// Root (a folder that could not be opened), reads no tool: every tool's rules
// are not checked, with the reason ErrNoPlugin gives. Plugins is never tested
// for nil (arch.ports.5): the entry points set it from host, always.
//
// Where a plugin of the tool is installed the check asks it; where none is,
// the rules of the tool are not checked, and the reason names the tool and
// how to install a plugin of it (release 1 ships no adapter that answers in
// its place). Each plugin read is a read run in the file journal, begun and
// then ended, the same run the import's read has.
type AuditPlugins struct {
	Plugins port.Plugins
	// Bundles is asked, where no plugin of a tool is found, how the folder comes
	// by one; with none, a plugin is added to the folder itself.
	Bundles port.Bundles
	// Dependencies reads the module a project's manifest names.
	Dependencies port.Dependencies
	Steps        port.Steps
	Sandbox      port.Sandbox
	FileJournal  port.FileJournal
	Clock        port.Clock
	// Tree and Writer mirror the files a read step matches into the scratch
	// folder; with neither, a read mirrors nothing.
	Tree   port.Tree
	Writer port.Writer
	// OpenHistory opens what lists the tracked files a mirror takes. It is
	// asked only when a plugin's plan asks a read step.
	OpenHistory func() (port.History, error)
	// Root is the repository the plugins are installed under.
	Root model.Root
	// folder is the project's folder below Root, "" where Root is it.
	folder string
	// released says the configs read are the release's own, by bare names:
	// each is read as if it stood in the project's folder, and the plugin is
	// handed it by its bare name.
	released bool
	// readRoot is the repository's root, which the configs a plugin reads are
	// named from, where Root, the folder its plugins are asked at, may lie
	// below it. "" is Root.
	readRoot model.Root
	// Command and Engine name the run in the journal.
	Command, Engine string
	// Found, when set, is told each tool a read bound, for the state file.
	Found *FoundTools
	// Reads, when set, has a read wait its turn on a root another run holds.
	// It is one command's, shared by its reads.
	Reads *Reads
	// printed, when set, takes what the steps of a read printed.
	printed *[]plugin.Result
	// prints, when set, keeps the reads of one judgement for its prints.
	prints *keptPrints
	// shared is the run of reads going side by side; nil, each read has
	// its own.
	shared *sharedRead
	// folderRun is a run over a --try-rulebook folder, which is told of no way
	// to add a plugin: only the plugins the project's lock names are read.
	folderRun bool
	// placed are the files gragas placed in the project by tool, paths of the
	// root, which a read of a tool's config names to a plugin that can say
	// which of them it holds.
	placed map[string][]string
	// follows is the release whose installed package a plugin that starts no
	// program is read by; nil where the run knows none, and it is not ready.
	follows *releaseAt
}

// entries is the check's audit.Entries: a tool's installed plugin where there
// is one, and the refusal ErrNoPlugin gives where there is none. tested is the
// tested set of the book the check reads, which picks the plugin of a tool as it
// picks it for the rank and the preset; nil where there is none.
func (a AuditPlugins) entries(tested *model.Tested, sources []audit.Source) audit.Entries {
	if a.Root == "" {
		return func(tool string) (audit.EntriesCall, string, string) {
			return nil, "", noPluginFor(tool, noConfigRead, addedHere).Error()
		}
	}
	return func(tool string) (audit.EntriesCall, string, string) {
		project := slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Tool == tool && s.Project })
		return func(ctx context.Context, in plugin.PlanRequest) (plugin.EntriesResponse, error) {
			p, found, err := pluginOf(ctx, a.Plugins, a.Root, tool, tested)
			if err != nil {
				return plugin.EntriesResponse{}, err
			}
			if !found {
				return plugin.EntriesResponse{}, a.none(ctx, tool, noConfigRead)
			}
			return a.read(ctx, p, tool, project, in)
		}, "", ""
	}
}

// none is the error of a run that finds no plugin of tool under the root, so
// that it cannot do what cannot says.
func (a AuditPlugins) none(ctx context.Context, tool, cannot string) error {
	if a.folderRun {
		return unlockedPluginError{cannot}
	}
	way, err := pluginWayAt(ctx, a.Bundles, a.Root)
	if err != nil {
		return fmt.Errorf("where the plugins of %s come from: %w", a.Root, err)
	}
	return noPluginFor(tool, cannot, way)
}

// configTarget is the target a tool's config is read at where the caller names
// none: the one the plugin's manifest names first, and source where it names
// none. The entries come from the config, so the first is enough.
func configTarget(m plugin.Tool) plugin.Target {
	if len(m.Targets) > 0 {
		return m.Targets[0]
	}
	return plugin.TargetSource
}

// firstConfig is the name and text of the request's first config, both empty
// where it has none.
func (a AuditPlugins) firstConfig(in plugin.PlanRequest) (string, []byte, error) {
	if len(in.Config) == 0 {
		return "", nil, nil
	}
	c := in.Config[0]
	if c.Data == nil || c.Data.Text == nil {
		return "", nil, fmt.Errorf("%s: the config holds no text", c.Path)
	}
	name := c.Path
	if a.released {
		name = path.Join(a.folder, name)
	}
	return name, []byte(*c.Data.Text), nil
}

// read is the plugin's entries over the request's config, in a read run of its
// own whose close is written whatever ends the read. The plugin is closed after.
func (a AuditPlugins) read(ctx context.Context, p port.Plugin, tool string, project bool, in plugin.PlanRequest) (out plugin.EntriesResponse, err error) {
	defer func() {
		if cerr := p.Close(); cerr != nil && err == nil {
			out, err = plugin.EntriesResponse{}, fmt.Errorf("the plugin of %s could not be closed: %w", tool, cerr)
		}
	}()
	if in.Target == "" {
		in.Target = configTarget(p.Manifest())
	}
	name, data, err := a.firstConfig(in)
	if err != nil {
		return plugin.EntriesResponse{}, err
	}
	// reads side by side share one run, which the one who started them ends
	shared := a.shared
	if shared == nil {
		shared = newSharedRead(a.Reads.journal(ctx, a.FileJournal), a.Clock, a.readAsk(), []string{tool})
	}
	run, err := shared.begin(ctx)
	if err != nil {
		return plugin.EntriesResponse{}, err
	}
	ended := false
	defer func() {
		switch {
		case !ended:
			shared.fail(fmt.Errorf("the read of %s did not end", tool))
		case err != nil:
			shared.fail(err)
		}
		if a.shared != nil {
			return
		}
		if cerr := shared.close(context.WithoutCancel(ctx)); cerr != nil {
			out, err = plugin.EntriesResponse{}, errors.Join(err, cerr)
		}
	}()
	read := pluginRead{released: a.released, folder: a.folder, sandbox: a.Sandbox, steps: a.Reads.steps(a.Steps), note: run.note, root: a.reading(), asked: a.Root, tree: a.Tree, writer: a.Writer, history: a.OpenHistory, project: project, reads: a.Reads, printed: a.printed, prints: a.prints, follows: a.follows}
	if a.Found != nil {
		read.found = func(f model.Found) { a.Found.note(tool, f) }
	}
	if a.printed != nil && len(in.Config) > 1 {
		read.more = in.Config[1:]
	}
	read.placed = a.placed[tool]
	out, err = read.entries(ctx, a.Reads.once(p), tool, in.Target, name, data)
	ended = true
	return out, err
}

func (a AuditPlugins) readAsk() model.ChangeAsk {
	return model.ChangeAsk{Root: a.Root, Command: a.Command, Engine: a.Engine}
}

// installed is the plugins installed under the root, each by name and version,
// in the order Plugins lists them: "" where none is listed or the run has no
// root. A config read for a tool is kept under it, so a plugin that is
// installed, upgraded or removed rereads every set.
func (a AuditPlugins) installed(ctx context.Context) (string, error) {
	if a.Root == "" {
		return "", nil
	}
	refs, err := a.Plugins.List(ctx, string(a.Root))
	if err != nil {
		return "", fmt.Errorf("the plugins installed under %s could not be listed: %w", a.Root, err)
	}
	var b strings.Builder
	for _, ref := range refs {
		b.WriteString(ref.Name + "@" + ref.Version + "\n")
	}
	return b.String(), nil
}

// reading is the root a plugin's reads are counted from.
func (a AuditPlugins) reading() model.Root {
	if a.readRoot != "" {
		return a.readRoot
	}
	return a.Root
}

// startsIn is the folder a read of the config named name starts in, "" for the
// root: the config's own, and with no config the project's.
func (r pluginRead) startsIn(name string) string {
	if name == "" {
		return r.folder
	}
	if dir := path.Dir(name); dir != "." && dir != "/" {
		return dir
	}
	return ""
}
