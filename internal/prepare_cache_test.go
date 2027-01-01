package internal

import (
	"strings"
	"testing"
)

// preparedCacheProblems is what is wrong with the build cache that the nightly
// writes: setup-go-lib restores the entry before this one, so without an empty
// start each entry keeps the builds of those before it, and every job downloads
// and unpacks them. gate/ci-prepare.sh empties it in the cache-write jobs, which
// build everything afterwards, and only where the entry restored is not the
// key's own, since that one is never written again.
func preparedCacheProblems(script string) []string {
	const block = "\ncase \"${GITHUB_JOB:-}\" in\ncache-write*)\n  if [ \"${SETUP_GO_LIB_HIT:-}\" != exact ]; then\n    go clean -cache\n  fi\n  ;;\nesac\n"
	at := strings.Index(script, block)
	var problems []string
	switch {
	case at < 0:
		problems = append(problems, "a cache-write job does not start with an empty build cache")
	case at > strings.Index(script, "\nexe=$(go env GOEXE)\n"):
		problems = append(problems, "the build cache is emptied after the tools are built into it")
	}
	if strings.Count(script, "go clean") > 1 {
		problems = append(problems, "the build cache is emptied a second time")
	}
	return problems
}

// TestTheNightlysCacheWriteStartsWithAnEmptyBuildCache holds gate/ci-prepare.sh
// to preparedCacheProblems. Plants: every job empties it, an exact entry is
// emptied too, it is emptied after the tools, and no job empties it.
func TestTheNightlysCacheWriteStartsWithAnEmptyBuildCache(t *testing.T) {
	t.Parallel()
	script := read(t, "gate/ci-prepare.sh")
	for _, p := range preparedCacheProblems(script) {
		t.Errorf("gate/ci-prepare.sh: %s", p)
	}
	for _, planted := range []string{
		strings.Replace(script, "\ncache-write*)\n", "\n*)\n", 1),
		strings.Replace(script, "!= exact", "!= never", 1),
		strings.Replace(script, "    go clean -cache\n", "    :\n", 1) + "go clean -cache\n",
		strings.Replace(script, "go clean -cache", ":", 1),
	} {
		if len(preparedCacheProblems(planted)) == 0 {
			t.Error("a planted ci-prepare.sh is judged sound: the test reads nothing")
		}
	}
}
