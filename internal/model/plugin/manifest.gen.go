// Written by gragas-generate from contract/plugin/v4/manifest.schema.json; edits are lost, so edit the source and run task gen.

package plugin

import "github.com/birdtable/gragas/internal/canon"

// WiringForm is one of the strings string, list, module lists.
type WiringForm string

const (
	// WiringFormString is "string".
	WiringFormString WiringForm = "string"
	// WiringFormList is "list".
	WiringFormList WiringForm = "list"
	// WiringFormModule is "module".
	WiringFormModule WiringForm = "module"
)

// Valid says whether WiringForm is one of the values.
func (e WiringForm) Valid() bool {
	switch e {
	case WiringFormString, WiringFormList, WiringFormModule:
		return true
	}
	return false
}

// PresetImport is a message or part of one of plugin contract 2.
type PresetImport struct {
	// At is where the project's config names the config it extends: a JSON pointer, a plain lookup with no expression's character and no control character.
	At   string     `json:"at"`
	Form WiringForm `json:"form"`
	// Target is what the extends line names: the installed build's file or package the project's config extends. {build} is the build's package name, which gragas fills from locate; no other placeholder.
	Target string `json:"target"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PresetImport) ToCanon() canon.Value {
	o := canon.Object{}
	o["at"] = canon.String(x.At)
	o["form"] = canon.String(x.Form)
	o["target"] = canon.String(x.Target)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PresetImport) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PresetImport) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "at", "form", "target"); err != nil {
		return err
	}
	{
		m, ok := o["at"]
		if !ok {
			return fault(p, "has no member at")
		}
		s1, err := text(m, pointer(p, "at"), 0, 1024, pattern1)
		if err != nil {
			return err
		}
		if !pattern2.MatchString(s1) {
			return fault(pointer(p, "at"), "does not match %s", pattern2)
		}
		x.At = s1
	}
	{
		m, ok := o["form"]
		if !ok {
			return fault(p, "has no member form")
		}
		s1, err := text(m, pointer(p, "form"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !WiringForm(s1).Valid() {
			return fault(pointer(p, "form"), "is not one of string, list, module")
		}
		x.Form = WiringForm(s1)
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 1, 256, pattern3)
		if err != nil {
			return err
		}
		x.Target = s1
	}
	return nil
}

// PresetExtra is a message or part of one of plugin contract 2.
type PresetExtra struct {
	// Path is one more preset file, held as preset.path is.
	Path   string        `json:"path"`
	Import *PresetImport `json:"import"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PresetExtra) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	if x.Import != nil {
		o["import"] = (*x.Import).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PresetExtra) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PresetExtra) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "import"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 0, 4096, pattern4)
		if err != nil {
			return err
		}
		if !pattern5.MatchString(s1) {
			return fault(pointer(p, "path"), "does not match %s", pattern5)
		}
		x.Path = s1
	}
	{
		m, ok := o["import"]
		if ok {
			var s PresetImport
			if err := s.read(m, pointer(p, "import")); err != nil {
				return err
			}
			x.Import = &s
		}
	}
	return nil
}

// PresetReadback is what the tool's config cannot say of a preset entry, so the read-back of plugin test's C23 compares only what a preset can say. It only narrows the read-back side: a preset entry that is dropped or changed on read-back is red whatever this holds, and a key read back that is neither in the preset nor in defaults is red. Absent where the config holds all of an entry (C23 compares value, options and severity of each).
type PresetReadback struct {
	// Severity is false: the tool's config holds no severity, so C23 compares none, and a plugin that declares it and reads a severity back from its own preset fails C23. true is what an absent member means, and is the same as leaving it out.
	Severity *bool `json:"severity"`
	// Defaults is the keys the tool turns on by itself, which C23 leaves out of the entries it reads back and the preset does not hold, and only those. In byte order, each once; an empty list is refused, leave the key out.
	Defaults []string `json:"defaults"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PresetReadback) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Severity != nil {
		o["severity"] = canon.Bool((*x.Severity))
	}
	if x.Defaults != nil {
		o["defaults"] = listOf(x.Defaults, func(x0 string) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PresetReadback) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PresetReadback) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "severity", "defaults"); err != nil {
		return err
	}
	if len(o) < 1 {
		return fault(p, "has fewer than 1 members")
	}
	{
		m, ok := o["severity"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "severity"))
			if err != nil {
				return err
			}
			s = t1
			x.Severity = &s
		}
	}
	{
		m, ok := o["defaults"]
		if ok {
			a1, err := array(m, pointer(p, "defaults"), 1, 1024)
			if err != nil {
				return err
			}
			x.Defaults = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "defaults"), i1), 1, 128, pattern4)
				if err != nil {
					return err
				}
				x.Defaults[i1] = s2
			}
			if err := distinct(x.Defaults, pointer(p, "defaults")); err != nil {
				return err
			}
		}
	}
	return nil
}

// ManifestPreset is a message or part of one of plugin contract 2.
type ManifestPreset struct {
	// Path is the preset file, where the engine writes what preset returns. Held to the adapter format's relative: slash-separated, no leading slash, no drive, no backslash, no step that is . or .., and only letters, digits, ., _, - and /.
	Path string `json:"path"`
	// Inputs is the files handed to preset as inputs, each held to the adapter format's relative.
	Inputs []string `json:"inputs"`
	// Mark is true: the mark stands in the first line of every preset file.
	Mark bool `json:"mark"`
	// More is further preset files, each written where the engine writes what preset returns; with the feature preset-files, since contract 3. path and wiring.import say of the first file what these say of the others.
	More []PresetExtra `json:"more"`
	// Readback is what the tool's config cannot say of a preset entry, so the read-back of plugin test's C23 compares only what a preset can say. It only narrows the read-back side: a preset entry that is dropped or changed on read-back is red whatever this holds, and a key read back that is neither in the preset nor in defaults is red. Absent where the config holds all of an entry (C23 compares value, options and severity of each).
	Readback *PresetReadback `json:"readback"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ManifestPreset) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	o["inputs"] = listOf(x.Inputs, func(x0 string) canon.Value { return canon.String(x0) })
	o["mark"] = canon.Bool(x.Mark)
	if x.More != nil {
		o["more"] = listOf(x.More, func(x0 PresetExtra) canon.Value { return x0.ToCanon() })
	}
	if x.Readback != nil {
		o["readback"] = (*x.Readback).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ManifestPreset) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ManifestPreset) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "inputs", "mark", "more", "readback"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 0, 4096, pattern4)
		if err != nil {
			return err
		}
		if !pattern5.MatchString(s1) {
			return fault(pointer(p, "path"), "does not match %s", pattern5)
		}
		x.Path = s1
	}
	{
		m, ok := o["inputs"]
		if !ok {
			return fault(p, "has no member inputs")
		}
		a1, err := array(m, pointer(p, "inputs"), 0, 16)
		if err != nil {
			return err
		}
		x.Inputs = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "inputs"), i1), 0, 4096, pattern4)
			if err != nil {
				return err
			}
			if !pattern5.MatchString(s2) {
				return fault(index(pointer(p, "inputs"), i1), "does not match %s", pattern5)
			}
			x.Inputs[i1] = s2
		}
		if err := distinct(x.Inputs, pointer(p, "inputs")); err != nil {
			return err
		}
	}
	{
		m, ok := o["mark"]
		if !ok {
			return fault(p, "has no member mark")
		}
		t1, err := truth(m, pointer(p, "mark"))
		if err != nil {
			return err
		}
		x.Mark = t1
	}
	{
		m, ok := o["more"]
		if ok {
			a1, err := array(m, pointer(p, "more"), 1, 16)
			if err != nil {
				return err
			}
			x.More = make([]PresetExtra, len(a1))
			for i1, e1 := range a1 {
				if err := x.More[i1].read(e1, index(pointer(p, "more"), i1)); err != nil {
					return err
				}
			}
		}
	}
	{
		m, ok := o["readback"]
		if ok {
			var s PresetReadback
			if err := s.read(m, pointer(p, "readback")); err != nil {
				return err
			}
			x.Readback = &s
		}
	}
	return nil
}

// WiringImport is a message or part of one of plugin contract 2.
type WiringImport struct {
	// At is where the project's config names the config it extends: a JSON pointer, a plain lookup with no expression's character and no control character.
	At string `json:"at"`
	// Form is string or list: what the key at holds; module: the project's config is a program, so gragas prints an import of target and the imported name for the list the config exports, and at is empty. module needs the feature import-module and an npm locate, and target starts with {build}/.
	Form WiringForm `json:"form"`
	// Target is what the extends line names: the installed build's file or package the project's config extends. {build} is the build's package name, which gragas fills from locate; no other placeholder.
	Target string `json:"target"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x WiringImport) ToCanon() canon.Value {
	o := canon.Object{}
	o["at"] = canon.String(x.At)
	o["form"] = canon.String(x.Form)
	o["target"] = canon.String(x.Target)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *WiringImport) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *WiringImport) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "at", "form", "target"); err != nil {
		return err
	}
	{
		m, ok := o["at"]
		if !ok {
			return fault(p, "has no member at")
		}
		s1, err := text(m, pointer(p, "at"), 0, 1024, pattern1)
		if err != nil {
			return err
		}
		if !pattern2.MatchString(s1) {
			return fault(pointer(p, "at"), "does not match %s", pattern2)
		}
		x.At = s1
	}
	{
		m, ok := o["form"]
		if !ok {
			return fault(p, "has no member form")
		}
		s1, err := text(m, pointer(p, "form"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !WiringForm(s1).Valid() {
			return fault(pointer(p, "form"), "is not one of string, list, module")
		}
		x.Form = WiringForm(s1)
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 1, 256, pattern3)
		if err != nil {
			return err
		}
		x.Target = s1
	}
	return nil
}

// WiringBaselineSetting is a key of the project's own settings file of the tool, a JSON pointer, and the value a person writes there so that only new findings count.
type WiringBaselineSetting struct {
	At    string `json:"at"`
	Value string `json:"value"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x WiringBaselineSetting) ToCanon() canon.Value {
	o := canon.Object{}
	o["at"] = canon.String(x.At)
	o["value"] = canon.String(x.Value)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *WiringBaselineSetting) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *WiringBaselineSetting) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "at", "value"); err != nil {
		return err
	}
	{
		m, ok := o["at"]
		if !ok {
			return fault(p, "has no member at")
		}
		s1, err := text(m, pointer(p, "at"), 1, 1024, pattern1)
		if err != nil {
			return err
		}
		if !pattern2.MatchString(s1) {
			return fault(pointer(p, "at"), "does not match %s", pattern2)
		}
		x.At = s1
	}
	{
		m, ok := o["value"]
		if !ok {
			return fault(p, "has no member value")
		}
		s1, err := text(m, pointer(p, "value"), 1, 256, pattern6)
		if err != nil {
			return err
		}
		x.Value = s1
	}
	return nil
}

