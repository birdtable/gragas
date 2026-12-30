package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	tagBook    = model.Root("/work/book")
	tagFolder  = "/out/1.2.3"
	tagVersion = "1.2.3"
	tagName    = "example"
)

// tagFolderFiles is a release folder of tagVersion, its rulebook.json naming
// tagName, as release --apply writes it in the parts release tag reads: a
// package, with its licence stated.
func tagFolderFiles() map[string]string {
	return map[string]string{
		"rulebook.json":        `{"contract":3,"licence_rules":"MIT","name":"` + tagName + `","version":"` + tagVersion + `"}` + "\n",
		"changelog.json":       "{\"releases\":[]}\n",
		"go/errors/rules.yaml": "rules: []\n",
		release.PackageFile:    `{"license":"MIT","name":"` + tagName + `","type":"module","version":"` + tagVersion + `"}` + "\n",
		release.AttributesFile: release.Attributes,
		release.GoModFile:      release.GoMod,
	}
}

// tagWorld is a rulebook repository with an identity and a commit at HEAD,
// and the release folder beside it, outside it, as release --apply writes.
func tagWorld(t *testing.T, repo porttest.Repo) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(string(tagBook), map[string]string{"rulebook.yaml": "rulebook: example\n"})
	w.Seed(tagFolder, tagFolderFiles())
	w.SeedRepo(tagBook, repo)
	return w
}

// aRepo is a repository with an identity, a commit at HEAD and the tag of
// the release before.
func aRepo() porttest.Repo {
	return porttest.Repo{
		Who:   &model.Identity{Name: "Ada", Email: "ada@example.org"},
		Heads: map[string]porttest.Rev{"HEAD": {Commit: strings.Repeat("c", 40)}, "main": {Commit: strings.Repeat("c", 40)}},
		Tags:  map[string]porttest.Rev{"v1.2.2": {Commit: strings.Repeat("b", 40)}},
	}
}

// TestTheReleaseTagPlanStatesTheRecomputedFingerprintAndWritesNothing: the
// plan's tag is v and rulebook.json's version, its message the writer's, its
// fingerprint the folder's own tree sum; and nothing is tagged.
func TestTheReleaseTagPlanStatesTheRecomputedFingerprintAndWritesNothing(t *testing.T) {
	t.Parallel()
	w := tagWorld(t, aRepo())
	plan, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	if err != nil {
		t.Fatal(err)
	}
	sum := porttest.TreeSum(tagFolderFiles())
	want, err := release.WriteTagMessage(release.TagMessage{Rulebook: tagName, Version: tagVersion, Fingerprint: sum})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tag != "v"+tagVersion || plan.Message != want || plan.Folder != tagFolder || plan.Root != tagBook {
		t.Errorf("PlanReleaseTag = %+v; want v%s in %s of %s with the message %q", plan, tagVersion, tagBook, tagFolder, want)
	}
	if len(w.Tags) != 0 {
		t.Errorf("the plan tagged %+v; want nothing written", w.Tags)
	}
}

// TestTheReleaseTagTakesItsVersionFromTheRulebookFile: the folder's name and
// the tags before say 1.2.3, its rulebook.json says 4.5.6, and the tag is of
// what the file says.
func TestTheReleaseTagTakesItsVersionFromTheRulebookFile(t *testing.T) {
	t.Parallel()
	w := tagWorld(t, aRepo())
	files := tagFolderFiles()
	files["rulebook.json"] = `{"contract":3,"licence_rules":"MIT","name":"` + tagName + `","version":"4.5.6"}` + "\n"
	// a release is a package, which states the same version
	files[release.PackageFile] = strings.Replace(files[release.PackageFile], tagVersion, "4.5.6", 1)
	w.Seed(tagFolder, files)
	plan, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tag != "v4.5.6" || plan.Version != "4.5.6" {
		t.Errorf("PlanReleaseTag = %q of version %q; want v4.5.6 of 4.5.6", plan.Tag, plan.Version)
	}
}

