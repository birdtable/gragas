package internal

import (
	"encoding/json"
	"strings"
	"testing"
)

// preparedTimesProblems is what is wrong with how gate/ci-prepare.sh gives go-lib's changes job the test times: inside
// that job's block, before it leaves, gate/test-times.json and gate/test-times-each.json are each copied to the file
// split reads.
func preparedTimesProblems(script string) []string {
	const from = `if [ "${GITHUB_JOB:-}" = changes ]; then`
	_, block, found := strings.Cut(script, from)
	block, _, left := strings.Cut(block, "exit 0")
	var problems []string
	for file, line := range preparedTimesCopies() {
		if !found || !left || !strings.Contains(block, line) {
			problems = append(problems, "the changes job does not get the times of "+file)
		}
	}
	return problems
}

// preparedTimesCopies is each file of times and the line that hands it to split.
func preparedTimesCopies() map[string]string {
	return map[string]string{
		"gate/test-times.json":      `cp gate/test-times.json "$RUNNER_TEMP/go-lib-times/times.json"`,
		"gate/test-times-each.json": `cp gate/test-times-each.json "$RUNNER_TEMP/go-lib-test-times/tests.json"`,
	}
}

// TestTheSplitHasTestTimesWithNoCache: the unit jobs are cut by package time, and a package with no time weighs its
// size, which leaves internal/journeys and cmd/gragas whole in one job each. Plants: the copy dropped, and the copy
// after the changes job has left.
func TestTheSplitHasTestTimesWithNoCache(t *testing.T) {
	t.Parallel()
	var times map[string]map[string]float64
	if err := json.Unmarshal([]byte(read(t, "gate/test-times.json")), &times); err != nil {
		t.Fatalf("gate/test-times.json is not an object of runner to folder to seconds: %v", err)
	}
	for _, pkg := range []string{"./internal/journeys", "./cmd/gragas"} {
		if times["ubuntu-latest"][pkg] <= 0 {
			t.Errorf("gate/test-times.json holds no time of %s on ubuntu-latest", pkg)
		}
	}
	prepare := read(t, "gate/ci-prepare.sh")
	for _, p := range preparedTimesProblems(prepare) {
		t.Errorf("gate/ci-prepare.sh: %s", p)
	}
	for file, cp := range preparedTimesCopies() {
		for _, planted := range []string{
			strings.Replace(prepare, cp, "true", 1),
			strings.Replace(prepare, cp, "true", 1) + "\n" + cp + "\n",
		} {
			if len(preparedTimesProblems(planted)) == 0 {
				t.Errorf("a plant with no copy of %s in the changes job is judged sound: the test reads nothing", file)
			}
		}
	}
}
