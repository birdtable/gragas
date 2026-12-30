package contracttest

import (
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// LinkFiles are what the folder holds when the Links suite starts, beside
// its links: a folder standing for a repository's own, and a file beside.
func LinkFiles() map[string]string {
	return map[string]string{
		"real/HEAD":   "head\n",
		"real/config": "config\n",
		"deep/a.txt":  "a\n",
		"beside.txt":  "beside\n",
	}
}

// LinkPlants are the links the Links suite plants, each path to its target,
// slash-separated and relative to the link's own folder: inside the root, a
// folder, a file, a target that is missing, and a link below a folder that
// is real; out, a folder beside the root that BeyondFiles fills; and two that
// lead to each other.
func LinkPlants() map[string]string {
	return map[string]string{
		"state":         "real",
		"history.jsonl": "real/config",
		"dangling":      "real/gone",
		"deep/via":      "../real",
		"out":           "../" + Beyond,
		"round":         "about",
		"about":         "round",
	}
}

// Beyond is the folder beside the root, the one the link "out" leads to.
const Beyond = "beyond"

// BeyondFiles are what Beyond holds. A maker on disk plants them there, next
// to the folder it answers, so a refusal through the link is of a file that
// is there; the fake world holds no file outside its roots and plants none.
func BeyondFiles() map[string]string {
	return map[string]string{"secret": "outside\n"}
}

// LinksMaker makes the Tree and the Writer under test over a folder holding
// files and links, as LinkFiles and LinkPlants give them: the Tree, which
// opened nothing yet, the Writer that writes in its roots, and the folder.
type LinksMaker func(t *testing.T, files, links map[string]string) (tree port.Tree, w port.Writer, dir string)

// Links runs the suite of links inside a root: a link at any
// component of a path, the last included, is refused for Replace, Append,
// Remove and Read, matching port.ErrOutside and naming the component, and what it
// leads to is left as it was. A link on no path written or read stops
// nothing. ReadWithin of LinkedName alone reads through a link that stays
// inside, and is ErrOutside with no bytes for one that leads out. Within answers a path whose last part is a link that leads inside
// with port.ErrLinked and places it nowhere. List gives a link as one special
// entry and follows one only on the folder asked for. That the error
// names where the link leads is held by the guard's own tests, which read
// the refusal, not by this suite, which reads no error's text (go.errors.8).
func Links(t *testing.T, build LinksMaker) {
	t.Helper()
	open := func(t *testing.T) (port.Tree, port.Writer, model.Root) {
		t.Helper()
		tr, w, dir := build(t, LinkFiles(), LinkPlants())
		root, err := tr.Open(dir)
		if err != nil {
			t.Fatalf("Open(%q) = %v", dir, err)
		}
		return tr, w, root
	}
	cases := []struct{ name, path, link string }{
		{"a link as a middle component", "state/HEAD", "state"},
		{"a link as the last component", "history.jsonl", "history.jsonl"},
		{"a link to a target that is missing", "dangling", "dangling"},
		{"a link below a real folder", "deep/via/config", "deep/via"},
	}
	for _, c := range cases {
		t.Run(c.name+" is refused for Replace, ReplaceFrom, Remove and Read", func(t *testing.T) {
			tr, w, root := open(t)
			refusedAt(t, "Read", c.path, c.link, func() error { _, err := tr.Read(root, c.path); return err })
			refusedAt(t, "Replace", c.path, c.link, func() error { return w.Replace(root, c.path, []byte("x\n")) })
			refusedAt(t, "ReplaceFrom", c.path, c.link, func() error { return w.ReplaceFrom(root, c.path, strings.NewReader("x\n")) })
			refusedAt(t, "Remove", c.path, c.link, func() error { return w.Remove(root, c.path) })
			for p, want := range LinkFiles() {
				holds(t, tr, root, p, want)
			}
			if _, err := tr.Read(root, "real/gone"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("a refused write made the link's missing target: Read(real/gone) = %v", err)
			}
		})
	}
	t.Run("Within: a path whose last part is a link that leads inside is ErrLinked", func(t *testing.T) { linkedLast(t, build) })
	t.Run("the control: the same files by their real paths, and a link beside, write and read", func(t *testing.T) {
		tr, w, root := open(t)
		if err := w.Replace(root, "real/HEAD", []byte("new\n")); err != nil {
			t.Errorf("Replace(real/HEAD) = %v", err)
		}
		if err := w.Replace(root, "deep/fresh/b.txt", []byte("b\n")); err != nil {
			t.Errorf("Replace(deep/fresh/b.txt) = %v", err)
		}
		if err := w.Replace(root, "beside.txt", []byte("beside\nmore\n")); err != nil {
			t.Errorf("Replace(beside.txt) = %v", err)
		}
		holds(t, tr, root, "real/HEAD", "new\n")
		holds(t, tr, root, "deep/fresh/b.txt", "b\n")
		holds(t, tr, root, "deep/a.txt", "a\n")
		holds(t, tr, root, "beside.txt", "beside\nmore\n")
	})
	linksOpened(t, open)
}

// linksOpened is the rows of OpenIn and FS over links: a folder
// reached through a link that stays inside opens as the folder it leads to,
// and one through a link that leads out is ErrOutside. The view opens a file
// as Read does, so a link at any step, inside or out, is refused there.
func linksOpened(t *testing.T, open func(t *testing.T) (port.Tree, port.Writer, model.Root)) {
	t.Helper()
	rows := []treeRow{
		{"List gives each link as one special entry and nothing from behind it", listedLinks},
		{"List of a link to a folder inside lists that folder under the link", listedThroughLink},
		{"a folder through a link inside opens as the folder it leads to", openInThroughLink},
		{"a folder through a link that leads out is ErrOutside", func(t *testing.T, tr port.Tree, root model.Root) {
			t.Helper()
			openInRefused(t, tr, root, []string{"out", "out/deeper"})
		}},
		{"Stat answers what a link inside leads to, and one that leads out, or round, is ErrOutside", statThroughLink},
		{"a folder opened in the view gives its names in parts, each link by its own name", viewFolderInParts},
		{"a file through a link at any step, inside or out, is refused in the view", viewThroughLink},
		{"ReadWithin of LinkedName reads a file through a link inside, at any step", linkedNameInside},
		{"ReadWithin of LinkedName through a link that leads out, or round, is ErrOutside with no bytes", linkedNameOutside},
		{"ReadWithin of SoleName and of AnyName through a link is ErrOutside with no bytes", namesThroughLink},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			tr, _, root := open(t)
			r.run(t, tr, root)
		})
	}
}

