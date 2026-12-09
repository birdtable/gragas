package contract

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"testing"

	mc "github.com/birdtable/gragas/internal/model/contract"
)

// TestTheReportSchemaNamesEachObservationOfContract15: per_rule observation
// is the three words of 1.0 and, from 1.5, as-set and excluded, in that order,
// each with a generated value. The field stays of 1.0: only its values are new.
func TestTheReportSchemaNamesEachObservationOfContract15(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(path.Join(realSchemas, "document-report.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	var node any = schema
	for _, step := range []string{"properties", "sections", "items", "properties", "per_rule", "items", "properties", "observation"} {
		m, ok := node.(map[string]any)
		if !ok || m[step] == nil {
			t.Fatalf("the report schema has no %s on the way to per_rule observation", step)
		}
		node = m[step]
	}
	obs := node.(map[string]any)
	var got []string
	for _, v := range obs["enum"].([]any) {
		got = append(got, v.(string))
	}
	want := []string{"held", "not held", "not observed", "as-set", "excluded"}
	if !slices.Equal(got, want) {
		t.Errorf("per_rule observation enum = %q, want %q", got, want)
	}
	if obs["x-introduced"] != "1.0" {
		t.Errorf("x-introduced = %v: the field is of 1.0, only two of its values are 1.5", obs["x-introduced"])
	}
	for word, v := range map[string]mc.ReportDocumentSectionsPerRuleObservation{
		"held":         mc.ReportDocumentSectionsPerRuleObservationHeld,
		"not held":     mc.ReportDocumentSectionsPerRuleObservationNotHeld,
		"not observed": mc.ReportDocumentSectionsPerRuleObservationNotObserved,
		"as-set":       mc.ReportDocumentSectionsPerRuleObservationAsSet,
		"excluded":     mc.ReportDocumentSectionsPerRuleObservationExcluded,
	} {
		if string(v) != word {
			t.Errorf("generated value %q is not %q", v, word)
		}
	}
}
