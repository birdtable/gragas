package main

import (
	"bytes"
	"cmp"
	"context"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/digest"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/ordered"
)

// sbomSuffix ends the name of an archive's SBOM, beside it and listed in the
// checksum file (.goreleaser.yaml, sboms.documents).
const sbomSuffix = ".cdx.json"

// Where the explorer's packages are declared, from the repository: the notices
// of the packages in the bundle, held to the Node lock by the explorer's own
// test, and the vendored fonts, which are no lock package.
const (
	noticesFile = "explorer/NOTICES.md"
	fontsFile   = "explorer/packages/tokens/fonts/PROVENANCE.json"
)

// What an SBOM says of its own limits.
const (
	explorerNote  = "The pkg:npm components are what the explorer's packages declare, not a reading of the built bundle."
	notListedNote = "The C and C++ code inside libduckdb is not listed."
)

// sbomTool is one run of cyclonedx-gomod: the program at program, an absolute
// path, with args, its target the system the binary was built for and cache
// the folder its go commands build in.
type sbomTool struct {
	program string
	args    []string
	target  system
	cache   string
	output  io.Writer
}

// sbomRequest is what sbom's flags asked for: the repository, the pinned
// cyclonedx-gomod, the archive, the file to write and the release's tag.
type sbomRequest struct {
	repo, tool, archive, out, tag string
}

func sbomFlags(args []string, diag *say.Speaker) (sbomRequest, bool) {
	set := flag.NewFlagSet("gragas-release sbom", flag.ContinueOnError)
	set.SetOutput(diag.W)
	repo := set.String("C", ".", "the repository whose explorer packages the SBOM lists")
	tool := set.String("tool", "", "cyclonedx-gomod, by its absolute path")
	archive := set.String("archive", "", "the archive whose binary the SBOM is of")
	out := set.String("out", "", "the SBOM to write")
	tag := set.String("version", "", "the release's tag, vX.Y.Z")
	if err := set.Parse(args); err != nil {
		return sbomRequest{}, false
	}
	bad := func(why string) (sbomRequest, bool) {
		diag.Text("gragas-release sbom: " + why + "\n" + usage)
		return sbomRequest{}, false
	}
	switch {
	case set.NArg() > 0:
		return bad(fmt.Sprintf("it takes no argument, and was given %q", set.Arg(0)))
	case !filepath.IsAbs(*tool):
		return bad(fmt.Sprintf("-tool %q is not an absolute path", *tool))
	case *archive == "" || *out == "":
		return bad("-archive and -out each name a file")
	case !tagForm.MatchString(*tag):
		return bad(fmt.Sprintf("-version %q is not a release tag, v and a semantic version", *tag))
	}
	return sbomRequest{repo: *repo, tool: *tool, archive: *archive, out: *out, tag: *tag}, true
}

// readBuildInfo is the build info a Go binary's bytes hold.
func readBuildInfo(data []byte) (*debug.BuildInfo, error) {
	bi, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read the binary's build info: %w", err)
	}
	return bi, nil
}

// target is the system bi says its binary was built for.
func target(bi *debug.BuildInfo) (system, error) {
	s := system{OS: setting(bi, "GOOS"), Arch: setting(bi, "GOARCH")}
	if s.OS == "" || s.Arch == "" {
		return system{}, errors.New("the binary's build info names no GOOS and GOARCH")
	}
	return s, nil
}

func setting(bi *debug.BuildInfo, key string) string {
	for _, s := range bi.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}

// serialOf is the SBOM's serial number: a UUID (version 8) from the binary's
// sha256, so two builds of one binary write one file.
func serialOf(bin []byte) string {
	b := digest.Sum(bin)
	b[6] = b[6]&0x0f | 0x80
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:16])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// sbomStep writes the SBOM of the binary in req.archive: what cyclonedx-gomod
// reads from it, told the system the binary itself was built for, with the
// explorer's declared packages added. A tool that is missing, fails or lists
// no module is an error, and so is an explorer whose packages cannot be read:
// nothing is written then.
func sbomStep(ctx context.Context, tc toolchain, req sbomRequest, diag *say.Speaker) (err error) {
	declared, err := explorerPackages(req.repo)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(req.archive)
	if err != nil {
		return fmt.Errorf("read archive: %w", err)
	}
	bin, err := binaryIn(data)
	if err != nil {
		return fmt.Errorf("%s: %w", req.archive, err)
	}
	bi, err := tc.BuildInfo(bin.Data)
	if err != nil {
		return fmt.Errorf("%s: %w", req.archive, err)
	}
	s, err := target(bi)
	if err != nil {
		return fmt.Errorf("%s: %w", req.archive, err)
	}
	if _, name, _ := strings.Cut(bin.Name, "/"); name != archivedName(s) {
		return fmt.Errorf("%s: the binary is built for %s and is named %q, not %q", req.archive, s, name, archivedName(s))
	}
	dir, remove, err := hosttrust.FreshFolder(nil, nil, "gragas-release-sbom-")
	if err != nil {
		return fmt.Errorf("make SBOM folder: %w", err)
	}
	defer func() { err = errors.Join(err, remove()) }()
	// the SBOM names the file it read, so it is the archive's own name for it
	name := filepath.Join(dir, runName(s.OS))
	if err := writeProgram(name, bin.Data); err != nil {
		return err
	}
	read := filepath.Join(dir, "read"+sbomSuffix)
	if err := tc.SBOM(ctx, sbomTool{
		program: req.tool,
		args:    []string{"bin", "-json", "-notimestamp", "-serial", serialOf(bin.Data), "-version", req.tag, "-output", read, name},
		target:  s,
		cache:   filepath.Join(dir, "gocache"),
		output:  diag.W,
	}); err != nil {
		return fmt.Errorf("%s: %w", req.archive, err)
	}
	raw, err := os.ReadFile(read)
	if err != nil {
		return fmt.Errorf("cyclonedx-gomod wrote no SBOM: %w", err)
	}
	filled, err := withExplorer(raw, declared)
	if err != nil {
		return err
	}
	return writeWhole(req.out, filled)
}