// WiringBaseline is how the tool starts on old code, one of the two forms and not both: command, a line a person runs once, or setting. gragas prints it for a person and neither runs nor writes it.
type WiringBaseline struct {
	// Command is the line that records what the tool finds today, in the words of run_line, printed and never run by gragas.
	Command *string `json:"command"`
	// Setting is a key of the project's own settings file of the tool, a JSON pointer, and the value a person writes there so that only new findings count.
	Setting *WiringBaselineSetting `json:"setting"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x WiringBaseline) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Command != nil {
		o["command"] = canon.String((*x.Command))
	}
	if x.Setting != nil {
		o["setting"] = (*x.Setting).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *WiringBaseline) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *WiringBaseline) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "command", "setting"); err != nil {
		return err
	}
	if len(o) < 1 {
		return fault(p, "has fewer than 1 members")
	}
	{
		m, ok := o["command"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "command"), 1, 256, pattern7)
			if err != nil {
				return err
			}
			s = s1
			x.Command = &s
		}
	}
	{
		m, ok := o["setting"]
		if ok {
			var s WiringBaselineSetting
			if err := s.read(m, pointer(p, "setting")); err != nil {
				return err
			}
			x.Setting = &s
		}
	}
	return nil
}

// InstallRaise is one of the strings go lists.
type InstallRaise string

const (
	// InstallRaiseGo is "go".
	InstallRaiseGo InstallRaise = "go"
)

// Valid says whether InstallRaise is one of the values.
func (e InstallRaise) Valid() bool {
	switch e {
	case InstallRaiseGo:
		return true
	}
	return false
}

// Wiring is how a project wires a preset in, and what gragas prints about it; absent where the tool needs neither an import, an install nor a run line.
type Wiring struct {
	Import *WiringImport `json:"import"`
	// Install is the tool's own documented install, words; {source} and {version} are the pin's source and version, which gragas fills and holds again to the word's characters. The engine prints it and never runs it. Where {source} stands directly before @ in a word it is the package's module path, host/path with no scheme, user part, port or .git, and where there is no such path, or from major version 2 on, the engine prints a sentence instead of the line.
	Install []string `json:"install"`
	// InstallPlugin is the tool's own documented install of one package build.requires names, words; {name} and {versions} are the package's name and version range as the manifest holds them, which gragas fills, quoting a word a shell would split or read as a sign; both stand in the words. The engine prints the line and never runs it.
	InstallPlugin []string `json:"install_plugin"`
	// RunLine is the run line gragas prints for a person to read, never runs: words, a space between them, and one command substitution such as $(go tool {tool}); {tool} is the tool's name, which gragas fills. Where the plugin's own run is not what a person is shown (go vet). gragas also fills {table}, the digest of the release's checkers.jsonl as the lock writes it (sha256: and hex), and {build}, the release's package name; a line with {table} takes no substitution. A line with {table} needs locate (manifest, name and version), resolve_from and the text <resolve_from>/{build}/, so that it names the copy check holds; {build} stands only there. Which word of the line is the program is not judged: the approval of the plugin covers that. It goes into no hook.
	RunLine *string `json:"run_line"`
	// RunLineAll is the run line over the whole tree, for CI, where nothing is staged: the words of run_line, printed and never run by gragas. Allowed only where run_line has --staged.
	RunLineAll *string `json:"run_line_all"`
	// Baseline is how the tool starts on old code, one of the two forms and not both: command, a line a person runs once, or setting. gragas prints it for a person and neither runs nor writes it.
	Baseline *WiringBaseline `json:"baseline"`
	// InstallRaises is what the install changes in the consumer's project beyond adding the tool: go, it raises the project's go line. gragas words the sentence; the plugin gives only the fact.
	InstallRaises []InstallRaise `json:"install_raises"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Wiring) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Import != nil {
		o["import"] = (*x.Import).ToCanon()
	}
	if x.Install != nil {
		o["install"] = listOf(x.Install, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.InstallPlugin != nil {
		o["install_plugin"] = listOf(x.InstallPlugin, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.RunLine != nil {
		o["run_line"] = canon.String((*x.RunLine))
	}
	if x.RunLineAll != nil {
		o["run_line_all"] = canon.String((*x.RunLineAll))
	}
	if x.Baseline != nil {
		o["baseline"] = (*x.Baseline).ToCanon()
	}
	if x.InstallRaises != nil {
		o["install_raises"] = listOf(x.InstallRaises, func(x0 InstallRaise) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Wiring) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Wiring) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "import", "install", "install_plugin", "run_line", "run_line_all", "baseline", "install_raises"); err != nil {
		return err
	}
	if len(o) < 1 {
		return fault(p, "has fewer than 1 members")
	}
	{
		m, ok := o["import"]
		if ok {
			var s WiringImport
			if err := s.read(m, pointer(p, "import")); err != nil {
				return err
			}
			x.Import = &s
		}
	}
	{
		m, ok := o["install"]
		if ok {
			a1, err := array(m, pointer(p, "install"), 1, 64)
			if err != nil {
				return err
			}
			x.Install = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "install"), i1), 1, 256, pattern8)
				if err != nil {
					return err
				}
				x.Install[i1] = s2
			}
		}
	}
	{
		m, ok := o["install_plugin"]
		if ok {
			a1, err := array(m, pointer(p, "install_plugin"), 1, 64)
			if err != nil {
				return err
			}
			x.InstallPlugin = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "install_plugin"), i1), 1, 256, pattern9)
				if err != nil {
					return err
				}
				x.InstallPlugin[i1] = s2
			}
		}
	}
	{
		m, ok := o["run_line"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "run_line"), 1, 256, pattern10)
			if err != nil {
				return err
			}
			s = s1
			x.RunLine = &s
		}
	}
	{
		m, ok := o["run_line_all"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "run_line_all"), 1, 256, pattern7)
			if err != nil {
				return err
			}
			s = s1
			x.RunLineAll = &s
		}
	}
	{
		m, ok := o["baseline"]
		if ok {
			var s WiringBaseline
			if err := s.read(m, pointer(p, "baseline")); err != nil {
				return err
			}
			x.Baseline = &s
		}
	}
	{
		m, ok := o["install_raises"]
		if ok {
			a1, err := array(m, pointer(p, "install_raises"), 1, 4)
			if err != nil {
				return err
			}
			x.InstallRaises = make([]InstallRaise, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "install_raises"), i1), 0, -1, nil)
				if err != nil {
					return err
				}
				if !InstallRaise(s2).Valid() {
					return fault(index(pointer(p, "install_raises"), i1), "is not one of go")
				}
				x.InstallRaises[i1] = InstallRaise(s2)
			}
			if err := distinct(x.InstallRaises, pointer(p, "install_raises")); err != nil {
				return err
			}
		}
	}
	return nil
}

// SettingAt is a key of the tool's own config, a JSON pointer, that names the placed file.
type SettingAt struct {
	File string     `json:"file"`
	At   string     `json:"at"`
	Form WiringForm `json:"form"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x SettingAt) ToCanon() canon.Value {
	o := canon.Object{}
	o["file"] = canon.String(x.File)
	o["at"] = canon.String(x.At)
	o["form"] = canon.String(x.Form)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *SettingAt) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *SettingAt) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "file", "at", "form"); err != nil {
		return err
	}
	{
		m, ok := o["file"]
		if !ok {
			return fault(p, "has no member file")
		}
		s1, err := text(m, pointer(p, "file"), 1, 128, pattern11)
		if err != nil {
			return err
		}
		x.File = s1
	}
	{
		m, ok := o["at"]
		if !ok {
			return fault(p, "has no member at")
		}
		s1, err := text(m, pointer(p, "at"), 1, 1024, pattern1)
		if err != nil {
			return err
		}
		if !pattern2.MatchString(s1) {
			return fault(pointer(p, "at"), "does not match %s", pattern2)
		}
		x.At = s1
	}
	{
		m, ok := o["form"]
		if !ok {
			return fault(p, "has no member form")
		}
		s1, err := text(m, pointer(p, "form"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !WiringForm(s1).Valid() {
			return fault(pointer(p, "form"), "is not one of string, list, module")
		}
		x.Form = WiringForm(s1)
	}
	return nil
}

// SettingArgv is words of the tool's command line that name the placed file.
type SettingArgv struct {
	File string `json:"file"`
	// Argv is words of the tool's command line that name the placed file; {file} is its path, which gragas fills.
	Argv []string `json:"argv"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x SettingArgv) ToCanon() canon.Value {
	o := canon.Object{}
	o["file"] = canon.String(x.File)
	o["argv"] = listOf(x.Argv, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *SettingArgv) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *SettingArgv) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "file", "argv"); err != nil {
		return err
	}
	{
		m, ok := o["file"]
		if !ok {
			return fault(p, "has no member file")
		}
		s1, err := text(m, pointer(p, "file"), 1, 128, pattern11)
		if err != nil {
			return err
		}
		x.File = s1
	}
	{
		m, ok := o["argv"]
		if !ok {
			return fault(p, "has no member argv")
		}
		a1, err := array(m, pointer(p, "argv"), 1, 16)
		if err != nil {
			return err
		}
		x.Argv = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "argv"), i1), 1, 256, pattern12)
			if err != nil {
				return err
			}
			x.Argv[i1] = s2
		}
	}
	return nil
}

// Setting is one of SettingAt, SettingArgv, by the alternative it holds; exactly one of its members is set.
type Setting struct {
	// At is set when the member is a SettingAt.
	At *SettingAt
	// Argv is set when the member is a SettingArgv.
	Argv *SettingArgv
}

// ToCanon is the alternative that is set; with none set it is null, which no
// schema accepts.
func (x Setting) ToCanon() canon.Value {
	switch {
	case x.At != nil:
		return x.At.ToCanon()
	case x.Argv != nil:
		return x.Argv.ToCanon()
	}
	return canon.Null{}
}

// FromCanon reads v into the alternative it is.
func (x *Setting) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Setting) read(v canon.Value, p string) error {
	var n int
	if a := new(SettingAt); a.read(v, p) == nil {
		x.At = a
		n++
	}
	if a := new(SettingArgv); a.read(v, p) == nil {
		x.Argv = a
		n++
	}
	if n != 1 {
		*x = Setting{}
		return fault(p, "is not exactly one of SettingAt, SettingArgv")
	}
	return nil
}

// LocateNpm is a package: gragas reads the build's package name at name in the release's manifest, then the installed build's version at version in that package's manifest below resolve_from, which the plugin must hold. manifest is a relative path in the same form as resolve_from; name and version are JSON pointers into it.
type LocateNpm struct {
	Manifest string `json:"manifest"`
	Name     string `json:"name"`
	Version  string `json:"version"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x LocateNpm) ToCanon() canon.Value {
	o := canon.Object{}
	o["manifest"] = canon.String(x.Manifest)
	o["name"] = canon.String(x.Name)
	o["version"] = canon.String(x.Version)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *LocateNpm) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *LocateNpm) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "manifest", "name", "version"); err != nil {
		return err
	}
	{
		m, ok := o["manifest"]
		if !ok {
			return fault(p, "has no member manifest")
		}
		s1, err := text(m, pointer(p, "manifest"), 0, 256, pattern4)
		if err != nil {
			return err
		}
		if !pattern5.MatchString(s1) {
			return fault(pointer(p, "manifest"), "does not match %s", pattern5)
		}
		x.Manifest = s1
	}
	{
		m, ok := o["name"]
		if !ok {
			return fault(p, "has no member name")
		}
		s1, err := text(m, pointer(p, "name"), 1, 1024, pattern1)
		if err != nil {
			return err
		}
		if !pattern2.MatchString(s1) {
			return fault(pointer(p, "name"), "does not match %s", pattern2)
		}
		x.Name = s1
	}
	{
		m, ok := o["version"]
		if !ok {
			return fault(p, "has no member version")
		}
		s1, err := text(m, pointer(p, "version"), 1, 1024, pattern1)
		if err != nil {
			return err
		}
		if !pattern2.MatchString(s1) {
			return fault(pointer(p, "version"), "does not match %s", pattern2)
		}
		x.Version = s1
	}
	return nil
}

// LocateGoTool is a Go tool: gragas reads the version of module from its require line in the project's modfile, and its hash from the go.sum beside it.
type LocateGoTool struct {
	Modfile string `json:"modfile"`
	Module  string `json:"module"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x LocateGoTool) ToCanon() canon.Value {
	o := canon.Object{}
	o["modfile"] = canon.String(x.Modfile)
	o["module"] = canon.String(x.Module)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *LocateGoTool) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *LocateGoTool) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "modfile", "module"); err != nil {
		return err
	}
	{
		m, ok := o["modfile"]
		if !ok {
			return fault(p, "has no member modfile")
		}
		s1, err := text(m, pointer(p, "modfile"), 0, 256, pattern4)
		if err != nil {
			return err
		}
		if !pattern5.MatchString(s1) {
			return fault(pointer(p, "modfile"), "does not match %s", pattern5)
		}
		x.Modfile = s1
	}
	{
		m, ok := o["module"]
		if !ok {
			return fault(p, "has no member module")
		}
		s1, err := text(m, pointer(p, "module"), 1, 256, pattern13)
		if err != nil {
			return err
		}
		x.Module = s1
	}
	return nil
}

// Locate is one of LocateNpm, LocateGoTool, by the alternative it holds; exactly one of its members is set.
type Locate struct {
	// Npm is set when the member is a LocateNpm.
	Npm *LocateNpm
	// GoTool is set when the member is a LocateGoTool.
	GoTool *LocateGoTool
}

// ToCanon is the alternative that is set; with none set it is null, which no
// schema accepts.
func (x Locate) ToCanon() canon.Value {
	switch {
	case x.Npm != nil:
		return x.Npm.ToCanon()
	case x.GoTool != nil:
		return x.GoTool.ToCanon()
	}
	return canon.Null{}
}

// FromCanon reads v into the alternative it is.
func (x *Locate) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Locate) read(v canon.Value, p string) error {
	var n int
	if a := new(LocateNpm); a.read(v, p) == nil {
		x.Npm = a
		n++
	}
	if a := new(LocateGoTool); a.read(v, p) == nil {
		x.GoTool = a
		n++
	}
	if n != 1 {
		*x = Locate{}
		return fault(p, "is not exactly one of LocateNpm, LocateGoTool")
	}
	return nil
}

