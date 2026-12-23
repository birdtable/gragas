package contract

import (
	"encoding/json"
	"net/url"
	"testing"
)

// placeOf is the uri of doc's one result, as it is written.
func placeOf(t *testing.T, doc []byte) string {
	t.Helper()
	var d struct {
		Runs []struct {
			Results []struct {
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(doc, &d); err != nil || len(d.Runs) != 1 || len(d.Runs[0].Results) != 1 || len(d.Runs[0].Results[0].Locations) != 1 {
		t.Fatalf("not one result at one place: %v\n%s", err, doc)
	}
	return d.Runs[0].Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI
}

// TestAFilesPlaceIsAURIReference: a result's file is written as RFC 3986 has a
// relative reference, which SARIF 2.1.0 asks of it (3.10.1): each letter a
// path may not hold is percent-encoded, a colon with them, the slashes stay,
// and a plain path keeps its bytes. A reader that decodes it has the file's
// own path back.
//
// Risk: a reader takes a#b.go for the file a, or ab:c.go for another scheme.
// The contract's schema does not see it, so the bytes are held here.
// Planted: the path written as it is.
func TestAFilesPlaceIsAURIReference(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"docs/ok.go":            "docs/ok.go",
		".github/a_b-c~1.yml":   ".github/a_b-c~1.yml",
		"a!$&'()*+,;=@b.go":     "a!$&'()*+,;=@b.go",
		"a b.go":                "a%20b.go",
		"a[1].go":               "a%5B1%5D.go",
		"app/[id]/a page.tsx":   "app/%5Bid%5D/a%20page.tsx",
		"a#b.go":                "a%23b.go",
		"a?b.go":                "a%3Fb.go",
		"100%.md":               "100%25.md",
		"a%20b.go":              "a%2520b.go",
		"ab:c.go":               "ab%3Ac.go",
		"docs/ab:c.go":          "docs/ab%3Ac.go",
		`a\b"c.go`:              "a%5Cb%22c.go",
		"\u00e9.go":             "%C3%A9.go",
		"a\tb.go":               "a%09b.go",
		"<name>":                "%3Cname%3E",
		"docs/<name>/a.md":      "docs/%3Cname%3E/a.md",
		"(not shown: a reason)": "(not%20shown%3A%20a%20reason)",
	} {
		doc, err := EncodeFindings(findingsTool(), []Result{{Check: "gragas.validate.1", File: file, Msg: "m"}})
		if err != nil {
			t.Errorf("%q: %v", file, err)
			continue
		}
		got := placeOf(t, doc)
		if got != want {
			t.Errorf("%q is written %q, want %q", file, got, want)
		}
		if u, err := url.Parse(got); err != nil || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || u.Path != file {
			t.Errorf("%q: a reader of %q has %+v, %v; want the path alone", file, got, u, err)
		}
	}
}
