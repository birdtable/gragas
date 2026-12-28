package coreapi

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	lookingFrom  = "https://example.com/rulebook.git"
	otherPackage = "node_modules/@example/other"
)

// lookingFiles is a release whose files say text.
func lookingFiles(text string) map[string]string {
	return map[string]string{"rules.json": "{}", "docs/a.md": text}
}

// lookingWorld is a project with files, and a source that has release 1.0.0,
// which the releases cache holds no copy of.
func lookingWorld(t *testing.T, files map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedRelease(lookingFrom, "v1.0.0", lookingFiles("one\n"))
	return w, w.Seed("/work/project", files)
}

// packagedAt is files as the package at the place at of a project.
func packagedAt(at string, files map[string]string) map[string]string {
	out := map[string]string{}
	for name, text := range files {
		out[at+"/"+name] = text
	}
	return out
}

// lookedFor is a project's entry for release 1.0.0 of lookingFrom.
func lookedFor(root model.Root, fingerprint, at string) model.ProjectRelease {
	return model.ProjectRelease{Root: root, Rulebook: "rulebook", Source: lookingFrom, Version: "1.0.0", Fingerprint: fingerprint, Package: at}
}

// textIn is what docs/a.md of the copy got says.
func textIn(t *testing.T, w *porttest.World, got model.Placed) string {
	t.Helper()
	text, ok := w.File(got.Root, "docs/a.md")
	if !ok {
		t.Fatalf("the copy at %s has no docs/a.md", got.Root)
	}
	return text
}

// notTaken fails the test unless err says that no copy was found and nothing
// was filled for fingerprint.
func notTaken(t *testing.T, w *porttest.World, fingerprint string, err error) {
	t.Helper()
	if !errors.Is(err, port.ErrNotFetched) {
		t.Fatalf("Held = %v; want port.ErrNotFetched", err)
	}
	if ref, ok := errors.AsType[*release.Refused](err); ok {
		t.Errorf("Held = %v; a package that is not taken makes the release no refused one", ref)
	}
	if release.WantForm(release.Want{Source: lookingFrom, Version: "1.0.0", ContentHash: fingerprint, NeedHash: true}) != nil {
		return
	}
	if root, err := w.Ports().Medium.Filled(t.Context(), fingerprint); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("the cache holds %q (%v); want nothing filled", root, err)
	}
}

