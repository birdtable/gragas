package coreapi

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
)

// TestARowOnTheCISaysAProjectsWordsAsTheyMayBeShown: the rows on CI quote the
// project's own commands, lines, jobs and files. Risk: one is said raw, or is
// looked at only once it is cut or escaped, where its words read otherwise.
func TestARowOnTheCISaysAProjectsWordsAsTheyMayBeShown(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/audit/tiers.json")
	if err != nil {
		t.Fatal(err)
	}
	tiers, err := tierRows(data)
	if err != nil {
		t.Fatal(err)
	}
	sum := digest.Sum([]byte("quillfern"))
	names, err := format.ParseNames([]byte(hex.EncodeToString(sum[:]) + "\nzorb quux\n"))
	if err != nil {
		t.Fatal(err)
	}
	const (
		husky = ".husky/pre-push"
		other = "on: [pull_request]\njobs:\n  ci:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm test\n"
		calls = "on: [pull_request]\njobs:\n  quillfern:\n    uses: acme/ci/.github/workflows/js.yml@v1\n"
		place = "command 2 of .husky/pre-push (not shown): "
	)
	for name, c := range map[string]struct {
		file, text, flow string
		says             []string
		not              string // what the row may not say
	}{
		"a word on no list":            {file: husky, text: "npm run lint\n", flow: other, says: []string{`"npm run lint": no job`}, not: "not shown"},
		"a name after a bidi mark":     {file: husky, text: "npm run \u202equillfern\n", flow: other, says: []string{`"<name>": no job`}, not: "quillfern"},
		"a name over the cut":          {file: husky, text: "npm run " + strings.Repeat("a", 44) + " quillfern\n", flow: other, says: []string{`"<name>": no job`}, not: "quil"},
		"a name the row joins":         {file: husky, text: "npm run zorb  quux\n", flow: other, says: []string{`"npm run <name>": no job`}, not: "zorb"},
		"a login in a link":            {file: husky, text: "npm test\ncurl https://bob:zq1x@host.example/x\n", flow: other, says: []string{place}, not: "zq1x"},
		"a login in an option's link":  {file: husky, text: "npm test\nnpm publish --registry=https://bob:zq1x@host.example\n", flow: other, says: []string{place}, not: "zq1x"},
		"an option named for a login":  {file: husky, text: "npm test\nnpm run send -- --token zq1x\n", flow: other, says: []string{place}, not: "zq1x"},
		"a variable named for a login": {file: husky, text: "npm test\nNPM_TOKEN=zq1x npm publish\n", flow: other, says: []string{place}, not: "zq1x"},
		"a user and password":          {file: husky, text: "npm test\ncurl -u bob:zq1x host.example\n", flow: other, says: []string{place}, not: "zq1x"},
		"a header":                     {file: husky, text: "npm test\ncurl -H 'Authorization: Bearer zq1x' host.example\n", flow: other, says: []string{place}, not: "zq1x"},
		"the line it is read up to":    {file: husky, text: "if \u202equillfern; then\n", flow: other, says: []string{whyNotShown}, not: "quillfern"},
		"that line past its cut":       {file: husky, text: "if " + strings.Repeat("a", 52) + " quillfern; then\n", flow: other, says: []string{whyNotShown}, not: "quil"},
		"a login on that line":         {file: husky, text: "if curl https://bob:zq1x@host.example; then\n", flow: other, says: []string{whyNotShown}, not: "zq1x"},
		"a job that runs another":      {file: husky, text: "npm run lint\n", flow: calls, says: []string{`"npm run lint": ` + whyNotShown}, not: "quillfern"},
		"a command its job quotes": {file: husky, text: "npm run \u202equillfern\n", flow: strings.Replace(other, "npm test", "npm run \u202equillfern\n        if: github.actor == 'x'", 1),
			says: []string{`"<name>": ` + whyNotShown}, not: "quillfern"},
		"a lefthook file that breaks off": {file: "lefthook.yml", text: "pre-push: {quillfern: [\n", flow: other, says: []string{"lefthook.yml cannot be read as a mapping"}, not: "quillfern"},
	} {
		repo := fstest.MapFS{"package.json": {Data: []byte("{}")}, c.file: {Data: []byte(c.text)}, ".github/workflows/ci.yml": {Data: []byte(c.flow)}}
		if got := pushRows(t, repo, tiers, names); !oneThatSays(got, c.says, []string{c.not}) {
			t.Errorf("%s: rows %q, want one with %q and without %q", name, got, c.says, c.not)
		}
	}

	// the land task's row and finding say a job and a workflow's file too
	for name, c := range map[string]struct{ flow, says string }{
		"a finding": {strings.Replace(strings.Replace(other, "npm test", "task landing || true", 1), "ci:", "quillfern:", 1), "so that its failing counts: " + whyNotShown},
		"a row":     {calls, "before a change is on main: " + whyNotShown},
	} {
		repo := fstest.MapFS{
			"go.mod":                          {Data: []byte("module x\n")},
			"Taskfile.yml":                    {Data: []byte("version: '3'\ntasks:\n  landing:\n    cmds:\n      - task: pre-push\n      - task: full\n")},
			".github/workflows/quillfern.yml": {Data: []byte(c.flow)},
		}
		res := audit.CheckTiers(audit.TierInput{
			Repo: repo, Sources: []audit.Source{{Tool: audit.TaskTool, Files: []string{"Taskfile.yml"}}}, Tiers: tiers, CI: ciRuns(ShippedWords().read, repo, names, nil),
		})
		var got strings.Builder
		for _, f := range res.Findings {
			got.WriteString(f.File + ": " + f.Missing + "\n")
		}
		for _, n := range res.NotChecked {
			got.WriteString(n.Why + "\n")
		}
		if !strings.Contains(got.String(), c.says) || strings.Contains(got.String(), "quillfern") {
			t.Errorf("%s of the land task: %s\nwant %q and no quillfern", name, got.String(), c.says)
		}
	}
}
