package plugins

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// The bounds the manifest schema states on place and waive.comment, held here
// for a value built in Go, which has met no schema. Of the wiring, Go holds
// only these, the place names' characters and each template's holes; the
// character sets of the argv words, the import target, the install words,
// setting.at and the locate fields are the schema's alone, held when a
// manifest is decoded. A value filled into a template (plugin.Fill) is the
// project's or the lock's, so its caller holds it to its field's
// characters again and prints it through plugin.Shown.
const (
	maxPlace         = 16
	maxPlaceName     = 128
	maxWaiveText     = 256
	maxNameSeparator = 8
	maxSettingArgv   = 16
)

// placeName is one name of place: one step, starting with a letter, a digit
// or _, after one leading dot at most, and ending in one or in -, as the
// schema's placeName says.
var placeName = regexp.MustCompile(`^\.?[A-Za-z0-9_]([A-Za-z0-9._-]*[A-Za-z0-9_-])?$`)

// judgeWiring holds what contract 2 adds to a manifest to what no schema can
// say: how place, setting, extends, locate and resolve_from stand together,
// and which placeholders each text may hold. It refuses, the first it meets:
//
//   - a place that is empty or past 16 names, a name that is not one step
//     of the schema's form or is past 128 bytes, or a name that one disk
//     would hold as an earlier one (model.SameName), so two placed files
//     could never be told apart;
//   - a setting where place is not held, a setting that holds neither form
//     or both, a setting whose file is not one of place, and argv words
//     that are empty, past 16, or name no {file};
//   - no setting where place is held: the placed file
//     would be pointed at by nothing;
//   - a merge whose file is not one of place, whose project is not one step of
//     the schema's form, or whose project is a name of place, on a disk that
//     folds names too: the person's file would be written over;
//   - an install word that holds a placeholder but {source} and {version};
//   - an install_plugin word that holds a placeholder but {name} and
//     {versions}, or words that do not name both;
//   - a run_line_all with no run_line that has --staged;
//   - a baseline that holds neither command nor setting, or both;
//   - a locate that holds neither form or both, and an npm locate where
//     resolve_from is not held, since the installed build is found below it;
//   - an installed_at without the feature installed-at or the feature without
//     it, one that is empty or past 16 paths, and a path past 256 bytes, given
//     twice, not of the schema's form, or with any but one {version};
//   - an installed_link or version_ends_at without its feature or the feature
//     without it, or with no installed_at, a link not of the schema's form, and
//     a character that a version or a path may hold;
//   - a run_line_shown without the feature run-line-shown or the feature
//     without it, one that holds {shown} not once or inside $( ), and a {shown}
//     in any other line;
//   - a run_line_config without the feature run-line-config or the feature
//     without it, one with no run_line or extends: false, one that holds
//     {config} not once or inside $( ), and a {config} in any other line;
//   - a {build} or {table} outside run_line and run_line_shown or inside a
//     $( ), a {build} with
//     no {table}, and a {table} with no npm locate, no resolve_from, or a
//     {build} anywhere but as the folder <resolve_from>/{build}/;
//   - a waive.comment that is empty, past 256 bytes, holds a character a
//     screen does not show as written, holds a placeholder but {entry} and
//     {waiver}, or cites no {waiver};
//   - a delivery that disagrees with place and extends.
func judgeWiring(m plugin.Tool) error {
	if err := judgePlace(m.Place); err != nil {
		return err
	}
	if err := judgeSetting(m); err != nil {
		return err
	}
	if err := judgeOwn(m); err != nil {
		return err
	}
	if w := m.Wiring; w != nil {
		if err := judgeLines(*w); err != nil {
			return err
		}
	}
	if err := judgeLocate(m); err != nil {
		return err
	}
	if err := judgeRunLineShown(m); err != nil {
		return err
	}
	if err := judgeRunLineConfig(m); err != nil {
		return err
	}
	if err := judgeRunTable(m); err != nil {
		return err
	}
	if err := judgePairTrees(m); err != nil {
		return err
	}
	if err := judgeInstalledAt(m); err != nil {
		return err
	}
	if err := judgeInstalledMore(m); err != nil {
		return err
	}
	if err := judgeMembersAdd(m); err != nil {
		return err
	}
	if err := judgeQuotedGlob(m); err != nil {
		return err
	}
	if err := judgeJudges(m); err != nil {
		return err
	}
	if err := judgeWaive(m); err != nil {
		return err
	}
	if err := judgeRootFile(m); err != nil {
		return err
	}
	return judgeDelivery(m)
}

