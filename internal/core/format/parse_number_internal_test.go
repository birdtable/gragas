package format

import (
	"strings"
	"testing"
)

// TestAPresetsNumberPastTheBoundIsAFinding: a file whose number has an
// exponent of six digits is not read, and the finding says why.
func TestAPresetsNumberPastTheBoundIsAFinding(t *testing.T) {
	t.Parallel()
	doc, findings, err := parse(nil, "preset.json", []byte("{\"options\":\n  {\"max\": 1.0e+100000}}\n"), "preset", nil)
	if err != nil || doc != nil || len(findings) != 1 {
		t.Fatalf("parse = %v, %+v, %v; want one finding", doc, findings, err)
	}
	if f := findings[0]; f.Line != 2 || !strings.Contains(f.Msg, "out of range") {
		t.Errorf("finding %+v, want line 2 and the bound", f)
	}
}
