package internal

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
	"github.com/santhosh-tekuri/jsonschema/v6"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/repo/archivetest"
)

// TestThePinnedSBOMToolWritesOneFileForOneBinary: the real cyclonedx-gomod,
// run twice through gragas-release sbom over a binary of another system than
// this one, writes the same bytes, names that system in every module, and the
// file holds to CycloneDX 1.6's published schema. Risk: a release whose two
// builds differ, or an SBOM that names the runner's system.
func TestThePinnedSBOMToolWritesOneFileForOneBinary(t *testing.T) {
	t.Parallel()
	tool := pinnedPath(t, "cyclonedx-gomod")
	says, sums, err := toolPin(lintDoc(t, "tools.yaml"), "cyclonedx-gomod")
	if err != nil || says == "" {
		t.Fatal(says, err)
	}
	if err := sumPinned(tool, sums); err != nil {
		t.Fatal(err)
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	run := func(dir string, env []string, args ...string) string {
		t.Helper()
		res, err := proc.Run(t.Context(), proc.Cmd{
			Path:      goTool,
			Args:      args,
			Dir:       dir,
			Env:       append(configtest.Inherited(), env...),
			Timeout:   5 * time.Minute,
			MaxOutput: 1 << 20,
			Drain:     10 * time.Second,
		})
		if err != nil || res.Code != 0 {
			t.Fatalf("go %q: exit %d, %v\n%s%s", args, res.Code, err, res.Stdout, res.Stderr)
		}
		return string(res.Stdout)
	}
	other := "windows"
	if strings.TrimSpace(run(".", nil, "env", "GOHOSTOS")) == other {
		other = "linux"
	}
	module := testenv.TempDir(t)
	for path, text := range map[string]string{
		"go.mod":     "module example.com/tiny\n\ngo 1.24\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep\n",
		"main.go":    "package main\n\nimport \"example.com/dep\"\n\nfunc main() { dep.Do() }\n",
		"dep/go.mod": "module example.com/dep\n\ngo 1.24\n",
		"dep/dep.go": "package dep\n\n// Do does nothing.\nfunc Do() {}\n",
	} {
		full := filepath.Join(module, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	binary := filepath.Join(module, "built")
	run(module, []string{"GOOS=" + other, "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off"}, "build", "-trimpath", "-o", binary, ".")
	bin, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(module, "a.tar.gz")
	if err := os.WriteFile(archive, archivetest.TarGz(t, archivetest.Entry{Name: "tiny/" + proc.FileName(other, "gragas"), Type: '0', Mode: int64(fs.FileMode(0o755)), Body: bin}), 0o600); err != nil {
		t.Fatal(err)
	}
	var files [2][]byte
	for i := range files {
		out := filepath.Join(module, []string{"one", "two"}[i]+".cdx.json")
		run(root, []string{"GOFLAGS=-mod=readonly"}, "run", "-trimpath", "./cmd/gragas-release", "sbom", "-C", ".", "-tool", tool, "-archive", archive, "-out", out, "-version", "v1.2.3")
		if files[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Errorf("two runs over one binary differ:\n%s\n%s", files[0], files[1])
	}
	for _, s := range []string{"goarch=amd64&goos=" + other + "&", "dep", "pkg:npm/", `"version": "v1.2.3"`} {
		if !bytes.Contains(files[0], []byte(s)) {
			t.Errorf("the SBOM holds no %q:\n%s", s, files[0])
		}
	}
	if bytes.Contains(files[0], []byte(`"timestamp"`)) {
		t.Errorf("the SBOM holds a time:\n%s", files[0])
	}

	// The published schema, under testdata/cyclonedx. The two it names are not
	// copied here and are stood in for, each stricter than the published one: a
	// signature is refused, and a licence id is one of gate/licences.txt.
	compiler := jsonschema.NewCompiler()
	const base = "http://cyclonedx.org/schema/"
	raw, err := os.ReadFile(filepath.Join("testdata", "cyclonedx", "bom-1.6.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	published, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	listed, err := os.ReadFile(filepath.Join(root, "gate", "licences.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var ids []any
	for line := range strings.SplitSeq(string(listed), "\n") {
		if f := strings.Fields(line); len(f) == 1 && f[0] != "#" {
			ids = append(ids, f[0])
		}
	}
	for name, doc := range map[string]any{
		"bom-1.6.schema.json":  published,
		"spdx.schema.json":     map[string]any{"type": "string", "enum": ids},
		"jsf-0.82.schema.json": map[string]any{"definitions": map[string]any{"signature": false}},
	} {
		if err := compiler.AddResource(base+name, doc); err != nil {
			t.Fatal(err)
		}
	}
	compiled, err := compiler.Compile(base + "bom-1.6.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(files[0]))
	if err != nil {
		t.Fatal(err)
	}
	if err := compiled.Validate(doc); err != nil {
		t.Errorf("the SBOM does not hold to CycloneDX 1.6: %v", err)
	}
}
