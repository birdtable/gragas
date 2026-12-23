package release_test

import (
	"errors"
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
		"a name with a space":     {release.TagMessage{Rulebook: "two words", Version: version, Fingerprint: aSum}, "name"},
		"a name with a login":     {release.TagMessage{Rulebook: "https://someone:zorbquux@host.example/book", Version: version, Fingerprint: aSum}, "name"},
		"a name in capitals":      {release.TagMessage{Rulebook: "Book", Version: version, Fingerprint: aSum}, "name"},
		"a name with an end left": {release.TagMessage{Rulebook: "book-", Version: version, Fingerprint: aSum}, "name"},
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
			if err != nil && strings.Contains(err.Error(), "zorbquux") {
				t.Errorf("the refusal says the name: %v", err)
			}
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

// TestAWalkOfNoFileHoldsTheTagsFolderToNone: a walk that names no file, its
// list nil, is still the walk the folder is held to, so a folder that holds a
// rulebook.json is refused by its name.
// Risk: a walk with nothing in it read as no walk, and a tag that states the
// fingerprint of an empty folder for one that is not.
func TestAWalkOfNoFileHoldsTheTagsFolderToNone(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	book := w.Seed("/releases/"+version, map[string]string{release.RulebookTable: aTable(name, version)})
	got, err := release.PlanTag(w.Ports().Tree, book, model.TreeSum{Root: book, Fingerprint: aSum}, nil)
	r, ok := errors.AsType[*release.Refused](err)
	if !ok || r.Cause != release.FileChanged || !strings.Contains(r.Msg, release.RulebookTable) {
		t.Errorf("PlanTag = %+v, %v; want rulebook.json refused as changed", got, err)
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

// TestATagIsPlannedFromTheRulebookAndTheFingerprintGiven: the tag is v and
// the version rulebook.json states, the message states its name and version
// and the fingerprint the caller recomputed, in the writer's form.
func TestATagIsPlannedFromTheRulebookAndTheFingerprintGiven(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := asPackage(t, releaseFiles(), name)
	book := w.Seed("/releases/"+version, files)
	plan, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum), nil)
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
// rulebook.json that names no one release, is refused before any tag is planned.
func TestAFolderThatIsNotAReleaseIsNotTagged(t *testing.T) {
	t.Parallel()
	noTable := releaseFiles()
	delete(noTable, release.RulebookTable)
	legacy := releaseFiles()
	legacy["release/rulebook.json"] = aTable(name, version)
	table := func(text string) map[string]string {
		files := releaseFiles()
		files[release.RulebookTable] = text
		return files
	}
	for label, c := range map[string]struct {
		files map[string]string
		cause release.Cause
		names string
	}{
		"no rulebook.json":     {noTable, release.FileMissing, release.RulebookTable},
		"the old layout":       {legacy, release.Legacy, "release entry"},
		"no JSON":              {table("not json\n"), release.FileNotPlain, release.RulebookTable},
		"no name":              {table(aTable("", version)), release.FileNotPlain, "no name or no version"},
		"a version of no form": {table(aTable(name, "v1")), release.TagMessageBad, "v1"},
		"a name of two words":  {table(aTable("two words", version)), release.TagMessageBad, "the rulebook's name"},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			book := w.Seed("/releases/"+version, c.files)
			plan, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum), nil)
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
	files := releaseFiles()
	files[release.RulebookTable] = strings.Replace(aTable(name, version), major(), "99", 1)
	book := w.Seed("/releases/"+version, files)
	_, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum), nil)
	if nr, ok := errors.AsType[*release.NotReady](err); !ok || nr.Theirs != "99.0" {
		t.Fatalf("%v; want not ready on contract 99.0", err)
	}
}

// TestTheFingerprintIsTheCallersAndNoFileOfTheFolders: a fingerprint file
// in the folder is one more file of its tree, never the message's value.
func TestTheFingerprintIsTheCallersAndNoFileOfTheFolders(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := asPackage(t, releaseFiles(), name)
	other := release.TreeHash + strings.Repeat("f", 64)
	files["fingerprint"] = other + "\n"
	book := w.Seed("/releases/"+version, files)
	plan, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum), nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Stated.Fingerprint != aSum || strings.Contains(plan.Message, other) {
		t.Errorf("the message is %q; want it to state %s, the sum given, and never %s", plan.Message, aSum, other)
	}
}