// Waive is what gragas waive prints for this tool; absent where the tool has no suppression comment.
type Waive struct {
	// Comment is the tool's own suppression comment, which gragas waive prints for the person to write: {entry} is the tool's entry the waived rule binds, {rule} the tool's own rule name, the entry up to its last name_separator, {waiver} the waiver's id, which the comment must cite. Printed, never written.
	Comment string `json:"comment"`
	// NameSeparator is what stands between the tool's rule name and the name of one setting of it in an entry's key: {rule} is the key up to the last one, and the whole key where it holds none. Held with {rule} in comment and the feature waive-rule in needs, and not without them.
	NameSeparator *string `json:"name_separator"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Waive) ToCanon() canon.Value {
	o := canon.Object{}
	o["comment"] = canon.String(x.Comment)
	if x.NameSeparator != nil {
		o["name_separator"] = canon.String((*x.NameSeparator))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Waive) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Waive) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "comment", "name_separator"); err != nil {
		return err
	}
	{
		m, ok := o["comment"]
		if !ok {
			return fault(p, "has no member comment")
		}
		s1, err := text(m, pointer(p, "comment"), 1, 256, pattern4)
		if err != nil {
			return err
		}
		if !pattern14.MatchString(s1) {
			return fault(pointer(p, "comment"), "does not match %s", pattern14)
		}
		x.Comment = s1
	}
	{
		m, ok := o["name_separator"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "name_separator"), 1, 8, pattern4)
			if err != nil {
				return err
			}
			s = s1
			x.NameSeparator = &s
		}
	}
	return nil
}

// ConfigRules is for a tool that keeps each rule in a file of its own.
type ConfigRules struct {
	// Dirs is the key, in the config, of the list of folders of rule files, each inside the project.
	Dirs string `json:"dirs"`
	// Utils is the key of the folders of rules the rules may refer to.
	Utils *string `json:"utils"`
	// Ext is file name endings, each with its dot, in the tool's case.
	Ext []string `json:"ext"`
	// As is the name a rule file is given to the plugin under.
	As string `json:"as"`
	// Unsure is keys of the config that change what a rule is read against: with one set, no rule is said to be held.
	Unsure []string `json:"unsure"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ConfigRules) ToCanon() canon.Value {
	o := canon.Object{}
	o["dirs"] = canon.String(x.Dirs)
	if x.Utils != nil {
		o["utils"] = canon.String((*x.Utils))
	}
	o["ext"] = listOf(x.Ext, func(x0 string) canon.Value { return canon.String(x0) })
	o["as"] = canon.String(x.As)
	if x.Unsure != nil {
		o["unsure"] = listOf(x.Unsure, func(x0 string) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ConfigRules) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ConfigRules) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "dirs", "utils", "ext", "as", "unsure"); err != nil {
		return err
	}
	{
		m, ok := o["dirs"]
		if !ok {
			return fault(p, "has no member dirs")
		}
		s1, err := text(m, pointer(p, "dirs"), 0, 64, pattern15)
		if err != nil {
			return err
		}
		x.Dirs = s1
	}
	{
		m, ok := o["utils"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "utils"), 0, 64, pattern15)
			if err != nil {
				return err
			}
			s = s1
			x.Utils = &s
		}
	}
	{
		m, ok := o["ext"]
		if !ok {
			return fault(p, "has no member ext")
		}
		a1, err := array(m, pointer(p, "ext"), 1, 8)
		if err != nil {
			return err
		}
		x.Ext = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "ext"), i1), 0, 16, pattern16)
			if err != nil {
				return err
			}
			x.Ext[i1] = s2
		}
	}
	{
		m, ok := o["as"]
		if !ok {
			return fault(p, "has no member as")
		}
		s1, err := text(m, pointer(p, "as"), 1, 128, pattern11)
		if err != nil {
			return err
		}
		x.As = s1
	}
	{
		m, ok := o["unsure"]
		if ok {
			a1, err := array(m, pointer(p, "unsure"), 1, 16)
			if err != nil {
				return err
			}
			x.Unsure = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "unsure"), i1), 0, 64, pattern15)
				if err != nil {
					return err
				}
				x.Unsure[i1] = s2
			}
		}
	}
	return nil
}

// ConfigTarget is one of the strings source, config lists.
type ConfigTarget string

const (
	// ConfigTargetSource is "source".
	ConfigTargetSource ConfigTarget = "source"
	// ConfigTargetConfig is "config".
	ConfigTargetConfig ConfigTarget = "config"
)

// Valid says whether ConfigTarget is one of the values.
func (e ConfigTarget) Valid() bool {
	switch e {
	case ConfigTargetSource, ConfigTargetConfig:
		return true
	}
	return false
}

// ConfigWord is a message or part of one of plugin contract 2.
type ConfigWord struct {
	Word  string   `json:"word"`
	Names []string `json:"names"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ConfigWord) ToCanon() canon.Value {
	o := canon.Object{}
	o["word"] = canon.String(x.Word)
	o["names"] = listOf(x.Names, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ConfigWord) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ConfigWord) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "word", "names"); err != nil {
		return err
	}
	{
		m, ok := o["word"]
		if !ok {
			return fault(p, "has no member word")
		}
		s1, err := text(m, pointer(p, "word"), 0, 32, pattern17)
		if err != nil {
			return err
		}
		x.Word = s1
	}
	{
		m, ok := o["names"]
		if !ok {
			return fault(p, "has no member names")
		}
		a1, err := array(m, pointer(p, "names"), 0, 1024)
		if err != nil {
			return err
		}
		x.Names = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "names"), i1), 0, 128, pattern18)
			if err != nil {
				return err
			}
			x.Names[i1] = s2
		}
	}
	return nil
}

// ConfigSets is how the config switches the tool's checks on and off.
type ConfigSets struct {
	// Default is the key path of the word that names a set.
	Default []string `json:"default"`
	// Enable is the key path of the list that adds to the set.
	Enable []string `json:"enable"`
	// Disable is the key path of the list that takes from it.
	Disable []string `json:"disable"`
	// Unset is the word an absent key means.
	Unset string `json:"unset"`
	// Every is the word whose set holds every name.
	Every string `json:"every"`
	// Of is each word's names; a word with no list here is a set that cannot be told.
	Of []ConfigWord `json:"of"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ConfigSets) ToCanon() canon.Value {
	o := canon.Object{}
	o["default"] = listOf(x.Default, func(x0 string) canon.Value { return canon.String(x0) })
	o["enable"] = listOf(x.Enable, func(x0 string) canon.Value { return canon.String(x0) })
	o["disable"] = listOf(x.Disable, func(x0 string) canon.Value { return canon.String(x0) })
	o["unset"] = canon.String(x.Unset)
	o["every"] = canon.String(x.Every)
	o["of"] = listOf(x.Of, func(x0 ConfigWord) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ConfigSets) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ConfigSets) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "default", "enable", "disable", "unset", "every", "of"); err != nil {
		return err
	}
	{
		m, ok := o["default"]
		if !ok {
			return fault(p, "has no member default")
		}
		a1, err := array(m, pointer(p, "default"), 1, 16)
		if err != nil {
			return err
		}
		x.Default = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "default"), i1), 0, 128, pattern18)
			if err != nil {
				return err
			}
			x.Default[i1] = s2
		}
	}
	{
		m, ok := o["enable"]
		if !ok {
			return fault(p, "has no member enable")
		}
		a1, err := array(m, pointer(p, "enable"), 1, 16)
		if err != nil {
			return err
		}
		x.Enable = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "enable"), i1), 0, 128, pattern18)
			if err != nil {
				return err
			}
			x.Enable[i1] = s2
		}
	}
	{
		m, ok := o["disable"]
		if !ok {
			return fault(p, "has no member disable")
		}
		a1, err := array(m, pointer(p, "disable"), 1, 16)
		if err != nil {
			return err
		}
		x.Disable = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "disable"), i1), 0, 128, pattern18)
			if err != nil {
				return err
			}
			x.Disable[i1] = s2
		}
	}
	{
		m, ok := o["unset"]
		if !ok {
			return fault(p, "has no member unset")
		}
		s1, err := text(m, pointer(p, "unset"), 0, 32, pattern17)
		if err != nil {
			return err
		}
		x.Unset = s1
	}
	{
		m, ok := o["every"]
		if !ok {
			return fault(p, "has no member every")
		}
		s1, err := text(m, pointer(p, "every"), 0, 32, pattern17)
		if err != nil {
			return err
		}
		x.Every = s1
	}
	{
		m, ok := o["of"]
		if !ok {
			return fault(p, "has no member of")
		}
		a1, err := array(m, pointer(p, "of"), 1, 16)
		if err != nil {
			return err
		}
		x.Of = make([]ConfigWord, len(a1))
		for i1, e1 := range a1 {
			if err := x.Of[i1].read(e1, index(pointer(p, "of"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ToolConfig is the tool's own config file, which explain and check compare with the book; approving the plugin grants the read. Absent for a tool that takes no config file.
type ToolConfig struct {
	// Files is the names the tool looks for in one folder, in the tool's own order; a name may be a path below that folder.
	Files []string `json:"files"`
	// Beside is names the tool may read in place of files: with one there, nothing is compared and check says so.
	Beside []string `json:"beside"`
	// RuleFiles is for a tool that keeps each rule in a file of its own.
	RuleFiles *ConfigRules `json:"rule_files"`
	// Project is the plugin reads other files of the project beside the config: tracked files, within the bounds of the read step.
	Project *bool `json:"project"`
	// Target is what read is told it reads; source when absent.
	Target *ConfigTarget `json:"target"`
	// Sets is how the config switches the tool's checks on and off.
	Sets *ConfigSets `json:"sets"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ToolConfig) ToCanon() canon.Value {
	o := canon.Object{}
	o["files"] = listOf(x.Files, func(x0 string) canon.Value { return canon.String(x0) })
	if x.Beside != nil {
		o["beside"] = listOf(x.Beside, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.RuleFiles != nil {
		o["rule_files"] = (*x.RuleFiles).ToCanon()
	}
	if x.Project != nil {
		o["project"] = canon.Bool((*x.Project))
	}
	if x.Target != nil {
		o["target"] = canon.String((*x.Target))
	}
	if x.Sets != nil {
		o["sets"] = (*x.Sets).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ToolConfig) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ToolConfig) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "files", "beside", "rule_files", "project", "target", "sets"); err != nil {
		return err
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 1, 128)
		if err != nil {
			return err
		}
		x.Files = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "files"), i1), 1, 128, pattern19)
			if err != nil {
				return err
			}
			x.Files[i1] = s2
		}
	}
	{
		m, ok := o["beside"]
		if ok {
			a1, err := array(m, pointer(p, "beside"), 1, 128)
			if err != nil {
				return err
			}
			x.Beside = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "beside"), i1), 1, 128, pattern19)
				if err != nil {
					return err
				}
				x.Beside[i1] = s2
			}
		}
	}
	{
		m, ok := o["rule_files"]
		if ok {
			var s ConfigRules
			if err := s.read(m, pointer(p, "rule_files")); err != nil {
				return err
			}
			x.RuleFiles = &s
		}
	}
	{
		m, ok := o["project"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "project"))
			if err != nil {
				return err
			}
			s = t1
			x.Project = &s
		}
	}
	{
		m, ok := o["target"]
		if ok {
			var s ConfigTarget
			s1, err := text(m, pointer(p, "target"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !ConfigTarget(s1).Valid() {
				return fault(pointer(p, "target"), "is not one of source, config")
			}
			s = ConfigTarget(s1)
			x.Target = &s
		}
	}
	{
		m, ok := o["sets"]
		if ok {
			var s ConfigSets
			if err := s.read(m, pointer(p, "sets")); err != nil {
				return err
			}
			x.Sets = &s
		}
	}
	return nil
}

// CommentBetween is one of the strings space, stars, non-letters lists.
type CommentBetween string

const (
	// CommentBetweenSpace is "space".
	CommentBetweenSpace CommentBetween = "space"
	// CommentBetweenStars is "stars".
	CommentBetweenStars CommentBetween = "stars"
	// CommentBetweenNonLetters is "non-letters".
	CommentBetweenNonLetters CommentBetween = "non-letters"
)

// Valid says whether CommentBetween is one of the values.
func (e CommentBetween) Valid() bool {
	switch e {
	case CommentBetweenSpace, CommentBetweenStars, CommentBetweenNonLetters:
		return true
	}
	return false
}

// CommentForm is a message or part of one of plugin contract 2.
type CommentForm struct {
	Kind      string          `json:"kind"`
	Words     []string        `json:"words"`
	After     []string        `json:"after"`
	Files     []string        `json:"files"`
	Between   *CommentBetween `json:"between"`
	AnyCase   *bool           `json:"any_case"`
	WholeWord *bool           `json:"whole_word"`
	Closed    *bool           `json:"closed"`
	Leading   *bool           `json:"leading"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x CommentForm) ToCanon() canon.Value {
	o := canon.Object{}
	o["kind"] = canon.String(x.Kind)
	o["words"] = listOf(x.Words, func(x0 string) canon.Value { return canon.String(x0) })
	o["after"] = listOf(x.After, func(x0 string) canon.Value { return canon.String(x0) })
	o["files"] = listOf(x.Files, func(x0 string) canon.Value { return canon.String(x0) })
	if x.Between != nil {
		o["between"] = canon.String((*x.Between))
	}
	if x.AnyCase != nil {
		o["any_case"] = canon.Bool((*x.AnyCase))
	}
	if x.WholeWord != nil {
		o["whole_word"] = canon.Bool((*x.WholeWord))
	}
	if x.Closed != nil {
		o["closed"] = canon.Bool((*x.Closed))
	}
	if x.Leading != nil {
		o["leading"] = canon.Bool((*x.Leading))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *CommentForm) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *CommentForm) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "kind", "words", "after", "files", "between", "any_case", "whole_word", "closed", "leading"); err != nil {
		return err
	}
	{
		m, ok := o["kind"]
		if !ok {
			return fault(p, "has no member kind")
		}
		s1, err := text(m, pointer(p, "kind"), 1, 32, nil)
		if err != nil {
			return err
		}
		x.Kind = s1
	}
	{
		m, ok := o["words"]
		if !ok {
			return fault(p, "has no member words")
		}
		a1, err := array(m, pointer(p, "words"), 1, 16)
		if err != nil {
			return err
		}
		x.Words = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "words"), i1), 1, 128, nil)
			if err != nil {
				return err
			}
			x.Words[i1] = s2
		}
	}
	{
		m, ok := o["after"]
		if !ok {
			return fault(p, "has no member after")
		}
		a1, err := array(m, pointer(p, "after"), 1, 7)
		if err != nil {
			return err
		}
		x.After = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "after"), i1), 0, 4, pattern20)
			if err != nil {
				return err
			}
			x.After[i1] = s2
		}
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 1, 32)
		if err != nil {
			return err
		}
		x.Files = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "files"), i1), 1, 128, nil)
			if err != nil {
				return err
			}
			x.Files[i1] = s2
		}
	}
	{
		m, ok := o["between"]
		if ok {
			var s CommentBetween
			s1, err := text(m, pointer(p, "between"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !CommentBetween(s1).Valid() {
				return fault(pointer(p, "between"), "is not one of space, stars, non-letters")
			}
			s = CommentBetween(s1)
			x.Between = &s
		}
	}
	{
		m, ok := o["any_case"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "any_case"))
			if err != nil {
				return err
			}
			s = t1
			x.AnyCase = &s
		}
	}
	{
		m, ok := o["whole_word"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "whole_word"))
			if err != nil {
				return err
			}
			s = t1
			x.WholeWord = &s
		}
	}
	{
		m, ok := o["closed"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "closed"))
			if err != nil {
				return err
			}
			s = t1
			x.Closed = &s
		}
	}
	{
		m, ok := o["leading"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "leading"))
			if err != nil {
				return err
			}
			s = t1
			x.Leading = &s
		}
	}
	return nil
}

