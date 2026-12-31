package config

// Every file gragas keeps, made in one place (store.state-files.1,
// cli.config.5), and the table that says who writes each (architecture 5.5,
// store.seams.4). A test in internal/cli/root runs every command that writes
// over the in-memory ports and fails on a written path the table does not
// hold.

import (
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/pathglob"
)

// File is one of gragas's own files in its own folders.
type File int

// gragas's own files.
const (
	FileSettings File = iota
	FileTools
	FileRunLog
)

// settingsName and toolsName are the settings file's name and the tools file's
// in the config folder, and notSettings and notTools the names of a YAML file
// there, which is refused and never read.
const (
	settingsName = "settings.json"
	notSettings  = "settings.yaml"
	toolsName    = "tools.json"
	notTools     = "tools.yaml"
)

// Path is where f is, "" when its folder is unknown. Every path of
// gragas's own files is made here.
func (c Config) Path(f File) string {
	switch f {
	case FileSettings:
		if c.Named {
			return c.SettingsFile
		}
		return under(c.ConfigDir, settingsName)
	case FileTools:
		if c.Settings.Tools != "" {
			return c.Settings.Tools
		}
		return under(c.ConfigDir, toolsName)
	case FileRunLog:
		return under(c.StateDir, "runs.jsonl")
	}
	return ""
}

func under(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}

// Place is the folder a kept file is in.
type Place string

// The places gragas keeps files.
const (
	// InRepository: a rulebook repository's tree, the folder -C names.
	InRepository Place = "the repository"
	// InProject: a project's root, in .gragas/ or beside it.
	InProject Place = "the project"
	// InState, InConfig and InCache: gragas's own folders.
	InState  Place = "the state folder"
	InConfig Place = "the config folder"
	InCache  Place = "the cache folder"
)

// StateFile is the project's state file, relative to the project root: the one
// place its path is written, for the table and for the line init prints to keep
// it out of git (store.state-files.1).
const StateFile = ".gragas/state.json"

// PinFile is the project's pin, relative to the project root: the file in
// which a repository names its rulebook. internal/core/project
// reads it, from the name its caller hands it.
const PinFile = ".gragas/pin.json"

// ProjectDir is the folder a project keeps its files in, below its root and,
// for a manifest, below a package of a monorepo.
const ProjectDir = ".gragas"

// ProjectFile is one of the files a project keeps (architecture 7.2).
type ProjectFile int

// A project's files.
const (
	ProjectPin ProjectFile = iota
	ProjectLock
	// ProjectHistory is the project's history: one line for each yes, the
	// run's last step.
	ProjectHistory
	ProjectBaselines
	// ProjectSettings is the project's own settings, over the rulebook's.
	ProjectSettings
	// ProjectHolds is how far the project holds its rules, as the last whole
	// check found it. gragas makes it and git does not take it.
	ProjectHolds
	// ProjectPresets is a folder: the preset files of one tool that gragas
	// places, each as its release ships it.
	ProjectPresets
	ProjectState
	// ProjectManifest is a package's manifest, below the package's folder.
	ProjectManifest
	// ProjectChecks names the project's own checks that hold rules.
	ProjectChecks
	// ProjectLayout names the project's own file sets.
	ProjectLayout
	// ProjectOwners names the places that own what a binding bans.
	ProjectOwners
)

// ProjectFiles is every file a project keeps, in the order architecture 7.2
// names them.
func ProjectFiles() []ProjectFile {
	return []ProjectFile{
		ProjectPin, ProjectLock, ProjectHistory,
		ProjectBaselines, ProjectSettings,
		ProjectChecks, ProjectLayout, ProjectOwners,
		ProjectHolds, ProjectPresets, ProjectState,
		ProjectManifest,
	}
}

// ProjectPath is where f is, relative to the project root and
// slash-separated: every path of a project's files is made here
// (store.state-files.1). of is the tool whose presets ProjectPresets names
// and the package, relative to the root, whose manifest ProjectManifest
// names ("" or "." for the root's own); the other files take "". A presets
// folder ends in a slash.
//
// of is confined to the project: a tool is one name, and a package a path
// in the project, relative to its root, slash-separated, with no empty, . or
// .. step and no backslash or colon. Any other of, like an unknown f, makes
// "", no path, so a writer that takes one from a file or a flag writes
// nowhere outside. A pattern such as * or ** is a name, for the table.
func ProjectPath(f ProjectFile, of string) string {
	switch {
	case f == ProjectPresets && (!inProject(of) || strings.Contains(of, "/")):
		return ""
	case f == ProjectManifest && of != "" && of != "." && !inProject(of):
		return ""
	}
	switch f {
	case ProjectPin:
		return PinFile
	case ProjectLock:
		return path.Join(ProjectDir, "lock.json")
	case ProjectHistory:
		return path.Join(ProjectDir, "history.jsonl")
	case ProjectBaselines:
		return path.Join(ProjectDir, "baseline.jsonl")
	case ProjectChecks:
		return path.Join(ProjectDir, "checks.json")
	case ProjectLayout:
		return path.Join(ProjectDir, "layout.json")
	case ProjectOwners:
		return path.Join(ProjectDir, "owners.json")
	case ProjectSettings:
		return path.Join(ProjectDir, "settings.json")
	case ProjectHolds:
		return path.Join(ProjectDir, "holds.json")
	case ProjectPresets:
		return path.Join(ProjectDir, "presets", of) + "/"
	case ProjectState:
		return StateFile
	case ProjectManifest:
		return path.Join(of, ProjectDir, "manifest.json")
	}
	return ""
}

