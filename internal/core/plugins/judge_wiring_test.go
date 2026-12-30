package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// extending is the good manifest of a plugin whose tool extends: an install line, an npm locate and a waive comment.
func extending() plugin.Tool {
	m := good()
	m.Extends = true
	m.Delivery = plugin.DeliveryExtend
	m.Wiring = &plugin.Wiring{
		Install: []string{"npm", "install", "--save-dev", "{source}@{version}"},

		InstallPlugin: []string{"npm", "install", "--save-dev", "{name}@{versions}"},
	}
	m.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	m.Waive = &plugin.Waive{Comment: "// lintel-disable-next-line {entry} -- gragas waiver {waiver}"}
	return m
}

// placing is the good manifest of a plugin whose tool cannot extend: files
// to place and the setting that points the tool at one, and a go-tool locate.
func placing() plugin.Tool {
	m := good()
	m.Delivery = plugin.DeliveryPlace
	m.Place = []string{"lintel.yaml", "lintel-extra.yaml", ".lintel.yml"}
	m.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: "lintel.yaml", Argv: []string{"--config={file}"}}}
	m.Locate = &plugin.Locate{GoTool: &plugin.LocateGoTool{Modfile: "tools/go.mod", Module: "example.com/lintel/v2"}}
	return m
}

// TestJudgeHasNothingAgainstAContract2Manifest: both kinds of plugin, the
// one that extends and the one that places, pass, and the schema takes both.
func TestJudgeHasNothingAgainstAContract2Manifest(t *testing.T) {
	t.Parallel()
	at := placing()
	at.Setting = &plugin.Setting{At: &plugin.SettingAt{File: "lintel-extra.yaml", At: "/settings/config", Form: plugin.WiringFormList}}
	for name, m := range map[string]plugin.Tool{"extending": extending(), "placing": placing(), "placing by a key": at} {
		if err := plugins.Judge(m); err != nil {
			t.Errorf("%s: Judge = %v, want nothing against it", name, err)
		}
		var back plugin.Tool
		if err := back.FromCanon(m.ToCanon()); err != nil {
			t.Errorf("%s: the generated types refuse it: %v", name, err)
		}
	}
}