// judgeDelivery holds delivery to place and extends: a place list is
// "place", extends true beside it or not, since something is written; else
// extends true is "extend"; else "none".
func judgeDelivery(m plugin.Tool) error {
	want := plugin.DeliveryNone
	switch {
	case m.Place != nil:
		want = plugin.DeliveryPlace
	case m.Extends:
		want = plugin.DeliveryExtend
	}
	if m.Delivery == want {
		return nil
	}
	return &ManifestError{Path: "/delivery", Why: fmt.Sprintf("delivery is %s, and place and extends make it %s", plugin.Shown(string(m.Delivery)), plugin.Shown(string(want)))}
}

// judgeLines holds what wiring names for a person: the install words and the lines.
func judgeLines(w plugin.Wiring) error {
	for i, word := range w.Install {
		if _, err := plugin.Holes(word, plugin.HoleSource, plugin.HoleVersion); err != nil {
			return &ManifestError{Path: fmt.Sprintf("/wiring/install/%d", i), Why: err.Error()}
		}
	}
	if err := judgeInstallPlugin(w.InstallPlugin); err != nil {
		return err
	}
	if b := w.Baseline; b != nil && (b.Command == nil) == (b.Setting == nil) {
		return &ManifestError{Path: "/wiring/baseline", Why: "a baseline holds exactly one of its two forms, command or setting"}
	}
	return judgeRunLineAll(w)
}

// judgeInstallPlugin holds install_plugin, where it is held, to the two holes
// {name} and {versions}, each of which stands in it: a line without a range
// would install a version the plugin does not know.
func judgeInstallPlugin(words []string) error {
	if words == nil {
		return nil
	}
	var all []string
	for i, word := range words {
		holes, err := plugin.Holes(word, plugin.HoleName, plugin.HoleVersions)
		if err != nil {
			return &ManifestError{Path: fmt.Sprintf("/wiring/install_plugin/%d", i), Why: err.Error()}
		}
		all = append(all, holes...)
	}
	for _, hole := range []string{plugin.HoleName, plugin.HoleVersions} {
		if !slices.Contains(all, hole) {
			return &ManifestError{Path: "/wiring/install_plugin", Why: "no word names {" + hole + "}, and the line installs a required package at its range"}
		}
	}
	return nil
}

// judgeRunLineAll holds run_line_all to a run_line that reads the staged files: only there does CI need another.
func judgeRunLineAll(w plugin.Wiring) error {
	// a word ends at a space or a parenthesis of $(...), and an option at its =
	breaks := func(r rune) bool { return r == ' ' || r == '\t' || r == '(' || r == ')' }
	staged := func(line *string) bool {
		return line != nil && slices.ContainsFunc(strings.FieldsFunc(*line, breaks), func(word string) bool {
			name, _, _ := strings.Cut(word, "=")
			return name == "--staged"
		})
	}
	switch {
	case w.RunLineAll == nil:
		return nil
	case staged(w.RunLineAll):
		return &ManifestError{Path: "/wiring/run_line_all", Why: "run_line_all holds --staged itself, and in CI nothing is staged"}
	case staged(w.RunLine):
		return nil
	}
	return &ManifestError{Path: "/wiring/run_line_all", Why: "run_line_all stands only beside a run_line with --staged, since any other run_line is the CI's too"}
}

// judgePairTrees holds pair_trees and the feature pair-trees to each other.
func judgePairTrees(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeaturePairTrees)
	takes := m.PairTrees != nil && *m.PairTrees
	if takes == (need >= 0) {
		return nil
	}
	if takes {
		return &ManifestError{Path: "/pair_trees", Why: fmt.Sprintf("pair_trees is true and needs does not name %s, so an engine that does not know the field would not refuse the plugin", plugin.Shown(plugin.FeaturePairTrees))}
	}
	return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no pair_trees: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeaturePairTrees))}
}

// judgeMembersAdd holds members_add and the feature members-add to each other,
// and each entry's key to one row.
func judgeMembersAdd(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeatureMembersAdd)
	seen := map[string]bool{}
	for i, a := range m.MembersAdd {
		if seen[a.Key] {
			return &ManifestError{Path: fmt.Sprintf("/members_add/%d/key", i), Why: fmt.Sprintf("members_add names %s twice", plugin.Shown(a.Key))}
		}
		seen[a.Key] = true
	}
	if (len(m.MembersAdd) > 0) == (need >= 0) {
		return nil
	}
	if need < 0 {
		return &ManifestError{Path: "/members_add", Why: fmt.Sprintf("members_add is held and needs does not name %s, so an engine that does not know the field would not refuse the plugin", plugin.Shown(plugin.FeatureMembersAdd))}
	}
	return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no members_add: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeatureMembersAdd))}
}