// inProject is whether s names a path inside the project, as the project's
// readers hold it: relative, slash-separated and clean, never the root
// itself, and with no backslash or colon, which another system reads as a
// separator or a volume.
func inProject(s string) bool {
	return fs.ValidPath(s) && s != "." && !strings.ContainsAny(s, `\:`)
}

// Kept is one row of the table of kept files.
type Kept struct {
	// Names are the files, as path.Match patterns relative to Place.
	Names []string
	Place Place
	// WrittenBy is the command that writes it, "nothing" for a file only
	// a person writes.
	WrittenBy string
	// Rebuilt says whether it can be made again, and how.
	Rebuilt string
	// Durability is how a write lands.
	Durability string
	// Built is whether this build writes it: a row that is not built is the
	// design's, for the milestone that builds it.
	Built bool
}

// Persisted is the table of every file gragas keeps.
func Persisted() []Kept {
	return []Kept{
		{Names: []string{"rulebook/rules.json"},
			Place: InRepository, WrittenBy: "nothing: gen wrote it, and format 3 ended gen", Rebuilt: "no",
			Durability: "replaced whole: a reader sees the old file or the new one", Built: true},
		{Names: []string{"ids.lock", "rulebook/ids.lock"}, Place: InRepository, WrittenBy: "rule new, where the rulebook has the file: one line a new rule",
			Rebuilt: "no, and it lives in the owner's git repository", Durability: "replaced whole, flushed", Built: true},
		{Names: []string{"*.run.lock", "*.root.lock", "log.lock", "*.lock.holder"}, Place: InState,
			WrittenBy: "every run that writes: the run lock of its root for its life, the root lock of a root around apply, prove and cache clear, and the log lock around one line of runs.jsonl",
			Rebuilt:   "not state", Durability: "a kernel advisory lock, and a note of the holder's start time, read for a message alone", Built: true},
		{Names: []string{"runs.jsonl"}, Place: InState, WrittenBy: "gen --apply, and every run that writes, one line at a time under the log lock",
			Rebuilt: "no, but it is a record, not a source", Durability: "append, one JSON line per run", Built: true},
		{Names: []string{settingsName, toolsName}, Place: InConfig, WrittenBy: "nothing: a person writes them",
			Rebuilt: "no", Durability: "not written by gragas"},
		{Names: []string{"history.jsonl"}, Place: InRepository, WrittenBy: "every plan that ends in a rulebook yes",
			Rebuilt: "no, and it lives in the owner's git repository", Durability: "append, one line, flushed"},
		{Names: []string{ProjectPath(ProjectHistory, "")}, Place: InProject, WrittenBy: "every project plan that ends in a yes, as its run's last step; the lock holds no yes",
			Rebuilt: "no, and it lives in the owner's git repository", Durability: "append, one line, flushed"},
		{Names: []string{ProjectPath(ProjectLock, ""), PinFile, ProjectPath(ProjectBaselines, "")}, Place: InProject,
			WrittenBy: "the project plans", Rebuilt: "no, and they live in the owner's git repository", Durability: "replaced whole, flushed"},
		{Names: []string{ProjectPath(ProjectChecks, ""), ProjectPath(ProjectLayout, ""), ProjectPath(ProjectOwners, "")}, Place: InProject, WrittenBy: "nothing: a person writes it",
			Rebuilt: "no, and it lives in the owner's git repository", Durability: "not written by gragas", Built: true},
		{Names: []string{ProjectPath(ProjectPresets, "*") + "*", ProjectPath(ProjectPresets, "*") + "**/*"}, Place: InProject,
			WrittenBy: "the project plans that place a preset: init and preset",
			Rebuilt:   "no, and they live in the owner's git repository; the lock holds each as placed, so an edit shows and is never overwritten", Durability: "replaced whole, flushed"},
		{Names: []string{ProjectPath(ProjectManifest, ""), ProjectPath(ProjectManifest, "**")}, Place: InProject,
			WrittenBy: "the project plans, or a person", Rebuilt: "no, and they live in the owner's git repository", Durability: "replaced whole, flushed"},
		{Names: []string{ProjectPath(ProjectSettings, "")}, Place: InProject, WrittenBy: "nothing: a person writes it",
			Rebuilt: "no, and it lives in the owner's git repository", Durability: "not written by gragas"},
		{Names: []string{ProjectPath(ProjectHolds, "")}, Place: InProject, WrittenBy: "check",
			Rebuilt: "yes, by the next check", Durability: "replaced whole: a reader sees the old file or the new one"},
		{Names: []string{StateFile}, Place: InProject, WrittenBy: "status, check, prove, upgrade",
			Rebuilt: "yes, by the next fetch", Durability: "replaced whole"},
		{Names: []string{"*.files/journal", "*.files/lock", "*.files/holder", "*.files/copies/*/*"}, Place: InState,
			WrittenBy:  "apply and every write of a root's files: the file journal, one folder a root; journal forget and cache clear forget ended runs",
			Rebuilt:    "no, but it is transient: an ended run is kept until it is forgotten",
			Durability: "the journal is append, one line, flushed, and written whole again by a forget; a copy is made once, flushed before its file changes"},
		{Names: []string{ExplainFolder + "/*", ConfigFolder + "/*"}, Place: InCache, WrittenBy: "explain, tools and check, one file a root, named by its digest; cache clear removes one past keep or unreadable",
			Rebuilt: "yes: from the rulebook, the lock and the manifests, or the tools' config, on the next need", Durability: "replaced whole: a reader sees the old file or the new one", Built: true},
		{Names: []string{AnswersFolder + "/*"}, Place: InCache, WrittenBy: "check outside CI, one file a plugin's answer, the oldest of a root removed past its bound; cache clear removes every one",
			Rebuilt: "yes: the plugin is asked again", Durability: "replaced whole: a reader sees the old file or the new one", Built: true},
		{Names: []string{"kept/" + ExplainFolder + "/*", "kept/" + ConfigFolder + "/*", "kept/" + AnswersFolder + "/*"}, Place: InState,
			WrittenBy: "explain, tools and check, each the digest of one kept file of the cache folder, which is used only while it has that digest; cache clear removes one whose file is gone",
			Rebuilt:   "yes: with the kept file, on the next need", Durability: "replaced whole", Built: true},
		{Names: []string{ReleasesFolder + "/*"}, Place: InCache, WrittenBy: "fetch, managed by cache",
			Rebuilt: "yes", Durability: "replaced whole"},
		{Names: []string{CopyFolder + "/*/*.duckdb", CopyFolder + "/*/*.duckdb.sha256", CopyFolder + "/*/.*.tmp"}, Place: InCache, WrittenBy: "validate, explain, coverage, tools and query, for a large rulebook; a new copy removes all but the 8 newest",
			Rebuilt: "yes: from the rule files, on the next need", Durability: "replaced whole", Built: true},
		{Names: []string{"scratch/*"}, Place: InCache, WrittenBy: "prove, one folder a run, removed when the run ends, a cancel included",
			Rebuilt: "yes: each run makes its own", Durability: "made and removed by the run that prepared it; never read by another", Built: true},
		{Names: []string{ToolsFolder + "/*"}, Place: InCache, WrittenBy: "a plugin's step whose grant names cache_vars: gragas makes the folders, and the grant's program writes in them",
			Rebuilt: "yes: a tool's cache, which its next step fills again", Durability: "the program's own; gragas never reads them", Built: true},
	}
}

// Holds is the row of table that holds the file name in place, and whether
// one does. A pattern is a glob of internal/pathglob, so a package's manifest
// is held at any depth.
func Holds(table []Kept, place Place, name string) (Kept, bool) {
	name = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(name)), "./")
	for _, k := range table {
		if k.Place != place {
			continue
		}
		for _, pattern := range k.Names {
			if ok, err := pathglob.Matches(pattern, name); err == nil && ok {
				return k, true
			}
		}
	}
	return Kept{}, false
}

// Where is the place of the absolute path p among c's own folders, and its
// name there, or false when p is in none of them.
func (c Config) Where(p string) (Place, string, bool) {
	for _, d := range []struct {
		place Place
		dir   string
	}{{InState, c.StateDir}, {InConfig, c.ConfigDir}, {InCache, c.CacheDir}} {
		if d.dir == "" {
			continue
		}
		if rel, err := filepath.Rel(d.dir, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return d.place, filepath.ToSlash(rel), true
		}
	}
	return "", "", false
}
