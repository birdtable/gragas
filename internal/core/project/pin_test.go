package project_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// pinFile is the path every refusal names.
const pinFile = "proj/.gragas/pin.yaml"

// cleanPin is a pin with nothing wrong, a key a line: rulebook at 1, source
// at 2, parts at 3, format at 4. Each row below edits one key of it.
const cleanPin = "rulebook: fixture-base\nsource: rulebook\nparts: [base, go, web]\nformat: 1\n"

// with is cleanPin with key's line written as value, or taken out when value
// is "".
func with(key, value string) string {
	lines := strings.SplitAfter(cleanPin, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, key+":") {
			lines[i] = ""
			if value != "" {
				lines[i] = key + ": " + value + "\n"
			}
		}
	}
	return strings.Join(lines, "")
}

// pinNames is the FileNames port a pin's path is judged by: the fake
// world's, which takes a slash-rooted path as absolute, as this system's own
// paths.
func pinNames(t *testing.T) port.FileNames {
	t.Helper()
	return porttest.NewWorld(t).Ports().FileNames
}

// refused holds ParsePin of doc to the one refusal want, a *PinError with no
// pin.
func refused(t *testing.T, doc, want string) {
	t.Helper()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
	var pe *project.PinError
	if !errors.As(err, &pe) || err.Error() != want || !reflect.DeepEqual(pin, model.Pin{}) {
		t.Errorf("ParsePin of %q = %+v, %v; want it refused: %s", doc, pin, err, want)
	}
}

func TestPinReadsACleanPin(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "pin", "clean.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		doc  string
		want model.Pin
	}{
		{string(data), model.Pin{Rulebook: "fixture-base", Source: "rulebook", Parts: []string{"base", "go", "web"}, Format: 1}},
		{with("source", "."), model.Pin{Rulebook: "fixture-base", Source: ".", Parts: []string{"base", "go", "web"}, Format: 1}},
		{with("source", "books/main"), model.Pin{Rulebook: "fixture-base", Source: "books/main", Parts: []string{"base", "go", "web"}, Format: 1}},
		{"format: 1\nparts:\n  - base\nsource: rulebook\nrulebook: fixture-base\n", model.Pin{Rulebook: "fixture-base", Source: "rulebook", Parts: []string{"base"}, Format: 1}},
	} {
		if got, err := project.ParsePin(pinNames(t), pinFile, []byte(tc.doc)); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParsePin of %q = %+v, %v; want %+v", tc.doc, got, err, tc.want)
		}
	}
}

