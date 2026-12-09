package internal

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/ordered"
)

// ciStep and ciJob are the parts of a job of a workflow that the workflow tests read.
type ciStep struct {
	Name string  `json:"name"`
	ID   string  `json:"id"`
	If   string  `json:"if"`
	Env  ciTexts `json:"env"`
	Run  string  `json:"run"`
	Uses string  `json:"uses"`
	With ciTexts `json:"with"`
}

type ciJob struct {
	If     string   `json:"if"`
	Needs  []string `json:"needs"`
	RunsOn string   `json:"runs-on"`
	Steps  []ciStep `json:"steps"`
}

// ciTexts is a step's env or with: each value as its text, as GitHub hands
// it to the step, so fetch-depth: 0 is "0" and cache: false is "false". A
// value that is neither text nor a number, a boolean or null fails the
// decode.
type ciTexts map[string]string

func (c *ciTexts) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*c = make(ciTexts, len(raw))
	for k, v := range raw {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			(*c)[k] = s
			continue
		}
		var scalar any
		if err := json.Unmarshal(v, &scalar); err != nil {
			return err
		}
		switch scalar.(type) {
		case float64, bool:
			(*c)[k] = string(v)
		case nil:
			(*c)[k] = ""
		default:
			return fmt.Errorf("%s: %s is not a scalar", k, v)
		}
	}
	return nil
}

// workflowInto decodes the workflow at path into v. It reads the workflow
// through internal/ordered, as GitHub reads one (ParseTextKeys): ordered is the
// one package that imports the YAML library. The value then goes through its
// JSON into v's json fields.
func workflowInto(t *testing.T, path string, v any) {
	t.Helper()
	ciDocInto(t, read(t, path), v)
}

// ciDocInto decodes the workflow doc into v as workflowInto decodes a file.
func ciDocInto(t *testing.T, doc string, v any) {
	t.Helper()
	tree, err := ordered.ParseTextKeys([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(ordered.JSON(tree, 0)), v); err != nil {
		t.Fatal(err)
	}
}

// ciBashRunsScripts says why no bash here runs a script as the runner does, or "" when
// one does: the bash first on PATH must run a script and hand it the environment it was given.
// A Windows runner's PATH may name WSL's bash first, which does neither.
func ciBashRunsScripts(t *testing.T) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "-c", `printf %s "$CI_PROBE"`)
	cmd.Env = append(configtest.Inherited(), "CI_PROBE=ok")
	out, err := cmd.Output()
	switch {
	case err != nil:
		return fmt.Sprintf("bash did not run a script: %v", err)
	case string(out) != "ok":
		return fmt.Sprintf("bash did not see the environment it was given: it printed %q", out)
	}
	return ""
}
