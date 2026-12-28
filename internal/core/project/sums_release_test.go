package project_test

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/ordered"
)

// TestTheChecksumsReaderTakesTheNamesTheReleaseBuilds holds the four archive
// names the lock's gragas row is read by to what .goreleaser.yaml names an
// archive and to the targets of the release. Planted failure: another name
// template, another archive format or a fifth target makes a checksums.txt the
// reader refuses.
func TestTheChecksumsReaderTakesTheNamesTheReleaseBuilds(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	v, err := ordered.ParseYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := v.(*ordered.Map)
	if doc == nil || len(ordered.Maps(doc.List("archives"))) != 1 {
		t.Fatal("the release config holds no single archive")
	}
	archive := ordered.Maps(doc.List("archives"))[0]
	formats := ordered.Strings(archive.List("formats"))
	if len(formats) != 1 {
		t.Fatalf("the archive names the formats %q, not one", formats)
	}
	var sums strings.Builder
	var targets []string
	for _, b := range ordered.Maps(doc.List("builds")) {
		targets = append(targets, ordered.Strings(b.List("targets"))...)
	}
	for i, target := range targets {
		goos, rest, _ := strings.Cut(target, "_")
		goarch, _, _ := strings.Cut(rest, "_")
		name := strings.NewReplacer("{{ .ProjectName }}", doc.Str("project_name"), "{{ .Version }}", "1.2.3",
			"{{ .Os }}", goos, "{{ .Arch }}", goarch).Replace(archive.Str("name_template"))
		sums.WriteString(strings.Repeat(string(rune('a'+i)), 64) + "  " + name + "." + formats[0] + "\n")
	}
	if _, err := project.ReadChecksums("1.2.3", []byte(sums.String())); err != nil {
		t.Errorf("the reader refuses the sums of the archives the release config names: %v\n%s", err, sums.String())
	}
}
