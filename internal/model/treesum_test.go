package model_test

import (
	"maps"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTreeSumOfReadsTheFilesOfAListing: a listing gives each file's digest by
// its path, a space in it kept; a folder and a link give none, and an empty
// listing gives a walk of no file, which is not nil. Planted failure: the
// kind left unread gives the link's target as a digest.
func TestTreeSumOfReadsTheFilesOfAListing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		listing string
		want    map[string]string
	}{
		"files, a folder and a link": {
			listing: "folder\tgo\t\nfile\tgo/a b.yaml\t0a1b\nlink\tgo/l\ta b.yaml\nfile\tz\t2c3d\n",
			want:    map[string]string{"go/a b.yaml": "0a1b", "z": "2c3d"},
		},
		"nothing": {want: map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := model.TreeSumOf("/cache/rel", "t2:00", []byte(c.listing))
			if got.Root != "/cache/rel" || got.Fingerprint != "t2:00" || got.Files == nil || !maps.Equal(got.Files, c.want) {
				t.Errorf("TreeSumOf = %+v, want the files %v of /cache/rel at t2:00", got, c.want)
			}
		})
	}
}
