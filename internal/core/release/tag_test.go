package release_test

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// aSum is a tree sum of the form a fingerprint has.
const aSum = release.TreeHash + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// TestATagMessageWrittenIsTheOneParseTagMessageReads: the writer's text is
// the form, byte for byte, and the reader answers what was written.
func TestATagMessageWrittenIsTheOneParseTagMessageReads(t *testing.T) {
	t.Parallel()
	m := release.TagMessage{Rulebook: name, Version: version, Fingerprint: aSum}
	got, err := release.WriteTagMessage(m)
	if err != nil {
		t.Fatal(err)
	}
	if want := "release " + name + " " + version + "\n\nfingerprint: " + aSum + "\n"; got != want {
		t.Errorf("WriteTagMessage = %q; want %q", got, want)
	}
	back, err := release.ParseTagMessage(got)
	if err != nil {
		t.Fatal(err)
	}
	if back != m {
		t.Errorf("ParseTagMessage(WriteTagMessage(m)) = %+v; want %+v", back, m)
	}
}

// TestWriteTagMessageRefusesWhatNoTagCouldState: a message the reader would
// refuse, or read as another release, is never written.
func TestWriteTagMessageRefusesWhatNoTagCouldState(t *testing.T) {
	t.Parallel()
	for label, c := range map[string]struct {
		m     release.TagMessage
		names string
	}{
		"no name":                 {release.TagMessage{Version: version, Fingerprint: aSum}, "name"},
		"a name with a space":     {release.TagMessage{Rulebook: "two words", Version: version, Fingerprint: aSum}, "two words"},
		"a name with a newline":   {release.TagMessage{Rulebook: "a\nfingerprint:", Version: version, Fingerprint: aSum}, "name"},
		"a v on the version":      {release.TagMessage{Rulebook: name, Version: "v" + version, Fingerprint: aSum}, "v" + version},
		"no version":              {release.TagMessage{Rulebook: name, Fingerprint: aSum}, "major.minor.patch"},
		"no fingerprint":          {release.TagMessage{Rulebook: name, Version: version}, "fingerprint"},
		"a sha256 fingerprint":    {release.TagMessage{Rulebook: name, Version: version, Fingerprint: "sha256:" + strings.Repeat("a", 64)}, "sha256"},
		"an upper-case sum":       {release.TagMessage{Rulebook: name, Version: version, Fingerprint: strings.ToUpper(aSum)}, "fingerprint"},
		"a sum with a line after": {release.TagMessage{Rulebook: name, Version: version, Fingerprint: aSum + "\nfingerprint: " + aSum}, "fingerprint"},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			got, err := release.WriteTagMessage(c.m)
			if got != "" {
				t.Errorf("WriteTagMessage = %q; want nothing written", got)
			}
			refusedAs(t, err, release.TagMessageBad, c.names)
		})
	}
}

// TestTheStandInsTagMessagesAreTheWritersOwn holds the copies of the form
// that layers below core/release keep, which cannot import the writer, to
// it byte for byte: a change of the form fails here, never in a fetch.
func TestTheStandInsTagMessagesAreTheWritersOwn(t *testing.T) {
	t.Parallel()
	want, err := release.WriteTagMessage(release.TagMessage{Rulebook: name, Version: version, Fingerprint: aSum})
	if err != nil {
		t.Fatal(err)
	}
	if got := porttest.TagMessage(name, version, aSum); got != want {
		t.Errorf("porttest.TagMessage = %q; want the writer's %q", got, want)
	}
	stated, err := release.ParseTagMessage(contracttest.TheTagMessage)
	if err != nil {
		t.Fatal(err)
	}
	again, err := release.WriteTagMessage(stated)
	if err != nil {
		t.Fatal(err)
	}
	if again != contracttest.TheTagMessage {
		t.Errorf("contracttest.TheTagMessage = %q; want the writer's %q", contracttest.TheTagMessage, again)
	}
}

// tagFiles is a release folder as release --apply writes it, in the parts
// PlanTag reads: the bundle's contract, identity and release.
func tagFiles(bundle string) map[string]string {
	files := releaseFiles()
	files["bundle.json"] = bundle
	return files
}

// TestAWalkOfNoFileHoldsTheTagsFolderToNone: a walk that names no file, its
// list nil, is still the walk the folder is held to, so a folder that holds a
// bundle is refused by the bundle's name.
// Risk: a walk with nothing in it read as no walk, and a tag that states the
// fingerprint of an empty folder for one that is not.
func TestAWalkOfNoFileHoldsTheTagsFolderToNone(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	book := w.Seed("/releases/"+version, map[string]string{release.BundlePath: aBundle(name, version, version)})
	got, err := release.PlanTag(w.Ports().Tree, book, model.TreeSum{Root: book, Fingerprint: aSum})
	r, ok := errors.AsType[*release.Refused](err)
	if !ok || r.Cause != release.FileChanged || !strings.Contains(r.Msg, release.BundlePath) {
		t.Errorf("PlanTag = %+v, %v; want bundle.json refused as changed", got, err)
	}
}