// TestTheTagMadeStatesTheFingerprintOfTheFolderItHolds: the one tag made is
// of the folder, and its message, read back as a fetch reads it, states the
// fingerprint the folder's tree sums to.
func TestTheTagMadeStatesTheFingerprintOfTheFolderItHolds(t *testing.T) {
	t.Parallel()
	w := tagWorld(t, aRepo())
	plan, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	if err != nil {
		t.Fatal(err)
	}
	made, err := coreapi.TagRelease(t.Context(), w.Ports(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Tags) != 1 || w.Tags[0].Folder != tagFolder || w.Tags[0].Root != tagBook || w.Tags[0].Made != made {
		t.Fatalf("tagged %+v; want the one tag %+v of %s in %s", w.Tags, made, tagFolder, tagBook)
	}
	stated, err := release.ParseTagMessage(w.Tags[0].Message)
	if err != nil {
		t.Fatal(err)
	}
	if stated.Fingerprint != porttest.TreeSum(tagFolderFiles()) || stated.Version != tagVersion || stated.Rulebook != tagName {
		t.Errorf("the tag states %+v; want %s %s at the folder's own sum %s", stated, tagName, tagVersion, porttest.TreeSum(tagFolderFiles()))
	}
	if made.Tag != "v"+tagVersion || made.Parent != strings.Repeat("c", 40) {
		t.Errorf("made %+v; want v%s on a commit whose parent is HEAD's", made, tagVersion)
	}
}

// TestAnExistingTagIsRefusedByThePlanAndNotMoved: a tag of the release's
// name already there ends the dry run refused, and nothing is tagged.
func TestAnExistingTagIsRefusedByThePlanAndNotMoved(t *testing.T) {
	t.Parallel()
	repo := aRepo()
	repo.Tags["v"+tagVersion] = porttest.Rev{Commit: strings.Repeat("d", 40)}
	w := tagWorld(t, repo)
	_, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	tagRefused(t, err, model.Refused, "v"+tagVersion, "already there")
	stillAt(t, w, "v"+tagVersion, strings.Repeat("d", 40))
}

// TestATagMadeBetweenThePlanAndTheApplyIsRefusedAndNotMoved: the apply
// meets the tag the plan did not, and ends on the same refusal.
func TestATagMadeBetweenThePlanAndTheApplyIsRefusedAndNotMoved(t *testing.T) {
	t.Parallel()
	w := tagWorld(t, aRepo())
	plan, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	if err != nil {
		t.Fatal(err)
	}
	repo := aRepo()
	repo.Tags["v"+tagVersion] = porttest.Rev{Commit: strings.Repeat("d", 40)}
	w.SeedRepo(tagBook, repo)
	_, err = coreapi.TagRelease(t.Context(), w.Ports(), plan)
	tagRefused(t, err, model.Refused, "v"+tagVersion, "already there")
	stillAt(t, w, "v"+tagVersion, strings.Repeat("d", 40))
}

// TestNoIdentityEndsThePlanNamingIt: a repository that names no one to tag
// as ends the dry run, naming the identity, and nothing is tagged.
func TestNoIdentityEndsThePlanNamingIt(t *testing.T) {
	t.Parallel()
	repo := aRepo()
	repo.Who = nil
	w := tagWorld(t, repo)
	_, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	if err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("%v; want an error naming the identity", err)
	}
	if len(w.Tags) != 0 {
		t.Errorf("tagged %+v; want nothing", w.Tags)
	}
}

// TestAFolderThatIsNotAReleaseIsRefusedNamingIt: a folder a fetch refuses
// ends the dry run refused, saying it is not a release.
func TestAFolderThatIsNotAReleaseIsRefusedNamingIt(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(string(tagBook), map[string]string{"rulebook.yaml": "rulebook: example\n"})
	w.Seed(tagFolder, map[string]string{"notes.txt": "not a release\n"})
	w.SeedRepo(tagBook, aRepo())
	_, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	tagRefused(t, err, model.Refused, "not a release", "rulebook.json")
	if len(w.Tags) != 0 {
		t.Errorf("tagged %+v; want nothing", w.Tags)
	}
}