// judgeQuotedGlob holds the quoted globs of the lines and the feature
// quoted-glob to each other.
func judgeQuotedGlob(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeatureQuotedGlob)
	var lines []*string
	if w := m.Wiring; w != nil {
		lines = []*string{w.RunLine, w.RunLineAll, w.RunLineShown, w.RunLineConfig}
		if w.Baseline != nil {
			lines = append(lines, w.Baseline.Command)
		}
	}
	holds := slices.ContainsFunc(lines, func(l *string) bool { return l != nil && plugin.HoldsGlob(*l) })
	if holds == (need >= 0) {
		return nil
	}
	if holds {
		return &ManifestError{Path: "/wiring", Why: fmt.Sprintf("a line holds a quoted glob and needs does not name %s", plugin.Shown(plugin.FeatureQuotedGlob))}
	}
	return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and no line holds a quoted glob: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeatureQuotedGlob))}
}

// judgeJudges holds wiring.judges and the feature judges to each other, and
// each of its globs to the grammar, below the folder it is read from.
func judgeJudges(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeatureJudges)
	var globs []string
	if m.Wiring != nil {
		globs = m.Wiring.Judges
	}
	switch {
	case globs == nil && need < 0:
		return nil
	case globs == nil:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no wiring.judges: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeatureJudges))}
	case need < 0:
		return &ManifestError{Path: "/wiring", Why: fmt.Sprintf("wiring holds judges and needs does not name %s", plugin.Shown(plugin.FeatureJudges))}
	case len(globs) == 0:
		return &ManifestError{Path: "/wiring/judges", Why: "judges holds no glob; leave it out to have the line always asked for"}
	}
	for i, g := range globs {
		at := fmt.Sprintf("/wiring/judges/%d", i)
		if why := globFaultBelow(g); why != "" {
			return &ManifestError{Path: at, Why: plugin.Shown(g) + " " + why}
		}
	}
	return nil
}