// walkedAs is the walk of the folder book, its fingerprint the one given, so a
// message that states it states the caller's.
func walkedAs(t *testing.T, w *porttest.World, book model.Root, fingerprint string) model.TreeSum {
	t.Helper()
	got, err := w.Ports().Remote.SumFiles(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	got.Fingerprint = fingerprint
	return got
}

// aBundle is a bundle of contract and format this engine reads, naming
// the rulebook and the release version given.
func aBundle(rulebook, own, rel string) string {
	return `{"contract":"` + model.ContractVersion + `","format":` + formatOf() +
		`,"identity":{"name":"` + rulebook + `","version":"` + own + `"},"release":{"version":"` + rel + `"}}` + "\n"
}

// TestATagIsPlannedFromTheBundleAndTheFingerprintGiven: the tag is v and
// the bundle's version, the message states the bundle's name and version
// and the fingerprint the caller recomputed, in the writer's form.
func TestATagIsPlannedFromTheBundleAndTheFingerprintGiven(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := tagFiles(aBundle(name, version, version))
	book := w.Seed("/releases/"+version, files)
	plan, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum))
	if err != nil {
		t.Fatal(err)
	}
	stated := release.TagMessage{Rulebook: name, Version: version, Fingerprint: aSum}
	msg, err := release.WriteTagMessage(stated)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tag != tag || plan.Stated != stated || plan.Message != msg || plan.Files != len(files) {
		t.Errorf("PlanTag = %+v; want the tag %s, %+v, %q and %d files", plan, tag, stated, msg, len(files))
	}
}

// TestAFolderThatIsNotAReleaseIsNotTagged: what a fetch refuses, and a
// bundle that names no one release, is refused before any tag is planned.
func TestAFolderThatIsNotAReleaseIsNotTagged(t *testing.T) {
	t.Parallel()
	good := aBundle(name, version, version)
	noBundle := releaseFiles()
	delete(noBundle, "bundle.json")
	legacy := tagFiles(good)
	legacy["release/bundle.json"] = good
	for label, c := range map[string]struct {
		files map[string]string
		cause release.Cause
		names string
	}{
		"no bundle":            {noBundle, release.FileMissing, "bundle.json"},
		"the old layout":       {legacy, release.Legacy, "release entry"},
		"a bundle of no JSON":  {tagFiles("not json\n"), release.FileNotPlain, "bundle.json"},
		"no identity":          {tagFiles(`{"contract":"` + model.ContractVersion + `","release":{"version":"1.2.3"}}`), release.FileNotPlain, "identity"},
		"no release":           {tagFiles(`{"contract":"` + model.ContractVersion + `","identity":{"name":"x","version":"1.2.3"}}`), release.FileNotPlain, "release"},
		"no name":              {tagFiles(aBundle("", version, version)), release.FileNotPlain, "identity.name"},
		"two versions":         {tagFiles(aBundle(name, "1.2.2", version)), release.FileNotPlain, "1.2.2"},
		"a version of no form": {tagFiles(aBundle(name, "v1", "v1")), release.TagMessageBad, "v1"},
		"a name of two words":  {tagFiles(aBundle("two words", version, version)), release.TagMessageBad, "two words"},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			book := w.Seed("/releases/"+version, c.files)
			plan, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum))
			if plan.Message != "" {
				t.Errorf("PlanTag = %+v; want no message", plan)
			}
			refusedAs(t, err, c.cause, c.names)
		})
	}
}

// TestAFolderOfAnotherContractMajorIsNotReadyToTag: as a fetch ends it.
func TestAFolderOfAnotherContractMajorIsNotReadyToTag(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := tagFiles(strings.Replace(aBundle(name, version, version), `"contract":"`+model.ContractVersion+`"`, `"contract":"99.0"`, 1))
	book := w.Seed("/releases/"+version, files)
	_, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum))
	if nr, ok := errors.AsType[*release.NotReady](err); !ok || nr.Theirs != "99.0" {
		t.Fatalf("%v; want not ready on contract 99.0", err)
	}
}

// TestTheFingerprintIsTheCallersAndNoFileOfTheFolders: a fingerprint file
// in the folder is one more file of its tree, never the message's value.
func TestTheFingerprintIsTheCallersAndNoFileOfTheFolders(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := maps.Clone(tagFiles(aBundle(name, version, version)))
	other := release.TreeHash + strings.Repeat("f", 64)
	files["fingerprint"] = other + "\n"
	book := w.Seed("/releases/"+version, files)
	plan, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Stated.Fingerprint != aSum || strings.Contains(plan.Message, other) {
		t.Errorf("the message is %q; want it to state %s, the sum given, and never %s", plan.Message, aSum, other)
	}
}

// formatOf is this engine's rulebook format as the bundle states it.
func formatOf() string { return strconv.Itoa(model.FormatVersion) }