// binaryIn is the one file of an archive that is its binary, by its name with
// any extension: which one its system gives it is held once the binary has said
// what it was built for.
func binaryIn(data []byte) (entry, error) {
	entries, err := ReadArchive(data)
	if err != nil {
		return entry{}, err
	}
	var found []entry
	for _, e := range entries {
		if _, name, _ := strings.Cut(e.Name, "/"); strings.TrimSuffix(name, path.Ext(name)) == "gragas" {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		return entry{}, fmt.Errorf("the archive holds %d gragas binaries, and an SBOM is of one", len(found))
	}
	return found[0], nil
}

// npmPackage is one package the explorer declares.
type npmPackage struct{ name, version, licence string }

func (p npmPackage) purl() string {
	return "pkg:npm/" + strings.Replace(p.name, "@", "%40", 1) + "@" + p.version
}

var (
	noticeHeading = regexp.MustCompile(`(?m)^## `)
	noticeOf      = regexp.MustCompile(`(?m)^## (\S+)@([^@\s]+)\n\nLicence: (.+)$`)
)

// explorerPackages are the packages the explorer of the repository at repo
// declares, by purl: every one of its notices and every vendored font. A file
// that cannot be read, or names none, or holds a heading that names none, is
// an error: an SBOM is never written without the explorer.
func explorerPackages(repo string) ([]npmPackage, error) {
	notices, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(noticesFile)))
	if err != nil {
		return nil, fmt.Errorf("the explorer's notices: %w", err)
	}
	found := noticeOf.FindAllStringSubmatch(string(notices), -1)
	if len(found) == 0 || len(found) != len(noticeHeading.FindAllString(string(notices), -1)) {
		return nil, fmt.Errorf("%s: it names no package, or a heading of it names none", noticesFile)
	}
	var out []npmPackage
	for _, m := range found {
		out = append(out, npmPackage{name: m[1], version: m[2], licence: m[3]})
	}
	raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(fontsFile)))
	if err != nil {
		return nil, fmt.Errorf("the explorer's fonts: %w", err)
	}
	fonts, err := readFonts(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fontsFile, err)
	}
	out = append(out, fonts...)
	slices.SortFunc(out, func(a, b npmPackage) int { return cmp.Compare(a.purl(), b.purl()) })
	return slices.Compact(out), nil
}

// readFonts reads the bytes of fontsFile: the package of every vendored font.
// It answers packages or an error, never both, and never none.
func readFonts(raw []byte) ([]npmPackage, error) {
	var fonts struct {
		Copies []struct {
			Package string `json:"package"`
			Version string `json:"version"`
			License string `json:"license"`
		} `json:"copies"`
	}
	if err := json.Unmarshal(raw, &fonts); err != nil {
		return nil, fmt.Errorf("read the fonts' JSON: %w", err)
	}
	if len(fonts.Copies) == 0 {
		return nil, errors.New("it names no font")
	}
	var out []npmPackage
	for _, f := range fonts.Copies {
		if f.Package == "" || f.Version == "" {
			return nil, errors.New("a font with no package or version")
		}
		out = append(out, npmPackage{name: f.Package, version: f.Version, licence: f.License})
	}
	return out, nil
}

// withExplorer is the tool's SBOM raw with the explorer's packages added and
// what the file says of its limits. A file that lists no module is refused.
func withExplorer(raw []byte, declared []npmPackage) ([]byte, error) {
	read, err := ordered.ParseJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("cyclonedx-gomod's SBOM: %w", err)
	}
	doc, ok := read.(*ordered.Map)
	if !ok || len(doc.List("components")) == 0 {
		return nil, errors.New("cyclonedx-gomod's SBOM lists no module")
	}
	metadata := doc.Sub("metadata")
	if metadata == nil {
		return nil, errors.New("cyclonedx-gomod's SBOM holds no metadata")
	}
	components := doc.List("components")
	for _, p := range declared {
		c := object("type", "library", "bom-ref", p.purl(), "name", p.name, "version", p.version, "purl", p.purl(), "scope", "required")
		if p.licence != "" {
			c.Set("licenses", []any{licensed(p.licence)}, 0)
		}
		components = append(components, c)
	}
	doc.Set("components", components, 0)
	metadata.Set("properties", append(metadata.List("properties"),
		object("name", "gragas:explorer", "value", explorerNote),
		object("name", "gragas:not-listed", "value", notListedNote)), 0)
	return []byte(ordered.JSON(doc, 2) + "\n"), nil
}

// object is the JSON object of the names and values of pairs, in their order.
func object(pairs ...string) *ordered.Map {
	m := ordered.NewMap(0)
	for i := 0; i+1 < len(pairs); i += 2 {
		m.Set(pairs[i], pairs[i+1], 0)
	}
	return m
}

// licensed is one entry of a component's licenses, by the licence's name.
func licensed(name string) *ordered.Map {
	m := ordered.NewMap(0)
	m.Set("license", object("name", name), 0)
	return m
}
