package model

// PluginGrant is one program a plugin may ask the engine to run, as `plugin
// approve` shows it before the yes. Every text is the
// manifest's own, in the form the screen draws: the core escapes it.
type PluginGrant struct {
	// ID is the grant's name: what a run asks for it by.
	ID string `json:"id"`
	// Where is how its program is found: "pinned" for the pinned places
	// alone, "path" for those and one place below the project, "script" for an
	// interpreted script a package manifest names.
	Where string `json:"where"`
	// Path is the place below the project, for Where "path"; else "".
	Path string `json:"path"`
	// Manifest, ScriptAt and Interpreter are a script's package manifest, the
	// JSON pointer of its path there, and the program that runs it; else "".
	Manifest    string `json:"manifest"`
	ScriptAt    string `json:"script_at"`
	Interpreter string `json:"interpreter"`
	// Versions is the range of versions the program is held to; VersionArgv
	// and VersionPattern say how its version is asked and read ("" for the
	// default pattern).
	Versions       string   `json:"versions"`
	VersionArgv    []string `json:"version_argv"`
	VersionPattern string   `json:"version_pattern"`
	// WholeLine is true for a grant with no script: the plugin hands the
	// program the whole command line, and the screen says so.
	WholeLine bool `json:"whole_line"`
	// CacheVars is the variables the program reads where to keep its cache
	// by, each of which the engine points at a folder of its own choosing; empty for none. A trust input as resolve_from is: the
	// screen shows them, and the yes covers them.
	CacheVars []string `json:"cache_vars"`
}

// PluginApproval is what an approval of one installed plugin covers, read from
// its manifest alone: the screen before the yes, and the
// record of it once given. A manifest that is refused has none.
type PluginApproval struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Digest is the bundle's digest as it lies on disk: the one thing an
	// approval is of.
	Digest Digest `json:"digest"`
	// GrantsDigest is the digest of the grants, kept with the approval.
	GrantsDigest Digest `json:"grants_digest"`
	// Held is the grants one by one, by id and digest, sorted: what Approve
	// records and a later screen compares with the prior approval's. Not in
	// the document.
	Held []GrantHeld `json:"-"`
	// Since is how the grants compare with the plugin's prior approval.
	Since GrantsSince `json:"since"`
	Tool  string      `json:"tool"`
	// ToolVersions is the tool versions the plugin serves.
	ToolVersions string        `json:"tool_versions"`
	Grants       []PluginGrant `json:"grants"`
	// Builds are the names of the files the plugin may write below
	// .gragas/presets/<tool>/; ResolveFrom the folder a run links in, "" for
	// none; Install the tool's install words, which the engine prints and
	// never runs.
	Builds []string `json:"builds,omitempty"`
	// Reads is what the manifest's config lets gragas open in the project, a
	// line each; the grants' digest covers it.
	Reads       []string `json:"reads,omitempty"`
	ResolveFrom string   `json:"resolve_from"`
	// InstalledAt is where the manifest says a project's package manager puts
	// the tool: the paths whose names gragas reads for its version.
	InstalledAt []string `json:"installed_at,omitempty"`
	// InstalledLink is where the manifest says the project's own link to the
	// tool lies, and VersionEndsAt the character a version ends at in a name of
	// installed_at; each "" for none.
	InstalledLink string   `json:"installed_link,omitempty"`
	VersionEndsAt string   `json:"version_ends_at,omitempty"`
	Install       []string `json:"install"`
	// GoModule says, in the screen's words, that the plugin says its tool
	// needs a Go module; "" where it does not say so.
	GoModule string `json:"go_module,omitempty"`
	// RunLine is the tool's own command, which the engine prints for a hook and never runs; "" for none.
	RunLine string `json:"run_line,omitempty"`
	// RunLineAll is that command over the whole tree, for CI; "" for none.
	RunLineAll string `json:"run_line_all,omitempty"`
	// RunLineShown is the line that runs the tool with the file of the role
	// shown, {shown} standing for that file's path; "" for none.
	RunLineShown string `json:"run_line_shown,omitempty"`
	// RunLineConfig is the line that runs the tool on one config of the project
	// below its root, {config} standing for that config's path; "" for none.
	RunLineConfig string `json:"run_line_config,omitempty"`
	// BaselineCommand is the command a person runs once, so that only new
	// findings count; BaselineAt and BaselineValue are the key of the tool's
	// settings and the value a person writes there for the same. A manifest
	// holds one of the two forms or neither, and the engine does neither.
	BaselineCommand string `json:"baseline_command,omitempty"`
	BaselineAt      string `json:"baseline_at,omitempty"`
	BaselineValue   string `json:"baseline_value,omitempty"`
	// Harness is set for a harness plugin alone, which has no tool, grant,
	// preset or install words.
	Harness *PluginHarness `json:"harness,omitempty"`
	// Copy says where the release's copy came from and what vouches for it, for
	// a plugin of a release that no fetch brought here; "" for any other.
	Copy string `json:"copy,omitempty"`
	// Approved is whether Digest is approved on this machine now. Recorded is
	// true on the answer of a run that wrote the approval.
	Approved bool `json:"approved"`
	Recorded bool `json:"recorded"`
}

