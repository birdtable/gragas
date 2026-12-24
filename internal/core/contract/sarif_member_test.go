package contract

import (
	"errors"
	"strings"
	"testing"
)

// A SARIF document names its contract in properties.contract, and one of
// contract 2.5 and before at the top. A document that names both, neither, or
// a new one at the top is refused; one of an older major is not ready.
func TestSARIFIsReadWithItsContractInTheOldPlaceOrTheNew(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	const rest = `"version":"2.1.0","runs":[]}`
	var older *NotReady
	if _, err := Validate(SARIF, []byte(`{"contract":"2.5",`+rest), s); !errors.As(err, &older) {
		t.Errorf("the old place of an older major: %v, want not ready", err)
	}
	for name, c := range map[string]struct{ head, says string }{
		"the new place":     {`{"properties":{"contract":"3.0"},`, ""},
		"both":              {`{"contract":"2.5","properties":{"contract":"3.0"},`, "twice"},
		"neither":           {`{`, "no properties.contract"},
		"a new one, on top": {`{"contract":"3.0",`, "names it in properties.contract"},
	} {
		v, err := Validate(SARIF, []byte(c.head+rest), s)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var said []string
		for _, f := range v.Findings {
			said = append(said, f.Msg)
		}
		got := strings.Join(said, "; ")
		if (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q, want %q", name, got, c.says)
		}
	}
}