// globFaultBelow says why g is not a glob of gragas's grammar that stays below
// the folder it is read from, "" where it is one.
func globFaultBelow(g string) string {
	if strings.ContainsAny(g, `[]{}\`) {
		return "has a glob character beyond *, ? and **"
	}
	for part := range strings.SplitSeq(g, "/") {
		switch {
		case part == "":
			return "has an empty part"
		case part == "." || part == "..":
			return "has a step that is . or .., and a glob stays below the folder it is read from"
		case part != "**" && strings.Contains(part, "**"):
			return "has ** with other characters in its part"
		}
	}
	return ""
}

// judgePlace holds each name of place to one step of the schema's form, and
// no two to one name on a disk that folds names.
func judgePlace(place []string) error {
	if place == nil {
		return nil
	}
	if len(place) == 0 || len(place) > maxPlace {
		return &ManifestError{Path: "/place", Why: fmt.Sprintf("place holds %d names, and holds 1 to %d; leave it out to place nothing", len(place), maxPlace)}
	}
	for i, name := range place {
		at := fmt.Sprintf("/place/%d", i)
		if len(name) > maxPlaceName || !placeName.MatchString(name) {
			return &ManifestError{Path: at, Why: fmt.Sprintf("%s is not one name below the tool's presets folder: one step of letters, digits, ., _ and -, never . or .., starting with a letter, a digit or _ after one leading dot at most, not ending in a dot, at most %d bytes", plugin.Shown(name), maxPlaceName)}
		}
		if gitsOwn(name) {
			return &ManifestError{Path: at, Why: plugin.Shown(name) + " is a name git reads as its own"}
		}
		if j := slices.IndexFunc(place[:i], func(p string) bool { return model.SameName(p, name) }); j >= 0 {
			return &ManifestError{Path: at, Why: fmt.Sprintf("%s is place %d's name, %s, on a disk that folds names, and each placed file is its own", plugin.Shown(name), j, plugin.Shown(place[j]))}
		}
	}
	return nil
}

// judgeOwn holds the project's own file apart from the placed files: once
// gragas writes one at its name, the lock holds it as a placed file and every
// later build is refused.
func judgeOwn(m plugin.Tool) error {
	if m.Build == nil || m.Build.Own == nil {
		return nil
	}
	own := *m.Build.Own
	if j := slices.IndexFunc(m.Place, func(p string) bool { return model.SameName(p, own) }); j >= 0 {
		return &ManifestError{Path: "/build/own", Why: fmt.Sprintf("%s is place %d's name, %s, and the project's own file is never written", plugin.Shown(own), j, plugin.Shown(m.Place[j]))}
	}
	return nil
}

// judgeSetting holds the setting to place and to extends.
func judgeSetting(m plugin.Tool) error {
	s := m.Setting
	if s == nil {
		if m.Place != nil {
			return &ManifestError{Path: "/setting", Why: "place is held, so a setting must point the tool at a placed file"}
		}
		return nil
	}
	if m.Place == nil {
		return &ManifestError{Path: "/setting", Why: "a setting points the tool at a placed file, and place is not held"}
	}
	var file, form string
	switch {
	case s.At != nil && s.Argv == nil:
		file, form = s.At.File, "at"
	case s.Argv != nil && s.At == nil:
		file, form = s.Argv.File, "argv"
	default:
		return &ManifestError{Path: "/setting", Why: "a setting holds exactly one of its two forms, at or argv"}
	}
	if !slices.Contains(m.Place, file) {
		return &ManifestError{Path: "/setting/file", Why: fmt.Sprintf("%s is not one of place, and a setting points the tool at a placed file", plugin.Shown(file))}
	}
	if form == "at" {
		return nil
	}
	argv := s.Argv.Argv
	if len(argv) == 0 || len(argv) > maxSettingArgv {
		return &ManifestError{Path: "/setting/argv", Why: fmt.Sprintf("argv holds %d words, and holds 1 to %d", len(argv), maxSettingArgv)}
	}
	named := false
	for i, word := range argv {
		holes, err := plugin.Holes(word, plugin.HoleFile)
		if err != nil {
			return &ManifestError{Path: fmt.Sprintf("/setting/argv/%d", i), Why: err.Error()}
		}
		named = named || len(holes) > 0
	}
	if !named {
		return &ManifestError{Path: "/setting/argv", Why: "no word names {file}, so the words point the tool at no placed file"}
	}
	return nil
}

// judgeLocate holds locate to one form, and an npm locate to resolve_from.
func judgeLocate(m plugin.Tool) error {
	l := m.Locate
	if l == nil {
		return nil
	}
	switch {
	case l.Npm != nil && l.GoTool == nil:
		if m.ResolveFrom == nil {
			return &ManifestError{Path: "/locate", Why: "an npm locate reads the installed build below resolve_from, and resolve_from is not held"}
		}
	case l.GoTool != nil && l.Npm == nil:
	default:
		return &ManifestError{Path: "/locate", Why: "a locate holds exactly one of its two forms, npm or go-tool"}
	}
	return nil
}

// judgeWaive holds the waive comment to its bound, to the shown class, and
// to its placeholders, of which {waiver} stands at least once; and {rule},
// name_separator and the feature waive-rule to each other.
func judgeWaive(m plugin.Tool) error {
	const at, sepAt = "/waive/comment", "/waive/name_separator"
	need := slices.Index(m.Needs, plugin.FeatureWaiveRule)
	alone := func() error {
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no waive.name_separator: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeatureWaiveRule))}
	}
	if m.Waive == nil {
		if need >= 0 {
			return alone()
		}
		return nil
	}
	c, sep := m.Waive.Comment, m.Waive.NameSeparator
	if c == "" || len(c) > maxWaiveText {
		return &ManifestError{Path: at, Why: fmt.Sprintf("the comment holds %d bytes, and holds 1 to %d", len(c), maxWaiveText)}
	}
	if strings.IndexFunc(c, model.Unshowable) >= 0 {
		return &ManifestError{Path: at, Why: fmt.Sprintf("%s holds a character a screen does not show as written", plugin.Shown(c))}
	}
	holes, err := plugin.Holes(c, plugin.HoleEntry, plugin.HoleRule, plugin.HoleWaiver)
	if err != nil {
		return &ManifestError{Path: at, Why: err.Error()}
	}
	if !slices.Contains(holes, plugin.HoleWaiver) {
		return &ManifestError{Path: at, Why: fmt.Sprintf("%s cites no {waiver}, and the comment cites the waiver it writes for", plugin.Shown(c))}
	}
	named := slices.Contains(holes, plugin.HoleRule)
	switch {
	case sep == nil && named:
		return &ManifestError{Path: at, Why: fmt.Sprintf("%s holds {rule} and the manifest holds no waive.name_separator, which says where the rule's name ends", plugin.Shown(c))}
	case sep == nil && need >= 0:
		return alone()
	case sep == nil:
		return nil
	case *sep == "" || len(*sep) > maxNameSeparator:
		return &ManifestError{Path: sepAt, Why: fmt.Sprintf("the separator holds %d bytes, and holds 1 to %d", len(*sep), maxNameSeparator)}
	case strings.IndexFunc(*sep, model.Unshowable) >= 0:
		return &ManifestError{Path: sepAt, Why: fmt.Sprintf("%s holds a character a screen does not show as written", plugin.Shown(*sep))}
	case !named:
		return &ManifestError{Path: sepAt, Why: "the comment holds no {rule}, so the separator cuts nothing"}
	case need < 0:
		return &ManifestError{Path: sepAt, Why: fmt.Sprintf("the manifest holds name_separator and needs does not name %s: a manifest that holds it needs the feature, so an engine without it refuses the plugin", plugin.Shown(plugin.FeatureWaiveRule))}
	}
	return nil
}

// gitsOwn says whether git reads name as its own: .git and every name that
// begins with it, in any case.
func gitsOwn(name string) bool { return strings.HasPrefix(strings.ToLower(name), ".git") }
