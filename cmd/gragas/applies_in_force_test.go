package main

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheViewsHoldTheRulesCheckHoldsInForce: over one rulebook with a rule of
// each status, with no scope, a package's scope and a file's, file_rules,
// package_rules and rule_packages give the rules that a project check judges,
// and no other. Each rule is bound to a task the project lacks,
// so the check names each rule it judges. Risk: a query gives a proposed or a
// retired rule as one to follow.
func TestTheViewsHoldTheRulesCheckHoldsInForce(t *testing.T) {
	t.Parallel()
	_, made, run, _ := tablesProject(t)
	for range 15 {
		if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Say why.", "--strength", "must", "--apply"); code != 0 {
			t.Fatalf("gragas rule new: exit %d\n%s", code, said)
		}
	}
	var rules, bindings string
	// 1 to 4 have no scope, 5 to 8 a kind's, 9 to 12 a file's, 13 to 16 a
	// library's. The project
	// names the kind, without which a scope of a kind is undecided.
	// check matches a path against the folder, so the glob of the files' scope
	// is one that a folder matches too.
	var scoped string
	for i, status := range slices.Repeat([]string{"active", "trial", "proposed", "retired"}, 4) {
		n := strconv.Itoa(i + 1)
		if i >= 4 {
			scope := []string{"a-program", "all-files", "with-pgx"}[i/4-1]
			scoped += `{"rule_id":"base.general.` + n + `","scope_id":"` + scope + `"}` + "\n"
		}
		rules += `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"base.general.` + n + `","statement":"Say why.","status":"` + status + `","strength":"must"}` + "\n"
		bindings += `{"entry":"gate-` + n + `","n":1,"rule_id":"base.general.` + n + `","run_point":"commit","rung":0,"severity":"error","target":"config","tool_id":"task"}` + "\n"
	}
	writeIn(t, made, "rules.jsonl", rules)
	writeIn(t, made, "bindings.jsonl", bindings)
	writeIn(t, made, "tools.jsonl", `{"description":"the task runner","hand_written_presets":false,"tool_id":"task"}`+"\n")
	writeIn(t, made, "tag_matchers.jsonl", `{"matcher_kind":"declared","name":"part:base","pattern":null,"tag_id":"base"}`+"\n")

	for name, rows := range map[string]string{
		"dimensions.jsonl":   `{"description":"d","dimension_id":"path","when_missing":"nothing"}` + "\n" + `{"description":"d","dimension_id":"library","when_missing":"nothing"}`,
		"tags.jsonl":         `{"description":"d","dimension_id":"path","tag_id":"path.all"}` + "\n" + `{"description":"d","dimension_id":"kind","tag_id":"kind.cli"}` + "\n" + `{"description":"d","dimension_id":"kind","tag_id":"kind.service"}` + "\n" + `{"description":"d","dimension_id":"kind","tag_id":"kind.library"}` + "\n" + `{"description":"d","dimension_id":"library","tag_id":"pgx"}`,
		"tag_matchers.jsonl": `{"matcher_kind":"path","name":null,"pattern":"**","tag_id":"path.all"}`,
		"scopes.jsonl":       `{"description":"d","scope_id":"a-program"}` + "\n" + `{"description":"d","scope_id":"all-files"}` + "\n" + `{"description":"d","scope_id":"with-pgx"}`,
		"scope_tags.jsonl":   `{"is_excluded":false,"scope_id":"a-program","tag_id":"kind.cli"}` + "\n" + `{"is_excluded":false,"scope_id":"all-files","tag_id":"path.all"}` + "\n" + `{"is_excluded":false,"scope_id":"with-pgx","tag_id":"pgx"}`,
		"rule_scopes.jsonl":  strings.TrimSuffix(scoped, "\n"),
	} {
		was, err := os.ReadFile(filepath.Join(made, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		writeIn(t, made, name, string(was)+rows+"\n")
	}

	for _, c := range []struct {
		name  string
		kinds []string
		pgx   bool
		want  int
	}{
		// check judges four rules with no scope or a file's in every project, two
		// of a program in a program, and two of the library where it is chosen
		{"a program", []string{"cli"}, false, 6},
		{"a service", []string{"service"}, false, 4},
		{"a library", []string{"library"}, false, 4},
		{"a program and a service", []string{"cli", "service"}, false, 6},
		{"a library and a program", []string{"library", "cli"}, false, 6},
		{"no kind", nil, false, 4},
		{"a service with the library", []string{"service"}, true, 6},
		{"a program with the library", []string{"cli"}, true, 8},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			checkJudgesWhatTheViewsHold(t, made, c.kinds, c.pgx, c.want)
		})
	}
}

