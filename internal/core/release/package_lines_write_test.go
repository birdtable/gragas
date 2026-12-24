package release_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// TestThePlannedPackagesAreWrittenAndEveryOtherByteStays writes alpha 1.0.0, the package beta 2.0.0 the same way, and
// changes gamma to 3.0.0 on a yes.
//
// Risk: a project's package.json comes back in another order, indentation or line end, so its review holds lines nobody
// changed.
func TestThePlannedPackagesAreWrittenAndEveryOtherByteStays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, want string }{
		"behind the last":          {"{\n  \"devDependencies\": {\n    \"zorb\": \"1\"\n  },\n  \"name\": \"a\"\n}\n", "{\n  \"devDependencies\": {\n    \"zorb\": \"1\",\n    \"alpha\": \"1.0.0\",\n    \"beta\": \"2.0.0\"\n  },\n  \"name\": \"a\"\n}\n"},
		"no devDependencies":       {"{\n    \"name\": \"a\",\n    \"n\": 1.50\n}\n", "{\n    \"name\": \"a\",\n    \"n\": 1.50,\n    \"devDependencies\": {\n        \"alpha\": \"1.0.0\",\n        \"beta\": \"2.0.0\"\n    }\n}\n"},
		"an empty one":             {"{\n\t\"devDependencies\": {},\n\t\"name\": \"a\"\n}", "{\n\t\"devDependencies\": {\n\t\t\"alpha\": \"1.0.0\",\n\t\t\"beta\": \"2.0.0\"\n\t},\n\t\"name\": \"a\"\n}"},
		"an empty one, two lines":  {"{\n  \"devDependencies\": {\n  }\n}\n", "{\n  \"devDependencies\": {\n    \"alpha\": \"1.0.0\",\n    \"beta\": \"2.0.0\"\n  }\n}\n"},
		"an empty file":            {"{}", "{\n  \"devDependencies\": {\n    \"alpha\": \"1.0.0\",\n    \"beta\": \"2.0.0\"\n  }\n}"},
		"an empty file, two lines": {"{\r\n}\r\n", "{\r\n  \"devDependencies\": {\r\n    \"alpha\": \"1.0.0\",\r\n    \"beta\": \"2.0.0\"\r\n  }\r\n}\r\n"},
		"one line":                 {`{"name":"a","devDependencies":{"zorb":"1"}}`, `{"name":"a","devDependencies":{"zorb":"1","alpha":"1.0.0","beta":"2.0.0"}}`},
		"one line with blanks":     {`{ "name": "a", "private": true }`, `{ "name": "a", "private": true, "devDependencies": {"alpha": "1.0.0", "beta": "2.0.0"} }`},
		"one line, an empty one":   {`{"devDependencies":{}}`, `{"devDependencies":{"alpha": "1.0.0", "beta": "2.0.0"}}`},
		"CRLF":                     {"{\r\n  \"devDependencies\": {\r\n    \"zorb\": \"1\"\r\n  }\r\n}\r\n", "{\r\n  \"devDependencies\": {\r\n    \"zorb\": \"1\",\r\n    \"alpha\": \"1.0.0\",\r\n    \"beta\": \"2.0.0\"\r\n  }\r\n}\r\n"},
		"CRLF, no such key":        {"{\r\n  \"name\": \"a\"\r\n}", "{\r\n  \"name\": \"a\",\r\n  \"devDependencies\": {\r\n    \"alpha\": \"1.0.0\",\r\n    \"beta\": \"2.0.0\"\r\n  }\r\n}"},
		"a blank line between":     {"{\n  \"name\": \"a\",\n\n  \"type\": \"module\"\n}\n", "{\n  \"name\": \"a\",\n\n  \"type\": \"module\",\n  \"devDependencies\": {\n    \"alpha\": \"1.0.0\",\n    \"beta\": \"2.0.0\"\n  }\n}\n"},
		"a yes in its place":       {"{\n  \"devDependencies\": {\n    \"gamma\" : \"^2.0.0\",\n    \"zorb\" : \"1\"\n  }\n}\n", "{\n  \"devDependencies\": {\n    \"gamma\" : \"3.0.0\",\n    \"zorb\" : \"1\",\n    \"alpha\" : \"1.0.0\",\n    \"beta\" : \"2.0.0\"\n  }\n}\n"},
		"escapes and braces":       {"{\n  \"a\\u0062\": \"} , \\\" {\",\n  \"devDependencies\": {\n    \"z\": \"1\"\n  }\n}", "{\n  \"a\\u0062\": \"} , \\\" {\",\n  \"devDependencies\": {\n    \"z\": \"1\",\n    \"alpha\": \"1.0.0\",\n    \"beta\": \"2.0.0\"\n  }\n}"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			words, yes := "alpha@1.0.0 beta@2.0.0", []string(nil)
			if strings.Contains(c.file, "gamma") {
				words, yes = words+" gamma@3.0.0", []string{"gamma"}
			}
			plan, err := release.PlanPackages([]byte(c.file), []release.ToolWords{npmLine("lint", words)}, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := plan.Bytes(yes...)
			if err != nil || string(got) != c.want {
				t.Errorf("wrote %q, %v\nwant  %q", got, err, c.want)
			}
		})
	}
}

