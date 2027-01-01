package coreapi

// A plugin that starts no program: its tool is the package its release is
// installed as, and the version is read from that package's own manifest.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// packagesOf is where a run finds the package a release is installed as: of is
// the release, which names it, and from the folder of the config read, relative
// to the project's root. The zero value knows no release. A proof run is one:
// a rulebook's own repository installs no package of itself.
type packagesOf struct {
	tree port.Tree
	of   *releaseAt
	from string
}

// bindSteps is steps bound to s, the one way every caller binds a plugin. For a
// plugin that starts no program the scope is given the installed package, and
// where that cannot be read nothing is bound: the error matches
// port.ErrStepNotReady.
func bindSteps(ctx context.Context, steps port.Steps, s plugin.Scope, in packagesOf) (port.StepRunner, error) {
	if s.Manifest.NoProgram() {
		got, err := in.installed(s.Root, s.Manifest)
		if err != nil {
			return nil, err
		}
		s.Installed = got
	}
	return steps.Bind(ctx, s)
}

// installed is the package nearest to the config's folder, up to root, as
// nearestBuild finds a build: never through a link that leads out of root. A
// release that is not the one held is its own refusal, never a package that is
// missing.
func (in packagesOf) installed(root model.Root, m plugin.Tool) (plugin.Installed, error) {
	if in.of == nil || m.ResolveFrom == nil || m.Locate == nil || m.Locate.Npm == nil {
		return plugin.Installed{}, noPackage(m, "which release the project follows is not known here", nil)
	}
	npm := *m.Locate.Npm
	name, err := in.of.packageName(npm)
	if refused, ok := errors.AsType[*release.Refused](err); ok {
		return plugin.Installed{}, refused
	}
	if err != nil {
		return plugin.Installed{}, noPackage(m, "the release names no package", err)
	}
	from := path.Join("/", in.from)[1:] // relative and inside root, so the way up ends
	c, err := nearestBuild(in.tree, root, dirOrDot(from), installLocate{name: name, resolveFrom: *m.ResolveFrom, npm: npm})
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return plugin.Installed{}, noPackage(m, fmt.Sprintf("the package %s is not installed: no %s from %s up to the project's root holds it", name, *m.ResolveFrom, dirOrDot(from)), nil)
	case errors.Is(err, port.ErrOutside):
		return plugin.Installed{}, noPackage(m, "the installed package "+c.at+" is reached by a link that leads out of the project, so it was not read", nil)
	case err != nil:
		return plugin.Installed{}, noPackage(m, "the installed package "+c.at+" could not be opened", err)
	}
	version, err := plugins.BuildVersion(in.tree, c.dir, name, npm)
	if err != nil {
		return plugin.Installed{}, noPackage(m, "the version of the installed package "+c.at+" could not be read", err)
	}
	return plugin.Installed{Package: name, At: c.at, Version: version}, nil
}

// noPackageError is an installed package a plugin's tool cannot be judged by.
type noPackageError struct {
	says, fix string
	err       error
}

func noPackage(m plugin.Tool, says string, err error) error {
	return &noPackageError{says: says, fix: "install the release at a version inside " + m.ToolVersions + " with the project's package manager", err: err}
}

func (e *noPackageError) Error() string {
	if e.err != nil {
		return e.says + ": " + e.err.Error() + "; " + e.fix
	}
	return e.says + "; " + e.fix
}

// Unwrap is port.ErrStepNotReady, and why the package could not be read.
func (e *noPackageError) Unwrap() []error {
	if e.err == nil {
		return []error{port.ErrStepNotReady}
	}
	return []error{port.ErrStepNotReady, e.err}
}

// following is a with r as the release whose installed package a plugin that
// starts no program is read by.
func (a AuditPlugins) following(r releaseAt) AuditPlugins {
	a.follows = &r
	return a
}

// ofProject is a as check of the project l reads with it, by the release got.
func (a AuditPlugins) ofProject(tree port.Tree, l project.Loaded, got *pinnedRelease) AuditPlugins {
	a = a.following(atRelease(tree, l.Rulebook, got))
	a.readRoot = l.Root
	if l.Folder != "." {
		a.folder = l.Folder
	}
	return a
}

// recordPackages is where a record finds the installed package of m: the
// release the project at root follows, which is asked for only by a plugin that
// starts no program. A project whose release cannot be read knows none.
func recordPackages(ctx context.Context, p port.Ports, root model.Root, m plugin.Tool, configs []string) (packagesOf, error) {
	if !m.NoProgram() {
		return packagesOf{}, nil
	}
	l, err := loadLocked(ctx, p, readersOf(p), "", string(root), projectPinPath)
	if err != nil {
		if ctx.Err() != nil {
			return packagesOf{}, ctx.Err()
		}
		return packagesOf{}, noPackage(m, "the release the project follows could not be read", err)
	}
	of, from := atRelease(p.Tree, l.Rulebook, nil), "."
	if len(configs) > 0 {
		from = path.Dir(configs[0])
	}
	return packagesOf{tree: p.Tree, of: &of, from: from}, nil
}
