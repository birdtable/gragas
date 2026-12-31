package internal

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// full-checks runs the explorer's tests in parts (the Taskfile's explorer-test-parts): the tests that start no
// browser project once, then the browser projects once for each engine. What is held here is that no engine and no
// vitest project of the workspace is left out of them.
const partsTask = "explorer-test-parts"

// partsAll is the step of package.json's test scripts that runs every package's own tests and then the workspace's.
const partsAll = "node scripts/test-all.ts"

var (
	partsKnown    = regexp.MustCompile(`(?m)^export const known = \[([^\]]*)\] as const;$`)
	partsProject  = regexp.MustCompile(`(?:\bname: "|\bbrowserProject\(\s*")([\w-]+)"`)
	partsMember   = regexp.MustCompile(` (explorer-test-[a-z]+:[0-9]+m)\b`)
	partsFiltered = regexp.MustCompile(`--project (?:"([^"]+)"|(\S+))`)
)

// partsEngines is the engines explorer/test/engines.ts names.
func partsEngines(engines string) []string {
	var out []string
	if m := partsKnown.FindStringSubmatch(engines); m != nil {
		for name := range strings.SplitSeq(m[1], ",") {
			out = append(out, strings.Trim(strings.TrimSpace(name), `"`))
		}
	}
	return out
}

// partsCommands is each command of a task, joined: an entry's cmd, or its task's name.
func partsCommands(tasks *ordered.Map, name string) string {
	task := tasks.Sub(name)
	if task == nil {
		return ""
	}
	var out []string
	for _, c := range append(task.List("deps"), task.List("cmds")...) {
		out = append(out, browsersTexts(c)...)
	}
	return strings.Join(out, "\n")
}

// partsTakes says whether vitest's --project filter f takes the project: the node project by its own name, a browser
// project as <name>-<engine> (engines.ts's project), and a filter ending in * by what is before the star.
func partsTakes(f, project, engine string) bool {
	if prefix, star := strings.CutSuffix(f, "*"); star {
		return strings.HasPrefix(project+"-"+engine, prefix)
	}
	return f == project
}

// partsProblems says what the Taskfile, engines.ts, vitest.config.ts and package.json's scripts leave out of the
// parts.
func partsProblems(taskfile, engines, config string, scripts map[string]string) []string {
	v, err := ordered.ParseYAML([]byte(taskfile))
	if err != nil {
		return []string{err.Error()}
	}
	doc, ok := v.(*ordered.Map)
	if !ok || doc.Sub("tasks") == nil {
		return []string{"the Taskfile holds no tasks"}
	}
	tasks := doc.Sub("tasks")
	var problems []string
	full := strings.Split(partsCommands(tasks, "full-checks"), "\n")
	if !slices.Contains(full, partsTask) || slices.Contains(full, "explorer-test") {
		problems = append(problems, "full-checks does not run the explorer's tests as "+partsTask+" alone")
	}
	var members []string
	for _, m := range partsMember.FindAllStringSubmatch(partsCommands(tasks, partsTask), -1) {
		members = append(members, m[1])
	}
	known := partsEngines(engines)
	if len(known) == 0 {
		return append(problems, "explorer/test/engines.ts names no engine in the form this test reads")
	}
	want := []string{"explorer-test-own:16m"}
	for _, engine := range known {
		want = append(want, "explorer-test-"+engine+":21m")
		run := partsCommands(tasks, "explorer-test-"+engine)
		if !strings.Contains(run, `--env "GRAGAS_BROWSER_ENGINES=`+engine+`"`) || !strings.Contains(run, "-- run test:browsers") {
			problems = append(problems, "engine "+engine+" of engines.ts has no part that runs the browser projects in it")
		}
	}
	for _, name := range want {
		if !slices.Contains(members, name) {
			problems = append(problems, partsTask+" does not run "+name)
		}
	}
	own := partsCommands(tasks, "explorer-test-own")
	if !strings.Contains(own, "-- run test:own") || strings.Contains(own, "GRAGAS_BROWSER_ENGINES") {
		problems = append(problems, "explorer-test-own does not run test:own in the engines the run names")
	}
	// `run test` is every package's tests and then every project of the workspace (scripts/test-all.ts, held by
	// explorer/test/test-all.test.ts); the two scripts together must be.
	if !strings.Contains(scripts["test"], partsAll) || !strings.Contains(scripts["test:own"], partsAll) {
		problems = append(problems, "test:own does not run the packages' own tests as test does")
	}
	if strings.Contains(scripts["test:browsers"], partsAll) {
		problems = append(problems, "test:browsers runs the packages' own tests again, once for each engine")
	}
	var filters []string
	for _, script := range []string{scripts["test:own"], scripts["test:browsers"]} {
		for _, m := range partsFiltered.FindAllStringSubmatch(script, -1) {
			filters = append(filters, m[1]+m[2])
		}
	}
	// the names after "projects:" alone: a Vite plugin's name, above it, is no project
	_, list, _ := strings.Cut(config, "\n    projects: [\n")
	projects := partsProject.FindAllStringSubmatch(list, -1)
	if len(projects) == 0 {
		problems = append(problems, "explorer/vitest.config.ts names no project in the form this test reads")
	}
	for _, p := range projects {
		// a browser project runs as <name>-<engine> (engines.ts's project), the node project by its own name
		if !slices.ContainsFunc(filters, func(f string) bool { return partsTakes(f, p[1], known[0]) }) {
			problems = append(problems, "the vitest project "+p[1]+" is run by no part")
		}
	}
	return problems
}

