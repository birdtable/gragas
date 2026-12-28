package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheFolderOfAMissingConfigIsShownMasked: the folder a config is looked for
// from is the project's own word. Risk: a listed name in a folder's name is
// printed with the finding. Planted: the folder put in as it is.
func TestTheFolderOfAMissingConfigIsShownMasked(t *testing.T) {
	t.Parallel()
	p := pluginTools{
		manifests: map[string]plugin.Tool{"t": {Config: &plugin.ToolConfig{Files: []string{"t.yml"}}}},
		show:      func(s string) string { return strings.ReplaceAll(s, "zorbquux", "***") },
	}
	res := audit.Result{Findings: []audit.Finding{{Rule: "go.a.1", Tool: "t", Key: "k", File: "t.yml", Missing: "there is no t.yml, so k is not set"}}}
	p.foldAbsent(&res, project.Loaded{}, audit.Source{Tool: "t"}, configGroup{}, "svc/zorbquux")
	want := "there is no t.yml: check looks for t.yml in svc/*** or a folder above it, so 1 rule is not held: go.a.1 (k)"
	if len(res.Findings) != 1 || res.Findings[0].Missing != want {
		t.Errorf("findings = %+v", res.Findings)
	}
}
