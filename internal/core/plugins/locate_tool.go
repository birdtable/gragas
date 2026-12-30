package plugins

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// maxToolNames is the most names a folder on a path of installed_at holds: one
// of more is not read, and the version is not known.
const maxToolNames = 10_000

// InstalledTool is a tool as the project's folders have it installed. The
// version is the project's own word, the name of a file or a folder in it: no
// program is run and no file is opened to learn it.
type InstalledTool struct {
	// Folder is the folder the path of installed_at was read from, relative
	// to the project's, which is ".".
	Folder string
	// Pattern is the path of installed_at that has a match, {version} in it.
	Pattern string
	// Version is what stands in the place of {version}.
	Version string
}

// UnknownVersionError is why the project's folders do not say which version of
// a tool is installed. It matches ErrNotLocated. Its text gives no name found in
// the project but a version held to a version's letters.
type UnknownVersionError struct {
	// Folder is the folder the search ended in, relative to the project's,
	// which is ".".
	Folder string
	// Pattern is the path of installed_at the answer is of.
	Pattern string
	// Matches is how many files and folders fit the paths of installed_at in
	// Folder.
	Matches int
	// Why is the reason, in words.
	Why string
	// Err is the cause, nil where the folders were read and do not say it.
	Err error
}

func (e *UnknownVersionError) Error() string {
	return fmt.Sprintf("the installed version is not known: %s in the folder %s: %s", plugin.Shown(e.Pattern), plugin.Shown(e.Folder), e.Why)
}

// Unwrap is ErrNotLocated and the cause.
func (e *UnknownVersionError) Unwrap() []error {
	if e.Err == nil {
		return []error{ErrNotLocated}
	}
	return []error{ErrNotLocated, e.Err}
}

// ToolLocator finds installed tools in one project by the names in its folders.
// It keeps the names of each folder it listed, so a folder that many tools or
// units share, by its own path or through a link, is listed once. It is for one
// goroutine.
type ToolLocator struct {
	tree    port.Tree
	project model.Root
	listed  map[model.Root]namesRead
}

// namesRead is what listing one folder answered.
type namesRead struct {
	names []string
	err   error
}

// NewToolLocator is a locator over project, which tree opened.
func NewToolLocator(tree port.Tree, project model.Root) *ToolLocator {
	return &ToolLocator{tree: tree, project: project, listed: map[model.Root]namesRead{}}
}

// Locate is the version of a tool installed at one of patterns, the paths of its
// plugin's installed_at, in the folder from, relative to the project's, which is
// ".", or in the nearest folder above it that has a first step of one of them.
// The project's folder is the last.
//
// The version is known where exactly one file or folder there fits, over all
// patterns, and what stands for {version} is a version that can be put in order.
// Two that fit are not known, also where both say the same version, and the
// newest is never guessed. A folder that has the first step of a pattern and no
// match ends the search, since a tool above it is not the one from uses. A link
// is followed only inside the project; one that fits and leads out, or to
// nothing, counts as a match, and the version is not known.
//
// Any answer but a version is an UnknownVersionError.
func (l *ToolLocator) Locate(from string, patterns []string) (InstalledTool, error) {
	paths, err := toolPaths(patterns)
	if err != nil {
		return InstalledTool{}, err
	}
	for folder := from; ; folder = path.Dir(folder) {
		there, err := l.there(folder, paths)
		if err != nil {
			return InstalledTool{}, err
		}
		if len(there) > 0 {
			return l.only(folder, there)
		}
		if folder == "." {
			return InstalledTool{}, &UnknownVersionError{Folder: folder, Pattern: patterns[0], Why: "nothing is there, nor in a folder below it on the way to where the search began"}
		}
	}
}

// there is the paths whose first step folder has, by name alone: a link counts,
// wherever it leads.
func (l *ToolLocator) there(folder string, paths []toolPath) ([]toolPath, error) {
	names, err := l.names(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, folderUnread(folder, paths[0].pattern, err)
	}
	var there []toolPath
	for _, p := range paths {
		if slices.ContainsFunc(names, p.begins) {
			there = append(there, p)
		}
	}
	return there, nil
}

// only is the version at the one match of paths in folder.
func (l *ToolLocator) only(folder string, paths []toolPath) (InstalledTool, error) {
	var found []InstalledTool
	astray := false
	for _, p := range paths {
		versions, out, err := l.matches(folder, p)
		if err != nil {
			return InstalledTool{}, err
		}
		astray = astray || out
		for _, v := range versions {
			found = append(found, InstalledTool{Folder: folder, Pattern: p.pattern, Version: v})
		}
	}
	if len(found) == 0 {
		return InstalledTool{}, &UnknownVersionError{Folder: folder, Pattern: paths[0].pattern, Why: "its first step is there, and nothing inside the project fits the whole path"}
	}
	one := found[0]
	why := ""
	switch {
	case len(found) > 1:
		why = fmt.Sprintf("%d files or folders fit the paths the plugin names, and only one may", len(found))
	case astray:
		why = "the one that fits leads out of the project, or to nothing"
	case len(one.Version) > maxLocatedWord:
		why = fmt.Sprintf("what stands for {version} is %d bytes, and a version is at most %d", len(one.Version), maxLocatedWord)
	case !buildVersion.MatchString(one.Version):
		why = "what stands for {version} is no version"
	case strings.Contains(one.Version, "-") || !model.VersionOrdered(one.Version):
		why = fmt.Sprintf("%s is no version that can be held to a range: numbers with dots, and no part after a -", one.Version)
	}
	if why != "" {
		return InstalledTool{}, &UnknownVersionError{Folder: folder, Pattern: one.Pattern, Matches: len(found), Why: why}
	}
	return one, nil
}

