package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/host/treepin"
)

// browsersName starts the name of the folder, under the repository's .tools, where Playwright's own
// install places the browsers. The pinned version ends it, so a new pin never meets an old pin's folder.
// task tools sets PLAYWRIGHT_BROWSERS_PATH to it.
const browsersName = "playwright"

// runBrowsers is `browsers`: the folder Playwright's own install placed held to
// the tree digest tools.yaml pins for the platform, before a test starts a
// browser from it (supply.provenance.7). With --print it prints the digest of
// the folder and checks nothing, for a person who bumps the pin.
func runBrowsers(args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("browsers", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding tools.yaml and .tools/")
	platform := fl.String("platform", "", "the platform whose pin is read, as GOOS/GOARCH")
	print := fl.Bool("print", false, "print the folder's digest and check nothing")
	unmeasuredOK := fl.Bool("unmeasured-ok", false, "end green, saying so, on a system whose row says unmeasured (task tools places no browser there)")
	stale := fl.Bool("stale", false, "name the browsers folders of older pins, which can be removed, and check nothing")
	rest, err := parseInterspersed(fl, args)
	if err != nil || len(rest) != 0 || (*platform == "" && !*stale) {
		talk.Text(usage)
		return exitUsage
	}
	yaml, err := os.ReadFile(filepath.Join(*dir, "tools.yaml"))
	if err != nil {
		talk.Text("gragas-dev browsers: " + err.Error() + "\n")
		return exitFailed
	}
	version, err := readPlaywrightVersion(yaml)
	if err != nil {
		talk.Text("gragas-dev browsers: " + err.Error() + "\n")
		return exitFailed
	}
	name := browsersName + "-" + version
	folder := filepath.Join(*dir, ".tools", name)
	if *stale {
		if old := staleBrowsers(filepath.Join(*dir, ".tools"), name); len(old) > 0 {
			(&say.Speaker{W: stdout}).Text("browsers: left from an older pin, read by nothing, and safe to remove: " + strings.Join(old, ", ") + "\n")
		}
		return exitDone
	}
	if *print {
		sum, err := treepin.Sum(folder)
		if err != nil {
			talk.Text("gragas-dev browsers: " + err.Error() + "\n")
			return exitFailed
		}
		(&say.Speaker{W: stdout}).Text(sum + "\n")
		return exitDone
	}
	pin, err := readBrowsersPin(yaml, *platform)
	if err == nil {
		err = treepin.Check(folder, pin)
	}
	if un := (*unmeasuredError)(nil); *unmeasuredOK && errors.As(err, &un) {
		(&say.Speaker{W: stdout}).Text("browsers: " + un.Error() + ": no browser is placed, and the members that run one refuse here\n")
		return exitDone
	}
	if err != nil {
		talk.Text("gragas-dev browsers: " + err.Error() + "; run task tools, and never run a browser from the folder\n")
		written, err := writtenSince(folder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			talk.Text("gragas-dev browsers: what was written after the install is not read: " + err.Error() + "\n")
		}
		if len(written) > 0 {
			talk.Text("gragas-dev browsers: written after the install: " + strings.Join(written, ", ") + "\n")
		}
		return exitFailed
	}
	(&say.Speaker{W: stdout}).Text("browsers: .tools/" + name + " is the tree tools.yaml pins for " + *platform + "\n")
	return exitDone
}

// writtenSince names up to ten files of the browsers folder written after their browser's own
// INSTALLATION_COMPLETE, which Playwright writes once its install has placed the browser, each with
// its time in UTC: a refusal then says what was written there since. It reads names and times alone
// and decides nothing, so an entry it cannot read is left out. The empty DEPENDENCIES_VALIDATED, which
// task tools writes after the install, is left out too.
func writtenSince(folder string) (out []string, err error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", folder, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries := 0
	installed := map[string]time.Time{}
	err = fs.WalkDir(root.FS(), ".", func(path string, e fs.DirEntry, err error) error {
		if entries++; entries > treepin.MaxEntries || len(out) == 10 {
			return fs.SkipAll
		}
		if err != nil || e.IsDir() {
			return nil //nolint:nilerr // An unreadable entry is left out: the refusal stands without it.
		}
		browser, _, _ := strings.Cut(path, "/")
		at, seen := installed[browser]
		if !seen {
			if marker, err := root.Stat(browser + "/INSTALLATION_COMPLETE"); err == nil {
				at = marker.ModTime()
			}
			installed[browser] = at
		}
		info, err := e.Info()
		if err != nil || at.IsZero() || !info.ModTime().After(at) || (e.Name() == "DEPENDENCIES_VALIDATED" && info.Size() == 0) {
			return nil //nolint:nilerr // As above.
		}
		out = append(out, fmt.Sprintf("%q (%s)", path, info.ModTime().UTC().Format("15:04:05Z")))
		return nil
	})
	if err != nil {
		return out, fmt.Errorf("walk %s: %w", folder, err)
	}
	return out, nil
}

// playwrightVersion is the browsers block's own version line. It names a folder, so it holds no separator.
var playwrightVersion = regexp.MustCompile(`(?m)^browsers:\r?\n(?:(?:[ #].*)?\r?\n)*?  playwright: ([0-9]+\.[0-9]+\.[0-9]+[0-9a-z.-]*)\r?$`)

// readPlaywrightVersion is the Playwright version tools.yaml's browsers: block pins.
func readPlaywrightVersion(yaml []byte) (string, error) {
	m := playwrightVersion.FindSubmatch(yaml)
	if m == nil {
		return "", errors.New("tools.yaml's browsers block holds no playwright: version")
	}
	return string(m[1]), nil
}

// staleBrowsers is the browsers folders of dir that are not the pinned one, each as .tools/<name>.
func staleBrowsers(dir, pinned string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() && n != pinned && (n == browsersName || strings.HasPrefix(n, browsersName+"-")) {
			out = append(out, ".tools/"+n)
		}
	}
	return out
}