// LooseningValues is a value that loosens when its text is one of values: for a tool that reads a value as its exact text.
type LooseningValues struct {
	At []string `json:"at"`
	// Values is the texts of the values at the key that loosen the tool past its default: a string as it is, true or false, an integer in decimal.
	Values []string `json:"values"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x LooseningValues) ToCanon() canon.Value {
	o := canon.Object{}
	o["at"] = listOf(x.At, func(x0 string) canon.Value { return canon.String(x0) })
	o["values"] = listOf(x.Values, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *LooseningValues) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *LooseningValues) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "at", "values"); err != nil {
		return err
	}
	{
		m, ok := o["at"]
		if !ok {
			return fault(p, "has no member at")
		}
		a1, err := array(m, pointer(p, "at"), 1, 16)
		if err != nil {
			return err
		}
		x.At = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "at"), i1), 0, 128, pattern18)
			if err != nil {
				return err
			}
			x.At[i1] = s2
		}
	}
	{
		m, ok := o["values"]
		if !ok {
			return fault(p, "has no member values")
		}
		a1, err := array(m, pointer(p, "values"), 1, 16)
		if err != nil {
			return err
		}
		x.Values = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "values"), i1), 0, 32, pattern17)
			if err != nil {
				return err
			}
			x.Values[i1] = s2
		}
		if err := distinct(x.Values, pointer(p, "values")); err != nil {
			return err
		}
	}
	return nil
}

// LooseningUnless is a value that loosens whenever it is anything but the default, a value with no text too: for a tool whose reader casts a value's spelling.
type LooseningUnless struct {
	At []string `json:"at"`
	// Unless is the tool's default, as a value's text: any value there that is not null and either has no text (a mapping, a float) or whose text is anything else loosens the tool.
	Unless string `json:"unless"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x LooseningUnless) ToCanon() canon.Value {
	o := canon.Object{}
	o["at"] = listOf(x.At, func(x0 string) canon.Value { return canon.String(x0) })
	o["unless"] = canon.String(x.Unless)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *LooseningUnless) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *LooseningUnless) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "at", "unless"); err != nil {
		return err
	}
	{
		m, ok := o["at"]
		if !ok {
			return fault(p, "has no member at")
		}
		a1, err := array(m, pointer(p, "at"), 1, 16)
		if err != nil {
			return err
		}
		x.At = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "at"), i1), 0, 128, pattern18)
			if err != nil {
				return err
			}
			x.At[i1] = s2
		}
	}
	{
		m, ok := o["unless"]
		if !ok {
			return fault(p, "has no member unless")
		}
		s1, err := text(m, pointer(p, "unless"), 0, 32, pattern21)
		if err != nil {
			return err
		}
		x.Unless = s1
	}
	return nil
}

// Loosening is one of LooseningValues, LooseningUnless, by the alternative it holds; exactly one of its members is set.
type Loosening struct {
	// Values is set when the member is a LooseningValues.
	Values *LooseningValues
	// Unless is set when the member is a LooseningUnless.
	Unless *LooseningUnless
}

// ToCanon is the alternative that is set; with none set it is null, which no
// schema accepts.
func (x Loosening) ToCanon() canon.Value {
	switch {
	case x.Values != nil:
		return x.Values.ToCanon()
	case x.Unless != nil:
		return x.Unless.ToCanon()
	}
	return canon.Null{}
}

// FromCanon reads v into the alternative it is.
func (x *Loosening) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Loosening) read(v canon.Value, p string) error {
	var n int
	if a := new(LooseningValues); a.read(v, p) == nil {
		x.Values = a
		n++
	}
	if a := new(LooseningUnless); a.read(v, p) == nil {
		x.Unless = a
		n++
	}
	if n != 1 {
		*x = Loosening{}
		return fault(p, "is not exactly one of LooseningValues, LooseningUnless")
	}
	return nil
}

// Counted is what the engine's repository count reads of the tool: the lists of its config whose items exclude code from it, the values that loosen it past its default (by their texts, or unless the default), the word of a Go comment that silences it at its line, and whether its reader takes keys without their case. Absent where the tool has none of them. The engine counts the items at each path in each of the tool's config files, and in Go files each comment that is // and the word; the // and the Go file are the engine's.
type Counted struct {
	// Directives is the comments that silence the tool: where each is read and which words make one.
	Directives []CommentForm `json:"directives"`
	// Exclusions is key paths, from the config's root, to the lists whose every item excludes code from the tool, each path once.
	Exclusions [][]string `json:"exclusions"`
	// Loosening is values of the config that exclude more than the tool's default: each at a key path, from the config's root, each path once. With unless, a value loosens when it is there, not null, and anything but unless, a value with no text (a mapping, a float) too; with values, when its text is one of them, which is right only for a tool that reads a value as its exact text. A value's text is a string as it is, true or false, an integer in decimal, or a list as its items' texts in [ ] joined by ", ". A null or an absent key counts nothing and is no error.
	Loosening []Loosening `json:"loosening"`
	// Directive is the word that, after // at the start of a Go comment, silences the tool at its line.
	Directive *string `json:"directive"`
	// FoldKeys is whether the tool reads a config's keys without their case: each step of a path then matches a key in any case, and two keys of one mapping that differ only in case are a loosening row. Absent is false.
	FoldKeys *bool `json:"fold_keys"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Counted) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Directives != nil {
		o["directives"] = listOf(x.Directives, func(x0 CommentForm) canon.Value { return x0.ToCanon() })
	}
	if x.Exclusions != nil {
		o["exclusions"] = listOf(x.Exclusions, func(x0 []string) canon.Value {
			return listOf(x0, func(x1 string) canon.Value { return canon.String(x1) })
		})
	}
	if x.Loosening != nil {
		o["loosening"] = listOf(x.Loosening, func(x0 Loosening) canon.Value { return x0.ToCanon() })
	}
	if x.Directive != nil {
		o["directive"] = canon.String((*x.Directive))
	}
	if x.FoldKeys != nil {
		o["fold_keys"] = canon.Bool((*x.FoldKeys))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Counted) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Counted) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "directives", "exclusions", "loosening", "directive", "fold_keys"); err != nil {
		return err
	}
	if len(o) < 1 {
		return fault(p, "has fewer than 1 members")
	}
	{
		m, ok := o["directives"]
		if ok {
			a1, err := array(m, pointer(p, "directives"), 1, 16)
			if err != nil {
				return err
			}
			x.Directives = make([]CommentForm, len(a1))
			for i1, e1 := range a1 {
				if err := x.Directives[i1].read(e1, index(pointer(p, "directives"), i1)); err != nil {
					return err
				}
			}
		}
	}
	{
		m, ok := o["exclusions"]
		if ok {
			a1, err := array(m, pointer(p, "exclusions"), 1, 64)
			if err != nil {
				return err
			}
			x.Exclusions = make([][]string, len(a1))
			for i1, e1 := range a1 {
				a2, err := array(e1, index(pointer(p, "exclusions"), i1), 1, 16)
				if err != nil {
					return err
				}
				x.Exclusions[i1] = make([]string, len(a2))
				for i2, e2 := range a2 {
					s3, err := text(e2, index(index(pointer(p, "exclusions"), i1), i2), 0, 128, pattern18)
					if err != nil {
						return err
					}
					x.Exclusions[i1][i2] = s3
				}
			}
		}
	}
	{
		m, ok := o["loosening"]
		if ok {
			a1, err := array(m, pointer(p, "loosening"), 1, 16)
			if err != nil {
				return err
			}
			x.Loosening = make([]Loosening, len(a1))
			for i1, e1 := range a1 {
				if err := x.Loosening[i1].read(e1, index(pointer(p, "loosening"), i1)); err != nil {
					return err
				}
			}
		}
	}
	{
		m, ok := o["directive"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "directive"), 0, 32, pattern22)
			if err != nil {
				return err
			}
			s = s1
			x.Directive = &s
		}
	}
	{
		m, ok := o["fold_keys"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "fold_keys"))
			if err != nil {
				return err
			}
			s = t1
			x.FoldKeys = &s
		}
	}
	return nil
}

// BaselineFormat is one of the strings json, yaml lists.
type BaselineFormat string

const (
	// BaselineFormatJSON is "json".
	BaselineFormatJSON BaselineFormat = "json"
	// BaselineFormatYAML is "yaml".
	BaselineFormatYAML BaselineFormat = "yaml"
)

// Valid says whether BaselineFormat is one of the values.
func (e BaselineFormat) Valid() bool {
	switch e {
	case BaselineFormatJSON, BaselineFormatYAML:
		return true
	}
	return false
}

// ToolBaseline is how the engine counts the tool's own baseline or bulk-suppression file (spec S60), the file a project's baseline record names as its tool_file: the file's form, the key path to its entries, and, from each entry, the key path to its count. Decides: the count that file holds, and so whether the baseline grew. The engine reads the file from the project, confined to it, and never writes it; it runs nothing to count. Absent where the tool keeps no such file: a baseline that names a tool_file of that tool is then not counted. A manifest that holds baseline needs tool-baseline.
type ToolBaseline struct {
	// Format is the form the file is written in. Decides: which parser reads it.
	Format BaselineFormat `json:"format"`
	// Each is the key path, from the file's root, to its entries: each step a key, or * for every member of a mapping or item of a list at that step. Decides: which values are the file's entries.
	Each []string `json:"each"`
	// Count is the key path, from an entry, to its count, a whole number of 0 or more; each step a key. Absent, each entry counts 1. Decides: what an entry adds to the file's count.
	Count []string `json:"count"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ToolBaseline) ToCanon() canon.Value {
	o := canon.Object{}
	o["format"] = canon.String(x.Format)
	o["each"] = listOf(x.Each, func(x0 string) canon.Value { return canon.String(x0) })
	if x.Count != nil {
		o["count"] = listOf(x.Count, func(x0 string) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ToolBaseline) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ToolBaseline) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "format", "each", "count"); err != nil {
		return err
	}
	{
		m, ok := o["format"]
		if !ok {
			return fault(p, "has no member format")
		}
		s1, err := text(m, pointer(p, "format"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !BaselineFormat(s1).Valid() {
			return fault(pointer(p, "format"), "is not one of json, yaml")
		}
		x.Format = BaselineFormat(s1)
	}
	{
		m, ok := o["each"]
		if !ok {
			return fault(p, "has no member each")
		}
		a1, err := array(m, pointer(p, "each"), 1, 16)
		if err != nil {
			return err
		}
		x.Each = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "each"), i1), 0, 128, pattern23)
			if err != nil {
				return err
			}
			x.Each[i1] = s2
		}
	}
	{
		m, ok := o["count"]
		if ok {
			a1, err := array(m, pointer(p, "count"), 1, 16)
			if err != nil {
				return err
			}
			x.Count = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "count"), i1), 0, 128, pattern24)
				if err != nil {
					return err
				}
				x.Count[i1] = s2
			}
		}
	}
	return nil
}