// TestAFolderChangedWhileTaggedFailsNamingTheTagToRemove: the folder summed
// again after the tag differs from the plan's, so the run fails, naming
// the tag whose message may not be its tree's.
func TestAFolderChangedWhileTaggedFailsNamingTheTagToRemove(t *testing.T) {
	t.Parallel()
	w := tagWorld(t, aRepo())
	plan, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Ports().Writer.Replace(model.Root(tagFolder), "go/errors/rules.yaml", []byte("rules: [changed]\n")); err != nil {
		t.Fatal(err)
	}
	_, err = coreapi.TagRelease(t.Context(), w.Ports(), plan)
	if !errors.Is(err, coreapi.ErrTagMoved) || !strings.Contains(err.Error(), "git tag -d v"+tagVersion) {
		t.Errorf("%v; want ErrTagMoved naming git tag -d v%s", err, tagVersion)
	}
}

// tagFails is a Remote whose TagFolder, or whose Sum, fails as a system does,
// by the path it was asked for.
type tagFails struct {
	port.Remote
	step string
}

func (f tagFails) TagFolder(ctx context.Context, root model.Root, folder, tag, message string) (model.FolderTag, error) {
	if f.step == "tag" {
		return model.FolderTag{}, &fs.PathError{Op: "open", Path: folder, Err: fs.ErrPermission}
	}
	return f.Remote.TagFolder(ctx, root, folder, tag, message)
}

func (f tagFails) Sum(ctx context.Context, root model.Root) (string, error) {
	if f.step == "sum again" {
		return "", &fs.PathError{Op: "read", Path: string(root), Err: fs.ErrPermission}
	}
	return f.Remote.Sum(ctx, root)
}

// TestAReleaseFolderToTagIsNamedAsItMayBeShown: a release folder that opened is
// named by its path in the plan and in every error, and where it was typed as
// an address that holds a login, by neither: the plan says why, and the error
// its cause alone. Planted failures: the opened folder in the plan's name, and
// each step's error printed as it came.
func TestAReleaseFolderToTagIsNamedAsItMayBeShown(t *testing.T) {
	t.Parallel()
	for typed, shown := range map[string]bool{"https://someone:made-up@host.example/r": false, "someone:made-up@host.example/r": false, "/out/made-up": true} {
		for _, step := range []string{"none", "list 1", "read within", "sum", "tag", "open again", "sum again", "changed"} {
			w := tagWorld(t, aRepo())
			at := w.Seed(path.Join("/out", typed), tagFolderFiles())
			p := w.Ports()
			f := &failsBelow{Tree: p.Tree, Remote: p.Remote, typed: typed, step: step, at: at}
			p.Tree, p.Remote = f, f
			plan, err := coreapi.PlanReleaseTag(t.Context(), p, coreapi.TagAsk{Root: tagBook, Folder: typed})
			if err == nil {
				if strings.Contains(plan.Named, "made-up") != shown || plan.Folder != string(at) {
					t.Errorf("the plan of %s names it %q, at %q, want it named by its path: %t", typed, plan.Named, plan.Folder, shown)
				}
				q := w.Ports()
				q.Remote = tagFails{Remote: q.Remote, step: step}
				switch step {
				case "open again":
					q.Tree = typedAs{Tree: q.Tree, typed: string(at)}
				case "changed":
					if err := q.Writer.Replace(at, "changelog.json", []byte("{}\n")); err != nil {
						t.Fatal(err)
					}
				}
				_, err = coreapi.TagRelease(t.Context(), q, plan)
			}
			if step == "none" {
				if err != nil {
					t.Errorf("%s: %v, want it tagged", typed, err)
				}
				continue
			}
			if err == nil || strings.Contains(err.Error(), "made-up") != shown {
				t.Errorf("%s fails for %s: %v, want the cause, and the folder named: %t", step, typed, err, shown)
			}
		}
	}
}

