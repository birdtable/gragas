package porttest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// NewStandinPlugin is the plugin every core test uses:
// a manifest, and an answer to each of the five operations that is a small
// deterministic function of the request, so a test drives the engine through it
// and needs no scripting. It serves no tool: the "config" it reads is lines of
// "key", "key severity" or "-key" (off), and the "run" it asks for lists them.
// The wasm standin of internal/dev/standin gives the same answer to the same
// request, and the suite of internal/port/contracttest holds the two to the
// same cases. It serves the tool versions of its manifest, so a test that needs
// another version sets Facts.ToolVersions. A test that needs another answer
// overwrites a field.
func NewStandinPlugin() *StandinPlugin {
	p := &StandinPlugin{
		Facts: plugin.Tool{
			Name: "standin", Version: "1.0.0", Tool: "standin", ToolVersions: ">=1.0.0 <2.0.0",
			Targets: []plugin.Target{plugin.TargetSource},
			Provides: []plugin.Op{
				plugin.OpPlan, plugin.OpEntries, plugin.OpFindings, plugin.OpRank, plugin.OpPreset,
				plugin.OpBuild, plugin.OpCompare, plugin.OpReport, plugin.OpComments,
			},
			Extends: true, Warning: true, ConfigLoadsCode: new(false),
			Build: &plugin.ManifestBuild{Names: []string{"standin.conf"}},
		},
	}
	p.unserved = p.standinUnserved
	p.OnPlan = heldTo(p, plugin.OpPlan, standinPlan)
	p.OnEntries = heldTo(p, plugin.OpEntries, standinEntries)
	p.OnFindings = heldTo(p, plugin.OpFindings, standinFindings)
	p.OnRank = heldTo(p, plugin.OpRank, standinRank)
	p.OnPreset = heldTo(p, plugin.OpPreset, standinPreset)
	p.OnBuild = heldTo(p, plugin.OpBuild, standinBuild)
	p.OnCompare = heldTo(p, plugin.OpCompare, standinCompare)
	p.OnReport = heldTo(p, plugin.OpReport, standinReport)
	p.OnComments = heldTo(p, plugin.OpComments, standinComments)
	return p
}

// heldTo is on held to what the standin holds every request to before it
// answers: what p does not serve is unsupported, and a body that is no request
// of op is a bug, in that order.
func heldTo[Q interface{ ToCanon() canon.Value }, A any, P interface {
	*Q
	FromCanon(v canon.Value) error
}](p *StandinPlugin, op plugin.Op, on func(Q) (A, error)) func(Q) (A, error) {
	return func(in Q) (A, error) {
		var none A
		body := in.ToCanon()
		if err := p.standinUnserved(body); err != nil {
			return none, err
		}
		if err := P(new(Q)).FromCanon(body); err != nil {
			return none, standinError(plugin.CodeBug, "", "the body is no request of %s: %v", op, err)
		}
		return on(in)
	}
}

// standinUnserved is the error for a body that names what the standin does not
// serve: a tool version outside its manifest's range, a target it does not
// read, a for the contract does not name. A member that is absent or ill-typed
// is none of them: the body is no request then.
func (p *StandinPlugin) standinUnserved(body canon.Value) error {
	o, ok := body.(canon.Object)
	if !ok {
		return nil
	}
	if v, ok := o["tool_version"].(canon.String); ok {
		if err := p.standinServes(string(v)); err != nil {
			return err
		}
	}
	if t, ok := o["target"].(canon.String); ok && t != canon.String(plugin.TargetSource) {
		return standinError(plugin.CodeUnsupported, "/target", "the standin serves source only")
	}
	if f, ok := o["for"].(canon.String); ok && !plugin.For(f).Valid() {
		return standinError(plugin.CodeUnsupported, "/for", "the standin serves no for %q", string(f))
	}
	return nil
}

// standinConfigs are the names the standin reads its config under, the second
// one the engine reads as data: a plan given another refuses it with the path.
func standinConfigs() []string { return []string{"standin.conf", "standin.json"} }

// standinError is a plugin's own error with a path.
func standinError(code plugin.Code, path, format string, args ...any) error {
	return &plugin.CallError{Code: code, Message: fmt.Sprintf(format, args...), Path: path}
}