func TestPinRefusesAnUnknownKey(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile(filepath.Join("testdata", "pin", "fixture.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for doc, want := range map[string]string{
		cleanPin + "kinds: [service]\n": pinFile + ":5: kinds is not a key of the pin: pin format 1 holds rulebook, source, parts and format, pin format 2 adds version and content_hash, and pin format 3 adds kinds and key",
		"version: 1.2.0\n" + cleanPin:   pinFile + ":1: version is not a key of the pin: pin format 1 holds rulebook, source, parts and format, pin format 2 adds version and content_hash, and pin format 3 adds kinds and key",
		cleanPin + "content_hash: x\n":  pinFile + ":5: content_hash is not a key of the pin: pin format 1 holds rulebook, source, parts and format, pin format 2 adds version and content_hash, and pin format 3 adds kinds and key",
		// The clean fixture project's pin, as the spec writes one, with no
		// format key, so judged by the newest: every key it holds is one of
		// format 3's, and it is refused for the format key it lacks.
		string(fixture): pinFile + ":1: has no format key: a pin holds rulebook, source, parts and format",
		// A format 2 pin names the keys format 3 adds.
		release("content_hash", "") + "content_hash: " + hash + "\nkinds: [service]\n": pinFile + ":7: kinds is not a key of the pin: pin format 2 holds rulebook, source, parts and format, and version and content_hash; pin format 3 adds kinds and key",
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesAKeyOfTheWrongType(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		with("rulebook", "[a]"):    pinFile + ":1: rulebook must be the rulebook's name, a string, and it is ['a']",
		with("source", "3"):        pinFile + ":2: source must be a folder of the repository or where a release is fetched from, a string, and it is 3",
		with("parts", "base"):      pinFile + ":3: parts must be a list of part names, and it is 'base'",
		with("parts", "[base, 1]"): pinFile + ":3: part 2 must be a part's name, a string, and it is 1",
		with("format", "one"):      pinFile + ":4: format must be a whole number, 3, and it is 'one'",
		with("format", "1.5"):      pinFile + ":4: format must be a whole number, 3, and it is 1.5",
		with("format", "\"1\""):    pinFile + ":4: format must be a whole number, 3, and it is '1'",
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesASourceThatLeavesTheRepository(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"..", "../rulebook", "books/../../rulebook", "books/.."} {
		refused(t, with("source", source), pinFile+":2: source \""+source+"\" leaves the repository: write a folder inside it, with no .. step")
	}
}

func TestPinRefusesASourceThatIsNoFolderOfTheRepository(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		with("source", "\"\""):                                 pinFile + ":2: source \"\" is empty: write the folder of the repository that holds the rulebook, or . for this one",
		with("source", "/books/rulebook"):                      pinFile + ":2: source \"/books/rulebook\" is absolute: write the folder relative to the project, inside the repository, or pin a release with version and content_hash",
		with("source", "https://example.com/fixture-base.git"): pinFile + ":2: source \"https://example.com/fixture-base.git\" is a git host or a mirror: pin a release of it with version and content_hash, or write a folder of the repository",
		with("source", "\"git@example.com:fixture-base.git\""): pinFile + ":2: source \"git@example.com:fixture-base.git\" is a git host or a mirror: pin a release of it with version and content_hash, or write a folder of the repository",
		with("source", "books//main"):                          pinFile + ":2: source \"books//main\" is not a clean path: write it slash-separated, with no empty or . step and no slash at the end",
		with("source", "./rulebook"):                           pinFile + ":2: source \"./rulebook\" is not a clean path: write it slash-separated, with no empty or . step and no slash at the end",
		with("source", "rulebook/"):                            pinFile + ":2: source \"rulebook/\" is not a clean path: write it slash-separated, with no empty or . step and no slash at the end",
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesAnEmptyFile(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{"", "\n\n", "# a pin to come\n", "---\n"} {
		refused(t, doc, pinFile+": is empty: a pin holds rulebook, source, parts and format")
	}
}

func TestPinRefusesAMissingKey(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"rulebook", "source", "parts", "format"} {
		refused(t, with(key, ""), pinFile+":1: has no "+key+" key: a pin holds rulebook, source, parts and format")
	}
}

func TestPinRefusesNoParts(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		with("parts", "[]"):            pinFile + ":3: parts is empty: name at least one part",
		with("parts", "[base, \"\"]"):  pinFile + ":3: part 2 is empty: write the part's name",
		with("parts", "[\" \", base]"): pinFile + ":3: part 1 is empty: write the part's name",
		with("parts", "~"):             pinFile + ":3: parts must be a list of part names, and it is None",
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesAnEmptyRulebookName(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"\"\"", "\"  \""} {
		refused(t, with("rulebook", value), pinFile+":1: rulebook is empty: write the rulebook's name")
	}
}

func TestPinFormatNewerIsNotReadyNamingBoth(t *testing.T) {
	t.Parallel()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(with("format", "4")+"signers: [a]\n"))
	var nr *project.PinNotReady
	want := pinFile + ":4: the pin is format 4, and this gragas reads pin format 3: install a gragas that reads pin format 4"
	if !errors.As(err, &nr) || err.Error() != want || !reflect.DeepEqual(pin, model.Pin{}) {
		t.Errorf("ParsePin of a format 4 pin = %+v, %v; want not ready: %s", pin, err, want)
	}
}

func TestPinFormatOlderIsRefusedByAStatedLine(t *testing.T) {
	t.Parallel()
	for _, n := range []string{"0", "-1"} {
		refused(t, with("format", n), pinFile+":4: format "+n+" is not a pin format: write format: 3")
	}
}

func TestPinRefusesWhatTheStrictReaderRefuses(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		cleanPin + "source: elsewhere\n":                                          pinFile + ":5: the key source is written again, first at line 2",
		"rulebook: &n fixture-base\nsource: rulebook\nparts: [base]\nformat: 1\n": pinFile + ":1: the anchor &n lets another place stand for this value; remove it",
		"- rulebook\n- source\n":                                                  pinFile + ":1: is not a mapping: a pin holds rulebook, source, parts and format",
	} {
		refused(t, doc, want)
	}
}

// FuzzPin holds the reader never to panic, and to answer either a refusal
// with no pin or a pin whose every key is set and whose source is a clean
// folder of the repository.
func FuzzPin(f *testing.F) {
	for _, name := range []string{"clean.yaml", "fixture.yaml"} {
		data, err := os.ReadFile(filepath.Join("testdata", "pin", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	for _, doc := range []string{cleanPin, with("source", ".."), with("format", "4"), releasePin, release3, with("parts", "[]"), "", "- a\n", "format: 1\n"} {
		f.Add([]byte(doc))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		pin, err := project.ParsePin(pinNames(t), pinFile, data)
		if err != nil {
			var pe *project.PinError
			var nr *project.PinNotReady
			if !errors.As(err, &pe) && !errors.As(err, &nr) || !reflect.DeepEqual(pin, model.Pin{}) {
				t.Fatalf("ParsePin of %q = %+v, %v; a refusal is a PinError or PinNotReady with no pin", data, pin, err)
			}
			return
		}
		if pin.Rulebook == "" || len(pin.Parts) == 0 || pin.Format < 1 || pin.Format > project.PinFormat {
			t.Fatalf("ParsePin of %q = %+v with no error; want every key set", data, pin)
		}
		folder := fs.ValidPath(pin.Source) && !strings.Contains(pin.Source, ":")
		switch {
		case pin.Version == "" && (pin.ContentHash != "" || !folder):
			t.Fatalf("ParsePin of %q = %+v with no error; with no version, want no hash and a clean folder", data, pin)
		case pin.Version != "" && (pin.Format < 2 || !strings.HasPrefix(pin.ContentHash, "t2:") || folder || pin.Source == ""):
			t.Fatalf("ParsePin of %q = %+v with no error; with a version, want format 2, a hash and a source that is no folder", data, pin)
		case pin.KeyFingerprint != "" && (pin.Version == "" || pin.Format < 3 || len(pin.KeyFingerprint) != 50):
			t.Fatalf("ParsePin of %q = %+v with no error; a key wants format 3, a version and a fingerprint", data, pin)
		case len(pin.Kinds) > 0 && pin.Format < 3:
			t.Fatalf("ParsePin of %q = %+v with no error; kinds want format 3", data, pin)
		}
	})
}

// hash is a content hash of the right form.
const hash = "t2:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// releasePin is a format 2 pin of a release, a key a line: rulebook at 1,
// source at 2, parts at 3, format at 4, version at 5, content_hash at 6.
const releasePin = "rulebook: rulebook\nsource: https://example.com/rulebook.git\nparts: [base]\nformat: 2\nversion: 1.0.0\ncontent_hash: " + hash + "\n"

// release is releasePin with key's line written as value, or taken out when
// value is "".
func release(key, value string) string {
	lines := strings.SplitAfter(releasePin, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, key+":") {
			lines[i] = ""
			if value != "" {
				lines[i] = key + ": " + value + "\n"
			}
		}
	}
	return strings.Join(lines, "")
}

func TestPinReadsARelease(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"https://example.com/rulebook.git", "ssh://git@example.com/rulebook.git", "/mirrors/rulebook.git"} {
		doc := release("source", "'"+source+"'")
		pin, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
		want := model.Pin{Rulebook: "rulebook", Source: source, Parts: []string{"base"}, Format: 2, Version: "1.0.0", ContentHash: hash}
		if err != nil || !reflect.DeepEqual(pin, want) {
			t.Errorf("ParsePin of %q = %+v, %v; want %+v", doc, pin, err, want)
		}
	}
}

func TestPinReadsAFormat1PinAsItIs(t *testing.T) {
	t.Parallel()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(cleanPin))
	want := model.Pin{Rulebook: "fixture-base", Source: "rulebook", Parts: []string{"base", "go", "web"}, Format: 1}
	if err != nil || !reflect.DeepEqual(pin, want) {
		t.Errorf("ParsePin of a format 1 pin = %+v, %v; want %+v", pin, err, want)
	}
}