// Grant changes, as a later approval is compared with the plugin's prior one
// by the grants' ids and digests.
const (
	GrantAdded   = "added"
	GrantRemoved = "removed"
	// GrantChanged is a grant whose id is in both and whose digest is not:
	// its scope or its program changed in place.
	GrantChanged = "changed"
)

// GrantChange is one grant that differs between the prior approval of a
// plugin and the bundle in hand: Change is GrantAdded, GrantRemoved or
// GrantChanged. ID is shown text.
type GrantChange struct {
	ID     string `json:"id"`
	Change string `json:"change"`
}

// GrantsSince is how the grants of a bundle compare with the newest approval
// of a plugin of that name: what `plugin approve` shows beside the grants.
type GrantsSince struct {
	// Prior is the reference the prior approval was shown by, as shown text;
	// "" for a first approval, which has none.
	Prior string `json:"prior"`
	// Recorded is false for a prior approval that kept no grants by id
	// and for a first approval: no comparison was made, and the screen shows
	// every grant.
	Recorded bool `json:"recorded"`
	// Changes is the grants added, removed or changed, sorted by id; empty
	// when Recorded and nothing changed, and always empty when not Recorded.
	Changes []GrantChange `json:"changes"`
}

// PluginHarness is what a harness plugin's approval covers, which runs no
// program: where its files go, and the hook a person will be asked to add.
// Every text is the manifest's own, as shown text.
type PluginHarness struct {
	// Off says that the project has the plugin and is not opted in to it, so
	// gragas writes nothing through it there.
	Off bool `json:"off,omitempty"`
	// Folder is the folder below the project its index and rule files go to,
	// and Index the index's file name in it.
	Folder string `json:"folder"`
	Index  string `json:"index"`
	// FilePattern is the field and its form that attach a rule file by the
	// file patterns of its rules, written at the head of each.
	FilePattern *PluginFilePattern `json:"file_pattern,omitempty"`
	// Hook is the line gragas prints and never writes.
	Hook *PluginHook `json:"hook,omitempty"`
}

// PluginFilePattern is a harness's field for a rule file's patterns, and the
// form it takes them in, "list" or "string".
type PluginFilePattern struct {
	Field string `json:"field"`
	Form  string `json:"form"`
}

// PluginHook is a harness's before-edit hook: the settings file the line is
// added to, the event, the matcher ("" for none) and the words of its command.
type PluginHook struct {
	File    string   `json:"file"`
	Event   string   `json:"event"`
	Matcher string   `json:"matcher"`
	Argv    []string `json:"argv"`
}