// TestOnlyAPackageThatDiffersTakesAYes asks the plan for bytes with and without a yes.
//
// Risk: a version the project chose changes with no yes of its own, or a yes moves a value no yes may move.
func TestOnlyAPackageThatDiffersTakesAYes(t *testing.T) {
	t.Parallel()
	const file = `{"dependencies":{"peer":"1.0.0"},"devDependencies":{"kept":"catalog:","old":"^1.0.0","same":"1.0.0","was":"1.0.0"}}`
	next := []release.ToolWords{npmLine("lint", "kept@1.0.0 old@2.0.0 peer@1.0.0 same@1.0.0")}
	plan, err := release.PlanPackages([]byte(file), next, []release.ToolWords{npmLine("lint", "was@1.0.0")})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := plan.Bytes(); err != nil || string(got) != file {
		t.Errorf("without a yes: %s, %v, want the file as it was", got, err)
	}
	if got, err := plan.Bytes("old"); err != nil || string(got) != strings.Replace(file, "^1.0.0", "2.0.0", 1) {
		t.Errorf("with a yes: %s, %v, want old at 2.0.0 and nothing else changed", got, err)
	}
	for _, name := range []string{"kept", "peer", "same", "was", "nobody"} {
		if got, err := plan.Bytes("old", name); err == nil || got != nil {
			t.Errorf("a yes for %s: %s, %v, want it refused", name, got, err)
		}
	}
}

// TestAPlanKeepsTheBytesItWasMadeFrom changes the caller's bytes behind the plan.
//
// Risk: what a person said yes to is not what is written.
func TestAPlanKeepsTheBytesItWasMadeFrom(t *testing.T) {
	t.Parallel()
	data := []byte(`{"name":"a"}`)
	plan, err := release.PlanPackages(data, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	copy(data, `{"name":"b"}`)
	got, err := plan.Bytes()
	if err != nil || string(got) != `{"name":"a"}` {
		t.Fatalf("the plan holds %s, %v, want the bytes it was made from", got, err)
	}
	copy(got, `{"name":"c"}`)
	if again, err := plan.Bytes(); err != nil || string(again) != `{"name":"a"}` {
		t.Errorf("a second time the plan holds %s, %v", again, err)
	}
}

// TestALintersWholeLineIsPlanned takes a long line as a plugin gives it: npm's waiver, scopes, and names with digits.
//
// Risk: the line of the linter that needs this most is refused for a word it always held.
func TestALintersWholeLineIsPlanned(t *testing.T) {
	t.Parallel()
	packages := strings.Fields("eslint@10.16.0 @eslint/js@10.0.1 typescript-eslint@8.74.0 typescript@6.0.3 " +
		"@eslint-community/eslint-plugin-eslint-comments@4.8.1 eslint-plugin-jsx-a11y-x@0.2.1 eslint-plugin-react@7.37.5 " +
		"@eslint-react/eslint-plugin@5.28.8 eslint-plugin-i18next@6.1.5 @typescript-eslint/scope-manager@8.74.0")
	plan, err := release.PlanPackages([]byte("{}\n"), []release.ToolWords{npmLine("eslint", "--legacy-peer-deps "+strings.Join(packages, " "))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := plan.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	var said []string
	for name, version := range got.DevDependencies {
		said = append(said, name+"@"+version)
	}
	slices.Sort(said)
	slices.Sort(packages)
	if !slices.Equal(said, packages) || len(plan.Refused) != 0 {
		t.Errorf("wrote %v, refused %v, want %v", said, plan.Refused, packages)
	}
}

// FuzzPlanPackages holds the plan to its promise on any bytes: a file it takes comes back with the packages under
// devDependencies, and with every other value, and the whole file where nothing is planned, as it was.
func FuzzPlanPackages(f *testing.F) {
	for _, s := range []string{
		"{}", "{\r\n}", `{"devDependencies":{}}`, "{\n  \"devDependencies\": {\n    \"alpha\": \"^1\"\n  }\n}\n",
		`{ "a" : [1, {"b": "}"}] , "devDependencies" : { "z" : "1" } }`, "[]", "",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		plan, err := release.PlanPackages(data, []release.ToolWords{npmLine("lint", "alpha@1.0.0 @zorb/quux@1.2.3")}, nil)
		if err != nil {
			return
		}
		var yes, set []string
		for _, l := range plan.Lines {
			switch l.State {
			case release.PackageDiffers:
				yes, set = append(yes, l.Name), append(set, l.Name)
			case release.PackageAdded:
				set = append(set, l.Name)
			case release.PackageSame, release.PackageKept, release.PackageElsewhere, release.PackageGone:
			}
		}
		got, err := plan.Bytes(yes...)
		if err != nil {
			t.Fatalf("no bytes for %q: %v", data, err)
		}
		if len(set) == 0 {
			if !bytes.Equal(got, data) {
				t.Fatalf("nothing is planned, and %q became %q", data, got)
			}
			return
		}
		var was, is map[string]any
		if json.Unmarshal(data, &was) != nil || json.Unmarshal(got, &is) != nil {
			t.Fatalf("%q became %q, which reads as no object", data, got)
		}
		want, _ := was["devDependencies"].(map[string]any)
		if want == nil {
			want = map[string]any{}
		}
		for _, name := range set {
			want[name] = map[string]string{"alpha": "1.0.0", "@zorb/quux": "1.2.3"}[name]
		}
		was["devDependencies"] = want
		if !reflect.DeepEqual(was, is) {
			t.Fatalf("%q became %q", data, got)
		}
	})
}