func TestPinRefusesAReleaseByName(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		release("content_hash", ""):                      pinFile + ":5: has version and no content_hash: a pinned release names the hash of its tree, t2: and 64 hex digits",
		release("version", ""):                           pinFile + ":5: has content_hash and no version: write the version of the release the hash is of",
		release("version", "v1.0.0"):                     pinFile + ":5: version \"v1.0.0\" starts with v: write the version alone, as 1.0.0; its tag is v and the version",
		release("version", "'1.0'"):                      pinFile + ":5: version \"1.0\" is not a semantic version: write it as major.minor.patch, as 1.0.0",
		release("version", "1.0.0+b1"):                   pinFile + ":5: version \"1.0.0+b1\" is not a semantic version: write it as major.minor.patch, as 1.0.0",
		release("version", "[1]"):                        pinFile + ":5: version must be a semantic version, a string, and it is [1]",
		release("content_hash", "t2:ABC"):                pinFile + ":6: content_hash \"t2:ABC\" is not t2: and 64 lowercase hex digits",
		release("content_hash", "'sha256:"+hash[3:]+"'"): pinFile + ":6: content_hash \"sha256:" + hash[3:] + "\" is not t2: and 64 lowercase hex digits",
		release("content_hash", hash+"0"):                pinFile + ":6: content_hash \"" + hash + "0\" is not t2: and 64 lowercase hex digits",
		release("content_hash", hash[:len(hash)-1]):      pinFile + ":6: content_hash \"" + hash[:len(hash)-1] + "\" is not t2: and 64 lowercase hex digits",
		release("content_hash", "[a]"):                   pinFile + ":6: content_hash must be t2: and 64 hex digits, a string, and it is ['a']",
		release("source", "rulebook"):                    pinFile + ":2: source \"rulebook\" is a folder of the repository, which has no release to fetch: write the rulebook's git host, mirror or path, or take version and content_hash out",
		release("source", "."):                           pinFile + ":2: source \".\" is a folder of the repository, which has no release to fetch: write the rulebook's git host, mirror or path, or take version and content_hash out",
		release("source", "\"\""):                        pinFile + ":2: source is empty: write where the release is fetched from, a git host, a mirror or a path",
		release("format", "1"):                           pinFile + ":5: version is not a key of the pin: pin format 1 holds rulebook, source, parts and format, pin format 2 adds version and content_hash, and pin format 3 adds kinds and key",
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesAReleaseFromWhereNoneIsFetched(t *testing.T) {
	t.Parallel()
	for _, source := range []string{
		"../rulebook",
		"rulebook/",
		"a//b",
		"http://example.com/r.git",
		"file:///mirrors/r.git",
		"ext::sh -c x",
		"example.com:r.git",
		"/mirrors/../etc/r.git",
		"/mirrors/r.git/",
		"/",
		"/.",
		"https://",
		"ssh:///r.git",
	} {
		refused(t, release("source", "'"+source+"'"), pinFile+":2: source \""+source+"\" is not where a release is fetched from: write an https:// or ssh:// URL, or an absolute, clean path with no .. step and no ::")
	}
}

// TestPinNeverShowsASecret holds that a source with a secret in its URL is
// refused at its line, naming the part, and that no refusal shows the
// secret, with a version or without one.
func TestPinNeverShowsASecret(t *testing.T) {
	t.Parallel()
	const marker = "planted-word"
	for source, why := range map[string]string{
		"https://u:" + marker + "@example.com/r.git":        "holds a password in its URL's user part",
		"ssh://git:" + marker + "@example.com/r.git":        "holds a password in its URL's user part",
		"http://u:" + marker + "@example.com/r.git":         "holds a password in its URL's user part",
		"https://example.com/r.git?private_token=" + marker: "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https://example.com/r.git#" + marker:               "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https://example.com/" + marker + "%40x/r.git":      "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https://" + marker + "@example.com/r.git":          "names a user in an https:// URL, which only an ssh:// URL may",
		"https://u:" + marker + "@example.com:443/r":        "holds a password in its URL's user part",
	} {
		want := pinFile + ":2: source " + why + ": the pin names where a secret is asked for, never the secret, so source is not shown"
		for _, doc := range []string{release("source", "'"+source+"'"), with("source", "'"+source+"'")} {
			_, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
			if err == nil || err.Error() != want {
				t.Errorf("ParsePin of %q = %v; want %s", doc, err, want)
			}
			if err != nil && strings.Contains(err.Error(), marker) {
				t.Errorf("the refusal of %q shows the secret: %v", doc, err)
			}
		}
	}
}

// rootedAt is a FileNames port whose system roots a path by root alone:
// Absolute is whether a path starts with it, so a test names a root no system
// has and the pin is seen to take the port's word, never a form of its own.
type rootedAt struct {
	port.FileNames
	root string
}

func (r rootedAt) Absolute(p string) bool { return strings.HasPrefix(p, r.root) }

// TestPinTakesARootThePortCallsAbsolute: a release's path is absolute when
// the FileNames port says so, whatever its root is spelt as, and is refused
// when the port says not, a slash root included; the pin's own checks still
// hold on what follows the root, so a doubled slash, a .. step or a colon
// past it is refused whatever the port says. Planted failure: releaseSource
// reading a slash root itself, which takes /mirrors where this port does not
// and refuses vol:/mirrors where it does.
func TestPinTakesARootThePortCallsAbsolute(t *testing.T) {
	t.Parallel()
	vol := rootedAt{pinNames(t), "vol:/"}
	doc := release("source", "'vol:/mirrors/rulebook.git'")
	if pin, err := project.ParsePin(vol, pinFile, []byte(doc)); err != nil || pin.Source != "vol:/mirrors/rulebook.git" {
		t.Errorf("ParsePin of a source the port calls absolute = %+v, %v, want it read", pin, err)
	}
	for _, row := range []struct {
		name, root, source string
	}{
		{"a slash root the port does not call one", "vol:/", "/mirrors/rulebook.git"},
		{"a doubled slash on a port that calls every path absolute", "", "//host/share/rulebook.git"},
		{"a .. step past the root", "v", "vol:/mirrors/../rulebook.git"},
		{"a colon past the root", "v", "vol:/a:b/rulebook.git"},
	} {
		_, err := project.ParsePin(rootedAt{pinNames(t), row.root}, pinFile, []byte(release("source", "'"+row.source+"'")))
		want := pinFile + ":2: source \"" + row.source + "\" is not where a release is fetched from: write an https:// or ssh:// URL, or an absolute, clean path with no .. step and no ::"
		if err == nil || err.Error() != want {
			t.Errorf("%s: ParsePin of the source %q on a port rooted at %q = %v, want it refused", row.name, row.source, row.root, err)
		}
	}
}

// fingerprint is a key fingerprint of the right form, the fixture
// projects' own.
const fingerprint = "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wA"

// release3 is a format 3 pin of a release, a key a line: rulebook at 1,
// source at 2, parts at 3, format at 4, version at 5, content_hash at 6,
// kinds at 7, key at 8.
const release3 = "rulebook: rulebook\nsource: https://example.com/rulebook.git\nparts: [base]\nformat: 3\nversion: 1.0.0\ncontent_hash: " + hash + "\nkinds: [service, library]\nkey: " + fingerprint + "\n"

func TestPinReadsFormat3KindsAndKey(t *testing.T) {
	t.Parallel()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(release3))
	want := model.Pin{
		Rulebook: "rulebook", Source: "https://example.com/rulebook.git", Parts: []string{"base"}, Format: 3,
		Version: "1.0.0", ContentHash: hash, Kinds: []string{"service", "library"}, KeyFingerprint: fingerprint,
	}
	if err != nil || !reflect.DeepEqual(pin, want) {
		t.Errorf("ParsePin of a format 3 pin = %+v, %v; want %+v", pin, err, want)
	}
	folder := strings.Replace(cleanPin, "format: 1", "format: 3", 1) + "kinds: [service]\n"
	pin, err = project.ParsePin(pinNames(t), pinFile, []byte(folder))
	if err != nil || !reflect.DeepEqual(pin.Kinds, []string{"service"}) || pin.KeyFingerprint != "" {
		t.Errorf("ParsePin of a format 3 pin of a folder = %+v, %v; want its kinds and no key", pin, err)
	}
}