// ProgramFound is a program found in the settings and the machine tools file alone: the pinned places, the safest form.
type ProgramFound struct {
	ID             string   `json:"id"`
	Versions       string   `json:"versions"`
	VersionArgv    []string `json:"version_argv"`
	VersionPattern *string  `json:"version_pattern"`
	CacheVars      []string `json:"cache_vars"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ProgramFound) ToCanon() canon.Value {
	o := canon.Object{}
	o["id"] = canon.String(x.ID)
	o["versions"] = canon.String(x.Versions)
	o["version_argv"] = listOf(x.VersionArgv, func(x0 string) canon.Value { return canon.String(x0) })
	if x.VersionPattern != nil {
		o["version_pattern"] = canon.String((*x.VersionPattern))
	}
	if x.CacheVars != nil {
		o["cache_vars"] = listOf(x.CacheVars, func(x0 string) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ProgramFound) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ProgramFound) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "id", "versions", "version_argv", "version_pattern", "cache_vars"); err != nil {
		return err
	}
	{
		m, ok := o["id"]
		if !ok {
			return fault(p, "has no member id")
		}
		s1, err := text(m, pointer(p, "id"), 0, 64, pattern25)
		if err != nil {
			return err
		}
		x.ID = s1
	}
	{
		m, ok := o["versions"]
		if !ok {
			return fault(p, "has no member versions")
		}
		s1, err := text(m, pointer(p, "versions"), 0, 256, pattern26)
		if err != nil {
			return err
		}
		x.Versions = s1
	}
	{
		m, ok := o["version_argv"]
		if !ok {
			return fault(p, "has no member version_argv")
		}
		a1, err := array(m, pointer(p, "version_argv"), 1, 16)
		if err != nil {
			return err
		}
		x.VersionArgv = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "version_argv"), i1), 1, 256, pattern6)
			if err != nil {
				return err
			}
			x.VersionArgv[i1] = s2
		}
	}
	{
		m, ok := o["version_pattern"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "version_pattern"), 1, 256, pattern1)
			if err != nil {
				return err
			}
			s = s1
			x.VersionPattern = &s
		}
	}
	{
		m, ok := o["cache_vars"]
		if ok {
			a1, err := array(m, pointer(p, "cache_vars"), 1, 8)
			if err != nil {
				return err
			}
			x.CacheVars = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "cache_vars"), i1), 5, 64, pattern27)
				if err != nil {
					return err
				}
				x.CacheVars[i1] = s2
			}
			if err := distinct(x.CacheVars, pointer(p, "cache_vars")); err != nil {
				return err
			}
		}
	}
	return nil
}

// ProgramAt is a program also looked for at one place below the project.
type ProgramAt struct {
	ID             string   `json:"id"`
	Versions       string   `json:"versions"`
	VersionArgv    []string `json:"version_argv"`
	VersionPattern *string  `json:"version_pattern"`
	CacheVars      []string `json:"cache_vars"`
	// Path is one place the program is looked for, below the project, with no system's suffix (host adds it); a pinned find never takes it. Held to the adapter format's relative: slash-separated, no leading slash, no drive, no backslash, no step that is . or .., and only letters, digits, ., _, - and /.
	Path string `json:"path"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ProgramAt) ToCanon() canon.Value {
	o := canon.Object{}
	o["id"] = canon.String(x.ID)
	o["versions"] = canon.String(x.Versions)
	o["version_argv"] = listOf(x.VersionArgv, func(x0 string) canon.Value { return canon.String(x0) })
	if x.VersionPattern != nil {
		o["version_pattern"] = canon.String((*x.VersionPattern))
	}
	if x.CacheVars != nil {
		o["cache_vars"] = listOf(x.CacheVars, func(x0 string) canon.Value { return canon.String(x0) })
	}
	o["path"] = canon.String(x.Path)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ProgramAt) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ProgramAt) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "id", "versions", "version_argv", "version_pattern", "cache_vars", "path"); err != nil {
		return err
	}
	{
		m, ok := o["id"]
		if !ok {
			return fault(p, "has no member id")
		}
		s1, err := text(m, pointer(p, "id"), 0, 64, pattern25)
		if err != nil {
			return err
		}
		x.ID = s1
	}
	{
		m, ok := o["versions"]
		if !ok {
			return fault(p, "has no member versions")
		}
		s1, err := text(m, pointer(p, "versions"), 0, 256, pattern26)
		if err != nil {
			return err
		}
		x.Versions = s1
	}
	{
		m, ok := o["version_argv"]
		if !ok {
			return fault(p, "has no member version_argv")
		}
		a1, err := array(m, pointer(p, "version_argv"), 1, 16)
		if err != nil {
			return err
		}
		x.VersionArgv = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "version_argv"), i1), 1, 256, pattern6)
			if err != nil {
				return err
			}
			x.VersionArgv[i1] = s2
		}
	}
	{
		m, ok := o["version_pattern"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "version_pattern"), 1, 256, pattern1)
			if err != nil {
				return err
			}
			s = s1
			x.VersionPattern = &s
		}
	}
	{
		m, ok := o["cache_vars"]
		if ok {
			a1, err := array(m, pointer(p, "cache_vars"), 1, 8)
			if err != nil {
				return err
			}
			x.CacheVars = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "cache_vars"), i1), 5, 64, pattern27)
				if err != nil {
					return err
				}
				x.CacheVars[i1] = s2
			}
			if err := distinct(x.CacheVars, pointer(p, "cache_vars")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 0, 4096, pattern4)
		if err != nil {
			return err
		}
		if !pattern5.MatchString(s1) {
			return fault(pointer(p, "path"), "does not match %s", pattern5)
		}
		x.Path = s1
	}
	return nil
}

// ProgramScript is an interpreted script a package manifest names, run by its interpreter with the script first; all three fields together.
type ProgramScript struct {
	ID             string   `json:"id"`
	Versions       string   `json:"versions"`
	VersionArgv    []string `json:"version_argv"`
	VersionPattern *string  `json:"version_pattern"`
	CacheVars      []string `json:"cache_vars"`
	// Manifest is an interpreted script: the package manifest that names it, relative to the project and never under a .bin folder (the opener holds the folder). Held to the adapter format's relative: slash-separated, no leading slash, no drive, no backslash, no step that is . or .., and only letters, digits, ., _, - and /, with @ as the first character of a step alone, for a scoped npm package.
	Manifest string `json:"manifest"`
	// ScriptAt is an interpreted script: the JSON pointer of its path in that manifest. The value there is a string, relative to the manifest's folder, and stays inside it by its spelling and through links; the schema cannot see that value, so the opener holds it. A JSON pointer, a plain lookup with no expression's character and no control character.
	ScriptAt string `json:"script_at"`
	// Interpreter is an interpreted script: the program that runs it; the engine puts the script first.
	Interpreter string `json:"interpreter"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ProgramScript) ToCanon() canon.Value {
	o := canon.Object{}
	o["id"] = canon.String(x.ID)
	o["versions"] = canon.String(x.Versions)
	o["version_argv"] = listOf(x.VersionArgv, func(x0 string) canon.Value { return canon.String(x0) })
	if x.VersionPattern != nil {
		o["version_pattern"] = canon.String((*x.VersionPattern))
	}
	if x.CacheVars != nil {
		o["cache_vars"] = listOf(x.CacheVars, func(x0 string) canon.Value { return canon.String(x0) })
	}
	o["manifest"] = canon.String(x.Manifest)
	o["script_at"] = canon.String(x.ScriptAt)
	o["interpreter"] = canon.String(x.Interpreter)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ProgramScript) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ProgramScript) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "id", "versions", "version_argv", "version_pattern", "cache_vars", "manifest", "script_at", "interpreter"); err != nil {
		return err
	}
	{
		m, ok := o["id"]
		if !ok {
			return fault(p, "has no member id")
		}
		s1, err := text(m, pointer(p, "id"), 0, 64, pattern25)
		if err != nil {
			return err
		}
		x.ID = s1
	}
	{
		m, ok := o["versions"]
		if !ok {
			return fault(p, "has no member versions")
		}
		s1, err := text(m, pointer(p, "versions"), 0, 256, pattern26)
		if err != nil {
			return err
		}
		x.Versions = s1
	}
	{
		m, ok := o["version_argv"]
		if !ok {
			return fault(p, "has no member version_argv")
		}
		a1, err := array(m, pointer(p, "version_argv"), 1, 16)
		if err != nil {
			return err
		}
		x.VersionArgv = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "version_argv"), i1), 1, 256, pattern6)
			if err != nil {
				return err
			}
			x.VersionArgv[i1] = s2
		}
	}
	{
		m, ok := o["version_pattern"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "version_pattern"), 1, 256, pattern1)
			if err != nil {
				return err
			}
			s = s1
			x.VersionPattern = &s
		}
	}
	{
		m, ok := o["cache_vars"]
		if ok {
			a1, err := array(m, pointer(p, "cache_vars"), 1, 8)
			if err != nil {
				return err
			}
			x.CacheVars = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "cache_vars"), i1), 5, 64, pattern27)
				if err != nil {
					return err
				}
				x.CacheVars[i1] = s2
			}
			if err := distinct(x.CacheVars, pointer(p, "cache_vars")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["manifest"]
		if !ok {
			return fault(p, "has no member manifest")
		}
		s1, err := text(m, pointer(p, "manifest"), 0, 4096, pattern4)
		if err != nil {
			return err
		}
		if !pattern28.MatchString(s1) {
			return fault(pointer(p, "manifest"), "does not match %s", pattern28)
		}
		x.Manifest = s1
	}
	{
		m, ok := o["script_at"]
		if !ok {
			return fault(p, "has no member script_at")
		}
		s1, err := text(m, pointer(p, "script_at"), 0, 1024, pattern1)
		if err != nil {
			return err
		}
		if !pattern29.MatchString(s1) {
			return fault(pointer(p, "script_at"), "does not match %s", pattern29)
		}
		x.ScriptAt = s1
	}
	{
		m, ok := o["interpreter"]
		if !ok {
			return fault(p, "has no member interpreter")
		}
		s1, err := text(m, pointer(p, "interpreter"), 0, 64, pattern25)
		if err != nil {
			return err
		}
		x.Interpreter = s1
	}
	return nil
}

// Program is one of ProgramFound, ProgramAt, ProgramScript, by the alternative it holds; exactly one of its members is set.
type Program struct {
	// Found is set when the member is a ProgramFound.
	Found *ProgramFound
	// At is set when the member is a ProgramAt.
	At *ProgramAt
	// Script is set when the member is a ProgramScript.
	Script *ProgramScript
}

// ToCanon is the alternative that is set; with none set it is null, which no
// schema accepts.
func (x Program) ToCanon() canon.Value {
	switch {
	case x.Found != nil:
		return x.Found.ToCanon()
	case x.At != nil:
		return x.At.ToCanon()
	case x.Script != nil:
		return x.Script.ToCanon()
	}
	return canon.Null{}
}

// FromCanon reads v into the alternative it is.
func (x *Program) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Program) read(v canon.Value, p string) error {
	var n int
	if a := new(ProgramFound); a.read(v, p) == nil {
		x.Found = a
		n++
	}
	if a := new(ProgramAt); a.read(v, p) == nil {
		x.At = a
		n++
	}
	if a := new(ProgramScript); a.read(v, p) == nil {
		x.Script = a
		n++
	}
	if n != 1 {
		*x = Program{}
		return fault(p, "is not exactly one of ProgramFound, ProgramAt, ProgramScript")
	}
	return nil
}

// Delivery is one of the strings extend, place, none lists.
type Delivery string

const (
	// DeliveryExtend is "extend".
	DeliveryExtend Delivery = "extend"
	// DeliveryPlace is "place".
	DeliveryPlace Delivery = "place"
	// DeliveryNone is "none".
	DeliveryNone Delivery = "none"
)

// Valid says whether Delivery is one of the values.
func (e Delivery) Valid() bool {
	switch e {
	case DeliveryExtend, DeliveryPlace, DeliveryNone:
		return true
	}
	return false
}

// RequiredPackage is a message or part of one of plugin contract 2.
type RequiredPackage struct {
	Name     string `json:"name"`
	Versions string `json:"versions"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x RequiredPackage) ToCanon() canon.Value {
	o := canon.Object{}
	o["name"] = canon.String(x.Name)
	o["versions"] = canon.String(x.Versions)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *RequiredPackage) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *RequiredPackage) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "name", "versions"); err != nil {
		return err
	}
	{
		m, ok := o["name"]
		if !ok {
			return fault(p, "has no member name")
		}
		s1, err := text(m, pointer(p, "name"), 1, 214, nil)
		if err != nil {
			return err
		}
		x.Name = s1
	}
	{
		m, ok := o["versions"]
		if !ok {
			return fault(p, "has no member versions")
		}
		s1, err := text(m, pointer(p, "versions"), 0, 256, pattern26)
		if err != nil {
			return err
		}
		x.Versions = s1
	}
	return nil
}

