package format

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// topVersion is the version line of a rulebook.yaml.
var topVersion = regexp.MustCompile(`(?m)^version: .*$`)

// released is the fixture book's rulebook.yaml after IdentityAtRelease with
// version and tested, and the identity that file loads as.
func released(t *testing.T, identity, version string, tested *model.Tested) (string, model.RulebookIdentity) {
	t.Helper()
	files := fixtureBook()
	files[IdentityFile] = identity
	w, root := world(t, files)
	got, err := load(t, w, root)
	if err != nil {
		t.Fatal(err)
	}
	p := w.Ports()
	tg, err := IdentityAtRelease(p.Tree, root, got, version, tested)
	if err != nil {
		t.Fatal(err)
	}
	if tg.Path != IdentityFile || tg.Append || tg.Before != digestOf([]byte(identity)) {
		t.Fatalf("target = %s append %t before %s; want %s replaced, before the digest of the file read", tg.Path, tg.Append, tg.Before, IdentityFile)
	}
	files[IdentityFile] = string(tg.Data)
	w, root = world(t, files)
	again, err := load(t, w, root)
	if err != nil {
		t.Fatalf("the written rulebook.yaml does not load: %v\n%s", err, tg.Data)
	}
	return string(tg.Data), again.Book.Identity
}

// TestAReleaseWritesItsVersionAndTestedSetAndKeepsEveryOtherLine: the
// version line takes the release's version and the tested block is replaced
// whole, while every other line, a comment included, is the file's own; the
// file loads as the identity with the new values. Risk: the yes rewrites the
// owner's file, drops a comment or a key, or writes YAML that no longer loads.
func TestAReleaseWritesItsVersionAndTestedSetAndKeepsEveryOtherLine(t *testing.T) {
	t.Parallel()
	old := strings.Replace(fixtureBook()[IdentityFile], "\nkind: overlay\n", "\nkind: overlay # the owner's note\n", 1)
	head, rest, ok := strings.Cut(old, "\ntested:\n")
	_, tail, ok2 := strings.Cut(rest, "\nbudgets:")
	if !ok || !ok2 || !topVersion.MatchString(head) || !strings.Contains(head, "# the owner's note") {
		t.Fatalf("the fixture's rulebook.yaml no longer holds a version, then a tested block before budgets:\n%s", old)
	}
	tested := &model.Tested{
		Tools:     []model.Version{{Name: "golangci-lint", Version: "2.2.0"}, {Name: "stylelint", Version: "16.1"}},
		Plugins:   []model.Version{{Name: "wrapcheck-plugin", Version: "1.4.0"}},
		MinEngine: "0.2.0",
	}
	text, id := released(t, old, "1.3.0", tested)
	want := topVersion.ReplaceAllString(head, "version: 1.3.0") +
		"\ntested:\n  tools:\n    - {name: golangci-lint, version: 2.2.0}\n    - {name: stylelint, version: \"16.1\"}\n" +
		"  plugins:\n    - {name: wrapcheck-plugin, version: 1.4.0}\n  min_engine: 0.2.0\nbudgets:" + tail
	if text != want {
		t.Errorf("rulebook.yaml =\n%s\nwant\n%s", text, want)
	}
	if id.Version != "1.3.0" || !reflect.DeepEqual(id.Tested, tested) {
		t.Errorf("the written file loads as version %s, tested %+v; want 1.3.0, %+v", id.Version, id.Tested, tested)
	}
}

// TestAReleaseWithNoTestedSetWritesItsVersionAloneAndAddsASetTheFileLacks:
// no set leaves the tested block as the file holds it, and a file with no
// block gains one at its end. Risk: a release with no proposal erases the
// owner's set, or one with a set it cannot place writes nothing.
func TestAReleaseWithNoTestedSetWritesItsVersionAloneAndAddsASetTheFileLacks(t *testing.T) {
	t.Parallel()
	old := fixtureBook()[IdentityFile]
	text, _ := released(t, old, "1.2.1", nil)
	if want := topVersion.ReplaceAllString(old, "version: 1.2.1"); text != want {
		t.Errorf("with no set, rulebook.yaml =\n%s\nwant only the version changed:\n%s", text, want)
	}
	head, rest, _ := strings.Cut(old, "\ntested:\n")
	_, tail, _ := strings.Cut(rest, "\nbudgets:")
	bare := head + "\nbudgets:" + tail
	set := &model.Tested{Adapters: []model.Version{{Name: "golangci-lint", Version: "1.0.0"}}, MinEngine: "0.1.0"}
	text, id := released(t, bare, "1.3.0", set)
	if !strings.HasSuffix(text, "\ntested:\n  adapters:\n    - {name: golangci-lint, version: 1.0.0}\n  min_engine: 0.1.0\n") || !reflect.DeepEqual(id.Tested, set) {
		t.Errorf("a file with no tested block, after the release:\n%s\nwant the set added at its end", text)
	}
}
