package audit

import (
	"context"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// RuleEntry is one rule of a rule file, and the file it was read from.
type RuleEntry struct {
	File  string
	Entry plugin.Entry
}

// RuleConfig is a project's config of a tool that keeps its rules in files of
// their own: the file, what it holds, and how the tool's plugin names them.
type RuleConfig struct {
	Tool, File string
	Data       []byte
	Rules      model.RuleFiles
}

// RulesRead is what the rule files held: the entries in the order of their
// keys, each file or folder that was not read, with why, and why no entry of
// them is sure to hold, "" for no reason.
type RulesRead struct {
	Found  []RuleEntry
	Unread []string
	Unsure string
	// Utils is the config's key for folders of rules to refer to, "" where the
	// config does not set it.
	Utils string
	// Unrun and Refused are NotRun of the reason no rule was read.
	Unrun, Refused bool
	// Uninstalled is NotChecked's of that reason.
	Uninstalled bool
}

// ReadRules reads the rule files cfg names, each by the tool's plugin, as
// check reads them. why is the reason no rule of the tool was read.
func ReadRules(ctx context.Context, repo fs.FS, entries Entries, cfg RuleConfig) (out RulesRead, why string, halt error) {
	dir := path.Dir(cfg.File)
	if dir == "." {
		dir = ""
	}
	in := Input{Repo: repo, Root: repo, Dir: dir, Entries: entries, Weigh: func(Binding, plugin.Entry) (string, []string) { return "", nil }}
	c := config{Tool: cfg.Tool, RuleFiles: &cfg.Rules, File: cfg.File, Data: cfg.Data, Present: true}
	read, why, halt := readRuleFiles(ctx, in, c)
	if halt != nil || why != "" {
		return RulesRead{Unrun: read.unrun, Refused: read.refused, Uninstalled: read.uninstalled}, why, halt
	}
	keys := make([]string, 0, len(read.found))
	for key := range read.found {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		for _, r := range read.found[key] {
			out.Found = append(out.Found, RuleEntry{File: r.file, Entry: r.entry})
		}
	}
	out.Unread, out.Unsure = read.unread, read.unsure
	if read.utils {
		out.Utils = cfg.Rules.Utils
	}
	return out, "", nil
}
