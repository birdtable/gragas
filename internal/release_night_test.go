package internal

import (
	"slices"
	"strings"
	"testing"
)

// releaseNightProblems is what is wrong with what release.yml asks of a night: its release job reads the
// vulnerability job of long-runs.yml, and nothing in the file asks a night for any other job (nightly-jobs).
func releaseNightProblems(t *testing.T, release string) []string {
	t.Helper()
	var r releaseWorkflow
	ciDocInto(t, release, &r)
	var out []string
	if got := r.Jobs["release"].With["nightly-vuln"]; got != "long-runs.yml" {
		out = append(out, "release.yml's release job reads the vulnerability job of '"+got+"', not of long-runs.yml")
	}
	asks := strings.Contains(strings.ToLower(release), "nightly-jobs")
	for _, job := range r.Jobs {
		for key := range job.With {
			asks = asks || strings.EqualFold(key, "nightly-jobs")
		}
	}
	if asks {
		out = append(out, "release.yml names nightly-jobs: a tag would wait for a night")
	}
	return out
}

// TestNoTagWaitsForANight: release.yml asks no night for its jobs, and holds the tag to the vulnerability job of
// long-runs.yml. Planted: the input back as go-release takes it, quoted, with an escape, in capitals, on the npm
// job and in a comment, and the vulnerability job's workflow gone or another. Risk: a tag waits for a night again,
// or is published with known vulnerabilities unread.
func TestNoTagWaitsForANight(t *testing.T) {
	t.Parallel()
	release := read(t, releaseWorkflowFile)
	for _, p := range releaseNightProblems(t, release) {
		t.Error(p)
	}
	const vuln = "      nightly-vuln: long-runs.yml\n"
	const npm = "      tag: ${{ github.ref_name }}\n      pack-command:"
	const asked = "names nightly-jobs"
	for claim, c := range map[string]struct{ from, to, says string }{
		"the input back":      {vuln, vuln + "      nightly-jobs: '{}'\n", asked},
		"the key quoted":      {vuln, vuln + "      \"nightly-jobs\": '{}'\n", asked},
		"the key escaped":     {vuln, vuln + "      \"nightly\\u002djobs\": '{}'\n", asked},
		"the key in capitals": {vuln, vuln + "      Nightly-Jobs: '{}'\n", asked},
		"on the npm job":      {npm, "      nightly-jobs: '{}'\n" + npm, asked},
		"in a comment":        {vuln, vuln + "      # nightly-jobs: '{}'\n", asked},
		"the read gone":       {vuln, "", "job of '', not of long-runs.yml"},
		"another workflow":    {vuln, "      nightly-vuln: test.yml\n", "job of 'test.yml', not of long-runs.yml"},
	} {
		if !strings.Contains(release, c.from) {
			t.Fatalf("%s: the plant finds no %q", claim, c.from)
		}
		got := strings.Join(releaseNightProblems(t, strings.Replace(release, c.from, c.to, 1)), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
}

// releaseScript sets a runner up and runs one part of the release tier: its case names every part.
const releaseScript = "gate/ci-release.sh"

// releaseScriptParts are the parts releaseScript's case takes, in its order.
func releaseScriptParts(t *testing.T, script string) []string {
	t.Helper()
	_, arms, _ := strings.Cut(script, "\ncase \"$part\" in\n")
	arms, _, _ = strings.Cut(arms, "\nesac\n")
	var parts []string
	for line := range strings.SplitSeq(arms, "\n") {
		labels, _, ok := strings.Cut(strings.TrimSpace(line), ")")
		if !ok || strings.HasPrefix(labels, "*") {
			continue
		}
		for label := range strings.SplitSeq(labels, "|") {
			parts = append(parts, strings.TrimSpace(label))
		}
	}
	if len(parts) == 0 {
		t.Fatalf("%s: no part read from its case", releaseScript)
	}
	return parts
}

// nightPartProblems: each part of the release tier has its row ci-release-<part> in long-runs.yml, on Linux; a
// row that names no system runs there.
func nightPartProblems(t *testing.T, parts []string, longRuns string) []string {
	t.Helper()
	entries := nightlyEntries(t, longRuns)
	var out []string
	for _, part := range parts {
		if !slices.ContainsFunc(entries, func(e extraCheck) bool {
			return e.Task == "ci-release-"+part && (len(e.Systems) == 0 || slices.Contains(e.Systems, "ubuntu-latest"))
		}) {
			out = append(out, "long-runs.yml runs no ci-release-"+part+" on Linux")
		}
	}
	return out
}

// TestNoPartOfTheReleaseTierLeavesTheNight: every part gate/ci-release.sh takes runs in the night on Linux.
// Planted: a part's row gone, a part without its Linux row, and a tenth part with no row. Risk: a part of the
// release tier runs nowhere, and nothing says so.
func TestNoPartOfTheReleaseTierLeavesTheNight(t *testing.T) {
	t.Parallel()
	script, longRuns := read(t, releaseScript), read(t, longRunsFile)
	for _, p := range nightPartProblems(t, releaseScriptParts(t, script), longRuns) {
		t.Error(p)
	}
	const lastArm = "  secrets) target=release-secrets-part ;;\n"
	for claim, c := range map[string]struct{ script, longRuns, says string }{
		"a row gone":   {script, strings.Replace(longRuns, `{"task": "ci-release-crash",`, `{"task": "ci-release-gone",`, 1), "no ci-release-crash on Linux"},
		"no Linux row": {script, strings.Replace(longRuns, `"ci-release-root", "systems": ["ubuntu-latest", `, `"ci-release-root", "systems": [`, 1), "no ci-release-root on Linux"},
		"a tenth part": {strings.Replace(script, lastArm, lastArm+"  tenth) target=release-tenth-part ;;\n", 1), longRuns, "no ci-release-tenth on Linux"},
	} {
		if c.script == script && c.longRuns == longRuns {
			t.Fatalf("%s: the plant changes nothing", claim)
		}
		got := strings.Join(nightPartProblems(t, releaseScriptParts(t, c.script), c.longRuns), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
}

// windowsLibraries are what the link puts into the Windows program that NOTICE has to name.
func windowsLibraries() []string {
	return []string{"libgcc", "libstdc++", "mingw-w64 runtime", "winpthreads"}
}

// windowsNoticeProblems: while the release has a Windows row, NOTICE's section on the Windows program names each
// library the cgo link puts into it.
func windowsNoticeProblems(release, notice string) []string {
	if !strings.Contains(release, `"target": "windows_amd64"`) {
		return nil
	}
	_, section, found := strings.Cut(notice, "\nIn the Windows program\n")
	if !found {
		return []string{"NOTICE has no section 'In the Windows program'"}
	}
	var out []string
	for _, library := range windowsLibraries() {
		if !strings.Contains(section, library) {
			out = append(out, "NOTICE's section on the Windows program does not name "+library)
		}
	}
	return out
}

// TestTheNoticeNamesWhatTheWindowsProgramHolds: NOTICE goes into every archive, so it names the libraries the
// static Windows link puts into gragas.exe. Planted: the section gone, and each library unnamed. Risk: the
// program is published without the notices those libraries ask to go along.
func TestTheNoticeNamesWhatTheWindowsProgramHolds(t *testing.T) {
	t.Parallel()
	release, notice := read(t, releaseWorkflowFile), read(t, "NOTICE")
	for _, p := range windowsNoticeProblems(release, notice) {
		t.Error(p)
	}
	if len(windowsNoticeProblems(release, strings.Replace(notice, "\nIn the Windows program\n", "\n", 1))) == 0 {
		t.Error("the section gone: judged sound")
	}
	for _, library := range windowsLibraries() {
		if len(windowsNoticeProblems(release, strings.ReplaceAll(notice, library, "a library"))) == 0 {
			t.Error(library + " unnamed: judged sound")
		}
	}
}