func openInThroughLink(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	real, err := tr.OpenIn(root, "real")
	if err != nil {
		t.Fatalf("OpenIn(real) = %v", err)
	}
	for _, dir := range []string{"state", "deep/via"} {
		if got, err := tr.OpenIn(root, dir); err != nil || got != real {
			t.Errorf("OpenIn(%q) = %q, %v, want %q, the root of real", dir, got, err, real)
		}
	}
	holds(t, tr, real, "HEAD", "head\n")
}

// statThroughLink: Stat follows a link at any step while it stays inside, and
// answers under the path it was asked; a missing target is fs.ErrNotExist.
func statThroughLink(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	for p, dir := range map[string]bool{"state": true, "deep/via": true, "state/HEAD": false, "history.jsonl": false} {
		if e, err := tr.Stat(root, p); err != nil || e.Dir != dir || e.Path != p {
			t.Errorf("Stat(%q) = %+v, %v, want what the link leads to, a folder: %t", p, e, err, dir)
		}
	}
	if e, err := tr.Stat(root, "dangling"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(dangling) = %+v, %v, want fs.ErrNotExist", e, err)
	}
	for _, p := range []string{"out", "out/secret", "round"} {
		if e, err := tr.Stat(root, p); !errors.Is(err, port.ErrOutside) {
			t.Errorf("Stat(%q) = %+v, %v, want ErrOutside", p, e, err)
		}
	}
}