// checkJudgesWhatTheViewsHold writes a project of the kinds over the rulebook in
// made, and holds check and the three views to the same rules.
func checkJudgesWhatTheViewsHold(t *testing.T, made string, kinds []string, pgx bool, want int) {
	t.Helper()
	tags, named := []string{`"part:base"`}, []string{}
	if pgx {
		tags = append(tags, `"library:pgx"`)
	}
	for _, k := range kinds {
		tags, named = append(tags, `"kind:`+k+`"`), append(named, `"`+k+`"`)
	}
	dir := t.TempDir()
	files := map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      `{"format":1,"rulebook":"my-rules","source":"book","tags":[` + strings.Join(tags, ",") + `]}` + "\n",
		".gragas/manifest.json": `{"format":1,"kinds":[` + strings.Join(named, ",") + `],"parts":["base"]}` + "\n",
		"Taskfile.yml":          "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n",
		"main.go":               "package main\n",
	}
	// the book is what the store loads: each table's file, rulebook.json as
	// one row and the rule files' lines as one file; the history is no table
	// of the views
	var book []model.StoreFile
	var lines []byte
	err := fs.WalkDir(os.DirFS(made), ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case d.IsDir():
			return nil
		}
		b, err := os.ReadFile(filepath.Join(made, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		files["book/"+name] = string(b)
		switch {
		case name == "rulebook.json":
			row := strings.ReplaceAll(strings.TrimSpace(string(b)), "\n", " ")
			book = append(book, model.StoreFile{Name: "rulebook_file.jsonl", Data: []byte(row + "\n")})
		case path.Base(path.Dir(name)) == "rules":
			lines = append(lines, b...)
		case path.Ext(name) == ".jsonl" && name != "history.jsonl":
			book = append(book, model.StoreFile{Name: name, Data: b})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	book = append(book, model.StoreFile{Name: "rule_lines.jsonl", Data: lines})
	writeFiles(t, dir, files)

	p := testWorld(t, nil, config.Config{StateDir: filepath.Join(t.TempDir(), "state")})
	checked, err := coreapi.CheckProjectAt(t.Context(), p, dir, ".gragas/pin.json", coreapi.ProjectAsk{Readers: coreapi.LoadReaders(p.Assets), Today: func() string { return "2026-11-22" }})
	if err != nil {
		t.Fatalf("CheckProjectAt: %v", err)
	}
	var judged []string
	for _, f := range checked.Findings {
		if f.Kind == model.GateToolConfig {
			judged = append(judged, regexp.MustCompile(`base\.general\.\d+`).FindString(f.Msg))
		}
	}
	slices.Sort(judged)
	judged = slices.Compact(judged)
	// the rules check judges are the active and the trial ones of each group
	if len(judged) != want {
		t.Fatalf("check judged %q, want %d rules; findings %+v", judged, want, checked.Findings)
	}

	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "Taskfile.yml", "main.go"}}
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	// each view holds what the one apply function answers: a package's rule is
	// each of its files', and a file's rule is its package's
	for _, view := range []string{"file_rules", "package_rules", "rule_packages"} {
		got := selected(t, rb, "SELECT DISTINCT rule_id FROM "+view+" ORDER BY rule_id")
		if !slices.Equal(got, judged) {
			t.Errorf("%s gives %q, check judges %q", view, got, judged)
		}
	}
}