func TestPinRefusesFormat3KindsAndKeyByLine(t *testing.T) {
	t.Parallel()
	edit := func(key, value string) string {
		lines := strings.SplitAfter(release3, "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, key+":") {
				lines[i] = key + ": " + value + "\n"
			}
		}
		return strings.Join(lines, "")
	}
	folder := strings.Replace(cleanPin, "format: 1", "format: 3", 1)
	for doc, want := range map[string]string{
		edit("kinds", "[service, service]"):   pinFile + ":7: kinds names service twice",
		edit("kinds", "service"):              pinFile + ":7: kinds must be a list of kind names, and it is 'service'",
		edit("kinds", "[service, '']"):        pinFile + ":7: kind 2 is empty: write the kind's name",
		edit("key", "SHA256:short"):           pinFile + ":8: key must be the fingerprint of the key the release is signed with, SHA256: and 43 characters of base64, as gragas prints it, and it is 'SHA256:short'",
		edit("key", "MD5:"+fingerprint[7:]):   pinFile + ":8: key must be the fingerprint of the key the release is signed with, SHA256: and 43 characters of base64, as gragas prints it, and it is 'MD5:" + fingerprint[7:] + "'",
		folder + "key: " + fingerprint + "\n": pinFile + ":5: has key and no version: a key's fingerprint verifies a release, and a folder of the repository is not signed; write the version, or take key out",
	} {
		refused(t, doc, want)
	}
}