// viewFolderInParts: the handle of a folder in the view answers no more names
// than it is asked for, then the rest, then io.EOF, and a link is among them,
// also one that leads out or to nothing.
func viewFolderInParts(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	view := viewOf(t, tr, root)
	f, err := view.Open(".")
	if err != nil {
		t.Fatalf("Open(.) in the view = %v", err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	}()
	folder, ok := f.(fs.ReadDirFile)
	if !ok {
		t.Fatalf("the view's folder is a %T, want one that lists its names", f)
	}
	var got []string
	for {
		entries, err := folder.ReadDir(2)
		if len(entries) > 2 {
			t.Fatalf("ReadDir(2) answered %d names", len(entries))
		}
		for _, e := range entries {
			got = append(got, e.Name())
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || len(entries) == 0 {
			t.Fatalf("ReadDir(2) = %d names, %v", len(entries), err)
		}
	}
	slices.Sort(got)
	listed, err := fs.ReadDir(view, ".")
	if err != nil {
		t.Fatalf("ReadDir(.) of the view = %v", err)
	}
	want := make([]string, 0, len(listed))
	for _, e := range listed {
		want = append(want, e.Name())
	}
	if !slices.Equal(got, want) || !slices.Contains(got, "out") || !slices.Contains(got, "dangling") {
		t.Errorf("the folder's names in parts = %q, want %q, with the links out and dangling", got, want)
	}
}

// linkedNameInside: ReadWithin of LinkedName reads the file a link inside leads
// to, within its bound, and a link to a target that is missing is
// fs.ErrNotExist.
func linkedNameInside(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	for p, want := range map[string]string{
		"state/HEAD": "head\n", "history.jsonl": "config\n", "deep/via/config": "config\n", "real/HEAD": "head\n",
	} {
		if data, err := tr.ReadWithin(root, p, ample, port.LinkedName); err != nil || string(data) != want {
			t.Errorf("ReadWithin(%q, LinkedName) = %q, %v, want %q", p, data, err, want)
		}
	}
	if data, err := tr.ReadWithin(root, "state/HEAD", 1, port.LinkedName); !errors.Is(err, pluginbundle.ErrOverBound) || data != nil {
		t.Errorf("ReadWithin(state/HEAD, 1, LinkedName) = %q, %v, want no bytes and ErrOverBound", data, err)
	}
	if data, err := tr.ReadWithin(root, "dangling", ample, port.LinkedName); !errors.Is(err, fs.ErrNotExist) || data != nil {
		t.Errorf("ReadWithin(dangling, LinkedName) = %q, %v, want no bytes and fs.ErrNotExist", data, err)
	}
}

// linkedNameOutside: a link that leads out of the root, to a file that is there
// or to none, and a link in a loop are ErrOutside with no bytes.
func linkedNameOutside(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	paths := []string{"out/gone", "round", "round/file"}
	for p := range BeyondFiles() {
		paths = append(paths, "out/"+p)
	}
	for _, p := range paths {
		if data, err := tr.ReadWithin(root, p, ample, port.LinkedName); !errors.Is(err, port.ErrOutside) || data != nil {
			t.Errorf("ReadWithin(%q, LinkedName) = %q, %v, want no bytes and ErrOutside", p, data, err)
		}
	}
}

// namesThroughLink: the two other names follow no link, inside or out.
func namesThroughLink(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	for _, n := range []port.Names{port.SoleName, port.AnyName} {
		for _, p := range []string{"state/HEAD", "history.jsonl", "deep/via/config", "out/secret"} {
			if data, err := tr.ReadWithin(root, p, ample, n); !errors.Is(err, port.ErrOutside) || data != nil {
				t.Errorf("ReadWithin(%q, %s) = %q, %v, want no bytes and ErrOutside", p, namesWord(n), data, err)
			}
		}
	}
}

func viewThroughLink(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	view := viewOf(t, tr, root)
	through := []string{"state/HEAD", "history.jsonl", "deep/via/config"}
	for p := range BeyondFiles() {
		through = append(through, "out/"+p)
	}
	viewRefuses(t, view, through)
	for p, want := range LinkFiles() {
		if got, err := fs.ReadFile(view, p); err != nil || string(got) != want {
			t.Errorf("the control: ReadFile(%q) in the view = %q, %v, want %q", p, got, err, want)
		}
	}
}

// refusedAt fails the test unless do's error matches port.ErrOutside and
// holds an *fs.PathError naming link as the component that is a link.
func refusedAt(t *testing.T, method, path, link string, do func() error) {
	t.Helper()
	err := do()
	if !errors.Is(err, port.ErrOutside) {
		t.Errorf("%s(%q) = %v, want ErrOutside", method, path, err)
		return
	}
	if at, ok := errors.AsType[*fs.PathError](err); !ok || at.Path != link {
		t.Errorf("%s(%q) = %v, want an *fs.PathError naming %s as the link", method, path, err, link)
	}
}

// linkedLast: Within answers a path whose last part is a link that leads
// inside with port.ErrLinked, carrying where it leads, and no path, and places
// the real path.
func linkedLast(t *testing.T, build LinksMaker) {
	t.Helper()
	tr, _, dir := build(t, LinkFiles(), LinkPlants())
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatalf("Open(%q) = %v", dir, err)
	}
	for below, to := range map[string]string{"/history.jsonl": "real/config", "/state": "real"} {
		got, err := tr.Within(root, dir+below)
		if !errors.Is(err, port.ErrLinked) || got != "" {
			t.Errorf("Within(%q) = %q, %v, want ErrLinked and no path", dir+below, got, err)
		}
		if at, ok := errors.AsType[*model.LinkedError](err); !ok || at.To != to {
			t.Errorf("Within(%q) = %v, want a *model.LinkedError that leads to %s", dir+below, err, to)
		}
	}
	if got, err := tr.Within(root, dir+"/real/config"); err != nil || got != "real/config" {
		t.Errorf("the control: Within(%q) = %q, %v, want real/config", dir+"/real/config", got, err)
	}
}

// listedLinks: a link below the folder listed is one entry, special and no
// folder, whatever it leads to, and nothing behind it is listed. Its size is
// not held: systems differ in what they give for a link.
func listedLinks(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	wantListed(t, tr, root, "",
		"about*", "beside.txt", "dangling*", "deep/", "deep/a.txt", "deep/via*", "history.jsonl*",
		"out*", "real/", "real/HEAD", "real/config", "round*", "state*")
	wantListed(t, tr, root, "deep", "deep/a.txt", "deep/via*")
}

// listedThroughLink: the folder asked for may itself be a link that stays
// inside, at any step, and its entries are named by the path asked. One that
// leads out or round, or to a file, is an error, and one to nothing is as a
// folder that is not there.
func listedThroughLink(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	wantListed(t, tr, root, "state", "state/HEAD", "state/config")
	wantListed(t, tr, root, "deep/via", "deep/via/HEAD", "deep/via/config")
	wantListed(t, tr, root, "dangling")
	for _, dir := range []string{"out", "round"} {
		if got, err := tr.List(root, dir, model.Every); !errors.Is(err, port.ErrOutside) || got != nil {
			t.Errorf("List(%q) = %+v, %v, want no list and ErrOutside", dir, got, err)
		}
	}
	if got, err := tr.List(root, "history.jsonl", model.Every); err == nil || errors.Is(err, fs.ErrNotExist) || got != nil {
		t.Errorf("List(history.jsonl) = %+v, %v, want no list and an error that is no fs.ErrNotExist", got, err)
	}
}

// wantListed fails the test unless dir's list is want, in order: a folder
// ends in "/", a special entry in "*", and no entry is marked a Link, which a
// history's entries are.
func wantListed(t *testing.T, tr port.Tree, root model.Root, dir string, want ...string) {
	t.Helper()
	list, err := tr.List(root, dir, model.Every)
	got := []string{}
	for _, e := range list {
		p := e.Path
		if e.Dir {
			p += "/"
		}
		if e.Special {
			p += "*"
		}
		if e.Link {
			p += " (Link)"
		}
		got = append(got, p)
	}
	if want == nil {
		want = []string{}
	}
	if err != nil || list == nil || !slices.Equal(got, want) {
		t.Errorf("List(%q) = %q, %v, want %q", dir, got, err, want)
	}
}