// readBrowsersPin is the tree digest of readBrowsersRow.
func readBrowsersPin(yaml []byte, platform string) (string, error) {
	tree, _, err := readBrowsersRow(yaml, platform)
	return tree, err
}

// hostField is a row's host: field, the platform its tree was measured as, which the install hands to
// Playwright as PLAYWRIGHT_HOST_PLATFORM_OVERRIDE, so every system of the row fetches the pinned builds.
var hostField = regexp.MustCompile(`^(.*), host: ([a-z0-9.-]+)$`)

// readBrowsersRow is the tree digest and host of the browsers: block of tools.yaml for
// platform, a line "    <platform>: {tree: browsers2:<hex>}", with an optional ", host: <name>", under "browsers:". A system
// whose browsers are not pinned has a row of its own, "    <platform>: {unmeasured: <why>}",
// and the step refuses it by name: a system is a key of the data, never a branch here.
func readBrowsersRow(yaml []byte, platform string) (tree, host string, err error) {
	in := false
	for line := range strings.SplitSeq(string(yaml), "\n") {
		switch {
		case line == "browsers:":
			in = true
		case in && line != "" && line[0] != ' ' && line[0] != '#':
			in = false
		case in && strings.HasPrefix(line, "  platforms:"):
		case in && strings.HasPrefix(line, "    "+platform+":"):
			v := strings.TrimSpace(strings.TrimPrefix(line, "    "+platform+":"))
			if why, ok := strings.CutPrefix(v, "{unmeasured:"); ok {
				return "", "", &unmeasuredError{platform: platform, why: strings.TrimSuffix(why, "}")}
			}
			v = strings.TrimSuffix(strings.TrimPrefix(v, "{tree:"), "}")
			v = strings.TrimSpace(v)
			if m := hostField.FindStringSubmatch(v); m != nil {
				v, host = m[1], m[2]
			}
			if len(v) == len(treepin.Prefix)+64 && strings.HasPrefix(v, treepin.Prefix) {
				return v, host, nil
			}
			return "", "", fmt.Errorf("tools.yaml's browsers pin for %s is not a browsers digest (%s and 64 hex)", platform, treepin.Prefix)
		}
	}
	return "", "", fmt.Errorf("tools.yaml pins no browsers for %s", platform)
}

// unmeasuredError is a row that says its system's browsers are not pinned. Only task tools reads it as green
// (--unmeasured-ok); a member that runs a browser refuses with it by name.
type unmeasuredError struct{ platform, why string }

func (e *unmeasuredError) Error() string {
	return "tools.yaml's browsers row for " + e.platform + " says its tree is not measured:" + e.why + "; measure it on that system with gragas-dev browsers --print --platform " + e.platform + " and put the digest in the row"
}
