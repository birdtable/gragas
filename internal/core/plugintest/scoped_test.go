package plugintest_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnEntryAskedInSomeFilesIsReadBackWithThem: C23 holds a read-back's
// exceptions to the files the build entry asks for, said either way. Planted:
// the files of the build entry dropped and every exception red (the rows that
// pass), and every exception let through (the rows that fail).
func TestAnEntryAskedInSomeFilesIsReadBackWithThem(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	sev := plugin.Severity("error")
	held := func(on bool, x ...plugin.Except) plugin.Entry {
		e := plugin.Entry{Key: "k", On: on, Value: canonInt(1), Except: append([]plugin.Except{}, x...)}
		if on {
			e.Severity = &sev
		}
		return e
	}
	offIn := func(g string) plugin.Except { return plugin.Except{Files: []string{g}, On: &no} }
	offOutside := func(g string) plugin.Except { return plugin.Except{Outside: []string{g}, On: &no} }
	onIn := func(g string) plugin.Except { return plugin.Except{Files: []string{g}, On: &yes, Severity: &sev} }
	onOutside := func(g string) plugin.Except { return plugin.Except{Outside: []string{g}, On: &yes, Severity: &sev} }
	const some, none, all = `"files":["src/**"],"exempt":[]`, `"files":[],"exempt":["gen/**"]`, `"files":[],"exempt":[]`
	const both = `"files":["src/**"],"exempt":["gen/**"]`
	const offSome = `"off":true,"files":["src/**"],"exempt":[]`
	warn := plugin.Severity("warning")
	unsaid := func(x plugin.Except) plugin.Except { x.On, x.Severity = nil, &warn; return x }
	const two = some + `},{"key":"k","options":null,"rules":["s"],"severity":"error","target":"source","trial":false,"value":1,"files":["lib/**"],"exempt":[]`
	twoOutside := plugin.Except{Outside: []string{"lib/**", "src/**"}, On: &no}
	for _, c := range []struct {
		name, asked string
		got         plugin.Entry
		status      string
		says        string
	}{
		{"files, off outside them", some, held(true, offOutside("src/**")), model.CheckPassed, ""},
		{"files, on in them", some, held(false, onIn("src/**")), model.CheckPassed, ""},
		{"left out, off in them", none, held(true, offIn("gen/**")), model.CheckPassed, ""},
		{"left out, on outside them", none, held(false, onOutside("gen/**")), model.CheckPassed, ""},
		{"files and left out, both off", both, held(true, offOutside("src/**"), offIn("gen/**")), model.CheckPassed, ""},
		{"files, other ones", some, held(true, offOutside("lib/**")), model.CheckFailed, "other files"},
		{"files, on in other ones", some, held(false, onIn("lib/**")), model.CheckFailed, "other files"},
		{"files, none read back", some, held(true), model.CheckFailed, "holding everywhere"},
		{"files, the opposite", some, held(true, offIn("src/**")), model.CheckFailed, "other files"},
		{"left out, none read back", none, held(true), model.CheckFailed, "holding everywhere"},
		{"everywhere, an exception", all, held(true, offIn("gen/**")), model.CheckFailed, "holds everywhere"},
		{"files and left out, on and off", both, held(false, onIn("src/**"), offIn("gen/**")), model.CheckPassed, "not compared"},
		{"a partial exception", some, held(true, plugin.Except{Partial: &yes, At: new(string)}), model.CheckPassed, "not compared"},
		{"no entry-except in needs", some, plugin.Entry{Key: "k", On: true, Severity: &sev, Value: canonInt(1)}, model.CheckPassed, "not compared"},
		{"left out, an exception with no on", none, held(true, unsaid(offIn("gen/**"))), model.CheckFailed, "other files"},
		{"files, an exception with no on", some, held(true, unsaid(offOutside("src/**"))), model.CheckFailed, "other files"},
		{"bound off in files, read off", offSome, held(false), model.CheckPassed, ""},
		{"bound off in files, off in them", offSome, held(false, offIn("src/**")), model.CheckPassed, ""},
		{"bound off in files, on in them", offSome, held(false, onIn("src/**")), model.CheckFailed, "read back on"},
		{"bound off in files, read on", offSome, held(true), model.CheckFailed, "read back on"},
		{"two items of one key", two, held(true, twoOutside), model.CheckPassed, ""},
		{"two items, the files of one", two, held(true, offOutside("src/**")), model.CheckFailed, "other files"},
	} {
		p := standin()
		p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			if in.Target != plugin.TargetSource || !inRange(in.ToolVersion) {
				return plugin.EntriesResponse{}, unsupported()
			}
			return plugin.EntriesResponse{Entries: []plugin.Entry{c.got}}, nil
		}
		b := full()
		b.Manifest = fullManifest("needs: []", "needs: [entry-except]")
		if c.got.Except == nil {
			b.Manifest = fullManifest()
		}
		b.Plugin = opened(t, p)
		for i, k := range b.Cases {
			if k.Name != "7-build" {
				continue
			}
			request := strings.Replace(string(k.Request), all, c.asked, 1)
			if c.asked != all && request == string(k.Request) {
				t.Fatal("the build case has another shape now: plant this again")
			}
			b.Cases[i].Request = []byte(request)
		}
		got := run(t, resave(b))[23]
		if said := strings.Join(got.What, "\n"); got.Status != c.status || !strings.Contains(said, c.says) {
			t.Errorf("%s: C23 = %s %v, want %s saying %q", c.name, got.Status, got.What, c.status, c.says)
		}
	}
}

// TestABuildEntrysGlobsCountFromThePackage: a build entry's globs count from
// the repository's root and a read-back's from the config's folder. Planted:
// the globs compared as they are (the row of a package's own folder).
func TestABuildEntrysGlobsCountFromThePackage(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, folder, glob, want string
		ok                       bool
	}{
		{"the root", "", "src/**", "src/**", true},
		{"under its folder", "app", "app/src/**", "src/**", true},
		{"at any depth", "app", "**/*.ts", "**/*.ts", true},
		{"another folder", "app", "lib/**", "", false},
		{"a longer name", "app", "application/**", "", false},
	} {
		got, ok := plugintest.FromFolder(c.folder, []string{c.glob})
		if ok != c.ok || strings.Join(got, ",") != c.want {
			t.Errorf("%s: %q from %q: %v, %v, want %q, %v", c.name, c.glob, c.folder, got, ok, c.want, c.ok)
		}
	}
}
