package npm_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/npm"
	"github.com/birdtable/gragas/internal/model"
)

// TestRequiresSaysTheKindOfEachSpec gives one dependency each way its spec may be written.
//
// Risk: a package of the registry is passed over as one that is not, or an address is taken for a package's name.
func TestRequiresSaysTheKindOfEachSpec(t *testing.T) {
	t.Parallel()
	for spec, want := range map[string]model.Requirement{
		"^1.2.0": {From: model.FromRegistry}, ">=1 <2 || 3.x": {From: model.FromRegistry},
		"latest": {From: model.FromRegistry}, "catalog:": {From: model.FromRegistry}, "catalog:old": {From: model.FromRegistry},
		"npm:^1.2.0": {From: model.FromRegistry}, "npm:1.2.0": {From: model.FromRegistry}, "npm:a@1": {From: model.FromRegistry},
		"npm:real@^1": {InPlace: "real", From: model.FromRegistry}, "npm:real": {InPlace: "real", From: model.FromRegistry},
		"npm:@s/real@1": {InPlace: "@s/real", From: model.FromRegistry}, "npm:@s/real": {InPlace: "@s/real", From: model.FromRegistry},
		"npm:7zip-bin@5.2.0": {InPlace: "7zip-bin", From: model.FromRegistry}, "npm:7zip-bin": {InPlace: "7zip-bin", From: model.FromRegistry},
		"npm:1.x": {From: model.FromRegistry}, "npm:*": {From: model.FromRegistry}, "npm:>=1.2 <2 || ~3.1.0-rc.1": {From: model.FromRegistry},
		"workspace:*": {From: model.FromWorkspace}, "workspace:../b": {From: model.FromWorkspace},
		"file:../b": {From: model.FromFolder}, "link:../b": {From: model.FromFolder}, "portal:../b": {From: model.FromFolder},
		"../b": {From: model.FromFolder}, "./b": {From: model.FromFolder}, "~/b": {From: model.FromFolder}, "/b": {From: model.FromFolder},
		"b-1.0.0.tgz": {From: model.FromFolder}, "b.TAR.GZ": {From: model.FromFolder},
		"https://example.com/b.tgz": {From: model.FromAddress}, "git+ssh://git@example.com/o/r": {From: model.FromAddress},
		"git@example.com:o/r": {From: model.FromAddress}, "github:o/r": {From: model.FromAddress}, "o/r#v1": {From: model.FromAddress},
	} {
		t.Run(spec, func(t *testing.T) {
			t.Parallel()
			specReadAs(t, spec, want)
		})
	}
	t.Run("an empty spec is of the registry", func(t *testing.T) {
		t.Parallel()
		specReadAs(t, "", model.Requirement{From: model.FromRegistry})
	})
}

// specReadAs holds the one dependency a, written with spec, to the row want.
func specReadAs(t *testing.T, spec string, want model.Requirement) {
	t.Helper()
	want.Name = "a"
	got, ok, err := npm.Reader{}.Requires("web/package.json", fmt.Appendf(nil, `{"dependencies":{"a":%q}}`, spec))
	if err != nil || !ok || !slices.Equal(got.Requires, []model.Requirement{want}) {
		t.Errorf("got %+v, %t, %v, want %+v", got, ok, err, want)
	}
}