// tagRefused holds err to a refusal of word whose sentence names each of says.
func tagRefused(t *testing.T, err error, word model.Word, says ...string) {
	t.Helper()
	r, ok, rerr := coreapi.RefusalOf(err)
	if !ok || rerr != nil {
		t.Fatalf("%v; want a refusal", err)
	}
	if r.Word() != word {
		t.Errorf("the refusal ends %q; want %q", r.Word(), word)
	}
	for _, s := range says {
		if !strings.Contains(r.Observed(), s) {
			t.Errorf("%q; want it to name %q", r.Observed(), s)
		}
	}
}

// stillAt holds the tag to the commit it was seeded on, with no tag made.
func stillAt(t *testing.T, w *porttest.World, tag, commit string) {
	t.Helper()
	if len(w.Tags) != 0 {
		t.Errorf("tagged %+v; want nothing", w.Tags)
	}
	tags, err := w.Ports().History.Tags(t.Context(), tagBook)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range tags {
		if g.Name == tag && g.Commit != commit {
			t.Errorf("%s is at %s; want it left at %s", tag, g.Commit, commit)
		}
	}
}

// TestNoFolderIsRefusedNamingIt: a folder that is not there ends the plan
// refused, naming it, and nothing is tagged.
func TestNoFolderIsRefusedNamingIt(t *testing.T) {
	t.Parallel()
	w := tagWorld(t, aRepo())
	p := w.Ports()
	p.Tree = noFolder{p.Tree}
	_, err := coreapi.PlanReleaseTag(t.Context(), p, coreapi.TagAsk{Root: tagBook, Folder: "/out/9.9.9"})
	tagRefused(t, err, model.Refused, "there is no folder /out/9.9.9 to tag")
	if len(w.Tags) != 0 {
		t.Errorf("tagged %+v; want nothing", w.Tags)
	}
}

// TestAFolderOfAnotherContractMajorIsNotReadyNamingTheUpdate: a release of
// a contract major this engine does not read is not refused as broken: the
// plan is not ready and says which gragas reads it.
func TestAFolderOfAnotherContractMajorIsNotReadyNamingTheUpdate(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(string(tagBook), map[string]string{"rulebook.yaml": "rulebook: example\n"})
	files := tagFolderFiles()
	files["rulebook.json"] = strings.Replace(files["rulebook.json"], `"contract":3`, `"contract":99`, 1)
	w.Seed(tagFolder, files)
	w.SeedRepo(tagBook, aRepo())
	_, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
	tagRefused(t, err, model.NotReady, "99")
	if r, _, _ := coreapi.RefusalOf(err); r == nil || !strings.Contains(r.Hint(), "update gragas to one that reads contract 99") {
		t.Errorf("the hint does not name the gragas that reads the release: %v", err)
	}
	if len(w.Tags) != 0 {
		t.Errorf("tagged %+v; want nothing", w.Tags)
	}
}

// noFolder is a tree whose Open finds no folder, as the host's does for a
// path that is not there; the fake fails a test that opens a root it was
// not seeded with.
type noFolder struct{ port.Tree }

func (noFolder) Open(dir string) (model.Root, error) {
	return "", &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist}
}

// TestARefusedTagSaysNoPartOfAListedName: a file of the release folder that is
// not read is named with a listed name hidden before its path is cut, and as
// it is with no list. A list that cannot be read leaves the reason and no word
// of the folder.
// Risk: a listed name is shown in part.
func TestARefusedTagSaysNoPartOfAListedName(t *testing.T) {
	t.Parallel()
	hide := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }
	files := tagFolderFiles()
	files[strings.Repeat("x", 72)+" zorb quux"] = strings.Repeat("y", release.MaxFile+1)
	unread := func(string) string { return "(not shown: the names list cannot be read)" }
	for _, c := range []struct {
		say   func(string) string
		holds string
	}{{hide, "<name>"}, {nil, "zorb..."}, {unread, "bytes, over the"}} {
		w := tagWorld(t, aRepo())
		w.Seed(tagFolder, files)
		_, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder, Say: c.say})
		if err == nil || !strings.Contains(err.Error(), c.holds) || c.say != nil && strings.Contains(err.Error(), "zorb") || strings.HasPrefix(c.holds, "bytes") && strings.Contains(err.Error(), "xxxx") {
			t.Errorf("want %q in %v", c.holds, err)
		}
	}
}
