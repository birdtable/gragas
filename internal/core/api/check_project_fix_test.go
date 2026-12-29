package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
)

// TestAToolFindingsFixNamesSomethingTheProjectCanEdit: the os-files finding is
// about Go files and the change-file finding about files of the changes folder,
// so "set os-files in .golangci.yml" names a key no file has. Their Fix lines
// name the exemptions file and the row's keys; a finding that is a key of the
// tool's own file still says to set it. Risk: a project is told to edit a key
// that is no key.
func TestAToolFindingsFixNamesSomethingTheProjectCanEdit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		kind string
		f    audit.Finding
		has  []string
		not  []string
	}{
		"os-files": {
			audit.KindOSFiles, audit.Finding{Rule: "arch.ports.24", Tool: "gragas", Key: "os-files", File: ".golangci.yml"},
			[]string{"gate/exemptions.json", `{"exemptions": [`, `"rule": "arch.ports.24"`, `"path": `, `"reason": `, `"exit": `, `"owner": `, `"expires": `, "go-proc or go-files"},
			[]string{"set os-files"},
		},
		"change files": {
			audit.KindYAMLKeys, audit.Finding{Rule: "supply.release.5", Tool: "changie", Key: "unreleasedDir", File: ".changie.yaml"},
			[]string{"gate/exemptions.json", `"rule": "supply.release.5"`, "<issue>-<kind> or <Kind>-<timestamp>", `"expires": `},
			[]string{"set unreleasedDir", `"path": `},
		},
		"a key of the tool's file": {
			audit.KindTaskNames, audit.Finding{Rule: "r.t.1", Tool: "task", Key: "gate", File: "Taskfile.yml"},
			[]string{"set gate in Taskfile.yml as the rule says"},
			[]string{"gate/exemptions.json"},
		},
	} {
		got := coreapi.ToolFix(c.kind, c.f)
		for _, s := range c.has {
			if !strings.Contains(got, s) {
				t.Errorf("%s: Fix %q lacks %q", name, got, s)
			}
		}
		for _, s := range c.not {
			if strings.Contains(got, s) {
				t.Errorf("%s: Fix %q holds %q", name, got, s)
			}
		}
	}
}
