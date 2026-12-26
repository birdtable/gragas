package pinned

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// ruleFiles are where a release that is a package keeps its rules, one rule
// a line: <layer>/<part>/rules/<concern>.jsonl.
const ruleFiles = "*/*/rules/*.jsonl"

// Rule is what the dev tools read of one rule of a release's rule files. It
// is an alias of an unnamed struct, so internal/dev/gate, which imports
// nothing of this package, takes it as it is.
type Rule = struct {
	ID, Status, Strength, Statement, Definition string
	Pros, Cons, Paths                           []string
}

// Stated is the rules of a release that is a package, read from its rule
// files. held is false for a release with no rulebook.json at its root: that
// release is its source files, in rulebook/. A package that cannot be read is
// an error, never a fall back to those files. BookIn has held every byte of
// the folder to the fingerprint FingerprintFile holds.
func (r Release) Stated() (rules []Rule, held bool, err error) {
	built, err := r.Built()
	if err != nil || !built {
		return nil, false, err
	}
	folder := os.DirFS(r.Dir)
	files, err := fs.Glob(folder, ruleFiles)
	if err != nil {
		return nil, false, fmt.Errorf("the release's rule files: %w", err)
	}
	seen := map[model.RuleID]bool{}
	for _, name := range files {
		data, err := fs.ReadFile(folder, name)
		if err != nil {
			return nil, false, fmt.Errorf("read the release's %s: %w", name, err)
		}
		n := 0
		for line := range strings.Lines(string(data)) {
			n++
			if strings.TrimSpace(line) == "" {
				continue
			}
			rule, err := statedLine([]byte(line))
			if err == nil && seen[rule.ID] {
				err = fmt.Errorf("the id %s is in a line before it", rule.ID)
			}
			if err != nil {
				return nil, false, fmt.Errorf("the release's %s:%d: %w", name, n, err)
			}
			seen[rule.ID] = true
			rules = append(rules, said(rule))
		}
	}
	return rules, true, nil
}

// ruleLine is what is read of one line of a rule file, by the line's own keys.
type ruleLine struct {
	ID        model.RuleID   `json:"id"`
	Statement string         `json:"statement"`
	Strength  model.Strength `json:"strength"`
	Status    model.Status   `json:"status"`
	Files     []string       `json:"files"`
	Reasoning struct {
		Definition string   `json:"definition"`
		Pros       []string `json:"pros"`
		Cons       []string `json:"cons"`
	} `json:"reasoning"`
	// Scope is no key of a line: it is where an older form keeps a rule's paths.
	Scope json.RawMessage `json:"scope"`
}

// wholeRepository is the entry of a line's files that is no path: the rule
// holds over the repository as a whole.
const wholeRepository = "repository"

// statedLine is the rule one line states. A line with no id, with a status or a
// strength no reader knows, or with the older form's scope, is refused.
func statedLine(line []byte) (ruleLine, error) {
	var rule ruleLine
	if err := json.Unmarshal(line, &rule); err != nil {
		return rule, fmt.Errorf("it is no rule: %w", err)
	}
	switch {
	case rule.ID == "":
		return rule, errors.New("it holds no id")
	case !slices.Contains(model.Statuses(), rule.Status):
		return rule, fmt.Errorf("the status %q is none a rule has", rule.Status)
	case !slices.Contains(model.Strengths(), rule.Strength):
		return rule, fmt.Errorf("the strength %q is none a rule has", rule.Strength)
	case rule.Scope != nil:
		return rule, errors.New("it holds scope, which no rule line has: its paths are in files")
	}
	return rule, nil
}

// said is rule in the words the dev tools read.
func said(rule ruleLine) Rule {
	why := rule.Reasoning
	out := Rule{
		ID: string(rule.ID), Status: string(rule.Status), Strength: string(rule.Strength), Statement: rule.Statement,
		Definition: why.Definition, Pros: why.Pros, Cons: why.Cons,
	}
	for _, path := range rule.Files {
		if path != wholeRepository {
			out.Paths = append(out.Paths, path)
		}
	}
	return out
}