// TestJudgeRefusesWiringTheSchemaCannotHold: each row is the good manifest
// with one thing of contract 2's wrong, refused at its pointer, saying why.
func TestJudgeRefusesWiringTheSchemaCannotHold(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		edit func(*plugin.Tool)
		from func() plugin.Tool
		path string
		said string
	}{
		{"an empty place", func(m *plugin.Tool) { m.Place = []string{} }, placing, "/place", "holds 0 names"},
		{"a place past 16 names", func(m *plugin.Tool) {
			m.Place = nil
			for i := range 17 {
				m.Place = append(m.Place, "f"+strings.Repeat("x", i))
			}
			m.Setting.Argv.File = "f"
		}, placing, "/place", "holds 17 names"},
		{"the project's own file under a placed name", func(m *plugin.Tool) {
			own := strings.ToUpper(m.Place[0])
			m.Build = &plugin.ManifestBuild{Own: &own}
		}, placing, "/build/own", "is place 0's name"},
		{"a name that climbs", func(m *plugin.Tool) { m.Place[1] = ".." }, placing, "/place/1", "is not one name"},
		{"a name with a separator", func(m *plugin.Tool) { m.Place[1] = "a/b" }, placing, "/place/1", "is not one name"},
		{"a name with a backslash", func(m *plugin.Tool) { m.Place[1] = "a" + `\` + "b" }, placing, "/place/1", "is not one name"},
		{"an absolute name", func(m *plugin.Tool) { m.Place[1] = "/lintel" }, placing, "/place/1", "is not one name"},
		{"a name ending in a dot", func(m *plugin.Tool) { m.Place[1] = "lintel." }, placing, "/place/1", "not ending in a dot"},
		{"a name of two leading dots", func(m *plugin.Tool) { m.Place[1] = "..lintel" }, placing, "/place/1", "is not one name"},
		{"the name .git", func(m *plugin.Tool) { m.Place[1] = ".git" }, placing, "/place/1", "git reads as its own"},
		{"the name .git in capitals", func(m *plugin.Tool) { m.Place[1] = ".GIT" }, placing, "/place/1", "git reads as its own"},
		{"the name .gitattributes", func(m *plugin.Tool) { m.Place[1] = ".gitattributes" }, placing, "/place/1", "git reads as its own"},
		{"the config name git would read as its own", func(m *plugin.Tool) { m.Place[1] = ".gitleaks.toml" }, placing, "/place/1", "git reads as its own"},
		{"a name past 128 bytes", func(m *plugin.Tool) { m.Place[1] = strings.Repeat("a", 129) }, placing, "/place/1", "at most 128 bytes"},
		{"a name a folding disk holds as an earlier one", func(m *plugin.Tool) { m.Place[1] = "LINTEL.yaml" }, placing, "/place/1", "is place 0's name"},
		{"no setting where the tool cannot extend", func(m *plugin.Tool) { m.Setting = nil }, placing, "/setting", "a setting must point"},
		{"a setting with no place", func(m *plugin.Tool) {
			m.Setting = &plugin.Setting{At: &plugin.SettingAt{File: "lintel.yaml", At: "/config", Form: plugin.WiringFormString}}
		}, extending, "/setting", "place is not held"},
		{"a setting of both forms", func(m *plugin.Tool) {
			m.Setting.At = &plugin.SettingAt{File: "lintel.yaml", At: "/config", Form: plugin.WiringFormString}
		}, placing, "/setting", "exactly one of its two forms"},
		{"a setting of no form", func(m *plugin.Tool) { m.Setting = &plugin.Setting{} }, placing, "/setting", "exactly one of its two forms"},
		{"a setting of a file not placed", func(m *plugin.Tool) { m.Setting.Argv.File = "other.yaml" }, placing, "/setting/file", "is not one of place"},
		{"argv with no words", func(m *plugin.Tool) { m.Setting.Argv.Argv = nil }, placing, "/setting/argv", "holds 0 words"},
		{"argv past 16 words", func(m *plugin.Tool) {
			m.Setting.Argv.Argv = append(m.Setting.Argv.Argv, make([]string, 16)...)
		}, placing, "/setting/argv", "holds 17 words"},
		{"argv that names no file", func(m *plugin.Tool) { m.Setting.Argv.Argv = []string{"--strict"} }, placing, "/setting/argv", "no word names {file}"},
		{"argv with another placeholder", func(m *plugin.Tool) { m.Setting.Argv.Argv = []string{"--config={file}", "{source}"} }, placing, "/setting/argv/1", "opens no placeholder of {file}"},
		{"an install word with another placeholder", func(m *plugin.Tool) { m.Wiring.Install[3] = "{build}" }, extending, "/wiring/install/3", "opens no placeholder of {source}, {version}"},
		{"a plugin install word with another placeholder", func(m *plugin.Tool) { m.Wiring.InstallPlugin = []string{"npm", "install", "{source}"} }, extending, "/wiring/install_plugin/2", "opens no placeholder of {name}, {versions}"},
		{"a plugin install that names no package", func(m *plugin.Tool) { m.Wiring.InstallPlugin = []string{"npm", "install"} }, extending, "/wiring/install_plugin", "names {name}"},
		{"a plugin install with no range", func(m *plugin.Tool) { m.Wiring.InstallPlugin = []string{"npm", "install", "{name}"} }, extending, "/wiring/install_plugin", "names {versions}"},
		{"an install word with an open brace", func(m *plugin.Tool) { m.Wiring.Install[3] = "{source" }, extending, "/wiring/install/3", "opens no placeholder"},
		{"a locate of no form", func(m *plugin.Tool) { m.Locate = &plugin.Locate{} }, extending, "/locate", "exactly one of its two forms"},
		{"a locate of both forms", func(m *plugin.Tool) {
			m.Locate.GoTool = &plugin.LocateGoTool{Modfile: "go.mod", Module: "example.com/x"}
		}, extending, "/locate", "exactly one of its two forms"},
		{"an npm locate with no resolve_from", func(m *plugin.Tool) {
			m.ResolveFrom = nil
			m.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lintel", Versions: ">=9.0.0 <10.0.0", VersionArgv: []string{"--version"}}}}
		}, extending, "/locate", "resolve_from is not held"},
		{"an npm manifest through .git", func(m *plugin.Tool) { m.Locate.Npm.Manifest = ".GIT/package.json" }, extending, "/locate/manifest", ".git"},
		{"a modfile through .git", func(m *plugin.Tool) { m.Locate.GoTool.Modfile = "tools/.git/go.mod" }, placing, "/locate/modfile", ".git"},
		{"an empty waive comment", func(m *plugin.Tool) { m.Waive.Comment = "" }, extending, "/waive/comment", "holds 0 bytes"},
		{"a waive comment past 256 bytes", func(m *plugin.Tool) { m.Waive.Comment = "{waiver}" + strings.Repeat("x", 249) }, extending, "/waive/comment", "holds 257 bytes"},
		{"a waive comment with a control", func(m *plugin.Tool) { m.Waive.Comment = "# {waiver}\u001b[2J" }, extending, "/waive/comment", "does not show as written"},
		{"a waive comment with a line break", func(m *plugin.Tool) { m.Waive.Comment = "# {waiver}\nrm" }, extending, "/waive/comment", "does not show as written"},
		{"a waive comment citing no waiver", func(m *plugin.Tool) { m.Waive.Comment = "// off {entry}" }, extending, "/waive/comment", "cites no {waiver}"},
		{"a waive comment with another placeholder", func(m *plugin.Tool) { m.Waive.Comment = "{waiver} {file}" }, extending, "/waive/comment", "opens no placeholder of {entry}, {rule}, {waiver}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := c.from()
			c.edit(&m)
			r := refusal(t, m)
			if r.Path != c.path || !strings.Contains(r.Why, c.said) {
				t.Errorf("refused at %s: %s; want %s saying %q", r.Path, r.Why, c.path, c.said)
			}
		})
	}
}

// TestJudgeHoldsWiringAtItsBounds: each cap of contract 2's wiring is held
// at its boundary: one under and the cap itself pass, one over is refused at
// its pointer, saying so.
//
// boundary: maxPlace (15 and 16 names pass, 17 are refused)
// boundary: maxPlaceName (127 and 128 bytes pass, 129 are refused)
// boundary: maxSettingArgv (15 and 16 words pass, 17 are refused)
// boundary: maxWaiveText (255 and 256 bytes pass, 257 are refused)
func TestJudgeHoldsWiringAtItsBounds(t *testing.T) {
	t.Parallel()
	place := func(n int) func(*plugin.Tool) {
		return func(m *plugin.Tool) {
			m.Place = nil
			for i := range n {
				m.Place = append(m.Place, "f"+strings.Repeat("x", i))
			}
			m.Setting.Argv.File = "f"
		}
	}
	name := func(n int) func(*plugin.Tool) {
		return func(m *plugin.Tool) { m.Place[1] = strings.Repeat("a", n) }
	}
	argv := func(n int) func(*plugin.Tool) {
		return func(m *plugin.Tool) {
			m.Setting.Argv.Argv = []string{"--config={file}"}
			for range n - 1 {
				m.Setting.Argv.Argv = append(m.Setting.Argv.Argv, "-v")
			}
		}
	}
	waive := func(n int) func(*plugin.Tool) {
		return func(m *plugin.Tool) { m.Waive.Comment = "{waiver}" + strings.Repeat("x", n-len("{waiver}")) }
	}
	for _, c := range []struct {
		name string
		edit func(*plugin.Tool)
		from func() plugin.Tool
		path string
		said string
	}{
		{"15 places", place(15), placing, "", ""},
		{"16 places", place(16), placing, "", ""},
		{"17 places", place(17), placing, "/place", "holds 17 names"},
		{"a 127-byte name", name(127), placing, "", ""},
		{"a 128-byte name", name(128), placing, "", ""},
		{"a 129-byte name", name(129), placing, "/place/1", "at most 128 bytes"},
		{"15 words of argv", argv(15), placing, "", ""},
		{"16 words of argv", argv(16), placing, "", ""},
		{"17 words of argv", argv(17), placing, "/setting/argv", "holds 17 words"},
		{"a 255-byte comment", waive(255), extending, "", ""},
		{"a 256-byte comment", waive(256), extending, "", ""},
		{"a 257-byte comment", waive(257), extending, "/waive/comment", "holds 257 bytes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := c.from()
			c.edit(&m)
			if c.path == "" {
				if err := plugins.Judge(m); err != nil {
					t.Errorf("Judge = %v, want nothing against it", err)
				}
				return
			}
			r := refusal(t, m)
			if r.Path != c.path || !strings.Contains(r.Why, c.said) {
				t.Errorf("refused at %s: %s; want %s saying %q", r.Path, r.Why, c.path, c.said)
			}
		})
	}
}

// TestJudgeHoldsTheRuleNamePlaceholder: {rule}, its separator and the feature
// are held together, so an engine without the feature refuses the plugin and
// no comment is printed with a setting's name where a rule's stands.
func TestJudgeHoldsTheRuleNamePlaceholder(t *testing.T) {
	t.Parallel()
	named := func(m *plugin.Tool) {
		sep := ":"
		m.Waive = &plugin.Waive{Comment: "// off {rule} {waiver}", NameSeparator: &sep}
		m.Needs = []string{plugin.FeatureWaiveRule}
	}
	m := extending()
	named(&m)
	if err := plugins.Judge(m); err != nil {
		t.Fatalf("a manifest with all three: %v", err)
	}
	for _, c := range []struct {
		name string
		bend func(*plugin.Tool)
		path string
		msg  string
	}{
		{"no feature", func(m *plugin.Tool) { m.Needs = nil }, "/waive/name_separator", "waive-rule"},
		{"no separator", func(m *plugin.Tool) { m.Waive.NameSeparator = nil }, "/waive/comment", "name_separator"},
		{"no {rule}", func(m *plugin.Tool) { m.Waive.Comment = "// off {entry} {waiver}" }, "/waive/name_separator", "{rule}"},
		{"an empty separator", func(m *plugin.Tool) { *m.Waive.NameSeparator = "" }, "/waive/name_separator", "1 to 8"},
		{"a separator with a control", func(m *plugin.Tool) { *m.Waive.NameSeparator = "\x1b" }, "/waive/name_separator", "does not show"},
		{"the feature alone", func(m *plugin.Tool) { m.Waive = nil }, "/needs/0", "waive-rule"},
	} {
		m := extending()
		named(&m)
		c.bend(&m)
		err := plugins.Judge(m)
		if err == nil || !strings.Contains(err.Error(), c.path) || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: %v, want a refusal at %s holding %q", c.name, err, c.path, c.msg)
		}
	}
}

// pair_trees and the feature pair-trees are held together.
func TestJudgeHoldsPairTreesToItsFeature(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		takes *bool
		needs []string
		path  string
	}{
		{"both", new(true), []string{plugin.FeaturePairTrees}, ""},
		{"neither", nil, nil, ""},
		{"no feature", new(true), nil, "/pair_trees"},
		{"the feature alone", nil, []string{plugin.FeaturePairTrees}, "/needs/0"},
		{"the feature with a no", new(false), []string{plugin.FeaturePairTrees}, "/needs/0"},
	} {
		m := extending()
		m.PairTrees, m.Needs = c.takes, c.needs
		err := plugins.Judge(m)
		if (err == nil) != (c.path == "") || err != nil && !strings.Contains(err.Error(), c.path) {
			t.Errorf("%s: %v, want a refusal at %q", c.name, err, c.path)
		}
	}
}

// TestJudgeHoldsRunLineAllToStaged: a second run line stands only where the first reads the staged files.
func TestJudgeHoldsRunLineAllToStaged(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		run, all *string
		path     string
	}{
		"beside --staged":    {new("lintel --staged"), new("lintel ."), ""},
		"with --staged":      {new("lintel --staged"), new("lintel --staged ."), "/wiring/run_line_all"},
		"with --staged=true": {new("lintel --staged"), new("lintel --staged=true"), "/wiring/run_line_all"},
		"with $(x --staged)": {new("lintel --staged"), new("lintel $(x --staged)"), "/wiring/run_line_all"},
		"beside no flag":     {new("lintel ."), new("lintel ."), "/wiring/run_line_all"},
		"alone":              {nil, new("lintel ."), "/wiring/run_line_all"},
	} {
		m := extending()
		m.Wiring.RunLine, m.Wiring.RunLineAll = c.run, c.all
		err := plugins.Judge(m)
		if (err == nil) != (c.path == "") || err != nil && !strings.Contains(err.Error(), c.path) {
			t.Errorf("%s: %v, want a refusal at %q", name, err, c.path)
		}
	}
}

// TestJudgeHoldsBaselineToOneForm: a tool starts on old code by a command or by a setting.
func TestJudgeHoldsBaselineToOneForm(t *testing.T) {
	t.Parallel()
	command := new("lintel --record .")
	setting := &plugin.WiringBaselineSetting{At: "/since", Value: "main"}
	for name, c := range map[string]struct {
		baseline plugin.WiringBaseline
		refused  bool
	}{
		"a command": {plugin.WiringBaseline{Command: command}, false},
		"a setting": {plugin.WiringBaseline{Setting: setting}, false},
		"neither":   {plugin.WiringBaseline{}, true},
		"both":      {plugin.WiringBaseline{Command: command, Setting: setting}, true},
	} {
		m := extending()
		m.Wiring.Baseline = &c.baseline
		err := plugins.Judge(m)
		if (err != nil) != c.refused || err != nil && !strings.Contains(err.Error(), "/wiring/baseline") {
			t.Errorf("%s: %v, refused want %v", name, err, c.refused)
		}
	}
}

// boundary: maxNameSeparator (7 and 8 bytes pass, 9 are refused)
func TestJudgeHoldsTheNameSeparatorToItsBound(t *testing.T) {
	t.Parallel()
	for n, ok := range map[int]bool{7: true, 8: true, 9: false} {
		m := extending()
		sep := strings.Repeat(":", n)
		m.Waive = &plugin.Waive{Comment: "// off {rule} {waiver}", NameSeparator: &sep}
		m.Needs = []string{plugin.FeatureWaiveRule}
		if err := plugins.Judge(m); (err == nil) != ok {
			t.Errorf("a separator of %d bytes: %v, want passed %t", n, err, ok)
		}
	}
}

// TestJudgeHoldsDeliveryToPlaceAndExtends: a place list is "place", extends
// beside it or not, and a word that says another thing is refused.
// Risk: a person is told the tool is given its rules another way than it is.
func TestJudgeHoldsDeliveryToPlaceAndExtends(t *testing.T) {
	t.Parallel()
	both := placing()
	both.Extends = true
	both.Locate = extending().Locate
	if err := plugins.Judge(both); err != nil {
		t.Errorf("place and extends as place: %v", err)
	}
	for _, said := range []plugin.Delivery{plugin.DeliveryExtend, plugin.DeliveryNone} {
		m := both
		m.Delivery = said
		if err := plugins.Judge(m); err == nil || !strings.Contains(err.Error(), "/delivery") {
			t.Errorf("place and extends as %s: %v, want a refusal at /delivery", said, err)
		}
	}
}

// A quoted glob in a line and the feature quoted-glob are held together.
func TestJudgeHoldsAQuotedGlobToItsFeature(t *testing.T) {
	t.Parallel()
	glob, plain := `stylelint "**/*.css"`, "stylelint ."
	for _, c := range []struct {
		name  string
		line  *string
		needs []string
		path  string
	}{
		{"both", &glob, []string{plugin.FeatureQuotedGlob}, ""},
		{"neither", &plain, nil, ""},
		{"no feature", &glob, nil, "/wiring"},
		{"the feature alone", &plain, []string{plugin.FeatureQuotedGlob}, "/needs/0"},
	} {
		m := extending()
		m.Wiring, m.Needs = &plugin.Wiring{RunLine: c.line}, c.needs
		err := plugins.Judge(m)
		if (err == nil) != (c.path == "") || err != nil && !strings.Contains(err.Error(), c.path) {
			t.Errorf("%s: %v, want a refusal at %q", c.name, err, c.path)
		}
	}
}

// wiring.judges and the feature judges are held together, and each entry is a
// glob that stays below the project.
func TestJudgeHoldsJudgesToItsFeatureAndItsGrammar(t *testing.T) {
	t.Parallel()
	need := []string{plugin.FeatureJudges}
	for _, c := range []struct {
		name   string
		judges []string
		needs  []string
		path   string
	}{
		{"both", []string{".github/workflows/**/*.yml", "**/action.yml"}, need, ""},
		{"neither", nil, nil, ""},
		{"no feature", []string{"a.yml"}, nil, "/wiring"},
		{"the feature alone", nil, need, "/needs/0"},
		{"an empty list", []string{}, need, "/wiring/judges"},
		{"an absolute glob", []string{"/a.yml"}, need, "/wiring/judges/0"},
		{"a step up", []string{"a.yml", "d/../a.yml"}, need, "/wiring/judges/1"},
		{"a step in place", []string{"./a.yml"}, need, "/wiring/judges/0"},
		{"braces", []string{"*.{yml,yaml}"}, need, "/wiring/judges/0"},
		{"an empty part", []string{"a//b"}, need, "/wiring/judges/0"},
		{"** beside other characters", []string{"a**"}, need, "/wiring/judges/0"},
	} {
		m := extending()
		m.Wiring, m.Needs = &plugin.Wiring{Judges: c.judges}, c.needs
		err := plugins.Judge(m)
		if (err == nil) != (c.path == "") || err != nil && !strings.Contains(err.Error(), c.path) {
			t.Errorf("%s: %v, want a refusal at %q", c.name, err, c.path)
		}
	}
}

// members_add and the feature members-add are held together, and one entry's
// key stands in one row.
func TestJudgeHoldsMembersAddToItsFeature(t *testing.T) {
	t.Parallel()
	row := plugin.MembersAdd{Key: "depguard", Options: []string{"rules"}}
	for _, c := range []struct {
		name  string
		adds  []plugin.MembersAdd
		needs []string
		says  []string
	}{
		{"both", []plugin.MembersAdd{row}, []string{plugin.FeatureMembersAdd}, nil},
		{"neither", nil, nil, nil},
		{"no feature", []plugin.MembersAdd{row}, nil, []string{"/members_add"}},
		{"the feature alone", nil, []string{plugin.FeatureMembersAdd}, []string{"/needs/0"}},
		{"one key twice", []plugin.MembersAdd{row, {Key: "depguard", Options: []string{"deny"}}}, []string{plugin.FeatureMembersAdd}, []string{"/members_add/1/key", "depguard"}},
	} {
		m := good()
		m.MembersAdd, m.Needs = c.adds, c.needs
		err := plugins.Judge(m)
		if (err == nil) != (c.says == nil) {
			t.Errorf("%s: %v, want a refusal %v", c.name, err, c.says)
			continue
		}
		for _, s := range c.says {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("%s: %v does not say %s", c.name, err, s)
			}
		}
	}
}

// Each row of members_add holds at least one option, each once.
func TestJudgeRefusesARowOfMembersAddWithNoOptionOrOneTwice(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		options string
		refused bool
	}{
		"one": {`["rules"]`, false}, "none": {`[]`, true}, "twice": {`["rules","rules"]`, true},
	} {
		files := addFiles()
		for i, f := range files {
			if f.Path == "plugin.json" {
				files[i].Data = []byte(strings.Replace(string(f.Data), `"needs": []`,
					`"needs": ["members-add"], "members_add": [{"key":"depguard","options":`+c.options+`}]`, 1))
			}
		}
		_, err := pluginbundle.Judge(addRef(), pluginbundle.BundleOf(files))
		if (err != nil) != c.refused || err != nil && !strings.Contains(err.Error(), "members_add") {
			t.Errorf("%s: %v, want refused %v", name, err, c.refused)
		}
	}
}