// TestAReleaseIsLookedForInOneOrder: the copy fetched from the source comes
// first, then the copy filled before, then the installed package, and a copy
// that is found ends the search.
//
// Risk: a package is taken over a copy that was fetched, so a refused copy is
// quietly passed over.
func TestAReleaseIsLookedForInOneOrder(t *testing.T) {
	t.Parallel()
	files := lookingFiles("one\n")
	sum := porttest.TreeSum(files)
	w, root := lookingWorld(t, packagedAt(packagePlace, files))
	p := w.Ports()
	bare := furtherReaders(p, nil).For(lookedFor(root, sum, ""))
	_, err := bare.Held(t.Context(), lookingFrom, "1.0.0")
	notTaken(t, w, sum, err)

	filled, err := furtherReaders(p, nil).For(lookedFor(root, sum, packagePlace)).Held(t.Context(), lookingFrom, "1.0.0")
	if err != nil || !filled.Filled || textIn(t, w, filled) != "one\n" {
		t.Fatalf("Held with the package = %+v, %v; want a copy filled from it", filled, err)
	}
	again, err := bare.Held(t.Context(), lookingFrom, "1.0.0")
	if err != nil || again != filled {
		t.Errorf("Held with no package = %+v, %v; want the copy filled before, %+v", again, err, filled)
	}
	fetched, err := p.Medium.Release(t.Context(), lookingFrom, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	got, err := furtherReaders(p, nil).For(lookedFor(root, sum, packagePlace)).Held(t.Context(), lookingFrom, "1.0.0")
	if err != nil || got.Filled || got.Root != fetched.Root {
		t.Errorf("Held = %+v, %v; want the fetched copy at %s", got, err, fetched.Root)
	}
}

// TestAFetchedCopyIsAnsweredWhateverThePinSays: a fetched copy that is not the
// one recorded is answered as it is found, for its reader to refuse, and the
// package that has the recorded fingerprint is not taken in its place.
//
// Risk: a cache that someone changed is hidden from the person.
func TestAFetchedCopyIsAnsweredWhateverThePinSays(t *testing.T) {
	t.Parallel()
	files := lookingFiles("the recorded one\n")
	sum := porttest.TreeSum(files)
	w, root := lookingWorld(t, packagedAt(packagePlace, files))
	p := w.Ports()
	fetched, err := p.Medium.Release(t.Context(), lookingFrom, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	got, err := furtherReaders(p, nil).For(lookedFor(root, sum, packagePlace)).Held(t.Context(), lookingFrom, "1.0.0")
	if err != nil || got.Filled || got.Root != fetched.Root {
		t.Errorf("Held = %+v, %v; want the fetched copy at %s", got, err, fetched.Root)
	}
	if _, err := p.Medium.Filled(t.Context(), sum); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("Filled = %v; want nothing filled beside a fetched copy", err)
	}
}

// TestEachRulebookIsReadFromItsOwnPackage: with two releases recorded, each is
// filled from the package at its own place and held to its own fingerprint,
// and a medium made for one looks at no package for the other.
//
// Risk: the second rulebook's rules are read from the first one's package.
func TestEachRulebookIsReadFromItsOwnPackage(t *testing.T) {
	t.Parallel()
	one, two := lookingFiles("one\n"), lookingFiles("two\n")
	files := packagedAt(packagePlace, one)
	maps.Copy(files, packagedAt(otherPackage, two))
	w, root := lookingWorld(t, files)
	const otherFrom = "https://example.com/other.git"
	w.SeedRelease(otherFrom, "v2.0.0", two)
	first := lookedFor(root, porttest.TreeSum(one), packagePlace)
	second := model.ProjectRelease{Root: root, Rulebook: "other", Source: otherFrom, Version: "2.0.0", Fingerprint: porttest.TreeSum(two), Package: otherPackage}
	rd := furtherReaders(w.Ports(), nil)
	if _, err := rd.For(first).Held(t.Context(), otherFrom, "2.0.0"); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("the first one's medium answers the second release: %v; want port.ErrNotFetched", err)
	}
	for _, c := range []struct {
		at   model.ProjectRelease
		text string
	}{{first, "one\n"}, {second, "two\n"}} {
		got, err := rd.For(c.at).Held(t.Context(), c.at.Source, c.at.Version)
		if err != nil {
			t.Errorf("%s: %v", c.at.Rulebook, err)
			continue
		}
		if text := textIn(t, w, got); text != c.text {
			t.Errorf("%s is read as %q; want its own package's %q", c.at.Rulebook, text, c.text)
		}
	}
	crossed := second
	crossed.Fingerprint = "t2:" + strings.Repeat("a", 64)
	_, err := rd.For(crossed).Held(t.Context(), otherFrom, "2.0.0")
	notTaken(t, w, crossed.Fingerprint, err)
}

// TestAPlaceTheProjectChoseIsHeldToThePin: the lock's place is the project's
// own word, so what is there is taken only when its files have the recorded
// fingerprint and its folder is inside the project and not git's or gragas's.
// The reason is kept whole for the code and said in fixed words, and the release
// is one that is not fetched.
//
// Risk: a pull request that changes the lock alone chooses the rules it is
// checked by.
func TestAPlaceTheProjectChoseIsHeldToThePin(t *testing.T) {
	t.Parallel()
	good := lookingFiles("one\n")
	sum := porttest.TreeSum(good)
	changed := lookingFiles("changed\n")
	more := lookingFiles("one\n")
	more["more.md"] = "more\n"
	for name, c := range map[string]struct {
		files map[string]string
		links map[string]string
		at    string
		says  string
	}{
		"another package":           {files: packagedAt(otherPackage, changed), at: otherPackage, says: sum},
		"a changed file":            {files: packagedAt(packagePlace, changed), at: packagePlace, says: sum},
		"a file more":               {files: packagedAt(packagePlace, more), at: packagePlace, says: sum},
		"nothing there":             {at: packagePlace, says: packagePlace},
		"a link out":                {links: map[string]string{packagePlace: "../../../elsewhere"}, at: packagePlace, says: packagePlace},
		"a link into git":           {files: packagedAt(".git/store", good), links: map[string]string{packagePlace: "../../.git/store"}, at: packagePlace, says: errInstalledIn.Error()},
		"a link into gragas":        {files: packagedAt(".gragas/store", good), links: map[string]string{packagePlace: "../../.gragas/store"}, at: packagePlace, says: errInstalledIn.Error()},
		"a place above the project": {at: "../elsewhere", says: errInstalledAt.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := lookingWorld(t, c.files)
			w.Seed("/work/elsewhere", good)
			for at, target := range c.links {
				w.Link(root, at, target)
			}
			_, err := furtherReaders(w.Ports(), nil).For(lookedFor(root, sum, c.at)).Held(t.Context(), lookingFrom, "1.0.0")
			notTaken(t, w, sum, err)
			left, ok := errors.AsType[*packageLeft](err)
			if !ok || !strings.Contains(left.why.Error(), c.says) {
				t.Fatalf("Held = %v; want a package left, for the reason %q", err, c.says)
			}
			if said := err.Error(); !strings.HasSuffix(said, "; "+packageReason(c.at, left.why)) || strings.Contains(said, sum) {
				t.Errorf("Held says %q; want the reason in its fixed words alone", said)
			}
		})
	}
}