// TestTheExplorersPartsRunEveryEngineAndProject: the tree holds it, and each plant is red in its own words: an engine
// added to engines.ts and not to the Taskfile, a part dropped from the run, a part under another limit, a part that
// names another engine, a project added to the workspace, the packages' tests run per engine, and full-checks running the whole again.
func TestTheExplorersPartsRunEveryEngineAndProject(t *testing.T) {
	t.Parallel()
	var pkg struct{ Scripts map[string]string }
	if err := json.Unmarshal([]byte(read(t, "explorer/package.json")), &pkg); err != nil {
		t.Fatal(err)
	}
	taskfile, engines, config := read(t, "Taskfile.yml"), read(t, "explorer/test/engines.ts"), read(t, "explorer/vitest.config.ts")
	if got := partsProblems(taskfile, engines, config, pkg.Scripts); len(got) != 0 {
		t.Fatalf("the tree:\n%s", strings.Join(got, "\n"))
	}
	type tree struct {
		taskfile, engines, config string
		scripts                   map[string]string
	}
	plants := []struct {
		name, want string
		change     func(p *tree)
	}{
		{"an engine added", "engine firefox of engines.ts has no part", func(p *tree) {
			p.engines = strings.Replace(p.engines, `"webkit"] as const`, `"webkit", "firefox"] as const`, 1)
		}},
		{"a part dropped from the run", partsTask + " does not run explorer-test-webkit", func(p *tree) {
			p.taskfile = strings.Replace(p.taskfile, " explorer-test-webkit:21m", "", 1)
		}},
		{"a part under another limit", partsTask + " does not run explorer-test-webkit:21m", func(p *tree) {
			p.taskfile = strings.Replace(p.taskfile, " explorer-test-webkit:21m", " explorer-test-webkit:16m", 1)
		}},
		{"a part in another engine", "engine webkit of engines.ts has no part", func(p *tree) {
			p.taskfile = strings.Replace(p.taskfile, `GRAGAS_BROWSER_ENGINES=webkit"`, `GRAGAS_BROWSER_ENGINES=chromium"`, 1)
		}},
		{"a project added", "the vitest project extra is run by no part", func(p *tree) {
			p.config += "\n          name: \"extra\",\n"
		}},
		{"the packages' tests in each engine", "test:browsers runs the packages' own tests again", func(p *tree) {
			p.scripts["test:browsers"] = partsAll + " && " + p.scripts["test:browsers"]
		}},
		{"full-checks runs the whole", "full-checks does not run the explorer's tests as", func(p *tree) {
			p.taskfile = strings.Replace(p.taskfile, "      - task: "+partsTask+"\n", "      - task: explorer-test\n", 1)
		}},
	}
	for _, plant := range plants {
		p := tree{taskfile, engines, config, maps.Clone(pkg.Scripts)}
		plant.change(&p)
		got := partsProblems(p.taskfile, p.engines, p.config, p.scripts)
		if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, plant.want) }) {
			t.Errorf("%s: got %q, want a problem saying %q", plant.name, got, plant.want)
		}
	}
}

