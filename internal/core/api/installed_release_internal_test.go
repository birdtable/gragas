package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	rulesPackage = "@example/rulebook"
	packagePlace = "node_modules/" + rulesPackage
)

// rootsOpened is a tree that keeps every folder it was asked to open.
type rootsOpened struct {
	port.Tree
	opened []string
}

func (r *rootsOpened) OpenIn(root model.Root, dir string) (model.Root, error) {
	r.opened = append(r.opened, dir)
	return r.Tree.OpenIn(root, dir)
}

// packageProject is a project with two units, a package in each of holders'
// node_modules, and links, beside a folder that is outside of it.
func packageProject(t *testing.T, holders []string, links map[string]string) (*rootsOpened, model.Root) {
	t.Helper()
	files := map[string]string{"apps/web/x": "", "apps/api/x": ""}
	for _, dir := range holders {
		files[path.Join(dir, packagePlace, "rules.json")] = "{}"
	}
	w := porttest.NewWorld(t)
	root := w.Seed("/work/project", files)
	w.Seed("/work/elsewhere", map[string]string{"rules.json": "{}"})
	w.Seed("/work/node_modules/"+rulesPackage, map[string]string{"rules.json": "{}"})
	for at, target := range links {
		w.Link(root, at, target)
	}
	return &rootsOpened{Tree: w.Ports().Tree}, root
}

// TestThePlaceOfAnInstalledPackageIsTheNearestOne: from a unit's folder up to
// the project's root the nearest package is answered by the path it was found
// by, and none outside the project is.
//
// Risk: a lock names a package of another project, or a place that the next
// install takes away.
func TestThePlaceOfAnInstalledPackageIsTheNearestOne(t *testing.T) {
	t.Parallel()
	inStore := "node_modules/.pnpm/rulebook@1.2.0"
	for name, c := range map[string]struct {
		holders []string
		links   map[string]string
		unit    string
		at      string
		err     error
	}{
		"at the root":                       {holders: []string{""}, at: packagePlace},
		"above the unit":                    {holders: []string{""}, unit: "apps/web", at: packagePlace},
		"in the unit":                       {holders: []string{"", "apps/web"}, unit: "apps/web", at: "apps/web/" + packagePlace},
		"in another unit":                   {holders: []string{"", "apps/web"}, unit: "apps/api", at: packagePlace},
		"none, with one above the project":  {unit: "apps/web"},
		"a link that ends in the project":   {holders: []string{inStore}, links: map[string]string{packagePlace: "../.pnpm/rulebook@1.2.0/" + packagePlace}, unit: "apps/web", at: packagePlace},
		"a link that ends out of a project": {links: map[string]string{packagePlace: "../../../elsewhere"}, unit: "apps/web", err: port.ErrOutside},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree, root := packageProject(t, c.holders, c.links)
			got, err := findPackage(tree, root, c.unit, rulesPackage)
			if got != c.at || !errors.Is(err, c.err) {
				t.Errorf("findPackage(%q) = %q, %v; want %q, %v", c.unit, got, err, c.at, c.err)
			}
		})
	}
}

// TestNoPackageIsLookedForByANameOrAFolderThatLeadsOut: a name that is no
// package's, and a unit's folder that is no path in the project, open no
// folder.
//
// Risk: a name the settings hold is followed out of the packages' folder.
func TestNoPackageIsLookedForByANameOrAFolderThatLeadsOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ unit, pkg string }{
		"no name":                {pkg: ""},
		"the folder above":       {pkg: ".."},
		"a name that climbs":     {pkg: "../rulebook"},
		"a scope that climbs":    {pkg: "@../rulebook"},
		"a scope, then above":    {pkg: "@example/.."},
		"three steps":            {pkg: "@example/rulebook/lib"},
		"a name from the root":   {pkg: "/elsewhere"},
		"a name in a line break": {pkg: "rulebook\n"},
		"a unit that climbs":     {unit: "../elsewhere", pkg: rulesPackage},
		"a unit from the root":   {unit: "/elsewhere", pkg: rulesPackage},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree, root := packageProject(t, []string{""}, nil)
			got, err := findPackage(tree, root, c.unit, c.pkg)
			if err == nil || got != "" || len(tree.opened) != 0 {
				t.Errorf("findPackage(%q, %q) = %q, %v, opened %q; want a refusal and nothing opened", c.unit, c.pkg, got, err, tree.opened)
			}
		})
	}
}

// errOtherFiles is a package that is not the release.
var errOtherFiles = errors.New("other files")

// packageWant is a release that a filled copy can be made for.
func packageWant() release.Want {
	return release.Want{Source: "https://host.example/rules", Version: "1.2.0", ContentHash: release.TreeHash + strings.Repeat("a", 64)}
}