// TestAFilesNameInAPackageIsNotSaid: a package that is refused for one file
// says nothing of the file, whose name may hold a word of the names list.
//
// Risk: a marked word is printed from a folder anyone can put a file in.
func TestAFilesNameInAPackageIsNotSaid(t *testing.T) {
	t.Parallel()
	const marked = "zorbquux"
	good := lookingFiles("one\n")
	sum := porttest.TreeSum(good)
	for name, link := range map[string]bool{"a file more": false, "a link": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := packagedAt(packagePlace, good)
			if !link {
				files[packagePlace+"/"+marked+".md"] = "more\n"
			}
			w, root := lookingWorld(t, files)
			if link {
				w.Link(root, packagePlace+"/"+marked, "docs/a.md")
			}
			say := func(word string) string { return strings.ReplaceAll(word, marked, "(hidden)") }
			_, err := furtherReaders(w.Ports(), say).For(lookedFor(root, sum, packagePlace)).Held(t.Context(), lookingFrom, "1.0.0")
			notTaken(t, w, sum, err)
			if strings.Contains(err.Error(), marked) {
				t.Errorf("Held says %q; want no name of a file", err)
			}
		})
	}
}

// TestAPinWithNoHashTakesNoPackage: with no fingerprint recorded, or one in no
// form gragas reads, nothing holds a package, so none is opened.
//
// Risk: a first pin is set to whatever is installed.
func TestAPinWithNoHashTakesNoPackage(t *testing.T) {
	t.Parallel()
	for name, hash := range map[string]string{"none": "", "no form": "sha256:1"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := lookingWorld(t, packagedAt(packagePlace, lookingFiles("one\n")))
			p := w.Ports()
			tree := &rootsOpened{Tree: p.Tree}
			p.Tree = tree
			_, err := furtherReaders(p, nil).For(lookedFor(root, hash, packagePlace)).Held(t.Context(), lookingFrom, "1.0.0")
			notTaken(t, w, hash, err)
			if len(tree.opened) > 0 {
				t.Errorf("opened %v; want no folder opened", tree.opened)
			}
		})
	}
}

