package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAChecksumsFileNamesEachOfTheFourArchivesOnce: the four sums are read from
// the file a release holds, and a file of any other form is refused. Risk: a
// lock that holds a sum of another file or release.
func TestAChecksumsFileNamesEachOfTheFourArchivesOnce(t *testing.T) {
	t.Parallel()
	sum := func(c string) string { return strings.Repeat(c, 64) }
	line := func(c, system string) string { return sum(c) + "  gragas_0.8.0_" + system + ".tar.gz\n" }
	a, l, r, w := line("a", "darwin_arm64"), line("b", "linux_amd64"), line("c", "linux_arm64"), line("d", "windows_amd64")
	got, err := project.ReadChecksums("0.8.0", []byte(a+l+r+w))
	if want := (model.GragasSums{DarwinArm64: sum("a"), LinuxAmd64: sum("b"), LinuxArm64: sum("c"), WindowsAmd64: sum("d")}); err != nil || got != want {
		t.Fatalf("read %+v, %v", got, err)
	}
	// the line of each archive's SBOM is passed over
	sbom := func(c, system string) string { return sum(c) + "  gragas_0.8.0_" + system + ".tar.gz.cdx.json\n" }
	sa := sbom("e", "darwin_arm64")
	withSBOMs := a + sa + l + sbom("f", "linux_amd64") + r + sbom("0", "linux_arm64") + w + sbom("1", "windows_amd64")
	if with, err := project.ReadChecksums("0.8.0", []byte(withSBOMs)); err != nil || with != got {
		t.Fatalf("with each SBOM's line: read %+v, %v", with, err)
	}
	for name, in := range map[string]string{
		"an SBOM twice":       a + sa + sa + l + r + w,
		"an SBOM of no one":   a + l + r + w + sbom("e", "freebsd_amd64"),
		"an SBOM's short sum": a + l + r + w + sa[1:],
		"empty":               "",
		"three":               a + l + r,
		"five":                a + l + r + w + line("e", "freebsd_amd64"),
		"one twice":           a + l + r + r,
		"another release":     a + l + r + strings.Replace(w, "0.8.0", "0.7.0", 1),
		"a short sum":         a[1:] + l + r + w,
		"an upper case sum":   strings.ToUpper(a[:64]) + a[64:] + l + r + w,
		"one space":           strings.Replace(a, "  ", " ", 1) + l + r + w,
		"a blank line":        a + l + r + w + "\n",
		"over the size bound": a + l + r + w + strings.Repeat(" ", model.ChecksumsLimit),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got, err := project.ReadChecksums("0.8.0", []byte(in)); err == nil || got != (model.GragasSums{}) {
				t.Errorf("read %+v, %v; want a refusal", got, err)
			}
		})
	}
}

// TestOnlyAStampedReleaseIsOne: a release build's stamp gives its number, and
// every other build is a development build.
func TestOnlyAStampedReleaseIsOne(t *testing.T) {
	t.Parallel()
	for stamp, want := range map[string]string{
		"v0.8.0": "0.8.0", "0.8.0": "0.8.0", "(devel)": "", "v0.0.0": "", "v0.0.0-dev": "",
		"v0.8.0-3-gabc1234": "", "0.0.0-dry.abc1234": "", "v0.8.0-rc.1": "", "v0.8": "",
	} {
		if got, ok := project.GragasRelease(stamp); got != want || ok != (want != "") {
			t.Errorf("%q: %q, %v; want %q", stamp, got, ok, want)
		}
	}
}