// ciQuartersProblems says what keeps CI's four explorer test jobs from being the whole run: each task runs explorer-test
// in Chromium with its own quarter, the workflow has a row for each with the same paths, and nothing lets a part that
// ran no test pass (vitest ends red on an empty one unless told otherwise; explorer/test/shards.test.ts holds that).
func ciQuartersProblems(taskfile, workflow, config string, scripts map[string]string) []string {
	v, err := ordered.ParseYAML([]byte(taskfile))
	if err != nil {
		return []string{err.Error()}
	}
	doc, ok := v.(*ordered.Map)
	if !ok || doc.Sub("tasks") == nil {
		return []string{"the Taskfile holds no tasks"}
	}
	var problems []string
	paths := map[string]string{}
	quarters := map[string]string{"1/4": "ci-explorer-test-a", "2/4": "ci-explorer-test-b", "3/4": "ci-explorer-test-c", "4/4": "ci-explorer-test-d"}
	for quarter, name := range quarters {
		text := partsCommands(doc.Sub("tasks"), name)
		if !strings.Contains(text, "explorer-test\n") || !strings.Contains(text, "chromium") || !strings.Contains(text, quarter) {
			problems = append(problems, name+" does not run explorer-test in Chromium with the shard "+quarter)
		}
		row := regexp.MustCompile(`\{"task": "` + name + `", "timeout": 10, "paths": (\[[^\]]*\])\}`).FindStringSubmatch(workflow)
		if row == nil {
			problems = append(problems, "the workflow has no row for "+name)
			continue
		}
		paths[name] = row[1]
	}
	for _, name := range quarters {
		if len(paths) == len(quarters) && paths[name] != paths["ci-explorer-test-a"] {
			problems = append(problems, name+" runs on other paths: the four parts run on different paths")
		}
	}
	for _, text := range []string{config, scripts["test"]} {
		if strings.Contains(text, "passWithNoTests") {
			problems = append(problems, "a part that ran no test would pass")
		}
	}
	slices.Sort(problems)
	return problems
}

// TestCIsFourExplorerTestJobsAreTheWholeRun: the tree holds it, and each plant is red.
func TestCIsFourExplorerTestJobsAreTheWholeRun(t *testing.T) {
	t.Parallel()
	var pkg struct{ Scripts map[string]string }
	if err := json.Unmarshal([]byte(read(t, "explorer/package.json")), &pkg); err != nil {
		t.Fatal(err)
	}
	taskfile, workflow := read(t, "Taskfile.yml"), read(t, ".github/workflows/test.yml")
	config := read(t, "explorer/vitest.config.ts")
	if got := ciQuartersProblems(taskfile, workflow, config, pkg.Scripts); len(got) != 0 {
		t.Fatalf("the tree:\n%s", strings.Join(got, "\n"))
	}
	for _, plant := range []struct{ want, taskfile, workflow, config string }{
		{"ci-explorer-test-b does not run", strings.Replace(taskfile, `SHARD: "2/4"}`+"\n        timeout: 10m", `SHARD: "1/4"}`+"\n        timeout: 10m", 1), workflow, config},
		{"no row for ci-explorer-test-b", taskfile, strings.Replace(workflow, `"ci-explorer-test-b"`, `"ci-other"`, 1), config},
		{"ci-explorer-test-c does not run", strings.Replace(taskfile, `SHARD: "3/4"}`, `SHARD: "1/4"}`, 1), workflow, config},
		{"ci-explorer-test-d does not run", strings.Replace(taskfile, `SHARD: "4/4"}`, `SHARD: "1/4"}`, 1), workflow, config},
		{"no row for ci-explorer-test-d", taskfile, strings.Replace(workflow, `"ci-explorer-test-d"`, `"ci-other"`, 1), config},
		{"different paths", taskfile, strings.Replace(workflow, `"ci-explorer-test-b", "timeout": 10, "paths": ["explorer/**", `, `"ci-explorer-test-b", "timeout": 10, "paths": [`, 1), config},
		{"ran no test would pass", taskfile, workflow, config + "\npassWithNoTests: true\n"},
	} {
		got := ciQuartersProblems(plant.taskfile, plant.workflow, plant.config, pkg.Scripts)
		if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, plant.want) }) {
			t.Errorf("got %q, want a problem saying %q", got, plant.want)
		}
	}
}