// TestRequiresReadsTheFourTables: a name in several is one row for each way it is required.
//
// Risk: a dependency under a table nobody reads is never asked after.
func TestRequiresReadsTheFourTables(t *testing.T) {
	t.Parallel()
	got, _, err := npm.Reader{}.Requires("package.json", []byte(`{"name":"@s/x","dependencies":{"a":"1","d":"file:d"},`+
		`"devDependencies":{"b":"1","a":"2"},"optionalDependencies":{"c":"1"},"peerDependencies":{"d":"1"},"bundleDependencies":["e"]}`))
	want := []model.Requirement{
		{Name: "a", From: model.FromRegistry}, {Name: "b", From: model.FromRegistry}, {Name: "c", From: model.FromRegistry},
		{Name: "d", From: model.FromFolder}, {Name: "d", From: model.FromRegistry},
	}
	if err != nil || got.Name != "@s/x" || !slices.Equal(got.Requires, want) {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
}

// TestRequiresAnswersNoOwnNameThatIsNoPackages: npm installs a project by any name, and nothing can require one of these.
//
// Risk: an address with a login in the place of a name is handed on as a name.
func TestRequiresAnswersNoOwnNameThatIsNoPackages(t *testing.T) {
	t.Parallel()
	for claim, c := range map[string]struct{ name, want string }{
		"a scoped name is answered":         {"@s/x", "@s/x"},
		"a name of letters and marks too":   {"X_1.y", "X_1.y"},
		"an address with a login is not":    {name: "https://bot:token@example.com/x"},
		"a name with a blank is not":        {name: "My app"},
		"a name of three parts is not":      {name: "@s/x/y"},
		"a name with an empty scope is not": {name: "@/x"},
		"two dots are not":                  {name: ".."},
		"an empty name is answered as none": {},
	} {
		got, ok, err := npm.Reader{}.Requires("package.json", fmt.Appendf(nil, `{"name":%q}`, c.name))
		if err != nil || !ok || got.Name != c.want {
			t.Errorf("%s: named %q: got %+v, %t, %v, want the name %q", claim, c.name, got, ok, err, c.want)
		}
	}
}

// TestRequiresRefusesAPackageJSONByItsPlaceAlone holds each refusal to its words, whole.
//
// Risk: an error repeats an address with a login, or a file that is not read whole reads as one with no requirement.
func TestRequiresRefusesAPackageJSONByItsPlaceAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ data, want string }{
		"no JSON":                          {`secret`, "web/package.json: not a package.json"},
		"no object":                        {`["secret"]`, "web/package.json: not a package.json"},
		"a name that is no text":           {`{"name":["secret"]}`, "web/package.json: name is no text"},
		"a table that is a list":           {`{"peerDependencies":["secret"]}`, "web/package.json: peerDependencies is no object of texts"},
		"a spec that is no text":           {`{"optionalDependencies":{"secret":1}}`, "web/package.json: optionalDependencies is no object of texts"},
		"a dependency with no name":        {`{"dependencies":{"":"secret"}}`, "web/package.json: dependencies: a dependency has no name"},
		"an alias of a word and a caret":   {`{"dependencies":{"a":"npm:^secret"}}`, "web/package.json: dependencies: an alias names no package"},
		"an alias of an address":           {`{"dependencies":{"a":"npm:https://bot:token@example.com/b.tgz"}}`, "web/package.json: dependencies: an alias names no package"},
		"an alias of a path":               {`{"dependencies":{"a":"npm:../b"}}`, "web/package.json: dependencies: an alias names no package"},
		"an alias of a repository":         {`{"dependencies":{"a":"npm:o/r"}}`, "web/package.json: dependencies: an alias names no package"},
		"a dependency named by an address": {`{"devDependencies":{"https://bot:token@example.com/b":"1"}}`, "web/package.json: devDependencies: a dependency's name is no package's"},
		"a dependency named by a blank":    {`{"dependencies":{"a b":"1"}}`, "web/package.json: dependencies: a dependency's name is no package's"},
		"an alias of nothing":              {`{"dependencies":{"a":"npm:@"}}`, "web/package.json: dependencies: an alias names no package"},
		"one byte more than is read":       {strings.Repeat(" ", over), "web/package.json: too large to read (over 8388608 bytes)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok, err := npm.Reader{}.Requires("web/package.json", []byte(c.data))
			if err == nil || err.Error() != c.want || ok || got.Requires != nil {
				t.Errorf("got %+v, %t, %v, want %q", got, ok, err, c.want)
			}
		})
	}
}

// FuzzRequiresAnswersAManifestOrAnErrorNeverBoth: any bytes a package.json holds are read to rows that each have a name
// and a kind, sorted and once each, or to an error and no rows, and never to a panic.
func FuzzRequiresAnswersAManifestOrAnErrorNeverBoth(f *testing.F) {
	f.Add("")
	for _, s := range []string{
		"{}", "null", pkgText, `{"name":null}`, `{"name":1}`, `{"dependencies":{"a":"npm:"}}`, `{"dependencies":{"a":"npm:@"}}`,
		`{"dependencies":{"a":"npm:@s/b@1"},"peerDependencies":{"a":"o/r"}}`, `{"dependencies":{"":""}}`, "\x00\xff{",
		`{"name":"a:b","dependencies":{"a":"npm:https://bot:token@example.com/b.tgz"}}`, `{"name":"a:b","dependencies":{"c:d":"1"}}`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data string) {
		got, ok, err := npm.Reader{}.Requires("package.json", []byte(data))
		if ok == (err != nil) || err != nil && got.Requires != nil {
			t.Fatalf("%+v and %t come with the error %v", got, ok, err)
		}
		if strings.Contains(got.Name, ":") {
			t.Errorf("the manifest's own name is %q", got.Name)
		}
		seen := map[model.Requirement]bool{}
		for _, r := range got.Requires {
			if r.Name == "" || r.From == "" || seen[r] {
				t.Errorf("row %+v has no name or no kind, or is there twice in %+v", r, got.Requires)
			}
			if strings.Contains(r.Name+r.InPlace, ":") {
				t.Errorf("row %+v holds an address for a name", r)
			}
			seen[r] = true
		}
	})
}