// TestThePackageAtTheLocksPlaceIsTheOnlyOneAsked: the package handed over is
// the one the lock names, one that is not the release is refused with its
// reason, and a nearer or a further one is not asked in its stead.
//
// Risk: a project is judged by a package that nobody put into its lock.
func TestThePackageAtTheLocksPlaceIsTheOnlyOneAsked(t *testing.T) {
	t.Parallel()
	inUnit := "apps/web/" + packagePlace
	for name, c := range map[string]struct {
		holders []string
		links   map[string]string
		at      string
		fill    error
		handed  string // the folder handed over, below the project
		err     error
	}{
		"there":                  {holders: []string{"", "apps/web"}, at: inUnit, handed: inUnit},
		"another release":        {holders: []string{"", "apps/web"}, at: inUnit, fill: errOtherFiles, handed: inUnit, err: errOtherFiles},
		"a link in the tree":     {holders: []string{"store"}, links: map[string]string{packagePlace: "../../store/" + packagePlace}, at: packagePlace, handed: "store/" + packagePlace},
		"gone, with one above":   {holders: []string{""}, at: inUnit, err: fs.ErrNotExist},
		"a link into git":        {holders: []string{".git/store"}, links: map[string]string{packagePlace: "../../.git/store/" + packagePlace}, at: packagePlace, err: errInstalledIn},
		"a link into gragas":     {holders: []string{"apps/web/.gragas"}, links: map[string]string{packagePlace: "../../apps/web/.gragas/" + packagePlace}, at: packagePlace, err: errInstalledIn},
		"a link out of the tree": {links: map[string]string{packagePlace: "../../../elsewhere"}, at: packagePlace, err: port.ErrOutside},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree, root := packageProject(t, c.holders, c.links)
			var handed []model.Root
			fill := func(_ context.Context, pkg model.Root, want release.Want) (model.Placed, error) {
				handed = append(handed, pkg)
				if !want.NeedHash {
					t.Error("the package was handed over with no hash needed")
				}
				return model.Placed{Root: pkg, Filled: true}, c.fill
			}
			got, err := installedPackage{tree: tree, root: root, at: c.at, fill: fill}.release(t.Context(), packageWant())
			if !errors.Is(err, c.err) || got.Filled != (c.err == nil) {
				t.Errorf("release = %+v, %v; want %v", got, err, c.err)
			}
			var wantHanded []model.Root
			if c.handed != "" {
				wantHanded = []model.Root{root + "/" + model.Root(c.handed)}
			}
			if !slices.Equal(handed, wantHanded) {
				t.Errorf("folders handed over: %q; want %q", handed, wantHanded)
			}
		})
	}
}

// TestAPackageNotTakenIsSaidWithoutALogin: the refusal names the place and the
// reason, and neither where the place holds a login.
func TestAPackageNotTakenIsSaidWithoutALogin(t *testing.T) {
	t.Parallel()
	if got := packageNotTaken(packagePlace, errOtherFiles).Error(); !strings.Contains(got, packagePlace) || !strings.Contains(got, errOtherFiles.Error()) {
		t.Errorf("said %q; want the place and the reason", got)
	}
	at := "node_modules/someone:zq12pw@host.example"
	err := packageNotTaken(at, fmt.Errorf("open %s: %w", at, errOtherFiles))
	if strings.Contains(err.Error(), "zq12pw") || !errors.Is(err, errOtherFiles) {
		t.Errorf("said %q; want no login, and an error that is still the reason", err)
	}
}

// TestNoFolderIsOpenedForAPlaceOrAPinThatNamesNoPackage: a lock that names no
// plain place, and a pin with no content hash, open no folder.
//
// Risk: a path the project's own files choose is followed out of the project,
// or a package is taken that no fingerprint holds.
func TestNoFolderIsOpenedForAPlaceOrAPinThatNamesNoPackage(t *testing.T) {
	t.Parallel()
	refusedFor := func(cause release.Cause) func(error) bool {
		return func(err error) bool {
			r, ok := errors.AsType[*release.Refused](err)
			return ok && r.Cause == cause
		}
	}
	is := func(want error) func(error) bool { return func(err error) bool { return errors.Is(err, want) } }
	hash := packageWant().ContentHash
	for name, c := range map[string]struct {
		at, hash string
		why      func(error) bool
	}{
		"no place":                {hash: hash, why: is(errNoInstalledAt)},
		"a place that climbs":     {at: "../elsewhere", hash: hash, why: is(errInstalledAt)},
		"a place from the root":   {at: "/elsewhere", hash: hash, why: is(errInstalledAt)},
		"the project itself":      {at: ".", hash: hash, why: is(errInstalledAt)},
		"a pin with no hash":      {at: packagePlace, why: refusedFor(release.HashEmpty)},
		"a pin with another form": {at: packagePlace, hash: strings.Repeat("a", 64), why: refusedFor(release.HashForm)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree, root := packageProject(t, []string{""}, nil)
			fill := func(context.Context, model.Root, release.Want) (model.Placed, error) {
				t.Error("a package was handed over")
				return model.Placed{}, nil
			}
			want := packageWant()
			want.ContentHash = c.hash
			_, err := installedPackage{tree: tree, root: root, at: c.at, fill: fill}.release(t.Context(), want)
			if err == nil || !c.why(err) || len(tree.opened) != 0 {
				t.Errorf("release = %v, opened %q; want the refusal and nothing opened", err, tree.opened)
			}
		})
	}
}
