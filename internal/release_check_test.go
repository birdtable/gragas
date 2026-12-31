package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/repo/archivetest"
)

// releaseArchive is a gzipped tar of one wrapping folder holding a binary, and
// extra after it.
func releaseArchive(t *testing.T, folder, binary string, extra ...archivetest.Entry) []byte {
	t.Helper()
	return archivetest.TarGz(t, append([]archivetest.Entry{{Name: folder + "/gragas", Body: []byte(binary)}}, extra...)...)
}

// TestHatchReleaseCheckHoldsTheReleaseFolder plants, against the pinned hatch
// and as release-build calls it, each fault of a release folder that
// gragas-release verify no longer holds itself (supply.release.6).
func TestHatchReleaseCheckHoldsTheReleaseFolder(t *testing.T) {
	t.Parallel()
	hatch := pinnedPath(t, "hatch")
	const folder = "gragas_1.2.3_linux_amd64"
	const name = folder + ".tar.gz"
	const other = "gragas_1.2.3_plan9_amd64.tar.gz"
	good := releaseArchive(t, folder, "binary")
	line := func(b []byte, n string) string { return digest.Hex(b) + "  " + n + "\n" }
	with := func(h archivetest.Entry) map[string]string {
		b := releaseArchive(t, folder, "binary", h)
		return map[string]string{name: string(b), "checksums.txt": line(b, name)}
	}
	for claim, c := range map[string]struct {
		files map[string]string
		red   bool
	}{
		"the control":                       {map[string]string{name: string(good), "checksums.txt": line(good, name)}, false},
		"a changed byte":                    {map[string]string{name: string(good) + "x", "checksums.txt": line(good, name)}, true},
		"a line that pins another digest":   {map[string]string{name: string(good), "checksums.txt": line([]byte("x"), name)}, true},
		"a line that is no digest":          {map[string]string{name: string(good), "checksums.txt": "abc  " + name + "\n"}, true},
		"an archive listed twice":           {map[string]string{name: string(good), "checksums.txt": line(good, name) + line(good, name)}, true},
		"an empty checksum file":            {map[string]string{name: string(good), "checksums.txt": ""}, true},
		"a missing line":                    {map[string]string{name: string(good), "checksums.txt": line(good, other)}, true},
		"an archive the file does not list": {map[string]string{name: string(good), other: "x", "checksums.txt": line(good, name)}, true},
		"a line for an archive not named":   {map[string]string{name: string(good), "checksums.txt": line(good, name) + line(good, other)}, true},
		"a name that leaves its folder":     {with(archivetest.Entry{Name: folder + "/../../x"}), true},
		"an absolute name":                  {with(archivetest.Entry{Name: "/work/x"}), true},
		"a link":                            {with(archivetest.Entry{Type: archivetest.Link, Name: folder + "/link", Link: "/work/sh"}), true},
		"a file outside the folder":         {with(archivetest.Entry{Name: "elsewhere/x"}), true},
	} {
		t.Run(claim, func(t *testing.T) {
			t.Parallel()
			dist := testenv.TempDir(t)
			for n, text := range c.files {
				if err := os.WriteFile(filepath.Join(dist, n), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			res, err := proc.Run(t.Context(), proc.Cmd{
				Path:      hatch,
				Args:      []string{"release", "check", "--dist", dist, "--wrapped", name},
				Dir:       dist,
				Env:       configtest.Inherited(),
				Timeout:   time.Minute,
				MaxOutput: 1 << 20,
				Drain:     10 * time.Second,
			})
			if err != nil {
				t.Fatalf("hatch release check did not run: %v (is the pinned hatch installed? run task tools)", err)
			}
			said := string(res.Stdout) + string(res.Stderr)
			want := 0
			if c.red {
				want = 1
			}
			if res.Code != want || c.red && !strings.Contains(said, "gragas_1.2.3_") && !strings.Contains(said, "red: the checksum file checksums.txt: ") {
				t.Errorf("exit %d, want %d, naming an archive or the checksum file:\n%s", res.Code, want, said)
			}
		})
	}
}
