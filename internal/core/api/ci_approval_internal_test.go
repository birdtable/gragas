package coreapi

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// TestCheckHoldsCIsApprovalToTheLock: what check says of the line a project's CI
// approves its plugins with.
//
// Risk: a job that approves the plugins of an older lock, found only when it
// ends. Planted: each case of readCIApprovals left out; a comment read as a
// line; the digest of a plugin whose name is hidden shown.
func TestCheckHoldsCIsApprovalToTheLock(t *testing.T) {
	t.Parallel()
	rows := []model.LockPlugin{{Name: "alpha", Version: "1.0.0", Digest: "sha256:" + strings.Repeat("a", 64)}}
	sum, err := pluginbundle.RowsDigest(rows)
	if err != nil {
		t.Fatal(err)
	}
	const ci, second = ".ci/a.yml", ".ci/b.yml"
	now := "gragas plugin approve --from-lock --digest " + string(sum) + " --apply"
	old := "gragas plugin approve --from-lock --digest sha256:" + strings.Repeat("b", 64) + " --apply"
	tiers := TierTable{}
	tiers.table.Wired = map[string][]string{string(model.WiringCI): {".ci/*.yml"}}
	for name, c := range map[string]struct {
		files     map[string]string
		rows      []model.LockPlugin
		mask      func(string) string
		find, row []string
		never     string
	}{
		"the line of this lock":      {files: map[string]string{ci: "- run: " + now + "\n"}, rows: rows},
		"over two lines":             {files: map[string]string{ci: strings.Replace(now, " --digest", " \\\n  --digest", 1)}, rows: rows},
		"quoted":                     {files: map[string]string{ci: strings.Replace(now, string(sum), `"`+string(sum)+`"`, 1)}, rows: rows},
		"beside another project's":   {files: map[string]string{ci: old + "\n" + now}, rows: rows},
		"a lock that names none":     {files: map[string]string{ci: old}},
		"no file of CI":              {files: map[string]string{"a.txt": old}, rows: rows},
		"an older digest, two files": {files: map[string]string{ci: old, second: old}, rows: rows, find: []string{ci + ", " + second, now}},
		"this one in a comment":      {files: map[string]string{ci: "# " + now + "\n" + old}, rows: rows, find: []string{ci, now}},
		"a digest cut short":         {files: map[string]string{ci: strings.TrimSuffix(now, now[len(now)-9:])}, rows: rows, row: []string{"no digest can be read", ci, now}},
		"a digest in a variable":     {files: map[string]string{ci: "gragas plugin approve --from-lock --digest $SUM --apply"}, rows: rows, row: []string{"no digest can be read", ci, now}},
		"no such line":               {files: map[string]string{ci: "gragas check"}, rows: rows, row: []string{"no line with", ci, now}},
		"a name that is not said": {files: map[string]string{ci: old}, rows: rows, find: []string{ci, "gragas plugin approve --from-lock"}, never: string(sum),
			mask: func(s string) string { return strings.ReplaceAll(s, "alpha", "<hidden>") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := fstest.MapFS{}
			for at, text := range c.files {
				repo[at] = &fstest.MapFile{Data: []byte(text)}
			}
			mask := c.mask
			if mask == nil {
				mask = asIs
			}
			l := project.Loaded{Folder: "."}
			l.Records.Lock = &model.LockRecord{Plugins: c.rows}
			out := ciApprovalChecks(repo, l, tiers, mask, model.ProjectCheck{})
			var found, said []string
			for _, f := range out.Findings {
				found = append(found, f.File+" "+f.Msg+" "+f.Fix)
			}
			for _, n := range out.NotChecked {
				said = append(said, n.Msg)
			}
			for _, side := range []struct{ got, want []string }{{found, c.find}, {said, c.row}} {
				if len(side.got) != min(len(side.want), 1) {
					t.Fatalf("findings %q, rows %q; want what holds %q and %q", found, said, c.find, c.row)
				}
				for _, want := range side.want {
					if !strings.Contains(side.got[0], want) {
						t.Errorf("%q does not hold %q", side.got[0], want)
					}
				}
			}
			if all := strings.Join(slices.Concat(found, said), " "); c.never != "" && strings.Contains(all, c.never) {
				t.Errorf("%q says the digest over a name that is hidden", all)
			}
		})
	}
}

// TestAPlanSaysCIsLineWhereTheLocksPluginsChange: ciSections over the rows of the
// lock before and of the one a plan writes.
//
// Risk: a job left at the digest of the last release. Planted: the line said
// each time, or never.
func TestAPlanSaysCIsLineWhereTheLocksPluginsChange(t *testing.T) {
	t.Parallel()
	row := func(name string) model.LockPlugin {
		return model.LockPlugin{Name: name, Version: "1.0.0", Digest: "sha256:" + strings.Repeat("a", 64)}
	}
	one, two := []model.LockPlugin{row("alpha")}, []model.LockPlugin{row("beta"), row("alpha")}
	sum, err := pluginbundle.RowsDigest(two)
	if err != nil {
		t.Fatal(err)
	}
	hides := func(s string) string { return strings.ReplaceAll(s, "beta", "<hidden>") }
	got, err := ciSections(one, two, hides)
	if err != nil || len(got) != 1 || got[0].Shown == nil {
		t.Fatalf("ciSections = %+v, %v; want one section with its shown form", got, err)
	}
	if text := strings.Join(got[0].Lines, " "); !strings.Contains(text, "gragas plugin approve --from-lock --digest "+string(sum)+" --apply") {
		t.Errorf("%q does not hold the line with %s", text, sum)
	}
	if text := strings.Join(got[0].Shown.Lines, " "); strings.Contains(text, string(sum)) || strings.Contains(text, "beta") {
		t.Errorf("%q shows what the names list hides", text)
	}
	if got, err := ciSections(two, []model.LockPlugin{two[1], two[0]}, asIs); err != nil || got != nil {
		t.Errorf("over the same rows in another order = %+v, %v; want none", got, err)
	}
	if got, err := ciSections(nil, nil, asIs); err != nil || got != nil {
		t.Errorf("over no rows = %+v, %v; want none", got, err)
	}
	if got, err := ciSections(one, nil, asIs); err != nil || len(got) != 1 || !strings.Contains(got[0].Lines[0], "out of your CI") {
		t.Errorf("over a lock that names none now = %+v, %v; want the line taken out", got, err)
	}
}