func standinPlan(in plugin.PlanRequest) (plugin.PlanResponse, error) {
	if in.For == plugin.ForRun {
		// A run over fixtures checks them, so a proof's pair is judged; a run
		// over none lists.
		argv := []string{"--list"}
		if len(in.Fixtures) > 0 {
			argv = append([]string{"check"}, in.Fixtures...)
		}
		return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "standin", Argv: argv}}}}, nil
	}
	for i, c := range in.Config {
		if names := standinConfigs(); !slices.Contains(names, c.Path) {
			return plugin.PlanResponse{}, standinError(plugin.CodeRefused, "/config/"+strconv.Itoa(i)+"/path", "the standin reads %s, not %s", strings.Join(names, " or "), c.Path)
		}
		if text, isText := textOf(c.Data); isText {
			if why := standinReaches(text); why != "" {
				return plugin.PlanResponse{}, standinError(plugin.CodeRefused, "/config/"+strconv.Itoa(i)+"/data", "the standin hands no tool this config: %s", why)
			}
		}
	}
	for _, c := range in.Config {
		if c.Data != nil {
			return plugin.PlanResponse{Steps: []plugin.Step{}, Final: true}, nil
		}
	}
	if len(in.Have) > 0 {
		return plugin.PlanResponse{Steps: []plugin.Step{}, Final: true}, nil
	}
	return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: "standin.conf"}}}}, nil
}

