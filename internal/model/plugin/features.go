package plugin

import "slices"

// FeatureCacheVars is the feature a manifest needs to hold cache_vars in a
// grant: the engine points each name a grant gives at a folder
// of its own choosing. An engine without it refuses the plugin at open.
const FeatureCacheVars = "cache-vars"

// FeatureOffEntries is the feature a manifest needs to be sent a preset entry
// switched off (PresetEntry.Off, with no severity): the engine sends one to no
// other plugin, and refuses to write that plugin's preset, since a plugin that
// does not know the field would write the entry on.
const FeatureOffEntries = "off-entries"

// FeatureEntryChecker is the feature a manifest needs to be sent where the
// checker code of an entry stands (PresetEntry.Checker): the engine sends the
// member to no other plugin, and builds no entry that names a checker of the
// rulebook's with one that does not need it.
const FeatureEntryChecker = "entry-checker"

// FeatureRefusalList says the engine reads refusals, every refusal of a build,
// in a plugin's error: a plugin sends the list to no engine whose requests
// lack it, and an engine that did not say it takes a list as a broken answer.
const FeatureRefusalList = "refusal-list"

// FeatureToolBaseline is the feature a manifest needs to hold baseline, how
// the engine counts the tool's own baseline file (spec S60): an engine without
// it refuses the plugin at open, so no engine counts a file by a rule it does
// not read.
const FeatureToolBaseline = "tool-baseline"

// FeatureWaiveRule is the feature a manifest needs to hold waive.name_separator
// and {rule} in its waive comment: an engine without it refuses the plugin at
// open and prints no comment with a hole left in it.
const FeatureWaiveRule = "waive-rule"

// FeaturePairTrees is the feature a manifest needs to hold pair_trees, a run
// over a folder of fixtures: an engine without it refuses the plugin at open.
const FeaturePairTrees = "pair-trees"

// FeatureInstalledAt is the feature a manifest needs to hold installed_at,
// where a project's package manager puts the tool: an engine without it refuses
// the plugin at open.
const FeatureInstalledAt = "installed-at"

// FeatureInstalledLink is the feature a manifest needs to hold installed_link,
// where the project's own link to the tool lies: an engine without it refuses
// the plugin at open.
const FeatureInstalledLink = "installed-link"

// FeatureVersionEndsAt is the feature a manifest needs to hold version_ends_at,
// the character a version ends at in a name of installed_at: an engine without
// it refuses the plugin at open.
const FeatureVersionEndsAt = "version-ends-at"

// FeatureMembersAdd is the feature a manifest needs to hold members_add, the
// options under whose object a member only adds: an engine without it refuses
// the plugin at open.
const FeatureMembersAdd = "members-add"

// FeaturePlacedHeld is the feature a manifest needs to be sent placed, the
// files gragas placed for its tool, and to answer held, those of them the
// project's export holds: an engine without it refuses the plugin at open.
const FeaturePlacedHeld = "placed-held"

// FeatureNoProgram is the feature a manifest needs to hold no grant, as a
// plugin that starts no program does: tool_versions then judges the installed
// package of its release. An engine without it refuses the plugin at open.
const FeatureNoProgram = "no-program"

// NoProgram says that x starts no program: it needs no-program and holds no
// grant. A manifest that holds one is read by its grants, whatever it needs.
func (x Tool) NoProgram() bool {
	return len(x.Programs) == 0 && slices.Contains(x.Needs, FeatureNoProgram)
}

// FeatureRootFile is the feature a manifest needs to hold root_file, the built
// file a project may also have at its root: an engine without it refuses the
// plugin at open.
const FeatureRootFile = "root-file"

// FeatureFileEndings is the feature a manifest needs to hold file_endings, the
// endings of the files its tool reads: an engine without it refuses the plugin
// at open.
const FeatureFileEndings = "file-endings"

// CacheVars is the cache_vars of the grant x holds, whichever its form; nil
// for a grant that gives none, or a Program that holds no form.
func (x Program) CacheVars() []string {
	switch {
	case x.Found != nil:
		return x.Found.CacheVars
	case x.At != nil:
		return x.At.CacheVars
	case x.Script != nil:
		return x.Script.CacheVars
	}
	return nil
}

// FeatureFilesRead is the feature a manifest needs for its findings answers to
// say which fixtures the tool read (FindingsResponse.Read): an answer of such a
// plugin with ran true holds read, and no other answer does.
const FeatureFilesRead = "files-read"

// FeatureEntryExcept is the feature a manifest needs for an entry of its
// entries answer to say where it does not hold (except): the core judges each
// exception as it judges the entry.
const FeatureEntryExcept = "entry-except"

// FeatureQuotedGlob is the feature a manifest needs to hold a glob in double
// quotes in a run line or in the line that records.
const FeatureQuotedGlob = "quoted-glob"

// FeatureConfigAtRepository is the feature a manifest needs to hold
// config.at_repository, that the tool takes its config from the root of the
// repository too: an engine without it refuses the plugin.
const FeatureConfigAtRepository = "config-at-repository"

// FeatureJudges is the feature a manifest needs to hold wiring.judges, the
// files its run line collects by itself: an engine without it refuses the
// plugin.
const FeatureJudges = "judges"

// FeatureGoModule is the feature a manifest needs to hold wiring.go_module,
// that its tool needs a Go module: an engine without it refuses the plugin.
const FeatureGoModule = "go-module"

// FeatureRunLineShown is the feature a manifest needs to hold
// wiring.run_line_shown, the line that runs its tool with the file of the role
// shown: an engine without it refuses the plugin.
const FeatureRunLineShown = "run-line-shown"

// FeatureRunLineConfig is the feature a manifest needs to hold
// wiring.run_line_config, the line that runs its tool on one config of the
// project below its root: an engine without it refuses the plugin.
const FeatureRunLineConfig = "run-line-config"

// FeatureReadNames is the feature a manifest needs for a read step of its plan
// to ask for the names of tracked files alone, with no content.
const FeatureReadNames = "read-names"

// FeatureBuiltResults is the feature a manifest needs to be handed the prints
// of its plan in a compare request: results, of the project's own files of one
// folder, and built_results, of the built files alone. Each folder that holds a
// config is a request of its own, since a print names no config.
const FeatureBuiltResults = "built-results"

// FeatureCompareUnseen is the feature a manifest needs for a compare answer to
// hold unseen.
const FeatureCompareUnseen = "compare-unseen"

// HeldTo refuses a member of x that a plugin that needs needs may not answer:
// unseen, empty too, without compare-unseen.
func (x CompareResponse) HeldTo(needs []string) error {
	if x.Unseen != nil && !slices.Contains(needs, FeatureCompareUnseen) {
		return &AnswerError{Path: "/ok/unseen", Why: "the member unseen is answered only by a plugin whose manifest needs " + FeatureCompareUnseen}
	}
	return nil
}

// SentTo is x as a plugin that needs needs is sent it: one that does not need
// built-results is sent results empty and no built_results.
func (x CompareRequest) SentTo(needs []string) CompareRequest {
	if !slices.Contains(needs, FeatureBuiltResults) {
		x.Results, x.BuiltResults = []Result{}, nil
	}
	return x
}
