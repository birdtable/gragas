package jsonschema_test

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// sarifReports is the reports the standard's schema reads: the journeys'
// goldens, the contract's fixture, and a project's, a proof's and a document
// check's report as the core's goldens hold them.
func sarifReports(t *testing.T) map[string][]byte {
	t.Helper()
	paths, err := filepath.Glob("../../journeys/testdata/sarif-*.golden")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no SARIF golden found: %v", err)
	}
	paths = append(paths, "../assets/contract/fixture/sarif.json",
		"../../core/contract/testdata/project.sarif.json", "../../core/contract/testdata/proof.sarif.json",
		"../../core/api/testdata/contract.sarif.json")
	out := map[string][]byte{}
	for _, path := range paths {
		if out[path], err = os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// uriReference is the characters of an RFC 3986 reference that names a file:
// no space, no bracket, and "%" only before two hex digits.
var uriReference = regexp.MustCompile(`^([A-Za-z0-9._~:/?#@!$&'()*+,;=-]|%[0-9A-Fa-f]{2})*$`)

// standard is the schema of SARIF 2.1.0 as OASIS publishes it (testdata, with
// its notice). "uri-reference" is a format, which the validator holds loosely
// (a space passes), so it is held here.
func standard(t *testing.T) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	c.RegisterFormat(&jsonschema.Format{Name: "uri-reference", Validate: func(v any) error {
		s, ok := v.(string)
		if !ok {
			return nil
		}
		if _, err := url.Parse(s); err != nil || !uriReference.MatchString(s) {
			return fmt.Errorf("%q is no URI reference", s)
		}
		return nil
	}})
	c.AssertFormat()
	schema, err := c.Compile("testdata/sarif-schema-2.1.0.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func refusedBy(t *testing.T, schema *jsonschema.Schema, data []byte) error {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(doc)
}

// The contract's SARIF schema is gragas's own, so it can't say what another
// reader of SARIF refuses.
func TestTheReportsAreSARIFByTheStandardsSchema(t *testing.T) {
	t.Parallel()
	schema := standard(t)
	for name, data := range sarifReports(t) {
		if err := refusedBy(t, schema, data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A uri is a format, which many validators skip: this one is held to refuse.
func TestTheStandardsSchemaHoldsAURIReference(t *testing.T) {
	t.Parallel()
	schema := standard(t)
	for uri, refused := range map[string]bool{"a/b.go": false, "a%20b.go": false, "a b.go": true, "a[1].go": true, "a%zz.go": true, ":a.go": true} {
		doc := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"x"}},"results":[{"message":{"text":"m"},` +
			`"locations":[{"physicalLocation":{"artifactLocation":{"uri":"` + uri + `"}}}]}]}]}`
		if err := refusedBy(t, schema, []byte(doc)); (err != nil) != refused {
			t.Errorf("%q: %v, want refused %v", uri, err, refused)
		}
	}
}

// The published schema alone refuses a document that names no version, a null
// in either place among them, and one naming it in both places.
func TestTheSARIFSchemaNamesOneContractPlace(t *testing.T) {
	t.Parallel()
	s := contractSchema(t)
	for name, c := range map[string]struct {
		names string
		held  bool
	}{
		"the old place":     {`"contract":"3.0",`, true},
		"the new place":     {`"properties":{"contract":"3.0"},`, true},
		"both":              {`"contract":"3.0","properties":{"contract":"3.0"},`, false},
		"neither":           {"", false},
		"an empty bag":      {`"properties":{},`, false},
		"a null at the top": {`"contract":null,`, false},
		"a null in the bag": {`"properties":{"contract":null},`, false},
	} {
		problems, err := s.Check(contractDocuments()["sarif"], []byte("{"+c.names+`"runs":[],"version":"2.1.0"}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		if (len(problems) == 0) != c.held {
			t.Errorf("%s: %v, want held %v", name, problems, c.held)
		}
	}
}
