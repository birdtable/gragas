package internal

import (
	"encoding/json"
	"strings"
	"testing"
)

// preparedTimesProblems is what is wrong with how gate/ci-prepare.sh gives go-lib's changes job the test times: inside
// that job's block, before it leaves, gate/test-times.json is copied to the file split reads.
func preparedTimesProblems(script string) []string {
	const from, copied = `if [ "${GITHUB_JOB:-}" = changes ]; then`, `cp gate/test-times.json "$RUNNER_TEMP/go-lib-times/times.json"`
	_, block, found := strings.Cut(script, from)
	block, _, left := strings.Cut(block, "exit 0")
	if !found || !left || !strings.Contains(block, copied) {
		return []string{"the changes job does not get the times of gate/test-times.json"}
	}
	return nil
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
	const cp = `cp gate/test-times.json "$RUNNER_TEMP/go-lib-times/times.json"`
	for _, planted := range []string{
		strings.Replace(prepare, cp, "true", 1),
		strings.Replace(prepare, cp, "true", 1) + "\n" + cp + "\n",
	} {
		if len(preparedTimesProblems(planted)) == 0 {
			t.Error("a plant with no copy in the changes job is judged sound: the test reads nothing")
		}
	}
}
