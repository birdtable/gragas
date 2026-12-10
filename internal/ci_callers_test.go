package internal

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// callerFile is the part of a workflow that the caller contract reads: its jobs, each with the
// workflow or action it calls, the keys it gives, and the jobs it waits for; and, for a workflow that is
// called, the inputs it requires.
type callerFile struct {
	On struct {
		Call struct {
			Inputs map[string]struct {
				Required bool `json:"required"`
			} `json:"inputs"`
		} `json:"workflow_call"`
	} `json:"on"`
	Jobs map[string]struct {
		Uses  string      `json:"uses"`
		With  ciTexts     `json:"with"`
		Needs callerNeeds `json:"needs"`
		Steps []ciStep    `json:"steps"`
	} `json:"jobs"`
}

// callerNeeds is a job's needs: a name or a list of them.
type callerNeeds []string

func (n *callerNeeds) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*n = callerNeeds{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(n))
}

var fortyHex = regexp.MustCompile(`@[0-9a-f]{40}$`)

// callerProblems is what is wrong with the workflow doc at path, called name, against the caller
// contract: every remote workflow or action is pinned to a full commit (40 hex), a call of a workflow of
// this repository gives each input that workflow requires, a call of the shared Go setup passes scope: gragas, and a verdict job waits for every other job
// of its workflow, so a job it does not wait for can fail unseen. required says the required inputs of each
// local workflow, by path.
func callerProblems(t *testing.T, name, doc string, required map[string][]string) []string {
	t.Helper()
	var f callerFile
	ciDocInto(t, doc, &f)
	var out []string
	for job, j := range f.Jobs {
		type call struct {
			uses string
			with ciTexts
		}
		var calls []call
		if j.Uses != "" {
			calls = append(calls, call{j.Uses, j.With})
		}
		for _, s := range j.Steps {
			if s.Uses != "" {
				calls = append(calls, call{s.Uses, s.With})
			}
		}
		for _, c := range calls {
			u := c.uses
			// Every call of the shared Go setup names the one cache folder, so a system keeps one across the tiers.
			if strings.Contains(u, "setup-go-lib") && c.with["scope"] != "gragas" {
				out = append(out, name+": job "+job+" calls "+u+" without scope: gragas, so its cache folder is not the one every tier shares")
			}
			if strings.HasPrefix(u, "./") {
				continue
			}
			if !fortyHex.MatchString(u) {
				out = append(out, name+": job "+job+" uses "+u+", which is not pinned to a 40-hex commit")
			}
		}
		if rel, ok := strings.CutPrefix(j.Uses, "./"); ok {
			for _, in := range required[rel] {
				if _, set := j.With[in]; !set {
					out = append(out, name+": job "+job+" does not set the required input "+in+" of "+rel)
				}
			}
		}
	}
	if v, ok := f.Jobs["verdict"]; ok {
		for job := range f.Jobs {
			if job != "verdict" && !slices.Contains(v.Needs, job) {
				out = append(out, name+": the verdict does not need job "+job)
			}
		}
	}
	return out
}

// TestEveryCallerGivesWhatItCallsItsContract holds the workflows' caller contract: remote workflows and
// actions are pinned by full commit, a local reusable workflow's required inputs are set by its callers,
// and a verdict needs every other job of its workflow. It plants each fault. Risk: a floating tag
// that changes what runs under a green check, a call that lacks an input and runs on a default, a job the
// verdict does not wait for.
func TestEveryCallerGivesWhatItCallsItsContract(t *testing.T) {
	files, err := filepath.Glob("../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	required := map[string][]string{}
	docs := map[string]string{}
	for _, file := range files {
		path := strings.TrimPrefix(file, "../")
		docs[path] = read(t, path)
		var f callerFile
		ciDocInto(t, docs[path], &f)
		for in, spec := range f.On.Call.Inputs {
			if spec.Required {
				required[path] = append(required[path], in)
			}
		}
	}
	for path, doc := range docs {
		for _, p := range callerProblems(t, path, doc, required) {
			t.Error(p)
		}
	}

	// A full pin is built here, so no 40-digit hex literal sits in the file.
	pin := strings.Repeat("ab12", 10)
	pinned := "      - uses: actions/checkout@" + pin + " # v7.0.1\n"
	floating := "      - uses: actions/checkout@v7\n"
	for name, tc := range map[string]struct {
		doc  string
		want string
	}{
		"a floating tag": {
			"jobs:\n  a:\n    steps:\n" + floating, "not pinned",
		},
		"a short sha": {
			"jobs:\n  a:\n    steps:\n      - uses: actions/checkout@3d3c42e\n", "not pinned",
		},
		"a verdict that skips a job": {
			"jobs:\n  a:\n    steps:\n" + pinned + "  b:\n    steps:\n" + pinned + "  verdict:\n    needs: [a]\n    steps:\n" + pinned, "does not need job b",
		},
		"a setup call with another scope": {
			"jobs:\n  a:\n    steps:\n      - uses: o/setup-go-lib/.github/actions/x@" + pin + "\n        with:\n          scope: other\n", "without scope: gragas",
		},
		"a setup call with no scope": {
			"jobs:\n  a:\n    steps:\n      - uses: o/setup-go-lib/.github/actions/x@" + pin + "\n", "without scope: gragas",
		},
		"a call without its input": {
			"jobs:\n  a:\n    uses: ./.github/workflows/x.yml\n", "required input need",
		},
	} {
		got := strings.Join(callerProblems(t, "plant", tc.doc, map[string][]string{".github/workflows/x.yml": {"need"}}), "\n")
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
	sound := "jobs:\n  a:\n    steps:\n" + pinned + "  verdict:\n    needs: [a]\n    steps:\n" + pinned
	if got := callerProblems(t, "sound", sound, nil); len(got) != 0 {
		t.Errorf("a sound workflow is judged unsound: %v", got)
	}
}