// ManifestBuild is what build may write and is handed.
type ManifestBuild struct {
	// Requires is the packages build may answer in requires, each with the range a person approves and wiring.install_plugin prints; any other is refused.
	Requires []RequiredPackage `json:"requires"`
	// Names is the patterns, below .gragas/presets/<tool>/, of the files build may answer.
	Names []string `json:"names"`
	// Inputs is the files handed to build as inputs.
	Inputs []string `json:"inputs"`
	// Mark is true: the mark stands in the first line of every built file.
	Mark bool `json:"mark"`
	// Own is where the tool's config cannot take in another file (extends false): the project's own file below .gragas/presets/<tool>/, which gragas reads and never writes and hands to build and compare as own. Absent where extends is true.
	Own *string `json:"own"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ManifestBuild) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Requires != nil {
		o["requires"] = listOf(x.Requires, func(x0 RequiredPackage) canon.Value { return x0.ToCanon() })
	}
	o["names"] = listOf(x.Names, func(x0 string) canon.Value { return canon.String(x0) })
	o["inputs"] = listOf(x.Inputs, func(x0 string) canon.Value { return canon.String(x0) })
	o["mark"] = canon.Bool(x.Mark)
	if x.Own != nil {
		o["own"] = canon.String((*x.Own))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ManifestBuild) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ManifestBuild) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "requires", "names", "inputs", "mark", "own"); err != nil {
		return err
	}
	{
		m, ok := o["requires"]
		if ok {
			a1, err := array(m, pointer(p, "requires"), 0, 64)
			if err != nil {
				return err
			}
			x.Requires = make([]RequiredPackage, len(a1))
			for i1, e1 := range a1 {
				if err := x.Requires[i1].read(e1, index(pointer(p, "requires"), i1)); err != nil {
					return err
				}
			}
			if err := distinctValues(x.Requires, pointer(p, "requires"), func(e RequiredPackage) canon.Value { return e.ToCanon() }); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["names"]
		if !ok {
			return fault(p, "has no member names")
		}
		a1, err := array(m, pointer(p, "names"), 1, 64)
		if err != nil {
			return err
		}
		x.Names = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "names"), i1), 1, 256, nil)
			if err != nil {
				return err
			}
			x.Names[i1] = s2
		}
		if err := distinct(x.Names, pointer(p, "names")); err != nil {
			return err
		}
	}
	{
		m, ok := o["inputs"]
		if !ok {
			return fault(p, "has no member inputs")
		}
		a1, err := array(m, pointer(p, "inputs"), 0, 16)
		if err != nil {
			return err
		}
		x.Inputs = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "inputs"), i1), 0, 4096, pattern5)
			if err != nil {
				return err
			}
			x.Inputs[i1] = s2
		}
		if err := distinct(x.Inputs, pointer(p, "inputs")); err != nil {
			return err
		}
	}
	{
		m, ok := o["mark"]
		if !ok {
			return fault(p, "has no member mark")
		}
		t1, err := truth(m, pointer(p, "mark"))
		if err != nil {
			return err
		}
		x.Mark = t1
	}
	{
		m, ok := o["own"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "own"), 1, 128, pattern11)
			if err != nil {
				return err
			}
			s = s1
			x.Own = &s
		}
	}
	return nil
}

// Ability is one of the strings leave-out, leave-out-folder, level-report, level-warn, change, change-folder, own-lines lists.
type Ability string

const (
	// AbilityLeaveOut is "leave-out".
	AbilityLeaveOut Ability = "leave-out"
	// AbilityLeaveOutFolder is "leave-out-folder".
	AbilityLeaveOutFolder Ability = "leave-out-folder"
	// AbilityLevelReport is "level-report".
	AbilityLevelReport Ability = "level-report"
	// AbilityLevelWarn is "level-warn".
	AbilityLevelWarn Ability = "level-warn"
	// AbilityChange is "change".
	AbilityChange Ability = "change"
	// AbilityChangeFolder is "change-folder".
	AbilityChangeFolder Ability = "change-folder"
	// AbilityOwnLines is "own-lines".
	AbilityOwnLines Ability = "own-lines"
)

// Valid says whether Ability is one of the values.
func (e Ability) Valid() bool {
	switch e {
	case AbilityLeaveOut, AbilityLeaveOutFolder, AbilityLevelReport, AbilityLevelWarn, AbilityChange, AbilityChangeFolder, AbilityOwnLines:
		return true
	}
	return false
}

// ManifestComments is a message or part of one of plugin contract 2.
type ManifestComments struct {
	// Files is the patterns of the source files comments is handed.
	Files []string `json:"files"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ManifestComments) ToCanon() canon.Value {
	o := canon.Object{}
	o["files"] = listOf(x.Files, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ManifestComments) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ManifestComments) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "files"); err != nil {
		return err
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 1, 64)
		if err != nil {
			return err
		}
		x.Files = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "files"), i1), 1, 256, nil)
			if err != nil {
				return err
			}
			x.Files[i1] = s2
		}
		if err := distinct(x.Files, pointer(p, "files")); err != nil {
			return err
		}
	}
	return nil
}

