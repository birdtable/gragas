// Written by gragas-generate from contract/plugin/v3/wire.schema.json; edits are lost, so edit the source and run task gen.

package plugin

import "github.com/birdtable/gragas/internal/canon"

// Target is one of the strings source, config, migration, container, workflow, iac, api-spec, prose, commit, telemetry-registry, dependency, package lists.
type Target string

const (
	// TargetSource is "source".
	TargetSource Target = "source"
	// TargetConfig is "config".
	TargetConfig Target = "config"
	// TargetMigration is "migration".
	TargetMigration Target = "migration"
	// TargetContainer is "container".
	TargetContainer Target = "container"
	// TargetWorkflow is "workflow".
	TargetWorkflow Target = "workflow"
	// TargetIac is "iac".
	TargetIac Target = "iac"
	// TargetAPISpec is "api-spec".
	TargetAPISpec Target = "api-spec"
	// TargetProse is "prose".
	TargetProse Target = "prose"
	// TargetCommit is "commit".
	TargetCommit Target = "commit"
	// TargetTelemetryRegistry is "telemetry-registry".
	TargetTelemetryRegistry Target = "telemetry-registry"
	// TargetDependency is "dependency".
	TargetDependency Target = "dependency"
	// TargetPackage is "package".
	TargetPackage Target = "package"
)

// Valid says whether Target is one of the values.
func (e Target) Valid() bool {
	switch e {
	case TargetSource, TargetConfig, TargetMigration, TargetContainer, TargetWorkflow, TargetIac, TargetAPISpec, TargetProse, TargetCommit, TargetTelemetryRegistry, TargetDependency, TargetPackage:
		return true
	}
	return false
}

// Severity is one of the strings error, warning, info lists.
type Severity string

const (
	// SeverityError is "error".
	SeverityError Severity = "error"
	// SeverityWarning is "warning".
	SeverityWarning Severity = "warning"
	// SeverityInfo is "info".
	SeverityInfo Severity = "info"
)

// Valid says whether Severity is one of the values.
func (e Severity) Valid() bool {
	switch e {
	case SeverityError, SeverityWarning, SeverityInfo:
		return true
	}
	return false
}

// Level is one of the strings isolated, sandboxed lists.
type Level string

const (
	// LevelIsolated is "isolated".
	LevelIsolated Level = "isolated"
	// LevelSandboxed is "sandboxed".
	LevelSandboxed Level = "sandboxed"
)

// Valid says whether Level is one of the values.
func (e Level) Valid() bool {
	switch e {
	case LevelIsolated, LevelSandboxed:
		return true
	}
	return false
}

// Bytes is a message or part of one of plugin contract 2.
type Bytes struct {
	Text   *string `json:"text"`
	Base64 *string `json:"base64"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Bytes) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Text != nil {
		o["text"] = canon.String((*x.Text))
	}
	if x.Base64 != nil {
		o["base64"] = canon.String((*x.Base64))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Bytes) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Bytes) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "text", "base64"); err != nil {
		return err
	}
	if err := exactlyOne(o, p, "text", "base64"); err != nil {
		return err
	}
	{
		m, ok := o["text"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "text"), 0, -1, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Text = &s
		}
	}
	{
		m, ok := o["base64"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "base64"), 0, -1, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Base64 = &s
		}
	}
	return nil
}

// File is a message or part of one of plugin contract 2.
type File struct {
	Path string `json:"path"`
	Data Bytes  `json:"data"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x File) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	o["data"] = x.Data.ToCanon()
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *File) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *File) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "data"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["data"]
		if !ok {
			return fault(p, "has no member data")
		}
		if err := x.Data.read(m, pointer(p, "data")); err != nil {
			return err
		}
	}
	return nil
}

// Config is a message or part of one of plugin contract 2.
type Config struct {
	Path string `json:"path"`
	Data *Bytes `json:"data"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Config) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	if x.Data != nil {
		o["data"] = (*x.Data).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Config) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Config) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["data"]
		if ok {
			var s Bytes
			if err := s.read(m, pointer(p, "data")); err != nil {
				return err
			}
			x.Data = &s
		}
	}
	return nil
}

// Run is a message or part of one of plugin contract 2.
type Run struct {
	Program string   `json:"program"`
	Argv    []string `json:"argv"`
	Stdin   *Bytes   `json:"stdin"`
	Place   []File   `json:"place"`
	Collect []string `json:"collect"`
	Level   *Level   `json:"level"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Run) ToCanon() canon.Value {
	o := canon.Object{}
	o["kind"] = canon.String("run")
	o["program"] = canon.String(x.Program)
	o["argv"] = listOf(x.Argv, func(x0 string) canon.Value { return canon.String(x0) })
	if x.Stdin != nil {
		o["stdin"] = (*x.Stdin).ToCanon()
	}
	if x.Place != nil {
		o["place"] = listOf(x.Place, func(x0 File) canon.Value { return x0.ToCanon() })
	}
	if x.Collect != nil {
		o["collect"] = listOf(x.Collect, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.Level != nil {
		o["level"] = canon.String((*x.Level))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Run) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Run) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "kind", "program", "argv", "stdin", "place", "collect", "level"); err != nil {
		return err
	}
	{
		m, ok := o["kind"]
		if !ok {
			return fault(p, "has no member kind")
		}
		if m != canon.String("run") {
			return fault(pointer(p, "kind"), "is not run")
		}
	}
	{
		m, ok := o["program"]
		if !ok {
			return fault(p, "has no member program")
		}
		s1, err := text(m, pointer(p, "program"), 1, 64, nil)
		if err != nil {
			return err
		}
		x.Program = s1
	}
	{
		m, ok := o["argv"]
		if !ok {
			return fault(p, "has no member argv")
		}
		a1, err := array(m, pointer(p, "argv"), 0, 256)
		if err != nil {
			return err
		}
		x.Argv = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "argv"), i1), 0, 4096, nil)
			if err != nil {
				return err
			}
			x.Argv[i1] = s2
		}
	}
	{
		m, ok := o["stdin"]
		if ok {
			var s Bytes
			if err := s.read(m, pointer(p, "stdin")); err != nil {
				return err
			}
			x.Stdin = &s
		}
	}
	{
		m, ok := o["place"]
		if ok {
			a1, err := array(m, pointer(p, "place"), 0, 16)
			if err != nil {
				return err
			}
			x.Place = make([]File, len(a1))
			for i1, e1 := range a1 {
				if err := x.Place[i1].read(e1, index(pointer(p, "place"), i1)); err != nil {
					return err
				}
			}
		}
	}
	{
		m, ok := o["collect"]
		if ok {
			a1, err := array(m, pointer(p, "collect"), 0, 16)
			if err != nil {
				return err
			}
			x.Collect = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "collect"), i1), 1, 4096, nil)
				if err != nil {
					return err
				}
				x.Collect[i1] = s2
			}
		}
	}
	{
		m, ok := o["level"]
		if ok {
			var s Level
			s1, err := text(m, pointer(p, "level"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Level(s1).Valid() {
				return fault(pointer(p, "level"), "is not one of isolated, sandboxed")
			}
			s = Level(s1)
			x.Level = &s
		}
	}
	return nil
}

// Read is a message or part of one of plugin contract 2.
type Read struct {
	Glob string `json:"glob"`
	// Names is with the feature read-names: ask for the names of the tracked files the glob matches, and no content. The engine places each as an empty file at its path and the result lists the paths; links and special files are left out, and no path is past the project's root.
	Names *bool `json:"names"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Read) ToCanon() canon.Value {
	o := canon.Object{}
	o["kind"] = canon.String("read")
	o["glob"] = canon.String(x.Glob)
	if x.Names != nil {
		o["names"] = canon.Bool((*x.Names))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Read) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Read) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "kind", "glob", "names"); err != nil {
		return err
	}
	{
		m, ok := o["kind"]
		if !ok {
			return fault(p, "has no member kind")
		}
		if m != canon.String("read") {
			return fault(pointer(p, "kind"), "is not read")
		}
	}
	{
		m, ok := o["glob"]
		if !ok {
			return fault(p, "has no member glob")
		}
		s1, err := text(m, pointer(p, "glob"), 1, 1024, nil)
		if err != nil {
			return err
		}
		x.Glob = s1
	}
	{
		m, ok := o["names"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "names"))
			if err != nil {
				return err
			}
			s = t1
			x.Names = &s
		}
	}
	return nil
}

// Kind is one of the strings run, read lists.
type Kind string

const (
	// KindRun is "run".
	KindRun Kind = "run"
	// KindRead is "read".
	KindRead Kind = "read"
)

// Valid says whether Kind is one of the values.
func (e Kind) Valid() bool {
	switch e {
	case KindRun, KindRead:
		return true
	}
	return false
}

// LeftOut is of a read with names that matched more than paths holds: how many it left out, in how many folders.
type LeftOut struct {
	Paths   int `json:"paths"`
	Folders int `json:"folders"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x LeftOut) ToCanon() canon.Value {
	o := canon.Object{}
	o["paths"] = canon.Int(x.Paths)
	o["folders"] = canon.Int(x.Folders)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *LeftOut) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *LeftOut) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "paths", "folders"); err != nil {
		return err
	}
	{
		m, ok := o["paths"]
		if !ok {
			return fault(p, "has no member paths")
		}
		n1, err := whole(m, pointer(p, "paths"), 1, 9007199254740991)
		if err != nil {
			return err
		}
		x.Paths = n1
	}
	{
		m, ok := o["folders"]
		if !ok {
			return fault(p, "has no member folders")
		}
		n1, err := whole(m, pointer(p, "folders"), 1, 9007199254740991)
		if err != nil {
			return err
		}
		x.Folders = n1
	}
	return nil
}

