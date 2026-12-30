package release_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

func TestAWithdrawnListsUnknownKeyIsNotSaidWithALogin(t *testing.T) {
	t.Parallel()
	for name, list := range map[string]string{
		"at the top":     `{"https://bob:zq@example.com/x":1}`,
		"in the archive": `{"format":1,"archived":{"https://bob:zq@example.com/x":1}}`,
		"in an entry":    `{"format":1,"withdrawn":[{"https://bob:zq@example.com/x":1}]}`,
	} {
		_, err := release.ParseWithdrawn([]byte(list))
		if err == nil || strings.Contains(err.Error(), "zq@") || !strings.Contains(err.Error(), "is no key of the withdrawn list here") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