// Merge is the project-owned file merged with the preset, whether the tool extends or not: gragas never writes project, and with none the merge uses an empty one. The merged file is owned by gragas, written with a plan and a yes whenever either half changes. Absent where the tool has nothing to merge.
type Merge struct {
	// Project is the project's own file below .gragas/presets/<tool>/, in the tool's own syntax; the plugin gives the extension (project.yml).
	Project string `json:"project"`
	// File is the merged file, which is one of place: the file the tool reads.
	File string `json:"file"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Merge) ToCanon() canon.Value {
	o := canon.Object{}
	o["project"] = canon.String(x.Project)
	o["file"] = canon.String(x.File)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Merge) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Merge) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "project", "file"); err != nil {
		return err
	}
	{
		m, ok := o["project"]
		if !ok {
			return fault(p, "has no member project")
		}
		s1, err := text(m, pointer(p, "project"), 1, 128, pattern11)
		if err != nil {
			return err
		}
		x.Project = s1
	}
	{
		m, ok := o["file"]
		if !ok {
			return fault(p, "has no member file")
		}
		s1, err := text(m, pointer(p, "file"), 1, 128, pattern11)
		if err != nil {
			return err
		}
		x.File = s1
	}
	return nil
}

// Tool is a plugin of a tool: gragas wires the tool's preset in, runs it and reads what it finds.
type Tool struct {
	// Needs is features beyond the base; contract 2 starts with none. An engine without one refuses the plugin at open (ErrFeature). The features: cache-vars, a grant's cache_vars; a manifest that holds cache_vars needs it, and one that needs it holds cache_vars in a grant, or the opener refuses it; off-entries, a preset entry switched off (off: true, no severity), which the engine sends only to a plugin that needs it and refuses to write the preset of any other; tool-baseline, the manifest's baseline; a manifest that holds baseline needs it, and one that needs it holds baseline, or the opener refuses it; preset-files, further preset files (preset.more); a manifest that holds more needs it, and one that needs it holds more, or the opener refuses it; refusal-list, every refusal of a preset given in one error; pair-trees, the member pair_trees, each held with the other; waive-rule, {rule} in waive.comment, each held with the other; files-read, the plugin says which fixtures its tool read (findings.response.read); entry-except, an entry says where it does not hold (entries.response.except); read-names, a read step may ask for names alone; import-module, an import in the form module; a manifest that holds one needs it, and one that needs it holds one, or the opener refuses it.
	Needs []string `json:"needs"`
	// Name is the bundle's folder.
	Name string `json:"name"`
	// Version is the plugin's own version, its folder below the name: three whole numbers with no leading zero, so semver orders it.
	Version string `json:"version"`
	// Tool is the name a binding uses.
	Tool string `json:"tool"`
	// ToolVersions is the tool versions served: one comparator, or a lower and an upper bound. It judges the grant whose id is tool, and no other; the opener refuses a manifest with no such grant.
	ToolVersions string   `json:"tool_versions"`
	Targets      []Target `json:"targets"`
	// Provides is at least one; an op outside it is answered unsupported (C15). merge is the operation that merges the preset with the project's own file (a manifest that provides it holds merge, and one that holds merge provides it, or the opener refuses it).
	Provides []Op `json:"provides"`
	// Extends is true: the project's config extends the installed build, by the line wiring.import names; false: the tool cannot, so gragas places the files of place and setting points the tool at one.
	Extends bool `json:"extends"`
	// Warning is false: the tool has no warning level.
	Warning bool `json:"warning"`
	// ConfigLoadsCode is true: a config this plugin hands to its tool can load code. false: it can't, since the tool loads none from its config or the plugin refuses every config that would. Left out: read as true.
	ConfigLoadsCode *bool `json:"config_loads_code"`
	// CodeConfigs is the names of the config files the tool looks for and runs as code, each a file's name alone, such as lint.config.js. A fixture of plugin record with one of these names, in whatever folder it lies, is recorded at the sandboxed level, as a config that loads code is read, and an example of prove placed at one of these names is run at the sandboxed level only. It only tightens. An empty list says that the tool runs no config file as code; absent, the record's plan says that the fixtures were not weighed, and prove runs the tool's examples only at a level given with --level.
	CodeConfigs []string `json:"code_configs"`
	// PairTrees is true: the plugin's run takes several fixtures at once, each at its own path from the project's root, so that prove may run a pair whose sides are folders of files. Held with the feature pair-trees in needs, and not without it. Left out: such a pair is not run, and prove says so. A tree can bring what a tool loads another way, such as a package.json or a file below node_modules, so a plugin that takes trees lists such names in code_configs too.
	PairTrees *bool           `json:"pair_trees"`
	Preset    *ManifestPreset `json:"preset"`
	// Wiring is how a project wires a preset in, and what gragas prints about it; absent where the tool needs neither an import, an install nor a run line.
	Wiring *Wiring `json:"wiring"`
	// ResolveFrom is the folder, relative to the config set, that a run links into the scratch folder so the tool resolves what the config imports. A folder of the project the tool then loads code from: a trust input of its own, shown at approval Held to the adapter format's relative: slash-separated, no leading slash, no drive, no backslash, no step that is . or .., and only letters, digits, ., _, - and /.
	ResolveFrom *string `json:"resolve_from"`
	// Place is the files gragas places in the project, each at .gragas/presets/<tool>/<name>, for a tool whose config cannot extend an installed build, or one that extends and also reads a placed file of the entries. Each name is one step: no separator, no . or .., and no two that one disk would hold as one name, which the opener refuses. Absent where there is nothing to place; an empty list is refused, leave the key out. The names are what the plugin's preset op answers files by; gragas writes them, never the plugin.
	Place []string `json:"place"`
	// Setting is the setting that points the tool at a placed file, or by which the project's own config adds it; file is one of place. Required where place is held, refused where place is not held. gragas prints it and never writes it into the project.
	Setting *Setting `json:"setting"`
	// Locate is where the project's installed build of this plugin's release is, and which version it is. gragas reads the project's files; the plugin reads none. A link is followed only where it leads to a file inside the project. Its two forms are told apart by their keys, as a grant's are, never by a value.
	Locate *Locate `json:"locate"`
	// Waive is what gragas waive prints for this tool; absent where the tool has no suppression comment.
	Waive *Waive `json:"waive"`
	// Config is the tool's own config file, which explain and check compare with the book; approving the plugin grants the read. Absent for a tool that takes no config file.
	Config *ToolConfig `json:"config"`
	// Counted is what the engine's repository count reads of the tool: the lists of its config whose items exclude code from it, the values that loosen it past its default (by their texts, or unless the default), the word of a Go comment that silences it at its line, and whether its reader takes keys without their case. Absent where the tool has none of them. The engine counts the items at each path in each of the tool's config files, and in Go files each comment that is // and the word; the // and the Go file are the engine's.
	Counted *Counted `json:"counted"`
	// Baseline is how the engine counts the tool's own baseline or bulk-suppression file (spec S60), the file a project's baseline record names as its tool_file: the file's form, the key path to its entries, and, from each entry, the key path to its count. Decides: the count that file holds, and so whether the baseline grew. The engine reads the file from the project, confined to it, and never writes it; it runs nothing to count. Absent where the tool keeps no such file: a baseline that names a tool_file of that tool is then not counted. A manifest that holds baseline needs tool-baseline.
	Baseline *ToolBaseline `json:"baseline"`
	// Programs is the grants: every program the plugin may ever ask the engine to run. No two alike; an id given twice is the opener's to refuse, since a screen that shows the first and a run that takes the last is the hole.
	Programs []Program `json:"programs"`
	// Wasm is the digest of plugin.wasm.
	Wasm string `json:"wasm"`
	// Delivery is how the tool is given the rules, said outright so gragas can tell a person: extend, the project's config extends the installed build; place, gragas places the files of place; none, there is nothing to place and nothing to extend (go vet), which gragas says in a sentence of its own. place is a place list, extends true beside it or not, since something is written; extend is extends true and no place list; none is neither; the opener refuses a manifest whose delivery disagrees with them.
	Delivery Delivery `json:"delivery"`
	// Build is what build may write and is handed.
	Build *ManifestBuild `json:"build"`
	// Can is what build can do to a rule; gragas refuses what is not listed.
	Can []Ability `json:"can"`
	// Cannot is what the tool cannot do, each with the try that showed it.
	Cannot   canon.Object      `json:"cannot"`
	Comments *ManifestComments `json:"comments"`
	// Merge is the project-owned file merged with the preset, whether the tool extends or not: gragas never writes project, and with none the merge uses an empty one. The merged file is owned by gragas, written with a plan and a yes whenever either half changes. Absent where the tool has nothing to merge.
	Merge *Merge `json:"merge"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Tool) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = canon.Int(4)
	o["needs"] = listOf(x.Needs, func(x0 string) canon.Value { return canon.String(x0) })
	o["kind"] = canon.String("tool")
	o["name"] = canon.String(x.Name)
	o["version"] = canon.String(x.Version)
	o["tool"] = canon.String(x.Tool)
	o["tool_versions"] = canon.String(x.ToolVersions)
	o["targets"] = listOf(x.Targets, func(x0 Target) canon.Value { return canon.String(x0) })
	o["provides"] = listOf(x.Provides, func(x0 Op) canon.Value { return canon.String(x0) })
	o["extends"] = canon.Bool(x.Extends)
	o["warning"] = canon.Bool(x.Warning)
	if x.ConfigLoadsCode != nil {
		o["config_loads_code"] = canon.Bool((*x.ConfigLoadsCode))
	}
	if x.CodeConfigs != nil {
		o["code_configs"] = listOf(x.CodeConfigs, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.PairTrees != nil {
		o["pair_trees"] = canon.Bool((*x.PairTrees))
	}
	if x.Preset != nil {
		o["preset"] = (*x.Preset).ToCanon()
	}
	if x.Wiring != nil {
		o["wiring"] = (*x.Wiring).ToCanon()
	}
	if x.ResolveFrom != nil {
		o["resolve_from"] = canon.String((*x.ResolveFrom))
	}
	if x.Place != nil {
		o["place"] = listOf(x.Place, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.Setting != nil {
		o["setting"] = (*x.Setting).ToCanon()
	}
	if x.Locate != nil {
		o["locate"] = (*x.Locate).ToCanon()
	}
	if x.Waive != nil {
		o["waive"] = (*x.Waive).ToCanon()
	}
	if x.Config != nil {
		o["config"] = (*x.Config).ToCanon()
	}
	if x.Counted != nil {
		o["counted"] = (*x.Counted).ToCanon()
	}
	if x.Baseline != nil {
		o["baseline"] = (*x.Baseline).ToCanon()
	}
	o["programs"] = listOf(x.Programs, func(x0 Program) canon.Value { return x0.ToCanon() })
	o["wasm"] = canon.String(x.Wasm)
	o["delivery"] = canon.String(x.Delivery)
	if x.Build != nil {
		o["build"] = (*x.Build).ToCanon()
	}
	if x.Can != nil {
		o["can"] = listOf(x.Can, func(x0 Ability) canon.Value { return canon.String(x0) })
	}
	if x.Cannot != nil {
		o["cannot"] = x.Cannot
	}
	if x.Comments != nil {
		o["comments"] = (*x.Comments).ToCanon()
	}
	if x.Merge != nil {
		o["merge"] = (*x.Merge).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Tool) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Tool) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "contract", "needs", "kind", "name", "version", "tool", "tool_versions", "targets", "provides", "extends", "warning", "config_loads_code", "code_configs", "pair_trees", "preset", "wiring", "resolve_from", "place", "setting", "locate", "waive", "config", "counted", "baseline", "programs", "wasm", "delivery", "build", "can", "cannot", "comments", "merge"); err != nil {
		return err
	}
	{
		m, ok := o["contract"]
		if !ok {
			return fault(p, "has no member contract")
		}
		if m != canon.Int(4) {
			return fault(pointer(p, "contract"), "is not 4")
		}
	}
	{
		m, ok := o["needs"]
		if !ok {
			return fault(p, "has no member needs")
		}
		a1, err := array(m, pointer(p, "needs"), 0, 64)
		if err != nil {
			return err
		}
		x.Needs = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "needs"), i1), 0, 64, pattern30)
			if err != nil {
				return err
			}
			x.Needs[i1] = s2
		}
		if err := distinct(x.Needs, pointer(p, "needs")); err != nil {
			return err
		}
	}
	{
		m, ok := o["kind"]
		if !ok {
			return fault(p, "has no member kind")
		}
		if m != canon.String("tool") {
			return fault(pointer(p, "kind"), "is not tool")
		}
	}
	{
		m, ok := o["name"]
		if !ok {
			return fault(p, "has no member name")
		}
		s1, err := text(m, pointer(p, "name"), 0, 64, pattern25)
		if err != nil {
			return err
		}
		x.Name = s1
	}
	{
		m, ok := o["version"]
		if !ok {
			return fault(p, "has no member version")
		}
		s1, err := text(m, pointer(p, "version"), 0, 256, pattern31)
		if err != nil {
			return err
		}
		x.Version = s1
	}
	{
		m, ok := o["tool"]
		if !ok {
			return fault(p, "has no member tool")
		}
		s1, err := text(m, pointer(p, "tool"), 0, 64, pattern25)
		if err != nil {
			return err
		}
		x.Tool = s1
	}
	{
		m, ok := o["tool_versions"]
		if !ok {
			return fault(p, "has no member tool_versions")
		}
		s1, err := text(m, pointer(p, "tool_versions"), 0, 256, pattern26)
		if err != nil {
			return err
		}
		x.ToolVersions = s1
	}
	{
		m, ok := o["targets"]
		if !ok {
			return fault(p, "has no member targets")
		}
		a1, err := array(m, pointer(p, "targets"), 1, -1)
		if err != nil {
			return err
		}
		x.Targets = make([]Target, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "targets"), i1), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Target(s2).Valid() {
				return fault(index(pointer(p, "targets"), i1), "is not one of source, config, migration, container, workflow, iac, api-spec, prose, commit, telemetry-registry, dependency, package")
			}
			x.Targets[i1] = Target(s2)
		}
		if err := distinct(x.Targets, pointer(p, "targets")); err != nil {
			return err
		}
	}
	{
		m, ok := o["provides"]
		if !ok {
			return fault(p, "has no member provides")
		}
		a1, err := array(m, pointer(p, "provides"), 1, -1)
		if err != nil {
			return err
		}
		x.Provides = make([]Op, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "provides"), i1), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Op(s2).Valid() {
				return fault(index(pointer(p, "provides"), i1), "is not one of plan, entries, findings, rank, preset, merge, build, compare, report, comments")
			}
			x.Provides[i1] = Op(s2)
		}
		if err := distinct(x.Provides, pointer(p, "provides")); err != nil {
			return err
		}
	}
	{
		m, ok := o["extends"]
		if !ok {
			return fault(p, "has no member extends")
		}
		t1, err := truth(m, pointer(p, "extends"))
		if err != nil {
			return err
		}
		x.Extends = t1
	}
	{
		m, ok := o["warning"]
		if !ok {
			return fault(p, "has no member warning")
		}
		t1, err := truth(m, pointer(p, "warning"))
		if err != nil {
			return err
		}
		x.Warning = t1
	}
	{
		m, ok := o["config_loads_code"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "config_loads_code"))
			if err != nil {
				return err
			}
			s = t1
			x.ConfigLoadsCode = &s
		}
	}
	{
		m, ok := o["code_configs"]
		if ok {
			a1, err := array(m, pointer(p, "code_configs"), 0, 64)
			if err != nil {
				return err
			}
			x.CodeConfigs = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "code_configs"), i1), 1, 128, pattern32)
				if err != nil {
					return err
				}
				x.CodeConfigs[i1] = s2
			}
			if err := distinct(x.CodeConfigs, pointer(p, "code_configs")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["pair_trees"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "pair_trees"))
			if err != nil {
				return err
			}
			s = t1
			x.PairTrees = &s
		}
	}
	{
		m, ok := o["preset"]
		if ok {
			var s ManifestPreset
			if err := s.read(m, pointer(p, "preset")); err != nil {
				return err
			}
			x.Preset = &s
		}
	}
	{
		m, ok := o["wiring"]
		if ok {
			var s Wiring
			if err := s.read(m, pointer(p, "wiring")); err != nil {
				return err
			}
			x.Wiring = &s
		}
	}
	{
		m, ok := o["resolve_from"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "resolve_from"), 0, 4096, pattern4)
			if err != nil {
				return err
			}
			if !pattern5.MatchString(s1) {
				return fault(pointer(p, "resolve_from"), "does not match %s", pattern5)
			}
			s = s1
			x.ResolveFrom = &s
		}
	}
	{
		m, ok := o["place"]
		if ok {
			a1, err := array(m, pointer(p, "place"), 1, 16)
			if err != nil {
				return err
			}
			x.Place = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "place"), i1), 1, 128, pattern11)
				if err != nil {
					return err
				}
				x.Place[i1] = s2
			}
			if err := distinct(x.Place, pointer(p, "place")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["setting"]
		if ok {
			var s Setting
			if err := s.read(m, pointer(p, "setting")); err != nil {
				return err
			}
			x.Setting = &s
		}
	}
	{
		m, ok := o["locate"]
		if ok {
			var s Locate
			if err := s.read(m, pointer(p, "locate")); err != nil {
				return err
			}
			x.Locate = &s
		}
	}
	{
		m, ok := o["waive"]
		if ok {
			var s Waive
			if err := s.read(m, pointer(p, "waive")); err != nil {
				return err
			}
			x.Waive = &s
		}
	}
	{
		m, ok := o["config"]
		if ok {
			var s ToolConfig
			if err := s.read(m, pointer(p, "config")); err != nil {
				return err
			}
			x.Config = &s
		}
	}
	{
		m, ok := o["counted"]
		if ok {
			var s Counted
			if err := s.read(m, pointer(p, "counted")); err != nil {
				return err
			}
			x.Counted = &s
		}
	}
	{
		m, ok := o["baseline"]
		if ok {
			var s ToolBaseline
			if err := s.read(m, pointer(p, "baseline")); err != nil {
				return err
			}
			x.Baseline = &s
		}
	}
	{
		m, ok := o["programs"]
		if !ok {
			return fault(p, "has no member programs")
		}
		a1, err := array(m, pointer(p, "programs"), 1, 16)
		if err != nil {
			return err
		}
		x.Programs = make([]Program, len(a1))
		for i1, e1 := range a1 {
			if err := x.Programs[i1].read(e1, index(pointer(p, "programs"), i1)); err != nil {
				return err
			}
		}
		if err := distinctValues(x.Programs, pointer(p, "programs"), func(e Program) canon.Value { return e.ToCanon() }); err != nil {
			return err
		}
	}
	{
		m, ok := o["wasm"]
		if !ok {
			return fault(p, "has no member wasm")
		}
		s1, err := text(m, pointer(p, "wasm"), 0, 71, pattern33)
		if err != nil {
			return err
		}
		x.Wasm = s1
	}
	{
		m, ok := o["delivery"]
		if !ok {
			return fault(p, "has no member delivery")
		}
		s1, err := text(m, pointer(p, "delivery"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Delivery(s1).Valid() {
			return fault(pointer(p, "delivery"), "is not one of extend, place, none")
		}
		x.Delivery = Delivery(s1)
	}
	{
		m, ok := o["build"]
		if ok {
			var s ManifestBuild
			if err := s.read(m, pointer(p, "build")); err != nil {
				return err
			}
			x.Build = &s
		}
	}
	{
		m, ok := o["can"]
		if ok {
			a1, err := array(m, pointer(p, "can"), 0, 16)
			if err != nil {
				return err
			}
			x.Can = make([]Ability, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "can"), i1), 0, -1, nil)
				if err != nil {
					return err
				}
				if !Ability(s2).Valid() {
					return fault(index(pointer(p, "can"), i1), "is not one of leave-out, leave-out-folder, level-report, level-warn, change, change-folder, own-lines")
				}
				x.Can[i1] = Ability(s2)
			}
			if err := distinct(x.Can, pointer(p, "can")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["cannot"]
		if ok {
			o1, err := object(m, pointer(p, "cannot"))
			if err != nil {
				return err
			}
			x.Cannot = o1
		}
	}
	{
		m, ok := o["comments"]
		if ok {
			var s ManifestComments
			if err := s.read(m, pointer(p, "comments")); err != nil {
				return err
			}
			x.Comments = &s
		}
	}
	{
		m, ok := o["merge"]
		if ok {
			var s Merge
			if err := s.read(m, pointer(p, "merge")); err != nil {
				return err
			}
			x.Merge = &s
		}
	}
	return nil
}

