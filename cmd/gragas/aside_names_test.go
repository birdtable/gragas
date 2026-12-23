package main

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// namesAt is the one owned file a test reads: the names list, or nothing that
// can be read when it is "".
type namesAt string

func (n namesAt) ReadOwned(string) ([]byte, error) {
	if n == "" {
		return nil, fs.ErrPermission
	}
	return []byte(n), nil
}

// TestMainsOwnLineHidesAListedName: what main says outside the command tree
// holds no listed name, and where the list cannot be read one line of ours
// stands for it.
//
// Risk: the folder in the store's report holds a name. Planted: the line said
// as it came.
func TestMainsOwnLineHidesAListedName(t *testing.T) {
	t.Parallel()
	for what, tc := range map[string]struct {
		list namesAt
		want string
	}{
		"a list that reads":          {list: "zorbquux\n", want: "<name>"},
		"a list that cannot be read": {want: coreapi.Unshown},
	} {
		var out bytes.Buffer
		hiddenAside(&out, tc.list, "/names", "gragas:", "not removed: a/zorbquux")
		if got := out.String(); strings.Contains(got, "zorbquux") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: said %q", what, got)
		}
	}
}
