package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

// closureFile is the repository's list of the modules the shipped binary may
// link, over every system a release is built for.
const closureFile = "gate/closure.txt"

// verify's second reading of an SBOM: it reads the binary's build info with
// the standard library and compares it with the finished file, and never asks
// cyclonedx-gomod.

type heldComponent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	PURL    string `json:"purl"`
}

type heldSBOM struct {
	BOMFormat string `json:"bomFormat"`
	Metadata  struct {
		Component  heldComponent `json:"component"`
		Properties []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"properties"`
	} `json:"metadata"`
	Components []heldComponent `json:"components"`
}

// sbomCheck is what verify holds every SBOM of one release folder to, and the
// modules it has read from them.
type sbomCheck struct {
	dist, tag       string
	sums            map[string]string
	declared        []npmPackage
	closure, linked map[string]bool
	buildInfo       func([]byte) (*debug.BuildInfo, error)
}

func newSBOMCheck(tc toolchain, req request, sums map[string]string) (sbomCheck, error) {
	declared, err := explorerPackages(req.repo)
	if err != nil {
		return sbomCheck{}, err
	}
	closure, err := closureModules(req.repo)
	if err != nil {
		return sbomCheck{}, err
	}
	return sbomCheck{dist: req.dist, tag: req.tag, sums: sums, declared: declared, closure: closure, linked: map[string]bool{}, buildInfo: tc.BuildInfo}, nil
}

// together is nil when the modules of all the SBOMs read are the closure list's.
func (c sbomCheck) together() error {
	return same("the SBOMs together", "Go modules", closureFile+" lists", c.linked, c.closure)
}

// held holds the SBOM beside the archive name: there, listed in the checksum
// file at its own sha256, naming the tag, the Go version and the system the
// binary's build info names, its Go components that build info's modules and
// its npm components what the explorer declares.
func (c sbomCheck) held(name string, s system, bi *debug.BuildInfo) error {
	file := name + sbomSuffix
	doc, err := c.read(file)
	if err != nil {
		return err
	}
	if err := c.names(file, doc, s, bi); err != nil {
		return err
	}
	return c.components(file, doc, s, bi)
}

func (c sbomCheck) read(file string) (heldSBOM, error) {
	raw, err := os.ReadFile(filepath.Join(c.dist, file))
	if err != nil {
		return heldSBOM{}, fmt.Errorf("the archive has no SBOM: %w", err)
	}
	if got, listed := c.sums[file]; !listed || got != sum(raw) {
		return heldSBOM{}, fmt.Errorf("%s does not list %s at its sha256 %s", sumsName, file, sum(raw))
	}
	doc, err := readSBOM(raw)
	if err != nil {
		return heldSBOM{}, fmt.Errorf("%s: %w", file, err)
	}
	return doc, nil
}

// readSBOM reads the bytes of an SBOM: a CycloneDX file, or an error and
// nothing of what was read.
func readSBOM(raw []byte) (heldSBOM, error) {
	var doc heldSBOM
	if err := json.Unmarshal(raw, &doc); err != nil {
		return heldSBOM{}, fmt.Errorf("read the SBOM's JSON: %w", err)
	}
	if doc.BOMFormat != "CycloneDX" {
		return heldSBOM{}, errors.New("it is no CycloneDX file")
	}
	return doc, nil
}

// toolProperty starts the name of each property cyclonedx-gomod writes of the
// build: every property of its own begins cdx:gomod:.
const toolProperty = "cdx:gomod:build:env:"

// names holds what the SBOM says of the program and of the system it was built for.
func (c sbomCheck) names(file string, doc heldSBOM, s system, bi *debug.BuildInfo) error {
	if v := doc.Metadata.Component.Version; v != c.tag {
		return fmt.Errorf("%s names version %q, not the tag %s", file, v, c.tag)
	}
	if n := doc.Metadata.Component.Name; n != bi.Main.Path {
		return fmt.Errorf("%s names the program %q, and the binary is %q", file, n, bi.Main.Path)
	}
	properties := map[string]string{}
	for _, p := range doc.Metadata.Properties {
		properties[p.Name] = p.Value
	}
	built, err := target(bi)
	if err != nil {
		return err
	}
	if built != s {
		return fmt.Errorf("the binary was built for %s, not %s", built, s)
	}
	for key, want := range map[string]string{toolProperty + "GOVERSION": bi.GoVersion, toolProperty + "GOOS": s.OS, toolProperty + "GOARCH": s.Arch} {
		if properties[key] != want {
			return fmt.Errorf("%s says %s %q, and the binary %q", file, key, properties[key], want)
		}
	}
	return nil
}

// components holds the SBOM's two kinds of component, and adds its modules to
// c.linked.
func (c sbomCheck) components(file string, doc heldSBOM, s system, bi *debug.BuildInfo) error {
	modules, npm := map[string]bool{}, map[string]bool{}
	for _, part := range doc.Components {
		switch {
		case strings.HasPrefix(part.PURL, "pkg:golang/"):
			if !strings.Contains(part.PURL, "goarch="+s.Arch+"&goos="+s.OS+"&") {
				return fmt.Errorf("%s names %s for another system than %s", file, part.PURL, s)
			}
			modules[part.Name+" "+part.Version] = true
			c.linked[part.Name] = true
		case strings.HasPrefix(part.PURL, "pkg:npm/"):
			npm[part.PURL] = true
		default:
			return fmt.Errorf("%s lists %q, which is neither a Go module nor an explorer package", file, part.Name)
		}
	}
	deps := map[string]bool{}
	for _, d := range bi.Deps {
		if d.Replace != nil {
			d = d.Replace
		}
		deps[d.Path+" "+d.Version] = true
	}
	if err := same(file, "Go modules", "the binary links", modules, deps); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, p := range c.declared {
		want[p.purl()] = true
	}
	return same(file, "explorer packages", "the explorer declares", npm, want)
}

// same is nil when the SBOM's set is want's, and else names both differences.
func same(file, what, whose string, got, want map[string]bool) error {
	missing := slices.DeleteFunc(slices.Sorted(maps.Keys(want)), func(k string) bool { return got[k] })
	extra := slices.DeleteFunc(slices.Sorted(maps.Keys(got)), func(k string) bool { return want[k] })
	if len(missing)+len(extra) == 0 {
		return nil
	}
	return fmt.Errorf("%s: the %s are not what %s: missing %q, extra %q", file, what, whose, missing, extra)
}

// closureModules are the module paths of the repository's closure list.
func closureModules(repo string) (map[string]bool, error) {
	raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(closureFile)))
	if err != nil {
		return nil, fmt.Errorf("the closure list: %w", err)
	}
	out := map[string]bool{}
	for line := range strings.Lines(string(raw)) {
		if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			out[f[0]] = true
		}
	}
	return out, nil
}