// FilePatternForm is one of the strings list, string lists.
type FilePatternForm string

const (
	// FilePatternFormList is "list".
	FilePatternFormList FilePatternForm = "list"
	// FilePatternFormString is "string".
	FilePatternFormString FilePatternForm = "string"
)

// Valid says whether FilePatternForm is one of the values.
func (e FilePatternForm) Valid() bool {
	switch e {
	case FilePatternFormList, FilePatternFormString:
		return true
	}
	return false
}

// FilePattern is the harness's field that attaches a rule file by the file patterns of its rules; one rule file carries several patterns.
type FilePattern struct {
	// Field is the key of the rule file's front matter that holds the patterns.
	Field string `json:"field"`
	// Form is list: one item per pattern; string: the patterns joined by separator.
	Form FilePatternForm `json:"form"`
	// Separator is required where form is string, refused where it is list; the opener holds it.
	Separator *string `json:"separator"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x FilePattern) ToCanon() canon.Value {
	o := canon.Object{}
	o["field"] = canon.String(x.Field)
	o["form"] = canon.String(x.Form)
	if x.Separator != nil {
		o["separator"] = canon.String((*x.Separator))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *FilePattern) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *FilePattern) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "field", "form", "separator"); err != nil {
		return err
	}
	{
		m, ok := o["field"]
		if !ok {
			return fault(p, "has no member field")
		}
		s1, err := text(m, pointer(p, "field"), 1, 64, pattern34)
		if err != nil {
			return err
		}
		x.Field = s1
	}
	{
		m, ok := o["form"]
		if !ok {
			return fault(p, "has no member form")
		}
		s1, err := text(m, pointer(p, "form"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !FilePatternForm(s1).Valid() {
			return fault(pointer(p, "form"), "is not one of list, string")
		}
		x.Form = FilePatternForm(s1)
	}
	{
		m, ok := o["separator"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "separator"), 1, 4, pattern35)
			if err != nil {
				return err
			}
			s = s1
			x.Separator = &s
		}
	}
	return nil
}

// Hook is the harness's before-edit hook, which gragas prints and never writes: the settings file it stands in, the event, and the words of its command.
type Hook struct {
	File    string  `json:"file"`
	Event   string  `json:"event"`
	Matcher *string `json:"matcher"`
	// Argv is the words of the hook's command; {query} is the saved query the hook runs, which gragas fills. --file-at <key> reads the path of the file about to be edited from the event on standard input; --answer-at <key> and --answer-with <key>=<event> say where the answer goes in one JSON document, and <event> is this hook's event, the only constant it may add. A key is 1 to 8 member names joined by dots and does not start with -. It prints and exits 0.
	Argv []string `json:"argv"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Hook) ToCanon() canon.Value {
	o := canon.Object{}
	o["file"] = canon.String(x.File)
	o["event"] = canon.String(x.Event)
	if x.Matcher != nil {
		o["matcher"] = canon.String((*x.Matcher))
	}
	o["argv"] = listOf(x.Argv, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Hook) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Hook) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "file", "event", "matcher", "argv"); err != nil {
		return err
	}
	{
		m, ok := o["file"]
		if !ok {
			return fault(p, "has no member file")
		}
		s1, err := text(m, pointer(p, "file"), 0, 4096, pattern4)
		if err != nil {
			return err
		}
		if !pattern5.MatchString(s1) {
			return fault(pointer(p, "file"), "does not match %s", pattern5)
		}
		x.File = s1
	}
	{
		m, ok := o["event"]
		if !ok {
			return fault(p, "has no member event")
		}
		s1, err := text(m, pointer(p, "event"), 1, 64, pattern15)
		if err != nil {
			return err
		}
		x.Event = s1
	}
	{
		m, ok := o["matcher"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "matcher"), 1, 128, pattern36)
			if err != nil {
				return err
			}
			s = s1
			x.Matcher = &s
		}
	}
	{
		m, ok := o["argv"]
		if !ok {
			return fault(p, "has no member argv")
		}
		a1, err := array(m, pointer(p, "argv"), 1, 16)
		if err != nil {
			return err
		}
		x.Argv = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "argv"), i1), 1, 256, pattern37)
			if err != nil {
				return err
			}
			x.Argv[i1] = s2
		}
	}
	return nil
}

// HarnessSpec is a message or part of one of plugin contract 2.
type HarnessSpec struct {
	// Folder is the folder below the project where the index and the rule files go: relative, no segment that is .. , no segment that is .git, .github, .gragas (gragas is its only writer), .husky or .githooks (hook folders run code at commit) in any case (.git, .GIT), and no segment that ends in a dot, which Windows drops (.git. names .git); the segment .harness and the segment ..x are names.
	Folder string `json:"folder"`
	// Index is the index's file name in folder, which is never config in any case: the tool's own file of that name is not the index.
	Index string `json:"index"`
	// FilePattern is the harness's field that attaches a rule file by the file patterns of its rules; one rule file carries several patterns.
	FilePattern *FilePattern `json:"file_pattern"`
	// Hook is the harness's before-edit hook, which gragas prints and never writes: the settings file it stands in, the event, and the words of its command.
	Hook *Hook `json:"hook"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x HarnessSpec) ToCanon() canon.Value {
	o := canon.Object{}
	o["folder"] = canon.String(x.Folder)
	o["index"] = canon.String(x.Index)
	if x.FilePattern != nil {
		o["file_pattern"] = (*x.FilePattern).ToCanon()
	}
	if x.Hook != nil {
		o["hook"] = (*x.Hook).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *HarnessSpec) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *HarnessSpec) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "folder", "index", "file_pattern", "hook"); err != nil {
		return err
	}
	if err := along(o, p, "hook", "file_pattern"); err != nil {
		return err
	}
	if err := along(o, p, "file_pattern", "hook"); err != nil {
		return err
	}
	{
		m, ok := o["folder"]
		if !ok {
			return fault(p, "has no member folder")
		}
		s1, err := text(m, pointer(p, "folder"), 0, 4096, pattern4)
		if err != nil {
			return err
		}
		if !pattern38.MatchString(s1) {
			return fault(pointer(p, "folder"), "does not match %s", pattern38)
		}
		x.Folder = s1
	}
	{
		m, ok := o["index"]
		if !ok {
			return fault(p, "has no member index")
		}
		s1, err := text(m, pointer(p, "index"), 1, 128, pattern11)
		if err != nil {
			return err
		}
		if !pattern39.MatchString(s1) {
			return fault(pointer(p, "index"), "does not match %s", pattern39)
		}
		x.Index = s1
	}
	{
		m, ok := o["file_pattern"]
		if ok {
			var s FilePattern
			if err := s.read(m, pointer(p, "file_pattern")); err != nil {
				return err
			}
			x.FilePattern = &s
		}
	}
	{
		m, ok := o["hook"]
		if ok {
			var s Hook
			if err := s.read(m, pointer(p, "hook")); err != nil {
				return err
			}
			x.Hook = &s
		}
	}
	return nil
}

// Harness is a plugin of an agent harness: it holds everything true of that harness, so gragas names none.
type Harness struct {
	// Needs is features beyond the base; contract 2 starts with none. An engine without one refuses the plugin at open (ErrFeature). The features: cache-vars, a grant's cache_vars; a manifest that holds cache_vars needs it, and one that needs it holds cache_vars in a grant, or the opener refuses it; off-entries, a preset entry switched off (off: true, no severity), which the engine sends only to a plugin that needs it and refuses to write the preset of any other; tool-baseline, the manifest's baseline; a manifest that holds baseline needs it, and one that needs it holds baseline, or the opener refuses it.
	Needs []string `json:"needs"`
	// Name is the bundle's folder.
	Name string `json:"name"`
	// Version is the plugin's own version, its folder below the name: three whole numbers with no leading zero, so semver orders it.
	Version string      `json:"version"`
	Harness HarnessSpec `json:"harness"`
	// Wasm is the digest of plugin.wasm.
	Wasm string `json:"wasm"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Harness) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = canon.Int(4)
	o["needs"] = listOf(x.Needs, func(x0 string) canon.Value { return canon.String(x0) })
	o["kind"] = canon.String("harness")
	o["name"] = canon.String(x.Name)
	o["version"] = canon.String(x.Version)
	o["harness"] = x.Harness.ToCanon()
	o["wasm"] = canon.String(x.Wasm)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Harness) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Harness) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "contract", "needs", "kind", "name", "version", "harness", "wasm"); err != nil {
		return err
	}
	{
		m, ok := o["contract"]
		if !ok {
			return fault(p, "has no member contract")
		}
		if m != canon.Int(4) {
			return fault(pointer(p, "contract"), "is not 4")
		}
	}
	{
		m, ok := o["needs"]
		if !ok {
			return fault(p, "has no member needs")
		}
		a1, err := array(m, pointer(p, "needs"), 0, 64)
		if err != nil {
			return err
		}
		x.Needs = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "needs"), i1), 0, 64, pattern30)
			if err != nil {
				return err
			}
			x.Needs[i1] = s2
		}
		if err := distinct(x.Needs, pointer(p, "needs")); err != nil {
			return err
		}
	}
	{
		m, ok := o["kind"]
		if !ok {
			return fault(p, "has no member kind")
		}
		if m != canon.String("harness") {
			return fault(pointer(p, "kind"), "is not harness")
		}
	}
	{
		m, ok := o["name"]
		if !ok {
			return fault(p, "has no member name")
		}
		s1, err := text(m, pointer(p, "name"), 0, 64, pattern25)
		if err != nil {
			return err
		}
		x.Name = s1
	}
	{
		m, ok := o["version"]
		if !ok {
			return fault(p, "has no member version")
		}
		s1, err := text(m, pointer(p, "version"), 0, 256, pattern31)
		if err != nil {
			return err
		}
		x.Version = s1
	}
	{
		m, ok := o["harness"]
		if !ok {
			return fault(p, "has no member harness")
		}
		if err := x.Harness.read(m, pointer(p, "harness")); err != nil {
			return err
		}
	}
	{
		m, ok := o["wasm"]
		if !ok {
			return fault(p, "has no member wasm")
		}
		s1, err := text(m, pointer(p, "wasm"), 0, 71, pattern33)
		if err != nil {
			return err
		}
		x.Wasm = s1
	}
	return nil
}
