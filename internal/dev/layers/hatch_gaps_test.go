package layers_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/layers"
)

// TestWhatTheLibraryTakesAndThisProgramDoesNotIsRefused: hatch/layers asks
// only that a key be there, and reads any scalar as its text. Each of these it
// takes and this program's table does not.
func TestWhatTheLibraryTakesAndThisProgramDoesNotIsRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, from, to, says string
	}{
		{"an empty holds", "holds: ports", `holds: ""`, "holds is missing"},
		{"an empty why", `why: "port: no"`, `why: ""`, "why is missing"},
		{"a pure layer with no standard package", "std: [io]", "std: []", "lists its standard packages"},
		{"an empty library path", `path: example.org/never`, `path: ""`, "path is missing"},
		{"a why that is a number on a library with no owner", `why: "never: no"`, "why: 5", "a library with no owner says why"},
		{"an also why that is a number", "{path: example.org/lib, owner: internal/host/x}", "{path: example.org/lib, owner: internal/host/x, also: [{owner: internal/core/b, why: 5}]}", "blank until or why"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			bad := strings.Replace(small, tc.from, tc.to, 1)
			if bad == small {
				t.Fatalf("the plant %q is not in the table", tc.from)
			}
			_, err := layers.Parse([]byte(bad))
			if !errors.Is(err, layers.ErrTable) || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("Parse = %v, want ErrTable saying %q", err, tc.says)
			}
		})
	}
}
