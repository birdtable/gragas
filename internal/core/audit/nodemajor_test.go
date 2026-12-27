package audit_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

func nodeRun(files ...string) (found []string, unread string) {
	var in []audit.NodeFile
	for i := 0; i+1 < len(files); i += 2 {
		in = append(in, audit.NodeFile{Path: files[i], Text: files[i+1]})
	}
	fs, rows := audit.CheckNodeMajor(audit.RepoRules{audit.KeyNodeMajor: "x.y.1"}, in)
	for _, f := range fs {
		found = append(found, fmt.Sprintf("%s:%d %s", f.File, f.Line, f.Missing))
	}
	var why []string
	for _, n := range rows {
		why = append(why, n.Why)
	}
	return found, strings.Join(why, "; ")
}

func TestNodeMajorFindsTwoMajors(t *testing.T) {
	t.Parallel()
	workflow := "jobs:\n  a:\n    steps:\n      - uses: actions/setup-node@v4\n        with:\n          node-version: 20\n"
	for _, c := range []struct{ name, path, text, want string }{
		{"nvmrc", "web/.nvmrc", "v20.11.1\n", "web/.nvmrc:1"},
		{"node-version", ".node-version", "# pinned\n20\n", ".node-version:2"},
		{"engines", "package.json", "{\n  \"engines\": {\n    \"node\": \"^20.1.0\"\n  }\n}\n", "package.json:3"},
		{"types", "package.json", "{\"devDependencies\": {\"@types/node\": \"~20.4\"}}", "package.json:1"},
		{"image", "svc/Dockerfile", "FROM --platform=linux/amd64 docker.io/library/node:20-alpine AS build\n", "svc/Dockerfile:1"},
		{"workflow", ".github/workflows/ci.yml", workflow, ".github/workflows/ci.yml:6"},
		{"a plain on key", ".github/workflows/ci.yml", "on:\n  push:\n" + workflow, ".github/workflows/ci.yml:8"},
		{"range below", "package.json", "{\"engines\": {\"node\": \">=16 <22\"}}", "package.json:1"},
		{"union", "package.json", "{\"engines\": {\"node\": \"^18 || 20.x\"}}", "package.json:1"},
	} {
		// The anchor sorts first, so the finding is at the other.
		got, _ := nodeRun("-/.nvmrc", "22\n", c.path, c.text)
		if len(got) != 1 || !strings.HasPrefix(got[0], c.want+" ") || !strings.Contains(got[0], "-/.nvmrc:1") {
			t.Errorf("%s: found %q, want one at %s against -/.nvmrc:1", c.name, got, c.want)
		}
	}
}

func TestNodeMajorAgrees(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, engines string }{
		{"open", ">=20"}, {"above", ">21"}, {"at most", "<=22"}, {"below a minor", "<22.5"},
		{"caret", "^22.1.0"}, {"union", "^20 || ^22"}, {"hyphen", "18 - 22"}, {"any", "*"}, {"spaced", ">= 22.0.0"},
	} {
		got, _ := nodeRun(".nvmrc", "22.3.0\n", "package.json", `{"engines": {"node": "`+c.engines+`"}}`)
		if len(got) != 0 {
			t.Errorf("%s: %s with 22 found %q", c.name, c.engines, got)
		}
	}
}

func TestNodeMajorNamesWhatItDoesNotRead(t *testing.T) {
	t.Parallel()
	matrix := "jobs:\n  a:\n    steps:\n      - uses: actions/setup-node@v4\n        with:\n          node-version: ${{ matrix.node }}\n" +
		"      - uses: actions/setup-node@v4\n        with:\n          node-version-file: .tool-versions\n"
	for _, c := range []struct{ name, path, text, want string }{
		{"lts", ".nvmrc", "lts/*\n", ".nvmrc"},
		{"matrix", ".github/workflows/ci.yml", matrix, "node-version names no major"},
		{"version file", ".github/workflows/ci.yml", matrix, "a file of another name"},
		{"arg image", "Dockerfile", "ARG V=20\nFROM node:${V}\n", "Dockerfile"},
		{"types latest", "package.json", `{"devDependencies": {"@types/node": "latest"}}`, "@types/node names no major"},
		{"not json", "package.json", "{", "package.json"},
	} {
		got, why := nodeRun("-/.nvmrc", "22\n", "-/.node-version", "22\n", c.path, c.text)
		if len(got) != 0 || !strings.Contains(why, c.want) {
			t.Errorf("%s: found %q, rows %q, want a row naming %q", c.name, got, why, c.want)
		}
	}
	got, why := nodeRun(".nvmrc", "22\n", "package.json", `{"name": "a"}`)
	if len(got) != 0 || !strings.Contains(why, "fewer than two") {
		t.Errorf("one declaration: found %q, rows %q", got, why)
	}
}

