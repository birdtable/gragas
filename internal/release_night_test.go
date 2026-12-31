package internal

import (
	"encoding/json"
	"strings"
	"testing"
)

// releaseNightProblems is what is wrong with the value release.yml gives go-release's nightly-jobs, beside the
// jobs long-runs.yml makes: it asks for the newest full night, and each name is a job of that night, spelled as
// the night shows it.
func releaseNightProblems(t *testing.T, release, longRuns string) []string {
	t.Helper()
	var r releaseWorkflow
	ciDocInto(t, release, &r)
	var value struct {
		Workflow string   `json:"workflow"`
		Jobs     []string `json:"jobs"`
		Night    string   `json:"night"`
	}
	strict := json.NewDecoder(strings.NewReader(r.Jobs["release"].With["nightly-jobs"]))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&value); err != nil {
		return []string{"release.yml's nightly-jobs cannot be read: " + err.Error()}
	}
	// The decoder takes a key in any case, and go-release takes it as written here alone.
	var keys map[string]any
	if err := json.Unmarshal([]byte(r.Jobs["release"].With["nightly-jobs"]), &keys); err != nil {
		return []string{"release.yml's nightly-jobs cannot be read: " + err.Error()}
	}
	var out []string
	for key := range keys {
		if key != "workflow" && key != "jobs" && key != "night" {
			out = append(out, "release.yml's nightly-jobs has the key '"+key+"', which go-release does not take")
		}
	}
	if value.Workflow != "long-runs.yml" {
		out = append(out, "release.yml's nightly-jobs reads '"+value.Workflow+"', not long-runs.yml")
	}
	if value.Night != "newest" {
		out = append(out, "release.yml's nightly-jobs has night '"+value.Night+"', not 'newest': a tag would wait for a night at its own commit")
	}
	asked := map[string]bool{}
	for _, name := range value.Jobs {
		if asked[name] {
			out = append(out, "release.yml's nightly-jobs names "+name+" twice")
		}
		asked[name] = true
	}
	return append(out, nightlyNameProblems(t, release, longRuns)...)
}

// TestTheReleaseReadsTheNewestFullNight: a tag takes the long parts from the newest full night on main, so
// release.yml says "night": "newest" and names only jobs long-runs.yml makes, each once. Planted: no night,
// another value of it, the key misspelled or in another case, a name with no job, a name spelled another way and a name twice.
// Risk: a tag waits for a night of its own, or is red on a name no night can show.
func TestTheReleaseReadsTheNewestFullNight(t *testing.T) {
	t.Parallel()
	release, longRuns := read(t, releaseWorkflowFile), read(t, longRunsFile)
	for _, p := range releaseNightProblems(t, release, longRuns) {
		t.Error(p)
	}
	const night, name = `"night": "newest", `, `"nightly / extra-check ci-release-root ubuntu-latest",`
	for claim, c := range map[string]struct{ from, to, says string }{
		"no night":             {night, "", "has night ''"},
		"the commit's night":   {night, `"night": "commit", `, "has night 'commit'"},
		"night in capitals":    {night, `"night": "Newest", `, "has night 'Newest'"},
		"the key misspelled":   {night, `"nigth": "newest", `, `unknown field "nigth"`},
		"the key in capitals":  {night, `"Night": "newest", `, "has the key 'Night'"},
		"a name with no job":   {name, `"nightly / extra-check ci-release-roots ubuntu-latest",`, "long-runs.yml gives no job"},
		"a second spelling":    {name, `"nightly/extra-check ci-release-root ubuntu-latest",`, "long-runs.yml gives no job"},
		"the calling job gone": {name, `"extra-check ci-release-root ubuntu-latest",`, "long-runs.yml gives no job"},
		"a name twice":         {name, name + "\n        " + name, "twice"},
	} {
		if !strings.Contains(release, c.from) {
			t.Fatalf("%s: the plant finds no %q", claim, c.from)
		}
		got := strings.Join(releaseNightProblems(t, strings.Replace(release, c.from, c.to, 1), longRuns), "\n")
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