// standinReaches is why the standin's plan refuses a config, "" for none: a
// config that reaches beyond its one file, as a real plugin's plan refuses one
// before anything runs. The standin's format reaches by a
// line whose key is extends, plugins or import; a key written with an escape,
// a backslash, may be read by a tool as another key; and a control character,
// all of Cc but tab, line feed and carriage return, may be too. The wasm
// standin gives the same reasons.
func standinReaches(text string) string {
	if strings.ContainsFunc(text, func(r rune) bool {
		return r != '\t' && r != '\n' && r != '\r' && (r < 0x20 || r == 0x7f || r >= 0x80 && r <= 0x9f)
	}) {
		return "a key holds a control character, which a tool may read as another key"
	}
	for line := range strings.SplitSeq(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		key := strings.TrimPrefix(f[0], "-")
		if slices.Contains([]string{"extends", "plugins", "import"}, key) {
			return "it sets " + key + ", which reaches beyond its one file"
		}
		if strings.Contains(key, `\`) {
			return "a key is written with an escape, which a tool may read as another key"
		}
	}
	return ""
}

// textOf is the text of bytes, and false for bytes that are not text.
func textOf(b *plugin.Bytes) (string, bool) {
	if b == nil || b.Text == nil {
		return "", b == nil
	}
	return *b.Text, true
}

// sourceOf is the text the standin reads its entries from and the pointer to
// it: the first config that has data, else the first result that has stdout.
func sourceOf(in plugin.EntriesRequest) (text, at string, err error) {
	for i, c := range in.Config {
		if c.Data != nil {
			at = "/config/" + strconv.Itoa(i) + "/data"
			s, ok := textOf(c.Data)
			if !ok {
				return "", at, standinError(plugin.CodeUnreadable, at, "the config is not text")
			}
			return s, at, nil
		}
	}
	for i, h := range in.Have {
		if h.Stdout != nil {
			at = "/have/" + strconv.Itoa(i) + "/stdout"
			s, ok := textOf(h.Stdout)
			if !ok {
				return "", at, standinError(plugin.CodeUnreadable, at, "the output is not text")
			}
			return s, at, nil
		}
	}
	return "", "", nil
}

// entryOf is one line of the standin's config as an entry.
func entryOf(line, at string) (plugin.Entry, error) {
	f := strings.Fields(line)
	e := plugin.Entry{On: true}
	switch {
	case len(f) == 1 && strings.HasPrefix(f[0], "-") && len(f[0]) > 1:
		e.Key, e.On = f[0][1:], false
	case len(f) == 1:
		e.Key = f[0]
	case len(f) == 2 && slices.Contains([]string{"error", "warning", "info"}, f[1]):
		s := plugin.Severity(f[1])
		e.Key, e.Severity = f[0], &s
	default:
		return e, standinError(plugin.CodeUnreadable, at, "the line %q is not an entry", line)
	}
	return e, nil
}

func standinEntries(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	text, at, err := sourceOf(in)
	if err != nil {
		return plugin.EntriesResponse{}, err
	}
	entries := []plugin.Entry{}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		e, err := entryOf(line, at)
		if err != nil {
			return plugin.EntriesResponse{}, err
		}
		if seen[e.Key] {
			return plugin.EntriesResponse{}, standinError(plugin.CodeUnreadable, at, "the key %q is there twice", e.Key)
		}
		seen[e.Key] = true
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b plugin.Entry) int { return strings.Compare(a.Key, b.Key) })
	return plugin.EntriesResponse{Entries: entries}, nil
}

// findingOf is one line "path:line:key:message" as a finding.
func findingOf(line, at string) (plugin.Finding, error) {
	f := strings.SplitN(line, ":", 4)
	if len(f) != 4 {
		return plugin.Finding{}, standinError(plugin.CodeUnreadable, at, "the line %q is not path:line:key:message", line)
	}
	n, err := strconv.Atoi(strings.TrimSpace(f[1]))
	if err != nil || n < 1 {
		return plugin.Finding{}, standinError(plugin.CodeUnreadable, at, "the line %q is not path:line:key:message", line)
	}
	path := f[0]
	return plugin.Finding{Key: f[2], Message: strings.TrimSpace(f[3]), Path: &path, Line: &n}, nil
}

// compareFindings orders findings by path, line, key and message.
func compareFindings(a, b plugin.Finding) int {
	if c := strings.Compare(*a.Path, *b.Path); c != 0 {
		return c
	}
	if c := *a.Line - *b.Line; c != 0 {
		return c
	}
	if c := strings.Compare(a.Key, b.Key); c != 0 {
		return c
	}
	return strings.Compare(a.Message, b.Message)
}

func standinFindings(in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
	for i, h := range in.Have {
		if h.Kind != plugin.KindRun || h.Stdout == nil {
			continue
		}
		at := "/have/" + strconv.Itoa(i) + "/stdout"
		text, ok := textOf(h.Stdout)
		if !ok {
			return plugin.FindingsResponse{}, standinError(plugin.CodeUnreadable, at, "the output is not text")
		}
		out := []plugin.Finding{}
		for line := range strings.SplitSeq(text, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			f, err := findingOf(line, at)
			if err != nil {
				return plugin.FindingsResponse{}, err
			}
			out = append(out, f)
		}
		slices.SortFunc(out, compareFindings)
		return plugin.FindingsResponse{Ran: true, Findings: out}, nil
	}
	why := "nothing ran"
	return plugin.FindingsResponse{Ran: false, Why: &why, Findings: []plugin.Finding{}}, nil
}

func standinRank(in plugin.RankRequest) (plugin.RankResponse, error) {
	words := make([]plugin.Word, len(in.Pairs))
	for i, p := range in.Pairs {
		preset, a := p.Preset.(canon.Int)
		found, b := p.Found.(canon.Int)
		switch {
		case !a || !b:
			words[i] = plugin.WordUnknown
		case found < preset:
			words[i] = plugin.WordTighter
		case found > preset:
			words[i] = plugin.WordWeaker
		default:
			words[i] = plugin.WordSame
		}
	}
	return plugin.RankResponse{Words: words}, nil
}

func standinPreset(in plugin.PresetRequest) (plugin.PresetResponse, error) {
	entries := slices.Clone(in.Entries)
	for i, e := range entries {
		at := "/entries/" + strconv.Itoa(i)
		switch {
		case e.Target != plugin.TargetSource:
			return plugin.PresetResponse{}, standinError(plugin.CodeUnsupported, at+"/target", "the standin serves source only")
		case e.Options != nil:
			return plugin.PresetResponse{}, standinError(plugin.CodeRefused, at+"/options", "the standin writes no options")
		case e.Key == "bug":
			return plugin.PresetResponse{}, standinError(plugin.CodeBug, "", "the standin was asked for the key that is its own bug")
		}
	}
	slices.SortFunc(entries, func(a, b plugin.PresetEntry) int { return strings.Compare(a.Key, b.Key) })
	var b strings.Builder
	if in.Mark != nil {
		b.WriteString("# " + *in.Mark + "\n")
	}
	for _, e := range entries {
		b.WriteString(e.Key)
		if e.Severity != nil {
			b.WriteString(" " + string(*e.Severity))
		}
		b.WriteString("\n")
	}
	return plugin.PresetResponse{Files: []plugin.PresetFile{{Path: "standin.conf", Text: b.String()}}}, nil
}

// standinServes is nil where the standin serves the tool version v. A version
// that is not of three parts is judged by its major, as standin.wasm judges it;
// one with no number for a major is left to the request's own reading.
func (p *StandinPlugin) standinServes(v string) error {
	served, err := model.ParseRange(p.Facts.ToolVersions)
	if err != nil {
		return fmt.Errorf("the standin's own tool_versions: %w", err)
	}
	in, err := model.InRange(served, v)
	if err != nil {
		major, _, _ := strings.Cut(v, ".")
		in, err = model.InRange(served, major+".0.0")
	}
	if err == nil && !in {
		return standinError(plugin.CodeUnsupported, "/tool_version", "the standin serves tool versions %s, not %s", p.Facts.ToolVersions, v)
	}
	return nil
}
