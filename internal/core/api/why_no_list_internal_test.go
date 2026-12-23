package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// TestWhyNoListSaysNoLoginWithNoNamesList: why a withdrawn list was not read
// is said with no login in it where no names list is set, a refusal and any
// other reason. Planted failure: the reason's own words said as they came.
func TestWhyNoListSaysNoLoginWithNoNamesList(t *testing.T) {
	t.Parallel()
	const login = "https://someone:madeupsecret@example.test/r"
	_, refused := release.ParseWithdrawn([]byte("format: !<" + login + "> 1\n"))
	for name, err := range map[string]error{
		"a refusal":      refused,
		"another reason": errors.New("fetch " + login + ": no answer"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := whyNoList(err, nil); strings.Contains(got, "madeupsecret") {
				t.Errorf("said %q, which holds the password", got)
			}
		})
	}
}