// TestALookByAHashIsLookingsOwn: a look for a release by a hash the caller has
// answers what looking does, in its order: the fetched copy, the filled one,
// and the package where a place is given. A hash that is empty or in no form is
// refused, and is not taken for a release that is not here.
//
// Risk: a release with no hash is told as not fetched, so its reader goes on to
// the source; or a look that names no package fills a copy from one.
func TestALookByAHashIsLookingsOwn(t *testing.T) {
	t.Parallel()
	files := lookingFiles("one\n")
	w, root := lookingWorld(t, packagedAt(packagePlace, files))
	p := w.Ports()
	want := release.Want{Source: lookingFrom, Version: "1.0.0", ContentHash: porttest.TreeSum(files), Name: "rulebook"}
	for cause, hash := range map[release.Cause]string{release.HashEmpty: "", release.HashForm: "main"} {
		bad := want
		bad.ContentHash = hash
		_, err := lookedUp(t.Context(), p, bad, root, packagePlace)
		if ref, ok := errors.AsType[*release.Refused](err); !ok || ref.Cause != cause || errors.Is(err, port.ErrNotFetched) {
			t.Errorf("a look by the hash %q = %v; want it refused as %s", hash, err, cause)
		}
	}
	_, err := lookedUp(t.Context(), p, want, root, "")
	notTaken(t, w, want.ContentHash, err)

	filled, err := lookedUp(t.Context(), p, want, root, packagePlace)
	if err != nil || !filled.Filled || textIn(t, w, filled) != "one\n" {
		t.Fatalf("a look with the package = %+v, %v; want a copy filled from it", filled, err)
	}
	if again, err := lookedUp(t.Context(), p, want, "", ""); err != nil || again != filled {
		t.Errorf("a look with no package = %+v, %v; want the copy filled before, %+v", again, err, filled)
	}
	fetched, err := p.Medium.Release(t.Context(), lookingFrom, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := lookedUp(t.Context(), p, want, root, packagePlace); err != nil || got.Filled || got.Root != fetched.Root {
		t.Errorf("a look = %+v, %v; want the fetched copy at %s", got, err, fetched.Root)
	}
}

// askedInOrder is a medium that keeps what was asked of the source and what was
// filled, in order.
type askedInOrder struct {
	port.Medium
	calls []string
}

func (m *askedInOrder) Release(ctx context.Context, from, version string) (model.Placed, error) {
	m.calls = append(m.calls, "release")
	return m.Medium.Release(ctx, from, version)
}

func (m *askedInOrder) Tag(ctx context.Context, from, version string) (model.TagInfo, error) {
	m.calls = append(m.calls, "tag")
	return m.Medium.Tag(ctx, from, version)
}

func (m *askedInOrder) Fill(ctx context.Context, hash string, files func(put func(string, []byte) error) error) (model.Root, error) {
	m.calls = append(m.calls, "fill")
	return m.Medium.Fill(ctx, hash, files)
}

// TestNoPackageFillsACopyBeforeItsTagIsAsked: the release's package is
// installed, and no copy of it is in the releases cache. Where only a copy
// that is there already may be read, nothing is filled. Where the package is
// taken, the tag is asked first.
//
// Risk: a look made before the tag's word names the package, so what a pull
// request installed fills the cache by a hash that it wrote itself. Planted: the
// package's place in the look of each of the first three.
func TestNoPackageFillsACopyBeforeItsTagIsAsked(t *testing.T) {
	t.Parallel()
	files := lookingFiles("one\n")
	sum := porttest.TreeSum(files)
	pin := pinned{role: "project", rulebook: "rulebook", version: "1.0.0", source: lookingFrom, hash: sum, field: "the lock"}
	rs := Releases{Cache: "/cache/releases", Fetch: true}
	for name, c := range map[string]struct {
		read func(ctx context.Context, p port.Ports, root model.Root) error
		want string
	}{
		"init, no package named": {want: "release", read: func(ctx context.Context, p port.Ports, root model.Root) error {
			_, err := (&InitPackage{Root: root}).read(ctx, p, rs, pin, true)
			return err
		}},
		"upgrade, the lock's release": {want: "release", read: func(ctx context.Context, p port.Ports, root model.Root) error {
			_, err := (&upgradePackages{to: InitPackage{Root: root}}).ofLock(ctx, p, rs, pin)
			return err
		}},
		"a copy by a typed hash": {want: "", read: func(ctx context.Context, p port.Ports, _ model.Root) error {
			_, err := filledCopy(ctx, p, Releases{Cache: rs.Cache}, pin)
			return err
		}},
		"init, the package named": {want: "tag, fill", read: func(ctx context.Context, p port.Ports, root model.Root) error {
			_, err := (&InitPackage{Root: root, Name: rulesPackage}).read(ctx, p, rs, pin, false)
			return err
		}},
		"upgrade, the target": {want: "tag, fill", read: func(ctx context.Context, p port.Ports, root model.Root) error {
			_, err := new(upgradePackages).target(root, packagePlace)(ctx, p, rs, pin)
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := lookingWorld(t, packagedAt(packagePlace, files))
			w.Seed(rs.Cache, map[string]string{})
			w.SeedTag(lookingFrom, "v1.0.0", strings.Repeat("c", 40), porttest.TagMessage("rulebook", "1.0.0", sum))
			p := w.Ports()
			asked := &askedInOrder{Medium: p.Medium}
			p.Medium = asked
			// the files are no whole rulebook, so each read ends on an error
			err := c.read(t.Context(), p, root)
			if got := strings.Join(asked.calls, ", "); got != c.want {
				t.Errorf("the medium was asked %q, and the read ended on %v; want %q", got, err, c.want)
			}
		})
	}
}