// matches is what stands for {version} in each name in folder that fits p, the
// steps after it there too. A name that leads out of the project, or to
// nothing, is one of them, and astray says there is one: what it leads to is not
// read, and beside another match it leaves open which of them the project runs.
func (l *ToolLocator) matches(folder string, p toolPath) (versions []string, astray bool, _ error) {
	parent := path.Join(folder, p.parent)
	names, err := l.names(parent)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, folderUnread(folder, p.pattern, err)
	}
	for _, name := range names {
		version, ok := p.version(name)
		if !ok {
			continue
		}
		_, err := l.tree.Stat(l.project, path.Join(parent, name, p.below))
		switch {
		case err == nil:
			versions = append(versions, version)
		case errors.Is(err, port.ErrOutside):
			versions, astray = append(versions, version), true
		case errors.Is(err, fs.ErrNotExist):
			// The name was listed, so where it is not there itself it is a link to
			// nothing, and else only the steps after it are missing.
			if _, err := l.tree.Stat(l.project, path.Join(parent, name)); err != nil {
				versions, astray = append(versions, version), true
			}
		default:
			return nil, false, folderUnread(folder, p.pattern, err)
		}
	}
	return versions, astray, nil
}

// names is the names in the folder at dir, sorted, a link by its own name. The
// folder is opened by Tree.OpenIn, so a link on the way is followed only inside
// the project.
func (l *ToolLocator) names(dir string) ([]string, error) {
	if dir == "." {
		dir = ""
	}
	folder, err := l.tree.OpenIn(l.project, dir)
	if err != nil {
		return nil, err
	}
	read, ok := l.listed[folder]
	if !ok {
		read.names, read.err = namesOf(l.tree, folder)
		l.listed[folder] = read
	}
	return read.names, read.err
}

// namesOf is the names in the folder root alone, sorted. It reads one more than
// maxToolNames at most, and answers none of a folder that has it.
func namesOf(tree port.Tree, root model.Root) (names []string, err error) {
	view, err := tree.FS(root)
	if err != nil {
		return nil, err
	}
	f, err := view.Open(".")
	if err != nil {
		return nil, fmt.Errorf("open the folder: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	folder, ok := f.(fs.ReadDirFile)
	if !ok {
		return nil, fmt.Errorf("list the folder: %w", errors.ErrUnsupported)
	}
	for len(names) <= maxToolNames {
		entries, err := folder.ReadDir(maxToolNames + 1 - len(names))
		if len(entries) == 0 {
			// The end, or a failure: a read of the rest tells them apart, as it
			// answers no error at the end.
			entries, err = folder.ReadDir(-1)
			if err == nil && len(entries) == 0 {
				slices.Sort(names)
				return names, nil
			}
		}
		if err != nil {
			return nil, fmt.Errorf("list the folder: %w", err)
		}
		for _, e := range entries {
			names = append(names, e.Name())
		}
	}
	return nil, pluginbundle.ErrOverBound
}

// folderUnread is the answer where a folder on the path of pattern could not be read.
func folderUnread(folder, pattern string, err error) error {
	why := "a folder on the path could not be read"
	switch {
	case errors.Is(err, pluginbundle.ErrOverBound):
		why = fmt.Sprintf("a folder on the path holds over %d names", maxToolNames)
	case errors.Is(err, port.ErrOutside):
		why = "a folder on the path leads out of the project"
	}
	return &UnknownVersionError{Folder: folder, Pattern: pattern, Why: why, Err: err}
}

// toolPath is one path of installed_at, cut at its hole.
type toolPath struct {
	// pattern is the path as the manifest has it.
	pattern string
	// parent is the steps before the one with the hole, "" for none, and below
	// the steps after it.
	parent, below string
	// before and after are what the step with the hole has around it.
	before, after string
}

// toolPaths cuts patterns, each held to the form a manifest is held to, so none
// leads out of the folder it is joined to.
func toolPaths(patterns []string) ([]toolPath, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("the plugin names no path its tool is installed at: %w", ErrNotLocated)
	}
	out := make([]toolPath, 0, len(patterns))
	for _, p := range patterns {
		if why := installedAtWhy(p); why != "" {
			return nil, fmt.Errorf("a path of installed_at: %s: %w", why, ErrNotLocated)
		}
		head, tail, _ := strings.Cut(p, "{"+plugin.HoleVersion+"}")
		cut := toolPath{pattern: p, before: head}
		if parent, before, ok := strings.CutLast(head, "/"); ok {
			cut.parent, cut.before = parent, before
		}
		cut.after, cut.below, _ = strings.Cut(tail, "/")
		out = append(out, cut)
	}
	return out, nil
}

// begins is whether name is the first step of p.
func (p toolPath) begins(name string) bool {
	if p.parent == "" {
		_, ok := p.version(name)
		return ok
	}
	first, _, _ := strings.Cut(p.parent, "/")
	return name == first
}

// version is what stands for {version} in name, where name fits the step with
// the hole. It begins with a digit, so ruleset-extra-1.0 is not a ruleset.
func (p toolPath) version(name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, p.before)
	if !ok {
		return "", false
	}
	v, ok := strings.CutSuffix(rest, p.after)
	return v, ok && v != "" && v[0] >= '0' && v[0] <= '9'
}
