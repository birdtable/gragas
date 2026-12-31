package internal

import (
	"fmt"
	"regexp"
	"testing"
)

// TestEveryPartOfTheHostileQuestionsHasItsTest: the hostile questions of a
// project are cut into hostileParts tests, and a part with no test would leave
// its questions unasked while every run stays green.
// Risk: a part is renamed, removed or called twice and nobody sees it.
func TestEveryPartOfTheHostileQuestionsHasItsTest(t *testing.T) {
	t.Parallel()
	source := read(t, "internal/journeys/query_hostile_test.go")
	if !regexp.MustCompile(`(?m)^const hostileParts = 2$`).MatchString(source) {
		t.Fatal("query_hostile_test.go does not declare hostileParts = 2; change this test with it")
	}
	for part := range 2 {
		test := fmt.Sprintf(`(?m)^func TestAHostileQueryOfAProjectIsRefusedAndLeavesItAsItWasPart%d\(t \*testing\.T\) \{\n\tt\.Parallel\(\)\n\thostileQueryPart\(t, %d\)\n\}`, part+1, part)
		if !regexp.MustCompile(test).MatchString(source) {
			t.Errorf("query_hostile_test.go has no test that asks part %d", part)
		}
	}
	if !regexp.MustCompile(`for i := part; i < len\(asks\); i \+= hostileParts \{`).MatchString(source) {
		t.Error("the questions are not cut by hostileParts")
	}
}