// Result is a message or part of one of plugin contract 2.
type Result struct {
	Round  int    `json:"round"`
	Step   int    `json:"step"`
	Kind   Kind   `json:"kind"`
	Exit   *int   `json:"exit"`
	Stdout *Bytes `json:"stdout"`
	Stderr *Bytes `json:"stderr"`
	Cut    *bool  `json:"cut"`
	Files  []File `json:"files"`
	// Paths is of a read with names: the tracked files the glob matches, each now an empty file at its path.
	Paths []string `json:"paths"`
	// LeftOut is of a read with names that matched more than paths holds: how many it left out, in how many folders.
	LeftOut *LeftOut `json:"left_out"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Result) ToCanon() canon.Value {
	o := canon.Object{}
	o["round"] = canon.Int(x.Round)
	o["step"] = canon.Int(x.Step)
	o["kind"] = canon.String(x.Kind)
	if x.Exit != nil {
		o["exit"] = canon.Int((*x.Exit))
	}
	if x.Stdout != nil {
		o["stdout"] = (*x.Stdout).ToCanon()
	}
	if x.Stderr != nil {
		o["stderr"] = (*x.Stderr).ToCanon()
	}
	if x.Cut != nil {
		o["cut"] = canon.Bool((*x.Cut))
	}
	o["files"] = listOf(x.Files, func(x0 File) canon.Value { return x0.ToCanon() })
	if x.Paths != nil {
		o["paths"] = listOf(x.Paths, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.LeftOut != nil {
		o["left_out"] = (*x.LeftOut).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Result) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Result) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := needs(o, p, "kind", canon.String("run"), "exit", "stdout", "stderr", "cut"); err != nil {
		return err
	}
	{
		m, ok := o["round"]
		if !ok {
			return fault(p, "has no member round")
		}
		n1, err := whole(m, pointer(p, "round"), 0, 2)
		if err != nil {
			return err
		}
		x.Round = n1
	}
	{
		m, ok := o["step"]
		if !ok {
			return fault(p, "has no member step")
		}
		n1, err := whole(m, pointer(p, "step"), 0, 15)
		if err != nil {
			return err
		}
		x.Step = n1
	}
	{
		m, ok := o["kind"]
		if !ok {
			return fault(p, "has no member kind")
		}
		s1, err := text(m, pointer(p, "kind"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Kind(s1).Valid() {
			return fault(pointer(p, "kind"), "is not one of run, read")
		}
		x.Kind = Kind(s1)
	}
	{
		m, ok := o["exit"]
		if ok {
			var s int
			n1, err := whole(m, pointer(p, "exit"), -9007199254740991, 9007199254740991)
			if err != nil {
				return err
			}
			s = n1
			x.Exit = &s
		}
	}
	{
		m, ok := o["stdout"]
		if ok {
			var s Bytes
			if err := s.read(m, pointer(p, "stdout")); err != nil {
				return err
			}
			x.Stdout = &s
		}
	}
	{
		m, ok := o["stderr"]
		if ok {
			var s Bytes
			if err := s.read(m, pointer(p, "stderr")); err != nil {
				return err
			}
			x.Stderr = &s
		}
	}
	{
		m, ok := o["cut"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "cut"))
			if err != nil {
				return err
			}
			s = t1
			x.Cut = &s
		}
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 0, 256)
		if err != nil {
			return err
		}
		x.Files = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Files[i1].read(e1, index(pointer(p, "files"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["paths"]
		if ok {
			a1, err := array(m, pointer(p, "paths"), 0, 10000)
			if err != nil {
				return err
			}
			x.Paths = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "paths"), i1), 1, 4096, nil)
				if err != nil {
					return err
				}
				x.Paths[i1] = s2
			}
		}
	}
	{
		m, ok := o["left_out"]
		if ok {
			var s LeftOut
			if err := s.read(m, pointer(p, "left_out")); err != nil {
				return err
			}
			x.LeftOut = &s
		}
	}
	return nil
}

// Gathered is a message or part of one of plugin contract 2.
type Gathered struct {
	ToolVersion string   `json:"tool_version"`
	Scratch     *string  `json:"scratch"`
	Config      []Config `json:"config"`
	// ConfigPath is one of config[].path, the file the tool is told to load; the order of config means nothing. Sent only to a plugin that needs preset-files; absent: as without the feature. A value that is none of config[].path is refused.
	ConfigPath *string  `json:"config_path"`
	Have       []Result `json:"have"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Gathered) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	if x.Scratch != nil {
		o["scratch"] = canon.String((*x.Scratch))
	}
	o["config"] = listOf(x.Config, func(x0 Config) canon.Value { return x0.ToCanon() })
	if x.ConfigPath != nil {
		o["config_path"] = canon.String((*x.ConfigPath))
	}
	o["have"] = listOf(x.Have, func(x0 Result) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Gathered) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Gathered) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["scratch"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "scratch"), 0, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Scratch = &s
		}
	}
	{
		m, ok := o["config"]
		if !ok {
			return fault(p, "has no member config")
		}
		a1, err := array(m, pointer(p, "config"), 0, 64)
		if err != nil {
			return err
		}
		x.Config = make([]Config, len(a1))
		for i1, e1 := range a1 {
			if err := x.Config[i1].read(e1, index(pointer(p, "config"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["config_path"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "config_path"), 1, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.ConfigPath = &s
		}
	}
	{
		m, ok := o["have"]
		if !ok {
			return fault(p, "has no member have")
		}
		a1, err := array(m, pointer(p, "have"), 0, 48)
		if err != nil {
			return err
		}
		x.Have = make([]Result, len(a1))
		for i1, e1 := range a1 {
			if err := x.Have[i1].read(e1, index(pointer(p, "have"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// For is one of the strings config, run lists.
type For string

const (
	// ForConfig is "config".
	ForConfig For = "config"
	// ForRun is "run".
	ForRun For = "run"
)

// Valid says whether For is one of the values.
func (e For) Valid() bool {
	switch e {
	case ForConfig, ForRun:
		return true
	}
	return false
}

// PlanRequest is a message or part of one of plugin contract 2.
type PlanRequest struct {
	ToolVersion string   `json:"tool_version"`
	Scratch     *string  `json:"scratch"`
	Config      []Config `json:"config"`
	// ConfigPath is one of config[].path, the file the tool is told to load; the order of config means nothing. Sent only to a plugin that needs preset-files; absent: as without the feature. A value that is none of config[].path is refused.
	ConfigPath *string  `json:"config_path"`
	Have       []Result `json:"have"`
	For        For      `json:"for"`
	Target     Target   `json:"target"`
	Round      int      `json:"round"`
	Fixtures   []string `json:"fixtures"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PlanRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	if x.Scratch != nil {
		o["scratch"] = canon.String((*x.Scratch))
	}
	o["config"] = listOf(x.Config, func(x0 Config) canon.Value { return x0.ToCanon() })
	if x.ConfigPath != nil {
		o["config_path"] = canon.String((*x.ConfigPath))
	}
	o["have"] = listOf(x.Have, func(x0 Result) canon.Value { return x0.ToCanon() })
	o["for"] = canon.String(x.For)
	o["target"] = canon.String(x.Target)
	o["round"] = canon.Int(x.Round)
	if x.Fixtures != nil {
		o["fixtures"] = listOf(x.Fixtures, func(x0 string) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PlanRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PlanRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["scratch"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "scratch"), 0, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Scratch = &s
		}
	}
	{
		m, ok := o["config"]
		if !ok {
			return fault(p, "has no member config")
		}
		a1, err := array(m, pointer(p, "config"), 0, 64)
		if err != nil {
			return err
		}
		x.Config = make([]Config, len(a1))
		for i1, e1 := range a1 {
			if err := x.Config[i1].read(e1, index(pointer(p, "config"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["config_path"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "config_path"), 1, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.ConfigPath = &s
		}
	}
	{
		m, ok := o["have"]
		if !ok {
			return fault(p, "has no member have")
		}
		a1, err := array(m, pointer(p, "have"), 0, 48)
		if err != nil {
			return err
		}
		x.Have = make([]Result, len(a1))
		for i1, e1 := range a1 {
			if err := x.Have[i1].read(e1, index(pointer(p, "have"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["for"]
		if !ok {
			return fault(p, "has no member for")
		}
		s1, err := text(m, pointer(p, "for"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !For(s1).Valid() {
			return fault(pointer(p, "for"), "is not one of config, run")
		}
		x.For = For(s1)
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Target(s1).Valid() {
			return fault(pointer(p, "target"), "is not one of source, config, migration, container, workflow, iac, api-spec, prose, commit, telemetry-registry, dependency, package")
		}
		x.Target = Target(s1)
	}
	{
		m, ok := o["round"]
		if !ok {
			return fault(p, "has no member round")
		}
		n1, err := whole(m, pointer(p, "round"), 0, 2)
		if err != nil {
			return err
		}
		x.Round = n1
	}
	{
		m, ok := o["fixtures"]
		if ok {
			a1, err := array(m, pointer(p, "fixtures"), 0, 1024)
			if err != nil {
				return err
			}
			x.Fixtures = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "fixtures"), i1), 1, 4096, nil)
				if err != nil {
					return err
				}
				x.Fixtures[i1] = s2
			}
		}
	}
	return nil
}

// Step is one of Run, Read, by the alternative it holds; exactly one of its members is set.
type Step struct {
	// Run is set when the member is a Run.
	Run *Run
	// Read is set when the member is a Read.
	Read *Read
}

// ToCanon is the alternative that is set; with none set it is null, which no
// schema accepts.
func (x Step) ToCanon() canon.Value {
	switch {
	case x.Run != nil:
		return x.Run.ToCanon()
	case x.Read != nil:
		return x.Read.ToCanon()
	}
	return canon.Null{}
}

// FromCanon reads v into the alternative it is.
func (x *Step) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Step) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	m, ok := o["kind"]
	if !ok {
		return fault(p, "has no member kind")
	}
	switch m {
	case canon.String("run"):
		x.Run = new(Run)
		return x.Run.read(v, p)
	case canon.String("read"):
		x.Read = new(Read)
		return x.Read.read(v, p)
	}
	return fault(pointer(p, "kind"), "is not one of run, read")
}

// PlanResponse is a message or part of one of plugin contract 2.
type PlanResponse struct {
	Steps []Step `json:"steps"`
	// Independent is true: the run steps of this round don't depend on each other and don't look at each other's files, so they may run side by side; no two of them then place one path and none collects files. Left out: one after another.
	Independent *bool `json:"independent"`
	Final       bool  `json:"final"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PlanResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["steps"] = listOf(x.Steps, func(x0 Step) canon.Value { return x0.ToCanon() })
	if x.Independent != nil {
		o["independent"] = canon.Bool((*x.Independent))
	}
	o["final"] = canon.Bool(x.Final)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PlanResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PlanResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "steps", "independent", "final"); err != nil {
		return err
	}
	{
		m, ok := o["steps"]
		if !ok {
			return fault(p, "has no member steps")
		}
		a1, err := array(m, pointer(p, "steps"), 0, 16)
		if err != nil {
			return err
		}
		x.Steps = make([]Step, len(a1))
		for i1, e1 := range a1 {
			if err := x.Steps[i1].read(e1, index(pointer(p, "steps"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["independent"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "independent"))
			if err != nil {
				return err
			}
			s = t1
			x.Independent = &s
		}
	}
	{
		m, ok := o["final"]
		if !ok {
			return fault(p, "has no member final")
		}
		t1, err := truth(m, pointer(p, "final"))
		if err != nil {
			return err
		}
		x.Final = t1
	}
	return nil
}

// EntriesRequest is a message or part of one of plugin contract 2.
type EntriesRequest struct {
	ToolVersion string   `json:"tool_version"`
	Scratch     *string  `json:"scratch"`
	Config      []Config `json:"config"`
	// ConfigPath is one of config[].path, the file the tool is told to load; the order of config means nothing. Sent only to a plugin that needs preset-files; absent: as without the feature. A value that is none of config[].path is refused.
	ConfigPath *string  `json:"config_path"`
	Have       []Result `json:"have"`
	Target     Target   `json:"target"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x EntriesRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	if x.Scratch != nil {
		o["scratch"] = canon.String((*x.Scratch))
	}
	o["config"] = listOf(x.Config, func(x0 Config) canon.Value { return x0.ToCanon() })
	if x.ConfigPath != nil {
		o["config_path"] = canon.String((*x.ConfigPath))
	}
	o["have"] = listOf(x.Have, func(x0 Result) canon.Value { return x0.ToCanon() })
	o["target"] = canon.String(x.Target)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *EntriesRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *EntriesRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["scratch"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "scratch"), 0, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Scratch = &s
		}
	}
	{
		m, ok := o["config"]
		if !ok {
			return fault(p, "has no member config")
		}
		a1, err := array(m, pointer(p, "config"), 0, 64)
		if err != nil {
			return err
		}
		x.Config = make([]Config, len(a1))
		for i1, e1 := range a1 {
			if err := x.Config[i1].read(e1, index(pointer(p, "config"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["config_path"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "config_path"), 1, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.ConfigPath = &s
		}
	}
	{
		m, ok := o["have"]
		if !ok {
			return fault(p, "has no member have")
		}
		a1, err := array(m, pointer(p, "have"), 0, 48)
		if err != nil {
			return err
		}
		x.Have = make([]Result, len(a1))
		for i1, e1 := range a1 {
			if err := x.Have[i1].read(e1, index(pointer(p, "have"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Target(s1).Valid() {
			return fault(pointer(p, "target"), "is not one of source, config, migration, container, workflow, iac, api-spec, prose, commit, telemetry-registry, dependency, package")
		}
		x.Target = Target(s1)
	}
	return nil
}

// Except is a message or part of one of plugin contract 2.
type Except struct {
	// Files is the exception holds for these: path globs from the config's folder.
	Files []string `json:"files"`
	// Outside is the exception holds for every path but these: path globs from the config's folder.
	Outside  []string    `json:"outside"`
	On       *bool       `json:"on"`
	Severity *Severity   `json:"severity"`
	Value    canon.Value `json:"value"`
	Options  canon.Value `json:"options"`
	Partial  *bool       `json:"partial"`
	// At is the setting's own place in the config, as a person would look for it; with partial.
	At *string `json:"at"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Except) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Files != nil {
		o["files"] = listOf(x.Files, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.Outside != nil {
		o["outside"] = listOf(x.Outside, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.On != nil {
		o["on"] = canon.Bool((*x.On))
	}
	if x.Severity != nil {
		o["severity"] = canon.String((*x.Severity))
	}
	if x.Value != nil {
		o["value"] = x.Value
	}
	if x.Options != nil {
		o["options"] = x.Options
	}
	if x.Partial != nil {
		o["partial"] = canon.Bool((*x.Partial))
	}
	if x.At != nil {
		o["at"] = canon.String((*x.At))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Except) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Except) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "files", "outside", "on", "severity", "value", "options", "partial", "at"); err != nil {
		return err
	}
	{
		m, ok := o["files"]
		if ok {
			a1, err := array(m, pointer(p, "files"), 1, 1024)
			if err != nil {
				return err
			}
			x.Files = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "files"), i1), 1, 1024, nil)
				if err != nil {
					return err
				}
				x.Files[i1] = s2
			}
			if err := distinct(x.Files, pointer(p, "files")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["outside"]
		if ok {
			a1, err := array(m, pointer(p, "outside"), 1, 1024)
			if err != nil {
				return err
			}
			x.Outside = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "outside"), i1), 1, 1024, nil)
				if err != nil {
					return err
				}
				x.Outside[i1] = s2
			}
			if err := distinct(x.Outside, pointer(p, "outside")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["on"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "on"))
			if err != nil {
				return err
			}
			s = t1
			x.On = &s
		}
	}
	{
		m, ok := o["severity"]
		if ok {
			var s Severity
			s1, err := text(m, pointer(p, "severity"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Severity(s1).Valid() {
				return fault(pointer(p, "severity"), "is not one of error, warning, info")
			}
			s = Severity(s1)
			x.Severity = &s
		}
	}
	{
		m, ok := o["value"]
		if ok {
			x.Value = m
		}
	}
	{
		m, ok := o["options"]
		if ok {
			x.Options = m
		}
	}
	{
		m, ok := o["partial"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "partial"))
			if err != nil {
				return err
			}
			s = t1
			x.Partial = &s
		}
	}
	{
		m, ok := o["at"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "at"), 1, 1024, nil)
			if err != nil {
				return err
			}
			s = s1
			x.At = &s
		}
	}
	return nil
}

// Entry is a message or part of one of plugin contract 2.
type Entry struct {
	Key      string      `json:"key"`
	On       bool        `json:"on"`
	Severity *Severity   `json:"severity"`
	Value    canon.Value `json:"value"`
	Options  canon.Value `json:"options"`
	// Except is where the entry does not hold as the members above say. With the feature entry-except; a plugin without it does not send it, and a plugin with it sends it in every entry, [] where there is none. Each exception is judged by itself, and any that weakens counts, so their order hides nothing. A severity, value or options an exception leaves out is the entry's own; a plugin sends each that differs. A plugin that has more than 1024 exceptions, or globs in one, sends one partial in their place, never a cut list; after a result with left_out, its exceptions on the entry are partial. No glob starts with !. A path the tool does not look at at all is on: false. An exception says its files by files or by outside, exactly one of the two, and on. A setting the plugin cannot put in globs for certain, or one that spares only some findings of the rule, is sent with partial: true and at, and may then say neither: it is counted as not judged, never as held.
	Except []Except `json:"except"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Entry) ToCanon() canon.Value {
	o := canon.Object{}
	o["key"] = canon.String(x.Key)
	o["on"] = canon.Bool(x.On)
	if x.Severity != nil {
		o["severity"] = canon.String((*x.Severity))
	}
	if x.Value != nil {
		o["value"] = x.Value
	}
	if x.Options != nil {
		o["options"] = x.Options
	}
	if x.Except != nil {
		o["except"] = listOf(x.Except, func(x0 Except) canon.Value { return x0.ToCanon() })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Entry) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Entry) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "key", "on", "severity", "value", "options", "except"); err != nil {
		return err
	}
	{
		m, ok := o["key"]
		if !ok {
			return fault(p, "has no member key")
		}
		s1, err := text(m, pointer(p, "key"), 1, 512, nil)
		if err != nil {
			return err
		}
		x.Key = s1
	}
	{
		m, ok := o["on"]
		if !ok {
			return fault(p, "has no member on")
		}
		t1, err := truth(m, pointer(p, "on"))
		if err != nil {
			return err
		}
		x.On = t1
	}
	{
		m, ok := o["severity"]
		if ok {
			var s Severity
			s1, err := text(m, pointer(p, "severity"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Severity(s1).Valid() {
				return fault(pointer(p, "severity"), "is not one of error, warning, info")
			}
			s = Severity(s1)
			x.Severity = &s
		}
	}
	{
		m, ok := o["value"]
		if ok {
			x.Value = m
		}
	}
	{
		m, ok := o["options"]
		if ok {
			x.Options = m
		}
	}
	{
		m, ok := o["except"]
		if ok {
			a1, err := array(m, pointer(p, "except"), 0, 1024)
			if err != nil {
				return err
			}
			x.Except = make([]Except, len(a1))
			for i1, e1 := range a1 {
				if err := x.Except[i1].read(e1, index(pointer(p, "except"), i1)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// EntriesResponse is a message or part of one of plugin contract 2.
type EntriesResponse struct {
	Entries []Entry `json:"entries"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x EntriesResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["entries"] = listOf(x.Entries, func(x0 Entry) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *EntriesResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *EntriesResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "entries"); err != nil {
		return err
	}
	{
		m, ok := o["entries"]
		if !ok {
			return fault(p, "has no member entries")
		}
		a1, err := array(m, pointer(p, "entries"), 0, 100000)
		if err != nil {
			return err
		}
		x.Entries = make([]Entry, len(a1))
		for i1, e1 := range a1 {
			if err := x.Entries[i1].read(e1, index(pointer(p, "entries"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// FindingsRequest is a message or part of one of plugin contract 2.
type FindingsRequest struct {
	ToolVersion string   `json:"tool_version"`
	Scratch     *string  `json:"scratch"`
	Config      []Config `json:"config"`
	// ConfigPath is one of config[].path, the file the tool is told to load; the order of config means nothing. Sent only to a plugin that needs preset-files; absent: as without the feature. A value that is none of config[].path is refused.
	ConfigPath *string  `json:"config_path"`
	Have       []Result `json:"have"`
	Fixtures   []string `json:"fixtures"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x FindingsRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	if x.Scratch != nil {
		o["scratch"] = canon.String((*x.Scratch))
	}
	o["config"] = listOf(x.Config, func(x0 Config) canon.Value { return x0.ToCanon() })
	if x.ConfigPath != nil {
		o["config_path"] = canon.String((*x.ConfigPath))
	}
	o["have"] = listOf(x.Have, func(x0 Result) canon.Value { return x0.ToCanon() })
	o["fixtures"] = listOf(x.Fixtures, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *FindingsRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *FindingsRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["scratch"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "scratch"), 0, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Scratch = &s
		}
	}
	{
		m, ok := o["config"]
		if !ok {
			return fault(p, "has no member config")
		}
		a1, err := array(m, pointer(p, "config"), 0, 64)
		if err != nil {
			return err
		}
		x.Config = make([]Config, len(a1))
		for i1, e1 := range a1 {
			if err := x.Config[i1].read(e1, index(pointer(p, "config"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["config_path"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "config_path"), 1, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.ConfigPath = &s
		}
	}
	{
		m, ok := o["have"]
		if !ok {
			return fault(p, "has no member have")
		}
		a1, err := array(m, pointer(p, "have"), 0, 48)
		if err != nil {
			return err
		}
		x.Have = make([]Result, len(a1))
		for i1, e1 := range a1 {
			if err := x.Have[i1].read(e1, index(pointer(p, "have"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["fixtures"]
		if !ok {
			return fault(p, "has no member fixtures")
		}
		a1, err := array(m, pointer(p, "fixtures"), 0, 1024)
		if err != nil {
			return err
		}
		x.Fixtures = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "fixtures"), i1), 1, 4096, nil)
			if err != nil {
				return err
			}
			x.Fixtures[i1] = s2
		}
	}
	return nil
}

// Finding is a message or part of one of plugin contract 2.
type Finding struct {
	Key      string    `json:"key"`
	Message  string    `json:"message"`
	Path     *string   `json:"path"`
	Line     *int      `json:"line"`
	Column   *int      `json:"column"`
	Severity *Severity `json:"severity"`
	URL      *string   `json:"url"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Finding) ToCanon() canon.Value {
	o := canon.Object{}
	o["key"] = canon.String(x.Key)
	o["message"] = canon.String(x.Message)
	if x.Path != nil {
		o["path"] = canon.String((*x.Path))
	}
	if x.Line != nil {
		o["line"] = canon.Int((*x.Line))
	}
	if x.Column != nil {
		o["column"] = canon.Int((*x.Column))
	}
	if x.Severity != nil {
		o["severity"] = canon.String((*x.Severity))
	}
	if x.URL != nil {
		o["url"] = canon.String((*x.URL))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Finding) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Finding) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "key", "message", "path", "line", "column", "severity", "url"); err != nil {
		return err
	}
	{
		m, ok := o["key"]
		if !ok {
			return fault(p, "has no member key")
		}
		s1, err := text(m, pointer(p, "key"), 1, 512, nil)
		if err != nil {
			return err
		}
		x.Key = s1
	}
	{
		m, ok := o["message"]
		if !ok {
			return fault(p, "has no member message")
		}
		s1, err := text(m, pointer(p, "message"), 0, 8192, nil)
		if err != nil {
			return err
		}
		x.Message = s1
	}
	{
		m, ok := o["path"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Path = &s
		}
	}
	{
		m, ok := o["line"]
		if ok {
			var s int
			n1, err := whole(m, pointer(p, "line"), 1, 4294967295)
			if err != nil {
				return err
			}
			s = n1
			x.Line = &s
		}
	}
	{
		m, ok := o["column"]
		if ok {
			var s int
			n1, err := whole(m, pointer(p, "column"), 1, 4294967295)
			if err != nil {
				return err
			}
			s = n1
			x.Column = &s
		}
	}
	{
		m, ok := o["severity"]
		if ok {
			var s Severity
			s1, err := text(m, pointer(p, "severity"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Severity(s1).Valid() {
				return fault(pointer(p, "severity"), "is not one of error, warning, info")
			}
			s = Severity(s1)
			x.Severity = &s
		}
	}
	{
		m, ok := o["url"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "url"), 0, 2048, nil)
			if err != nil {
				return err
			}
			s = s1
			x.URL = &s
		}
	}
	return nil
}

// FindingsResponse is a message or part of one of plugin contract 2.
type FindingsResponse struct {
	Ran bool `json:"ran"`
	// Read is the fixtures the tool read, each spelled as in the request's fixtures; a path that was not asked is refused. With the feature files-read: every answer with ran true holds it, an empty list saying that the tool read none, and an answer with ran false does not. A plugin without the feature does not send it. A proof counts a side of a plugin with the feature only where it holds every fixture of the side. It holds each fixture the tool took in, judged or not. A supporting file the tool needs and does not judge (a go.mod beside a .go file) is named only from a closed list of file names in the plugin, those its tool reads by name, and only when the run ended well; any other file the plugin cannot show as read is not named, so an example with an ending the tool does not know never counts as clean.
	Read     []string  `json:"read"`
	Why      *string   `json:"why"`
	Findings []Finding `json:"findings"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x FindingsResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["ran"] = canon.Bool(x.Ran)
	if x.Read != nil {
		o["read"] = listOf(x.Read, func(x0 string) canon.Value { return canon.String(x0) })
	}
	if x.Why != nil {
		o["why"] = canon.String((*x.Why))
	}
	o["findings"] = listOf(x.Findings, func(x0 Finding) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *FindingsResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *FindingsResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "ran", "read", "why", "findings"); err != nil {
		return err
	}
	{
		m, ok := o["ran"]
		if !ok {
			return fault(p, "has no member ran")
		}
		t1, err := truth(m, pointer(p, "ran"))
		if err != nil {
			return err
		}
		x.Ran = t1
	}
	{
		m, ok := o["read"]
		if ok {
			a1, err := array(m, pointer(p, "read"), 0, 1024)
			if err != nil {
				return err
			}
			x.Read = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "read"), i1), 1, 4096, nil)
				if err != nil {
					return err
				}
				x.Read[i1] = s2
			}
			if err := distinct(x.Read, pointer(p, "read")); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["why"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "why"), 0, 2048, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Why = &s
		}
	}
	{
		m, ok := o["findings"]
		if !ok {
			return fault(p, "has no member findings")
		}
		a1, err := array(m, pointer(p, "findings"), 0, 100000)
		if err != nil {
			return err
		}
		x.Findings = make([]Finding, len(a1))
		for i1, e1 := range a1 {
			if err := x.Findings[i1].read(e1, index(pointer(p, "findings"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Aspect is one of the strings value, options lists.
type Aspect string

const (
	// AspectValue is "value".
	AspectValue Aspect = "value"
	// AspectOptions is "options".
	AspectOptions Aspect = "options"
)

// Valid says whether Aspect is one of the values.
func (e Aspect) Valid() bool {
	switch e {
	case AspectValue, AspectOptions:
		return true
	}
	return false
}

// Pair is a message or part of one of plugin contract 2.
type Pair struct {
	Key    string      `json:"key"`
	Aspect Aspect      `json:"aspect"`
	Preset canon.Value `json:"preset"`
	Found  canon.Value `json:"found"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Pair) ToCanon() canon.Value {
	o := canon.Object{}
	o["key"] = canon.String(x.Key)
	o["aspect"] = canon.String(x.Aspect)
	o["preset"] = x.Preset
	o["found"] = x.Found
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Pair) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Pair) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["key"]
		if !ok {
			return fault(p, "has no member key")
		}
		s1, err := text(m, pointer(p, "key"), 1, 512, nil)
		if err != nil {
			return err
		}
		x.Key = s1
	}
	{
		m, ok := o["aspect"]
		if !ok {
			return fault(p, "has no member aspect")
		}
		s1, err := text(m, pointer(p, "aspect"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Aspect(s1).Valid() {
			return fault(pointer(p, "aspect"), "is not one of value, options")
		}
		x.Aspect = Aspect(s1)
	}
	{
		m, ok := o["preset"]
		if !ok {
			return fault(p, "has no member preset")
		}
		x.Preset = m
	}
	{
		m, ok := o["found"]
		if !ok {
			return fault(p, "has no member found")
		}
		x.Found = m
	}
	return nil
}

// RankRequest is a message or part of one of plugin contract 2.
type RankRequest struct {
	ToolVersion string `json:"tool_version"`
	Pairs       []Pair `json:"pairs"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x RankRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	o["pairs"] = listOf(x.Pairs, func(x0 Pair) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *RankRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *RankRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["pairs"]
		if !ok {
			return fault(p, "has no member pairs")
		}
		a1, err := array(m, pointer(p, "pairs"), 1, 10000)
		if err != nil {
			return err
		}
		x.Pairs = make([]Pair, len(a1))
		for i1, e1 := range a1 {
			if err := x.Pairs[i1].read(e1, index(pointer(p, "pairs"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Word is one of the strings tighter, weaker, same, unknown lists.
type Word string

const (
	// WordTighter is "tighter".
	WordTighter Word = "tighter"
	// WordWeaker is "weaker".
	WordWeaker Word = "weaker"
	// WordSame is "same".
	WordSame Word = "same"
	// WordUnknown is "unknown".
	WordUnknown Word = "unknown"
)

// Valid says whether Word is one of the values.
func (e Word) Valid() bool {
	switch e {
	case WordTighter, WordWeaker, WordSame, WordUnknown:
		return true
	}
	return false
}

// RankResponse is a message or part of one of plugin contract 2.
type RankResponse struct {
	Words []Word `json:"words"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x RankResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["words"] = listOf(x.Words, func(x0 Word) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *RankResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *RankResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "words"); err != nil {
		return err
	}
	{
		m, ok := o["words"]
		if !ok {
			return fault(p, "has no member words")
		}
		a1, err := array(m, pointer(p, "words"), 0, 10000)
		if err != nil {
			return err
		}
		x.Words = make([]Word, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "words"), i1), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Word(s2).Valid() {
				return fault(index(pointer(p, "words"), i1), "is not one of tighter, weaker, same, unknown")
			}
			x.Words[i1] = Word(s2)
		}
	}
	return nil
}

// PresetEntry is a message or part of one of plugin contract 2.
type PresetEntry struct {
	Key      string    `json:"key"`
	Target   Target    `json:"target"`
	Severity *Severity `json:"severity"`
	// Off is the entry is switched off and has no severity; sent only to a plugin whose manifest needs off-entries.
	Off     *bool       `json:"off"`
	Value   canon.Value `json:"value"`
	Options canon.Value `json:"options"`
	Trial   bool        `json:"trial"`
	Rules   []string    `json:"rules"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PresetEntry) ToCanon() canon.Value {
	o := canon.Object{}
	o["key"] = canon.String(x.Key)
	o["target"] = canon.String(x.Target)
	if x.Severity != nil {
		o["severity"] = canon.String((*x.Severity))
	}
	if x.Off != nil {
		o["off"] = canon.Bool((*x.Off))
	}
	if x.Value != nil {
		o["value"] = x.Value
	}
	if x.Options != nil {
		o["options"] = x.Options
	}
	o["trial"] = canon.Bool(x.Trial)
	o["rules"] = listOf(x.Rules, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PresetEntry) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PresetEntry) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["key"]
		if !ok {
			return fault(p, "has no member key")
		}
		s1, err := text(m, pointer(p, "key"), 1, 512, nil)
		if err != nil {
			return err
		}
		x.Key = s1
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Target(s1).Valid() {
			return fault(pointer(p, "target"), "is not one of source, config, migration, container, workflow, iac, api-spec, prose, commit, telemetry-registry, dependency, package")
		}
		x.Target = Target(s1)
	}
	{
		m, ok := o["severity"]
		if ok {
			var s Severity
			s1, err := text(m, pointer(p, "severity"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Severity(s1).Valid() {
				return fault(pointer(p, "severity"), "is not one of error, warning, info")
			}
			s = Severity(s1)
			x.Severity = &s
		}
	}
	{
		m, ok := o["off"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "off"))
			if err != nil {
				return err
			}
			s = t1
			x.Off = &s
		}
	}
	{
		m, ok := o["value"]
		if ok {
			x.Value = m
		}
	}
	{
		m, ok := o["options"]
		if ok {
			x.Options = m
		}
	}
	{
		m, ok := o["trial"]
		if !ok {
			return fault(p, "has no member trial")
		}
		t1, err := truth(m, pointer(p, "trial"))
		if err != nil {
			return err
		}
		x.Trial = t1
	}
	{
		m, ok := o["rules"]
		if !ok {
			return fault(p, "has no member rules")
		}
		a1, err := array(m, pointer(p, "rules"), 1, 4096)
		if err != nil {
			return err
		}
		x.Rules = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "rules"), i1), 0, 128, nil)
			if err != nil {
				return err
			}
			x.Rules[i1] = s2
		}
	}
	return nil
}

// PresetRequest is a message or part of one of plugin contract 2.
type PresetRequest struct {
	ToolVersion string        `json:"tool_version"`
	Mark        *string       `json:"mark"`
	Inputs      []File        `json:"inputs"`
	Entries     []PresetEntry `json:"entries"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PresetRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	if x.Mark != nil {
		o["mark"] = canon.String((*x.Mark))
	}
	o["inputs"] = listOf(x.Inputs, func(x0 File) canon.Value { return x0.ToCanon() })
	o["entries"] = listOf(x.Entries, func(x0 PresetEntry) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PresetRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PresetRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["mark"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "mark"), 0, 256, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Mark = &s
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
		x.Inputs = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Inputs[i1].read(e1, index(pointer(p, "inputs"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["entries"]
		if !ok {
			return fault(p, "has no member entries")
		}
		a1, err := array(m, pointer(p, "entries"), 0, 100000)
		if err != nil {
			return err
		}
		x.Entries = make([]PresetEntry, len(a1))
		for i1, e1 := range a1 {
			if err := x.Entries[i1].read(e1, index(pointer(p, "entries"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// PresetFile is a message or part of one of plugin contract 2.
type PresetFile struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PresetFile) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	o["text"] = canon.String(x.Text)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PresetFile) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PresetFile) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "text"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["text"]
		if !ok {
			return fault(p, "has no member text")
		}
		s1, err := text(m, pointer(p, "text"), 0, -1, nil)
		if err != nil {
			return err
		}
		x.Text = s1
	}
	return nil
}

// PresetResponse is a message or part of one of plugin contract 2.
type PresetResponse struct {
	Files []PresetFile `json:"files"`
	Notes []string     `json:"notes"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x PresetResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["files"] = listOf(x.Files, func(x0 PresetFile) canon.Value { return x0.ToCanon() })
	if x.Notes != nil {
		o["notes"] = listOf(x.Notes, func(x0 string) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *PresetResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *PresetResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "files", "notes"); err != nil {
		return err
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 1, 10000)
		if err != nil {
			return err
		}
		x.Files = make([]PresetFile, len(a1))
		for i1, e1 := range a1 {
			if err := x.Files[i1].read(e1, index(pointer(p, "files"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["notes"]
		if ok {
			a1, err := array(m, pointer(p, "notes"), 0, 100)
			if err != nil {
				return err
			}
			x.Notes = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "notes"), i1), 0, 1024, nil)
				if err != nil {
					return err
				}
				x.Notes[i1] = s2
			}
		}
	}
	return nil
}

// Code is one of the strings unsupported, unreadable, refused, bug lists.
type Code string

const (
	// CodeUnsupported is "unsupported".
	CodeUnsupported Code = "unsupported"
	// CodeUnreadable is "unreadable".
	CodeUnreadable Code = "unreadable"
	// CodeRefused is "refused".
	CodeRefused Code = "refused"
	// CodeBug is "bug".
	CodeBug Code = "bug"
)

// Valid says whether Code is one of the values.
func (e Code) Valid() bool {
	switch e {
	case CodeUnsupported, CodeUnreadable, CodeRefused, CodeBug:
		return true
	}
	return false
}

// Refusal is a message or part of one of plugin contract 2.
type Refusal struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Refusal) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	o["message"] = canon.String(x.Message)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Refusal) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Refusal) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "message"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 0, 1024, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["message"]
		if !ok {
			return fault(p, "has no member message")
		}
		s1, err := text(m, pointer(p, "message"), 1, 2048, nil)
		if err != nil {
			return err
		}
		x.Message = s1
	}
	return nil
}

// Error is a message or part of one of plugin contract 2.
type Error struct {
	Code    Code    `json:"code"`
	Message string  `json:"message"`
	Path    *string `json:"path"`
	// Refusals is every refusal of a preset, the first one met first, then the rest sorted by path, then message, as text (/entries/10 before /entries/2); only with code refused, of the preset op, to an engine that has the feature refusal-list. message and path are those of the first item. Past 100 the last message says how many are not listed.
	Refusals []Refusal `json:"refusals"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Error) ToCanon() canon.Value {
	o := canon.Object{}
	o["code"] = canon.String(x.Code)
	o["message"] = canon.String(x.Message)
	if x.Path != nil {
		o["path"] = canon.String((*x.Path))
	}
	if x.Refusals != nil {
		o["refusals"] = listOf(x.Refusals, func(x0 Refusal) canon.Value { return x0.ToCanon() })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Error) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Error) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "code", "message", "path", "refusals"); err != nil {
		return err
	}
	{
		m, ok := o["code"]
		if !ok {
			return fault(p, "has no member code")
		}
		s1, err := text(m, pointer(p, "code"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Code(s1).Valid() {
			return fault(pointer(p, "code"), "is not one of unsupported, unreadable, refused, bug")
		}
		x.Code = Code(s1)
	}
	{
		m, ok := o["message"]
		if !ok {
			return fault(p, "has no member message")
		}
		s1, err := text(m, pointer(p, "message"), 1, 2048, nil)
		if err != nil {
			return err
		}
		x.Message = s1
	}
	{
		m, ok := o["path"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "path"), 0, 1024, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Path = &s
		}
	}
	{
		m, ok := o["refusals"]
		if ok {
			a1, err := array(m, pointer(p, "refusals"), 0, 100)
			if err != nil {
				return err
			}
			x.Refusals = make([]Refusal, len(a1))
			for i1, e1 := range a1 {
				if err := x.Refusals[i1].read(e1, index(pointer(p, "refusals"), i1)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Op is one of the strings plan, entries, findings, rank, preset, merge, build, compare, report, comments lists.
type Op string

const (
	// OpPlan is "plan".
	OpPlan Op = "plan"
	// OpEntries is "entries".
	OpEntries Op = "entries"
	// OpFindings is "findings".
	OpFindings Op = "findings"
	// OpRank is "rank".
	OpRank Op = "rank"
	// OpPreset is "preset".
	OpPreset Op = "preset"
	// OpMerge is "merge".
	OpMerge Op = "merge"
	// OpBuild is "build".
	OpBuild Op = "build"
	// OpCompare is "compare".
	OpCompare Op = "compare"
	// OpReport is "report".
	OpReport Op = "report"
	// OpComments is "comments".
	OpComments Op = "comments"
)

// Valid says whether Op is one of the values.
func (e Op) Valid() bool {
	switch e {
	case OpPlan, OpEntries, OpFindings, OpRank, OpPreset, OpMerge, OpBuild, OpCompare, OpReport, OpComments:
		return true
	}
	return false
}

// Request is a message or part of one of plugin contract 2.
type Request struct {
	Features []string     `json:"features"`
	Op       Op           `json:"op"`
	Body     canon.Object `json:"body"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Request) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = canon.Int(3)
	o["features"] = listOf(x.Features, func(x0 string) canon.Value { return canon.String(x0) })
	o["op"] = canon.String(x.Op)
	o["body"] = x.Body
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Request) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Request) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["contract"]
		if !ok {
			return fault(p, "has no member contract")
		}
		if m != canon.Int(3) {
			return fault(pointer(p, "contract"), "is not 3")
		}
	}
	{
		m, ok := o["features"]
		if !ok {
			return fault(p, "has no member features")
		}
		a1, err := array(m, pointer(p, "features"), 0, 4096)
		if err != nil {
			return err
		}
		x.Features = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "features"), i1), 0, -1, nil)
			if err != nil {
				return err
			}
			x.Features[i1] = s2
		}
	}
	{
		m, ok := o["op"]
		if !ok {
			return fault(p, "has no member op")
		}
		s1, err := text(m, pointer(p, "op"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Op(s1).Valid() {
			return fault(pointer(p, "op"), "is not one of plan, entries, findings, rank, preset, merge, build, compare, report, comments")
		}
		x.Op = Op(s1)
	}
	{
		m, ok := o["body"]
		if !ok {
			return fault(p, "has no member body")
		}
		o1, err := object(m, pointer(p, "body"))
		if err != nil {
			return err
		}
		x.Body = o1
	}
	return nil
}

// Response is a message or part of one of plugin contract 2.
type Response struct {
	Ok    canon.Object `json:"ok"`
	Error *Error       `json:"error"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Response) ToCanon() canon.Value {
	o := canon.Object{}
	if x.Ok != nil {
		o["ok"] = x.Ok
	}
	if x.Error != nil {
		o["error"] = (*x.Error).ToCanon()
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Response) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Response) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "ok", "error"); err != nil {
		return err
	}
	if err := exactlyOne(o, p, "ok", "error"); err != nil {
		return err
	}
	{
		m, ok := o["ok"]
		if ok {
			o1, err := object(m, pointer(p, "ok"))
			if err != nil {
				return err
			}
			x.Ok = o1
		}
	}
	{
		m, ok := o["error"]
		if ok {
			var s Error
			if err := s.read(m, pointer(p, "error")); err != nil {
				return err
			}
			x.Error = &s
		}
	}
	return nil
}

// MergeRequest is a message or part of one of plugin contract 2.
type MergeRequest struct {
	ToolVersion string `json:"tool_version"`
	// Preset is the preset as shipped, the files of place; empty for a tool that extends, whose placed file holds the entries alone.
	Preset []File `json:"preset"`
	// Project is the project's own file, sent at the path of the manifest's merge.file (the place file it merges into), not at the path of merge.project; absent or empty, the merge uses an empty one.
	Project []File `json:"project"`
	// Entries is entries the project's own values complete, written into the merged file as preset writes one; one the plugin cannot write is refused with code refused and the entry's path.
	Entries []PresetEntry `json:"entries"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x MergeRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	o["preset"] = listOf(x.Preset, func(x0 File) canon.Value { return x0.ToCanon() })
	if x.Project != nil {
		o["project"] = listOf(x.Project, func(x0 File) canon.Value { return x0.ToCanon() })
	}
	if x.Entries != nil {
		o["entries"] = listOf(x.Entries, func(x0 PresetEntry) canon.Value { return x0.ToCanon() })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *MergeRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *MergeRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["preset"]
		if !ok {
			return fault(p, "has no member preset")
		}
		a1, err := array(m, pointer(p, "preset"), 0, 16)
		if err != nil {
			return err
		}
		x.Preset = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Preset[i1].read(e1, index(pointer(p, "preset"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["project"]
		if ok {
			a1, err := array(m, pointer(p, "project"), 0, 16)
			if err != nil {
				return err
			}
			x.Project = make([]File, len(a1))
			for i1, e1 := range a1 {
				if err := x.Project[i1].read(e1, index(pointer(p, "project"), i1)); err != nil {
					return err
				}
			}
		}
	}
	{
		m, ok := o["entries"]
		if ok {
			a1, err := array(m, pointer(p, "entries"), 0, 100000)
			if err != nil {
				return err
			}
			x.Entries = make([]PresetEntry, len(a1))
			for i1, e1 := range a1 {
				if err := x.Entries[i1].read(e1, index(pointer(p, "entries"), i1)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// MergedFile is a message or part of one of plugin contract 2.
type MergedFile struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x MergedFile) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	o["text"] = canon.String(x.Text)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *MergedFile) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *MergedFile) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "text"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["text"]
		if !ok {
			return fault(p, "has no member text")
		}
		s1, err := text(m, pointer(p, "text"), 0, -1, nil)
		if err != nil {
			return err
		}
		x.Text = s1
	}
	return nil
}

// MergeResponse is a message or part of one of plugin contract 2.
type MergeResponse struct {
	// Merged is false: the plugin has nothing to merge, and says so.
	Merged bool         `json:"merged"`
	Files  []MergedFile `json:"files"`
	// Notes is what the person reads of the merge; a value of the project's file that weakens a rule is named here.
	Notes []string `json:"notes"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x MergeResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["merged"] = canon.Bool(x.Merged)
	if x.Files != nil {
		o["files"] = listOf(x.Files, func(x0 MergedFile) canon.Value { return x0.ToCanon() })
	}
	if x.Notes != nil {
		o["notes"] = listOf(x.Notes, func(x0 string) canon.Value { return canon.String(x0) })
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *MergeResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *MergeResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "merged", "files", "notes"); err != nil {
		return err
	}
	if err := needs(o, p, "merged", canon.Bool(true), "files"); err != nil {
		return err
	}
	{
		m, ok := o["merged"]
		if !ok {
			return fault(p, "has no member merged")
		}
		t1, err := truth(m, pointer(p, "merged"))
		if err != nil {
			return err
		}
		x.Merged = t1
	}
	{
		m, ok := o["files"]
		if ok {
			a1, err := array(m, pointer(p, "files"), 1, 16)
			if err != nil {
				return err
			}
			x.Files = make([]MergedFile, len(a1))
			for i1, e1 := range a1 {
				if err := x.Files[i1].read(e1, index(pointer(p, "files"), i1)); err != nil {
					return err
				}
			}
		}
	}
	{
		m, ok := o["notes"]
		if ok {
			a1, err := array(m, pointer(p, "notes"), 0, 100)
			if err != nil {
				return err
			}
			x.Notes = make([]string, len(a1))
			for i1, e1 := range a1 {
				s2, err := text(e1, index(pointer(p, "notes"), i1), 0, 1024, nil)
				if err != nil {
					return err
				}
				x.Notes[i1] = s2
			}
		}
	}
	return nil
}

// BuildEntry is a message or part of one of plugin contract 2.
type BuildEntry struct {
	Key      string    `json:"key"`
	Target   Target    `json:"target"`
	Severity *Severity `json:"severity"`
	// Off is the entry is switched off and has no severity; sent only to a plugin whose manifest needs off-entries.
	Off     *bool       `json:"off"`
	Value   canon.Value `json:"value"`
	Options canon.Value `json:"options"`
	Trial   bool        `json:"trial"`
	Rules   []string    `json:"rules"`
	// Files is the globs, from the repository's root, of the files the entry's rules hold in.
	Files []string `json:"files"`
	// Exempt is the globs, from the repository's root, of the files left out of them.
	Exempt []string `json:"exempt"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x BuildEntry) ToCanon() canon.Value {
	o := canon.Object{}
	o["key"] = canon.String(x.Key)
	o["target"] = canon.String(x.Target)
	if x.Severity != nil {
		o["severity"] = canon.String((*x.Severity))
	}
	if x.Off != nil {
		o["off"] = canon.Bool((*x.Off))
	}
	if x.Value != nil {
		o["value"] = x.Value
	}
	if x.Options != nil {
		o["options"] = x.Options
	}
	o["trial"] = canon.Bool(x.Trial)
	o["rules"] = listOf(x.Rules, func(x0 string) canon.Value { return canon.String(x0) })
	o["files"] = listOf(x.Files, func(x0 string) canon.Value { return canon.String(x0) })
	o["exempt"] = listOf(x.Exempt, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *BuildEntry) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *BuildEntry) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["key"]
		if !ok {
			return fault(p, "has no member key")
		}
		s1, err := text(m, pointer(p, "key"), 1, 512, nil)
		if err != nil {
			return err
		}
		x.Key = s1
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Target(s1).Valid() {
			return fault(pointer(p, "target"), "is not one of source, config, migration, container, workflow, iac, api-spec, prose, commit, telemetry-registry, dependency, package")
		}
		x.Target = Target(s1)
	}
	{
		m, ok := o["severity"]
		if ok {
			var s Severity
			s1, err := text(m, pointer(p, "severity"), 0, -1, nil)
			if err != nil {
				return err
			}
			if !Severity(s1).Valid() {
				return fault(pointer(p, "severity"), "is not one of error, warning, info")
			}
			s = Severity(s1)
			x.Severity = &s
		}
	}
	{
		m, ok := o["off"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "off"))
			if err != nil {
				return err
			}
			s = t1
			x.Off = &s
		}
	}
	{
		m, ok := o["value"]
		if ok {
			x.Value = m
		}
	}
	{
		m, ok := o["options"]
		if ok {
			x.Options = m
		}
	}
	{
		m, ok := o["trial"]
		if !ok {
			return fault(p, "has no member trial")
		}
		t1, err := truth(m, pointer(p, "trial"))
		if err != nil {
			return err
		}
		x.Trial = t1
	}
	{
		m, ok := o["rules"]
		if !ok {
			return fault(p, "has no member rules")
		}
		a1, err := array(m, pointer(p, "rules"), 1, 4096)
		if err != nil {
			return err
		}
		x.Rules = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "rules"), i1), 0, 128, nil)
			if err != nil {
				return err
			}
			x.Rules[i1] = s2
		}
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 0, 4096)
		if err != nil {
			return err
		}
		x.Files = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "files"), i1), 1, 4096, nil)
			if err != nil {
				return err
			}
			x.Files[i1] = s2
		}
	}
	{
		m, ok := o["exempt"]
		if !ok {
			return fault(p, "has no member exempt")
		}
		a1, err := array(m, pointer(p, "exempt"), 0, 4096)
		if err != nil {
			return err
		}
		x.Exempt = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "exempt"), i1), 1, 4096, nil)
			if err != nil {
				return err
			}
			x.Exempt[i1] = s2
		}
	}
	return nil
}

// BuildPackage is a message or part of one of plugin contract 2.
type BuildPackage struct {
	// Folder is from the repository's root; empty is the root.
	Folder string `json:"folder"`
	// Tags is the package's value of every dimension the rulebook declares.
	Tags    []string     `json:"tags"`
	Entries []BuildEntry `json:"entries"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x BuildPackage) ToCanon() canon.Value {
	o := canon.Object{}
	o["folder"] = canon.String(x.Folder)
	o["tags"] = listOf(x.Tags, func(x0 string) canon.Value { return canon.String(x0) })
	o["entries"] = listOf(x.Entries, func(x0 BuildEntry) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *BuildPackage) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *BuildPackage) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "folder", "tags", "entries"); err != nil {
		return err
	}
	{
		m, ok := o["folder"]
		if !ok {
			return fault(p, "has no member folder")
		}
		s1, err := text(m, pointer(p, "folder"), 0, 4096, nil)
		if err != nil {
			return err
		}
		x.Folder = s1
	}
	{
		m, ok := o["tags"]
		if !ok {
			return fault(p, "has no member tags")
		}
		a1, err := array(m, pointer(p, "tags"), 0, 1024)
		if err != nil {
			return err
		}
		x.Tags = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "tags"), i1), 1, 128, nil)
			if err != nil {
				return err
			}
			x.Tags[i1] = s2
		}
	}
	{
		m, ok := o["entries"]
		if !ok {
			return fault(p, "has no member entries")
		}
		a1, err := array(m, pointer(p, "entries"), 0, 100000)
		if err != nil {
			return err
		}
		x.Entries = make([]BuildEntry, len(a1))
		for i1, e1 := range a1 {
			if err := x.Entries[i1].read(e1, index(pointer(p, "entries"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// RuleLeftOut is a message or part of one of plugin contract 2.
type RuleLeftOut struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
	// Until is the day it ends, 2027-03-01; empty means none. gragas sends no line that has ended.
	Until string `json:"until"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x RuleLeftOut) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = canon.String(x.Rule)
	o["folders"] = listOf(x.Folders, func(x0 string) canon.Value { return canon.String(x0) })
	o["until"] = canon.String(x.Until)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *RuleLeftOut) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *RuleLeftOut) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "rule", "folders", "until"); err != nil {
		return err
	}
	{
		m, ok := o["rule"]
		if !ok {
			return fault(p, "has no member rule")
		}
		s1, err := text(m, pointer(p, "rule"), 1, 128, nil)
		if err != nil {
			return err
		}
		x.Rule = s1
	}
	{
		m, ok := o["folders"]
		if !ok {
			return fault(p, "has no member folders")
		}
		a1, err := array(m, pointer(p, "folders"), 0, 10000)
		if err != nil {
			return err
		}
		x.Folders = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "folders"), i1), 0, 4096, nil)
			if err != nil {
				return err
			}
			x.Folders[i1] = s2
		}
	}
	{
		m, ok := o["until"]
		if !ok {
			return fault(p, "has no member until")
		}
		s1, err := text(m, pointer(p, "until"), 0, 10, nil)
		if err != nil {
			return err
		}
		x.Until = s1
	}
	return nil
}

// LevelWord is one of the strings report, warn lists.
type LevelWord string

const (
	// LevelWordReport is "report".
	LevelWordReport LevelWord = "report"
	// LevelWordWarn is "warn".
	LevelWordWarn LevelWord = "warn"
)

// Valid says whether LevelWord is one of the values.
func (e LevelWord) Valid() bool {
	switch e {
	case LevelWordReport, LevelWordWarn:
		return true
	}
	return false
}

// RuleLevel is a message or part of one of plugin contract 2.
type RuleLevel struct {
	Rule    string    `json:"rule"`
	Level   LevelWord `json:"level"`
	Folders []string  `json:"folders"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x RuleLevel) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = canon.String(x.Rule)
	o["level"] = canon.String(x.Level)
	o["folders"] = listOf(x.Folders, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *RuleLevel) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *RuleLevel) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "rule", "level", "folders"); err != nil {
		return err
	}
	{
		m, ok := o["rule"]
		if !ok {
			return fault(p, "has no member rule")
		}
		s1, err := text(m, pointer(p, "rule"), 1, 128, nil)
		if err != nil {
			return err
		}
		x.Rule = s1
	}
	{
		m, ok := o["level"]
		if !ok {
			return fault(p, "has no member level")
		}
		s1, err := text(m, pointer(p, "level"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !LevelWord(s1).Valid() {
			return fault(pointer(p, "level"), "is not one of report, warn")
		}
		x.Level = LevelWord(s1)
	}
	{
		m, ok := o["folders"]
		if !ok {
			return fault(p, "has no member folders")
		}
		a1, err := array(m, pointer(p, "folders"), 0, 10000)
		if err != nil {
			return err
		}
		x.Folders = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "folders"), i1), 0, 4096, nil)
			if err != nil {
				return err
			}
			x.Folders[i1] = s2
		}
	}
	return nil
}

// RuleChange is a message or part of one of plugin contract 2.
type RuleChange struct {
	Rule    string      `json:"rule"`
	Key     string      `json:"key"`
	Target  Target      `json:"target"`
	Value   canon.Value `json:"value"`
	Folders []string    `json:"folders"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x RuleChange) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = canon.String(x.Rule)
	o["key"] = canon.String(x.Key)
	o["target"] = canon.String(x.Target)
	o["value"] = x.Value
	o["folders"] = listOf(x.Folders, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *RuleChange) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *RuleChange) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "rule", "key", "target", "value", "folders"); err != nil {
		return err
	}
	{
		m, ok := o["rule"]
		if !ok {
			return fault(p, "has no member rule")
		}
		s1, err := text(m, pointer(p, "rule"), 1, 128, nil)
		if err != nil {
			return err
		}
		x.Rule = s1
	}
	{
		m, ok := o["key"]
		if !ok {
			return fault(p, "has no member key")
		}
		s1, err := text(m, pointer(p, "key"), 1, 512, nil)
		if err != nil {
			return err
		}
		x.Key = s1
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Target(s1).Valid() {
			return fault(pointer(p, "target"), "is not one of source, config, migration, container, workflow, iac, api-spec, prose, commit, telemetry-registry, dependency, package")
		}
		x.Target = Target(s1)
	}
	{
		m, ok := o["value"]
		if !ok {
			return fault(p, "has no member value")
		}
		x.Value = m
	}
	{
		m, ok := o["folders"]
		if !ok {
			return fault(p, "has no member folders")
		}
		a1, err := array(m, pointer(p, "folders"), 0, 10000)
		if err != nil {
			return err
		}
		x.Folders = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "folders"), i1), 0, 4096, nil)
			if err != nil {
				return err
			}
			x.Folders[i1] = s2
		}
	}
	return nil
}

// VersionFrom is one of the strings installed, manifest lists.
type VersionFrom string

const (
	// VersionFromInstalled is "installed".
	VersionFromInstalled VersionFrom = "installed"
	// VersionFromManifest is "manifest".
	VersionFromManifest VersionFrom = "manifest"
)

// Valid says whether VersionFrom is one of the values.
func (e VersionFrom) Valid() bool {
	switch e {
	case VersionFromInstalled, VersionFromManifest:
		return true
	}
	return false
}

// BuildRequest is a message or part of one of plugin contract 2.
type BuildRequest struct {
	ToolVersion string `json:"tool_version"`
	// VersionFrom is installed: the version locate read; manifest: the lowest the plugin serves.
	VersionFrom VersionFrom `json:"version_from"`
	Mark        *string     `json:"mark"`
	Inputs      []File      `json:"inputs"`
	// Places is the names a project fills in once, each with what it filled in.
	Places   canon.Object   `json:"places"`
	Packages []BuildPackage `json:"packages"`
	// Own is the project's own linter files as they are now.
	Own     []File        `json:"own"`
	LeftOut []RuleLeftOut `json:"left_out"`
	Level   []RuleLevel   `json:"level"`
	Changed []RuleChange  `json:"changed"`
	// Shown is values that wait for a person: they stand in the shown files and in no built file.
	Shown []RuleChange `json:"shown"`
	// StandsAt is where gragas will place a built file, for that file's relative paths; empty: where it is built.
	StandsAt *string `json:"stands_at"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x BuildRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	o["version_from"] = canon.String(x.VersionFrom)
	if x.Mark != nil {
		o["mark"] = canon.String((*x.Mark))
	}
	o["inputs"] = listOf(x.Inputs, func(x0 File) canon.Value { return x0.ToCanon() })
	o["places"] = x.Places
	o["packages"] = listOf(x.Packages, func(x0 BuildPackage) canon.Value { return x0.ToCanon() })
	o["own"] = listOf(x.Own, func(x0 File) canon.Value { return x0.ToCanon() })
	o["left_out"] = listOf(x.LeftOut, func(x0 RuleLeftOut) canon.Value { return x0.ToCanon() })
	o["level"] = listOf(x.Level, func(x0 RuleLevel) canon.Value { return x0.ToCanon() })
	o["changed"] = listOf(x.Changed, func(x0 RuleChange) canon.Value { return x0.ToCanon() })
	o["shown"] = listOf(x.Shown, func(x0 RuleChange) canon.Value { return x0.ToCanon() })
	if x.StandsAt != nil {
		o["stands_at"] = canon.String((*x.StandsAt))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *BuildRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *BuildRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["version_from"]
		if !ok {
			return fault(p, "has no member version_from")
		}
		s1, err := text(m, pointer(p, "version_from"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !VersionFrom(s1).Valid() {
			return fault(pointer(p, "version_from"), "is not one of installed, manifest")
		}
		x.VersionFrom = VersionFrom(s1)
	}
	{
		m, ok := o["mark"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "mark"), 0, 256, nil)
			if err != nil {
				return err
			}
			s = s1
			x.Mark = &s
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
		x.Inputs = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Inputs[i1].read(e1, index(pointer(p, "inputs"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["places"]
		if !ok {
			return fault(p, "has no member places")
		}
		o1, err := object(m, pointer(p, "places"))
		if err != nil {
			return err
		}
		x.Places = o1
	}
	{
		m, ok := o["packages"]
		if !ok {
			return fault(p, "has no member packages")
		}
		a1, err := array(m, pointer(p, "packages"), 0, 10000)
		if err != nil {
			return err
		}
		x.Packages = make([]BuildPackage, len(a1))
		for i1, e1 := range a1 {
			if err := x.Packages[i1].read(e1, index(pointer(p, "packages"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["own"]
		if !ok {
			return fault(p, "has no member own")
		}
		a1, err := array(m, pointer(p, "own"), 0, 10000)
		if err != nil {
			return err
		}
		x.Own = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Own[i1].read(e1, index(pointer(p, "own"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["left_out"]
		if !ok {
			return fault(p, "has no member left_out")
		}
		a1, err := array(m, pointer(p, "left_out"), 0, 100000)
		if err != nil {
			return err
		}
		x.LeftOut = make([]RuleLeftOut, len(a1))
		for i1, e1 := range a1 {
			if err := x.LeftOut[i1].read(e1, index(pointer(p, "left_out"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["level"]
		if !ok {
			return fault(p, "has no member level")
		}
		a1, err := array(m, pointer(p, "level"), 0, 100000)
		if err != nil {
			return err
		}
		x.Level = make([]RuleLevel, len(a1))
		for i1, e1 := range a1 {
			if err := x.Level[i1].read(e1, index(pointer(p, "level"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["changed"]
		if !ok {
			return fault(p, "has no member changed")
		}
		a1, err := array(m, pointer(p, "changed"), 0, 100000)
		if err != nil {
			return err
		}
		x.Changed = make([]RuleChange, len(a1))
		for i1, e1 := range a1 {
			if err := x.Changed[i1].read(e1, index(pointer(p, "changed"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["shown"]
		if !ok {
			return fault(p, "has no member shown")
		}
		a1, err := array(m, pointer(p, "shown"), 0, 100000)
		if err != nil {
			return err
		}
		x.Shown = make([]RuleChange, len(a1))
		for i1, e1 := range a1 {
			if err := x.Shown[i1].read(e1, index(pointer(p, "shown"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["stands_at"]
		if ok {
			var s string
			s1, err := text(m, pointer(p, "stands_at"), 0, 4096, nil)
			if err != nil {
				return err
			}
			s = s1
			x.StandsAt = &s
		}
	}
	return nil
}

// Role is one of the strings built, shown lists.
type Role string

const (
	// RoleBuilt is "built".
	RoleBuilt Role = "built"
	// RoleShown is "shown".
	RoleShown Role = "shown"
)

// Valid says whether Role is one of the values.
func (e Role) Valid() bool {
	switch e {
	case RoleBuilt, RoleShown:
		return true
	}
	return false
}

// BuiltFile is a message or part of one of plugin contract 2.
type BuiltFile struct {
	Path string `json:"path"`
	Text string `json:"text"`
	// Role is shown is never loaded by the build.
	Role   Role   `json:"role"`
	Folder string `json:"folder"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x BuiltFile) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	o["text"] = canon.String(x.Text)
	o["role"] = canon.String(x.Role)
	o["folder"] = canon.String(x.Folder)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *BuiltFile) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *BuiltFile) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "text", "role", "folder"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["text"]
		if !ok {
			return fault(p, "has no member text")
		}
		s1, err := text(m, pointer(p, "text"), 0, -1, nil)
		if err != nil {
			return err
		}
		x.Text = s1
	}
	{
		m, ok := o["role"]
		if !ok {
			return fault(p, "has no member role")
		}
		s1, err := text(m, pointer(p, "role"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Role(s1).Valid() {
			return fault(pointer(p, "role"), "is not one of built, shown")
		}
		x.Role = Role(s1)
	}
	{
		m, ok := o["folder"]
		if !ok {
			return fault(p, "has no member folder")
		}
		s1, err := text(m, pointer(p, "folder"), 0, 4096, nil)
		if err != nil {
			return err
		}
		x.Folder = s1
	}
	return nil
}

// Requirement is a message or part of one of plugin contract 2.
type Requirement struct {
	Name     string   `json:"name"`
	Versions string   `json:"versions"`
	Rules    []string `json:"rules"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Requirement) ToCanon() canon.Value {
	o := canon.Object{}
	o["name"] = canon.String(x.Name)
	o["versions"] = canon.String(x.Versions)
	o["rules"] = listOf(x.Rules, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Requirement) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Requirement) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "name", "versions", "rules"); err != nil {
		return err
	}
	{
		m, ok := o["name"]
		if !ok {
			return fault(p, "has no member name")
		}
		s1, err := text(m, pointer(p, "name"), 1, 256, nil)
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
		s1, err := text(m, pointer(p, "versions"), 0, 256, nil)
		if err != nil {
			return err
		}
		x.Versions = s1
	}
	{
		m, ok := o["rules"]
		if !ok {
			return fault(p, "has no member rules")
		}
		a1, err := array(m, pointer(p, "rules"), 1, 4096)
		if err != nil {
			return err
		}
		x.Rules = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "rules"), i1), 0, 128, nil)
			if err != nil {
				return err
			}
			x.Rules[i1] = s2
		}
	}
	return nil
}

// AddLine is what the project adds to a file of its own; data, never a command.
type AddLine struct {
	Folder string `json:"folder"`
	File   string `json:"file"`
	At     string `json:"at"`
	Form   string `json:"form"`
	Target string `json:"target"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x AddLine) ToCanon() canon.Value {
	o := canon.Object{}
	o["folder"] = canon.String(x.Folder)
	o["file"] = canon.String(x.File)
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
func (x *AddLine) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *AddLine) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "folder", "file", "at", "form", "target"); err != nil {
		return err
	}
	{
		m, ok := o["folder"]
		if !ok {
			return fault(p, "has no member folder")
		}
		s1, err := text(m, pointer(p, "folder"), 0, 4096, nil)
		if err != nil {
			return err
		}
		x.Folder = s1
	}
	{
		m, ok := o["file"]
		if !ok {
			return fault(p, "has no member file")
		}
		s1, err := text(m, pointer(p, "file"), 1, 4096, nil)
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
		s1, err := text(m, pointer(p, "at"), 0, 1024, nil)
		if err != nil {
			return err
		}
		x.At = s1
	}
	{
		m, ok := o["form"]
		if !ok {
			return fault(p, "has no member form")
		}
		s1, err := text(m, pointer(p, "form"), 1, 64, nil)
		if err != nil {
			return err
		}
		x.Form = s1
	}
	{
		m, ok := o["target"]
		if !ok {
			return fault(p, "has no member target")
		}
		s1, err := text(m, pointer(p, "target"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Target = s1
	}
	return nil
}

// NotDone is a message or part of one of plugin contract 2.
type NotDone struct {
	Rule    string   `json:"rule"`
	What    string   `json:"what"`
	Folders []string `json:"folders"`
	Why     string   `json:"why"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x NotDone) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = canon.String(x.Rule)
	o["what"] = canon.String(x.What)
	o["folders"] = listOf(x.Folders, func(x0 string) canon.Value { return canon.String(x0) })
	o["why"] = canon.String(x.Why)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *NotDone) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *NotDone) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "rule", "what", "folders", "why"); err != nil {
		return err
	}
	{
		m, ok := o["rule"]
		if !ok {
			return fault(p, "has no member rule")
		}
		s1, err := text(m, pointer(p, "rule"), 1, 128, nil)
		if err != nil {
			return err
		}
		x.Rule = s1
	}
	{
		m, ok := o["what"]
		if !ok {
			return fault(p, "has no member what")
		}
		s1, err := text(m, pointer(p, "what"), 1, 64, nil)
		if err != nil {
			return err
		}
		x.What = s1
	}
	{
		m, ok := o["folders"]
		if !ok {
			return fault(p, "has no member folders")
		}
		a1, err := array(m, pointer(p, "folders"), 0, 10000)
		if err != nil {
			return err
		}
		x.Folders = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "folders"), i1), 0, 4096, nil)
			if err != nil {
				return err
			}
			x.Folders[i1] = s2
		}
	}
	{
		m, ok := o["why"]
		if !ok {
			return fault(p, "has no member why")
		}
		s1, err := text(m, pointer(p, "why"), 1, 1024, nil)
		if err != nil {
			return err
		}
		x.Why = s1
	}
	return nil
}

// BuildResponse is a message or part of one of plugin contract 2.
type BuildResponse struct {
	Files    []BuiltFile   `json:"files"`
	Requires []Requirement `json:"requires"`
	Lines    []AddLine     `json:"lines"`
	NotDone  []NotDone     `json:"not_done"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x BuildResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["files"] = listOf(x.Files, func(x0 BuiltFile) canon.Value { return x0.ToCanon() })
	o["requires"] = listOf(x.Requires, func(x0 Requirement) canon.Value { return x0.ToCanon() })
	o["lines"] = listOf(x.Lines, func(x0 AddLine) canon.Value { return x0.ToCanon() })
	o["not_done"] = listOf(x.NotDone, func(x0 NotDone) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *BuildResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *BuildResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "files", "requires", "lines", "not_done"); err != nil {
		return err
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 1, 10000)
		if err != nil {
			return err
		}
		x.Files = make([]BuiltFile, len(a1))
		for i1, e1 := range a1 {
			if err := x.Files[i1].read(e1, index(pointer(p, "files"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["requires"]
		if !ok {
			return fault(p, "has no member requires")
		}
		a1, err := array(m, pointer(p, "requires"), 0, 1024)
		if err != nil {
			return err
		}
		x.Requires = make([]Requirement, len(a1))
		for i1, e1 := range a1 {
			if err := x.Requires[i1].read(e1, index(pointer(p, "requires"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["lines"]
		if !ok {
			return fault(p, "has no member lines")
		}
		a1, err := array(m, pointer(p, "lines"), 0, 10000)
		if err != nil {
			return err
		}
		x.Lines = make([]AddLine, len(a1))
		for i1, e1 := range a1 {
			if err := x.Lines[i1].read(e1, index(pointer(p, "lines"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["not_done"]
		if !ok {
			return fault(p, "has no member not_done")
		}
		a1, err := array(m, pointer(p, "not_done"), 0, 100000)
		if err != nil {
			return err
		}
		x.NotDone = make([]NotDone, len(a1))
		for i1, e1 := range a1 {
			if err := x.NotDone[i1].read(e1, index(pointer(p, "not_done"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// CompareRequest is a message or part of one of plugin contract 2.
type CompareRequest struct {
	ToolVersion string         `json:"tool_version"`
	Packages    []BuildPackage `json:"packages"`
	Built       []File         `json:"built"`
	Own         []File         `json:"own"`
	Results     []Result       `json:"results"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x CompareRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	o["packages"] = listOf(x.Packages, func(x0 BuildPackage) canon.Value { return x0.ToCanon() })
	o["built"] = listOf(x.Built, func(x0 File) canon.Value { return x0.ToCanon() })
	o["own"] = listOf(x.Own, func(x0 File) canon.Value { return x0.ToCanon() })
	o["results"] = listOf(x.Results, func(x0 Result) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *CompareRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *CompareRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["packages"]
		if !ok {
			return fault(p, "has no member packages")
		}
		a1, err := array(m, pointer(p, "packages"), 0, 10000)
		if err != nil {
			return err
		}
		x.Packages = make([]BuildPackage, len(a1))
		for i1, e1 := range a1 {
			if err := x.Packages[i1].read(e1, index(pointer(p, "packages"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["built"]
		if !ok {
			return fault(p, "has no member built")
		}
		a1, err := array(m, pointer(p, "built"), 0, 10000)
		if err != nil {
			return err
		}
		x.Built = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Built[i1].read(e1, index(pointer(p, "built"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["own"]
		if !ok {
			return fault(p, "has no member own")
		}
		a1, err := array(m, pointer(p, "own"), 0, 10000)
		if err != nil {
			return err
		}
		x.Own = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Own[i1].read(e1, index(pointer(p, "own"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["results"]
		if !ok {
			return fault(p, "has no member results")
		}
		a1, err := array(m, pointer(p, "results"), 0, 256)
		if err != nil {
			return err
		}
		x.Results = make([]Result, len(a1))
		for i1, e1 := range a1 {
			if err := x.Results[i1].read(e1, index(pointer(p, "results"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Verdict is one of the strings covered, stricter, weaker, extra, twice lists.
type Verdict string

const (
	// VerdictCovered is "covered".
	VerdictCovered Verdict = "covered"
	// VerdictStricter is "stricter".
	VerdictStricter Verdict = "stricter"
	// VerdictWeaker is "weaker".
	VerdictWeaker Verdict = "weaker"
	// VerdictExtra is "extra".
	VerdictExtra Verdict = "extra"
	// VerdictTwice is "twice".
	VerdictTwice Verdict = "twice"
)

// Valid says whether Verdict is one of the values.
func (e Verdict) Valid() bool {
	switch e {
	case VerdictCovered, VerdictStricter, VerdictWeaker, VerdictExtra, VerdictTwice:
		return true
	}
	return false
}

// CompareLine is a message or part of one of plugin contract 2.
type CompareLine struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	EndLine int      `json:"end_line"`
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
	// Verdict is twice: the project's own files set the same thing more than once, and this line is without effect; the rulebook and the project both setting it is covered, stricter or weaker. The line in force keeps its own verdict, and so do both where the plugin can't tell which takes effect.
	Verdict Verdict `json:"verdict"`
	// Ours is what the entries say, with the level and the changed value the call gives, never what is read back from a built file, which may hold the project's own lines.
	Ours   canon.Value `json:"ours"`
	Theirs canon.Value `json:"theirs"`
	// Looser is true: theirs, the project's value on this line, is the looser; false: ours is. Left out: the two are equal, which covered says, or with any other verdict the plugin can't tell.
	Looser *bool `json:"looser"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x CompareLine) ToCanon() canon.Value {
	o := canon.Object{}
	o["file"] = canon.String(x.File)
	o["line"] = canon.Int(x.Line)
	o["end_line"] = canon.Int(x.EndLine)
	o["rule"] = canon.String(x.Rule)
	o["folders"] = listOf(x.Folders, func(x0 string) canon.Value { return canon.String(x0) })
	o["verdict"] = canon.String(x.Verdict)
	if x.Ours != nil {
		o["ours"] = x.Ours
	}
	if x.Theirs != nil {
		o["theirs"] = x.Theirs
	}
	if x.Looser != nil {
		o["looser"] = canon.Bool((*x.Looser))
	}
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *CompareLine) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *CompareLine) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "file", "line", "end_line", "rule", "folders", "verdict", "ours", "theirs", "looser"); err != nil {
		return err
	}
	{
		m, ok := o["file"]
		if !ok {
			return fault(p, "has no member file")
		}
		s1, err := text(m, pointer(p, "file"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.File = s1
	}
	{
		m, ok := o["line"]
		if !ok {
			return fault(p, "has no member line")
		}
		n1, err := whole(m, pointer(p, "line"), 0, 100000000)
		if err != nil {
			return err
		}
		x.Line = n1
	}
	{
		m, ok := o["end_line"]
		if !ok {
			return fault(p, "has no member end_line")
		}
		n1, err := whole(m, pointer(p, "end_line"), 0, 100000000)
		if err != nil {
			return err
		}
		x.EndLine = n1
	}
	{
		m, ok := o["rule"]
		if !ok {
			return fault(p, "has no member rule")
		}
		s1, err := text(m, pointer(p, "rule"), 0, 128, nil)
		if err != nil {
			return err
		}
		x.Rule = s1
	}
	{
		m, ok := o["folders"]
		if !ok {
			return fault(p, "has no member folders")
		}
		a1, err := array(m, pointer(p, "folders"), 0, 10000)
		if err != nil {
			return err
		}
		x.Folders = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "folders"), i1), 0, 4096, nil)
			if err != nil {
				return err
			}
			x.Folders[i1] = s2
		}
	}
	{
		m, ok := o["verdict"]
		if !ok {
			return fault(p, "has no member verdict")
		}
		s1, err := text(m, pointer(p, "verdict"), 0, -1, nil)
		if err != nil {
			return err
		}
		if !Verdict(s1).Valid() {
			return fault(pointer(p, "verdict"), "is not one of covered, stricter, weaker, extra, twice")
		}
		x.Verdict = Verdict(s1)
	}
	{
		m, ok := o["ours"]
		if ok {
			x.Ours = m
		}
	}
	{
		m, ok := o["theirs"]
		if ok {
			x.Theirs = m
		}
	}
	{
		m, ok := o["looser"]
		if ok {
			var s bool
			t1, err := truth(m, pointer(p, "looser"))
			if err != nil {
				return err
			}
			s = t1
			x.Looser = &s
		}
	}
	return nil
}

// Missing is a rule whose entry the built file does not give the linter: the value there is neither ours nor the project's, or the key is not there.
type Missing struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Missing) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = canon.String(x.Rule)
	o["folders"] = listOf(x.Folders, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Missing) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Missing) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "rule", "folders"); err != nil {
		return err
	}
	{
		m, ok := o["rule"]
		if !ok {
			return fault(p, "has no member rule")
		}
		s1, err := text(m, pointer(p, "rule"), 1, 128, nil)
		if err != nil {
			return err
		}
		x.Rule = s1
	}
	{
		m, ok := o["folders"]
		if !ok {
			return fault(p, "has no member folders")
		}
		a1, err := array(m, pointer(p, "folders"), 0, 10000)
		if err != nil {
			return err
		}
		x.Folders = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "folders"), i1), 0, 4096, nil)
			if err != nil {
				return err
			}
			x.Folders[i1] = s2
		}
	}
	return nil
}

// Unread is a message or part of one of plugin contract 2.
type Unread struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Unread) ToCanon() canon.Value {
	o := canon.Object{}
	o["file"] = canon.String(x.File)
	o["why"] = canon.String(x.Why)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Unread) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Unread) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "file", "why"); err != nil {
		return err
	}
	{
		m, ok := o["file"]
		if !ok {
			return fault(p, "has no member file")
		}
		s1, err := text(m, pointer(p, "file"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.File = s1
	}
	{
		m, ok := o["why"]
		if !ok {
			return fault(p, "has no member why")
		}
		s1, err := text(m, pointer(p, "why"), 1, 1024, nil)
		if err != nil {
			return err
		}
		x.Why = s1
	}
	return nil
}

// CompareResponse is a message or part of one of plugin contract 2.
type CompareResponse struct {
	Lines   []CompareLine `json:"lines"`
	Missing []Missing     `json:"missing"`
	Unread  []Unread      `json:"unread"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x CompareResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["lines"] = listOf(x.Lines, func(x0 CompareLine) canon.Value { return x0.ToCanon() })
	o["missing"] = listOf(x.Missing, func(x0 Missing) canon.Value { return x0.ToCanon() })
	o["unread"] = listOf(x.Unread, func(x0 Unread) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *CompareResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *CompareResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "lines", "missing", "unread"); err != nil {
		return err
	}
	{
		m, ok := o["lines"]
		if !ok {
			return fault(p, "has no member lines")
		}
		a1, err := array(m, pointer(p, "lines"), 0, 100000)
		if err != nil {
			return err
		}
		x.Lines = make([]CompareLine, len(a1))
		for i1, e1 := range a1 {
			if err := x.Lines[i1].read(e1, index(pointer(p, "lines"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["missing"]
		if !ok {
			return fault(p, "has no member missing")
		}
		a1, err := array(m, pointer(p, "missing"), 0, 100000)
		if err != nil {
			return err
		}
		x.Missing = make([]Missing, len(a1))
		for i1, e1 := range a1 {
			if err := x.Missing[i1].read(e1, index(pointer(p, "missing"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["unread"]
		if !ok {
			return fault(p, "has no member unread")
		}
		a1, err := array(m, pointer(p, "unread"), 0, 10000)
		if err != nil {
			return err
		}
		x.Unread = make([]Unread, len(a1))
		for i1, e1 := range a1 {
			if err := x.Unread[i1].read(e1, index(pointer(p, "unread"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ReportRequest is a message or part of one of plugin contract 2.
type ReportRequest struct {
	ToolVersion string `json:"tool_version"`
	Report      File   `json:"report"`
	// Root is the project root's path, to shorten paths with; it comes back in no answer.
	Root     string         `json:"root"`
	Packages []BuildPackage `json:"packages"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ReportRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	o["report"] = x.Report.ToCanon()
	o["root"] = canon.String(x.Root)
	o["packages"] = listOf(x.Packages, func(x0 BuildPackage) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ReportRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ReportRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["report"]
		if !ok {
			return fault(p, "has no member report")
		}
		if err := x.Report.read(m, pointer(p, "report")); err != nil {
			return err
		}
	}
	{
		m, ok := o["root"]
		if !ok {
			return fault(p, "has no member root")
		}
		s1, err := text(m, pointer(p, "root"), 0, 4096, nil)
		if err != nil {
			return err
		}
		x.Root = s1
	}
	{
		m, ok := o["packages"]
		if !ok {
			return fault(p, "has no member packages")
		}
		a1, err := array(m, pointer(p, "packages"), 0, 10000)
		if err != nil {
			return err
		}
		x.Packages = make([]BuildPackage, len(a1))
		for i1, e1 := range a1 {
			if err := x.Packages[i1].read(e1, index(pointer(p, "packages"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// RuleCount is a message or part of one of plugin contract 2.
type RuleCount struct {
	Rule  string `json:"rule"`
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x RuleCount) ToCanon() canon.Value {
	o := canon.Object{}
	o["rule"] = canon.String(x.Rule)
	o["path"] = canon.String(x.Path)
	o["count"] = canon.Int(x.Count)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *RuleCount) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *RuleCount) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "rule", "path", "count"); err != nil {
		return err
	}
	{
		m, ok := o["rule"]
		if !ok {
			return fault(p, "has no member rule")
		}
		s1, err := text(m, pointer(p, "rule"), 1, 128, nil)
		if err != nil {
			return err
		}
		x.Rule = s1
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["count"]
		if !ok {
			return fault(p, "has no member count")
		}
		n1, err := whole(m, pointer(p, "count"), 1, 100000000)
		if err != nil {
			return err
		}
		x.Count = n1
	}
	return nil
}

// ReportResponse is a message or part of one of plugin contract 2.
type ReportResponse struct {
	Counts  []RuleCount `json:"counts"`
	Unknown []string    `json:"unknown"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x ReportResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["counts"] = listOf(x.Counts, func(x0 RuleCount) canon.Value { return x0.ToCanon() })
	o["unknown"] = listOf(x.Unknown, func(x0 string) canon.Value { return canon.String(x0) })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *ReportResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *ReportResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "counts", "unknown"); err != nil {
		return err
	}
	{
		m, ok := o["counts"]
		if !ok {
			return fault(p, "has no member counts")
		}
		a1, err := array(m, pointer(p, "counts"), 0, 100000)
		if err != nil {
			return err
		}
		x.Counts = make([]RuleCount, len(a1))
		for i1, e1 := range a1 {
			if err := x.Counts[i1].read(e1, index(pointer(p, "counts"), i1)); err != nil {
				return err
			}
		}
	}
	{
		m, ok := o["unknown"]
		if !ok {
			return fault(p, "has no member unknown")
		}
		a1, err := array(m, pointer(p, "unknown"), 0, 10000)
		if err != nil {
			return err
		}
		x.Unknown = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "unknown"), i1), 0, 512, nil)
			if err != nil {
				return err
			}
			x.Unknown[i1] = s2
		}
	}
	return nil
}

// CommentsRequest is a message or part of one of plugin contract 2.
type CommentsRequest struct {
	ToolVersion string `json:"tool_version"`
	Files       []File `json:"files"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x CommentsRequest) ToCanon() canon.Value {
	o := canon.Object{}
	o["tool_version"] = canon.String(x.ToolVersion)
	o["files"] = listOf(x.Files, func(x0 File) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *CommentsRequest) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *CommentsRequest) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	{
		m, ok := o["tool_version"]
		if !ok {
			return fault(p, "has no member tool_version")
		}
		s1, err := text(m, pointer(p, "tool_version"), 0, 256, pattern0)
		if err != nil {
			return err
		}
		x.ToolVersion = s1
	}
	{
		m, ok := o["files"]
		if !ok {
			return fault(p, "has no member files")
		}
		a1, err := array(m, pointer(p, "files"), 0, 10000)
		if err != nil {
			return err
		}
		x.Files = make([]File, len(a1))
		for i1, e1 := range a1 {
			if err := x.Files[i1].read(e1, index(pointer(p, "files"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Comment is a message or part of one of plugin contract 2.
type Comment struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	// Keys is empty: every rule.
	Keys  []string `json:"keys"`
	Rules []string `json:"rules"`
	Text  string   `json:"text"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Comment) ToCanon() canon.Value {
	o := canon.Object{}
	o["path"] = canon.String(x.Path)
	o["line"] = canon.Int(x.Line)
	o["end_line"] = canon.Int(x.EndLine)
	o["keys"] = listOf(x.Keys, func(x0 string) canon.Value { return canon.String(x0) })
	o["rules"] = listOf(x.Rules, func(x0 string) canon.Value { return canon.String(x0) })
	o["text"] = canon.String(x.Text)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Comment) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Comment) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "path", "line", "end_line", "keys", "rules", "text"); err != nil {
		return err
	}
	{
		m, ok := o["path"]
		if !ok {
			return fault(p, "has no member path")
		}
		s1, err := text(m, pointer(p, "path"), 1, 4096, nil)
		if err != nil {
			return err
		}
		x.Path = s1
	}
	{
		m, ok := o["line"]
		if !ok {
			return fault(p, "has no member line")
		}
		n1, err := whole(m, pointer(p, "line"), 0, 100000000)
		if err != nil {
			return err
		}
		x.Line = n1
	}
	{
		m, ok := o["end_line"]
		if !ok {
			return fault(p, "has no member end_line")
		}
		n1, err := whole(m, pointer(p, "end_line"), 0, 100000000)
		if err != nil {
			return err
		}
		x.EndLine = n1
	}
	{
		m, ok := o["keys"]
		if !ok {
			return fault(p, "has no member keys")
		}
		a1, err := array(m, pointer(p, "keys"), 0, 1024)
		if err != nil {
			return err
		}
		x.Keys = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "keys"), i1), 1, 512, nil)
			if err != nil {
				return err
			}
			x.Keys[i1] = s2
		}
	}
	{
		m, ok := o["rules"]
		if !ok {
			return fault(p, "has no member rules")
		}
		a1, err := array(m, pointer(p, "rules"), 0, 4096)
		if err != nil {
			return err
		}
		x.Rules = make([]string, len(a1))
		for i1, e1 := range a1 {
			s2, err := text(e1, index(pointer(p, "rules"), i1), 0, 128, nil)
			if err != nil {
				return err
			}
			x.Rules[i1] = s2
		}
	}
	{
		m, ok := o["text"]
		if !ok {
			return fault(p, "has no member text")
		}
		s1, err := text(m, pointer(p, "text"), 0, 4096, nil)
		if err != nil {
			return err
		}
		x.Text = s1
	}
	return nil
}

// CommentsResponse is a message or part of one of plugin contract 2.
type CommentsResponse struct {
	Comments []Comment `json:"comments"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x CommentsResponse) ToCanon() canon.Value {
	o := canon.Object{}
	o["comments"] = listOf(x.Comments, func(x0 Comment) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *CommentsResponse) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *CommentsResponse) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "comments"); err != nil {
		return err
	}
	{
		m, ok := o["comments"]
		if !ok {
			return fault(p, "has no member comments")
		}
		a1, err := array(m, pointer(p, "comments"), 0, 100000)
		if err != nil {
			return err
		}
		x.Comments = make([]Comment, len(a1))
		for i1, e1 := range a1 {
			if err := x.Comments[i1].read(e1, index(pointer(p, "comments"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}