func TestNodeMajorFile(t *testing.T) {
	t.Parallel()
	for p, want := range map[string]bool{
		".nvmrc": true, "a/.node-version": true, "a/package.json": true, "Dockerfile": true, "a/api.Dockerfile": true,
		"Dockerfile.dev": true, "Containerfile": true, ".github/workflows/ci.yaml": true, "a/action.yml": true,
		"a/ci.yml": false, "package-lock.json": false, "docs/Dockerfile.md": false,
	} {
		if got := audit.NodeMajorFile(p); got != want {
			t.Errorf("NodeMajorFile(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestNodeMajorReadsTabsAndBounds(t *testing.T) {
	t.Parallel()
	got, why := nodeRun(".nvmrc", "22\n", "package.json", "{\n\t\"engines\": {\n\t\t\"node\": \">22.0.0 <23\"\n\t}\n}\n")
	if len(got) != 0 || why != "" {
		t.Errorf("tabbed >22.0.0 <23 with 22: found %q, rows %q", got, why)
	}
	got, _ = nodeRun(".nvmrc", "22\n", "package.json", `{"engines": {"node": ">22"}}`)
	if len(got) != 1 {
		t.Errorf(">22 with 22: found %q, want one", got)
	}
}

func TestNodeMajorReadsImageNames(t *testing.T) {
	t.Parallel()
	got, why := nodeRun(".nvmrc", "22\n", "Dockerfile", "FROM registry.example:5000/library/node:20\nFROM golang:${V}\n")
	if len(got) != 1 || why != "" {
		t.Errorf("a registry with a port: found %q, rows %q, want one finding and no row", got, why)
	}
	for name, from := range map[string]string{
		"another folder": "FROM mirror.example/node:20\n",
		"continued":      "FROM --platform=linux/amd64 \\\n  node:20\n",
	} {
		got, why := nodeRun(".nvmrc", "22\n", ".node-version", "22\n", "Dockerfile", from)
		if len(got) != 0 || !strings.Contains(why, "Dockerfile:1") {
			t.Errorf("%s: found %q, rows %q, want a row", name, got, why)
		}
	}
}

// TestNodeMajorCapsAlternatives (boundary: maxAlternatives): 64 are read and 65 are not.
func TestNodeMajorCapsAlternatives(t *testing.T) {
	t.Parallel()
	for n, read := range map[int]bool{64: true, 65: false} {
		engines := strings.Repeat("20 || ", n-1) + "20"
		got, why := nodeRun(".nvmrc", "22\n", ".node-version", "22\n", "package.json", `{"engines": {"node": "`+engines+`"}}`)
		if (len(got) == 1) != read || strings.Contains(why, "alternatives") == read {
			t.Errorf("%d alternatives: found %d, rows %q", n, len(got), why)
		}
	}
}

// TestNodeMajorQuotesNoPartOfALongValue: the names list goes over the finished
// line, so a name cut in two would pass it. A long value is not quoted at all.
func TestNodeMajorQuotesNoPartOfALongValue(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("20.0.0 || ", 4) + "20.0.0-aaaaaaa.MadeUpName"
	fs, _ := audit.CheckNodeMajor(audit.RepoRules{audit.KeyNodeMajor: "x.y.1"}, []audit.NodeFile{
		{Path: ".nvmrc", Text: "22\n"}, {Path: "package.json", Text: `{"engines": {"node": "` + long + `"}}`},
	})
	if len(fs) != 1 || strings.Contains(fs[0].Missing, "Made") || !strings.Contains(fs[0].Missing, "engines.node, a range of more than 60 bytes") {
		t.Errorf("findings = %+v, want one naming the field alone", fs)
	}
}

// TestNodeMajorCapsDifferentRanges (boundary: maxRanges): 256 are compared and 257 give the row.
func TestNodeMajorCapsDifferentRanges(t *testing.T) {
	t.Parallel()
	for n, over := range map[int]bool{256: false, 257: true} {
		var files []string
		for i := range n {
			files = append(files, fmt.Sprintf("%03d/.nvmrc", i), fmt.Sprintf("%d\n", i+1))
		}
		got, why := nodeRun(files...)
		if strings.Contains(why, "different ranges") != over || len(got) != 255 {
			t.Errorf("%d ranges: found %d, rows %q", n, len(got), why)
		}
	}
}

// TestNodeMajorQuotesAValueUpToTheBound (boundary: maxQuoted): 60 bytes are
// quoted and 61 are not.
func TestNodeMajorQuotesAValueUpToTheBound(t *testing.T) {
	t.Parallel()
	for n, quoted := range map[int]bool{60: true, 61: false} {
		value := "20.0.0-" + strings.Repeat("a", n-len("20.0.0-"))
		fs, _ := audit.CheckNodeMajor(audit.RepoRules{audit.KeyNodeMajor: "x.y.1"}, []audit.NodeFile{
			{Path: ".nvmrc", Text: "22\n"}, {Path: "package.json", Text: `{"engines": {"node": "` + value + `"}}`},
		})
		if len(fs) != 1 || strings.Contains(fs[0].Missing, value) != quoted {
			t.Errorf("%d bytes: findings = %+v", n, fs)
		}
	}
}
