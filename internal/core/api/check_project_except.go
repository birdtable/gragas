package coreapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// against is the check's audit.Against over the book's bindings: the word
// link.Judge gives a setting, with the plugin's rank of a value or options that
// differ. What a finding quotes of the config is masked by names, then
// escaped. done closes the plugins that ranked; a tool with none served is no
// error, its differences being not judged.
func against(ctx context.Context, book model.Book, plugins AuditPlugins, show func(string) string, judged func(model.RuleID) bool) (judge audit.Against, done func() error) {
	judgeBy, done := againstBooks(ctx, book, plugins, show, judged)
	return judgeBy(book), done
}

// againstBooks is against for books that differ from book in the values of
// their bindings only, all ranked by the same plugins.
func againstBooks(ctx context.Context, book model.Book, plugins AuditPlugins, show func(string) string, judged func(model.RuleID) bool) (judgeBy func(model.Book) audit.Against, done func() error) {
	rk := newRankers(plugins.Plugins, plugins.Root).reading(book.Identity)
	// a rank is asked while other tools are read, so it takes one of their slots
	rk.calls = plugins.Reads.callSlots()
	value, options := rk.of(ctx), rk.ofAspect(ctx, plugin.AspectOptions)
	done = func() error {
		err := rk.close()
		if _, unserved := errors.AsType[*UnservedTools](err); unserved {
			return nil
		}
		return err
	}
	return func(book model.Book) audit.Against { return judgeWith(book, value, options, show, judged) }, done
}

// judgeWith is the audit.Against of book, with the ranks of value and options.
func judgeWith(book model.Book, value, options func(tool string) link.Rank, show func(string) string, judged func(model.RuleID) bool) audit.Against {
	return func(b audit.Binding, e plugin.Entry) (string, string) {
		bd, trial, ok := boundAt(book, b, judged)
		if !ok {
			return "", b.Key + " has no binding to compare with"
		}
		word, reason := link.Judge(bd, trial, e, value(bd.Tool), options(bd.Tool))
		if word == model.ObservedWeaker {
			// what an entry on trial is built at, not what it will be
			if trial && bd.Severity == model.SeverityError {
				bd.Severity = model.SeverityWarning
			}
			return "is weaker than the rulebook's rule: " + setting(e.On, e.Severity, e.Value, e.Options, show) +
				", where the rulebook has " + bindingSetting(bd, show), ""
		}
		// no word comes with its reason, which quotes the config, and every
		// other word holds
		return "", show(reason)
	}
}

// maskedShown is text without its logins and the names of the list, then escaped
// for a line.
func maskedShown(names *format.Names) func(string) string {
	return func(text string) string { return plugin.Shown(textSaid(names, text)) }
}

// showFiles makes each file of tool's rows what show makes of it. It runs
// after a package's folder is joined on, so the folder is shown too.
func showFiles(tool *audit.Result, show func(string) string) {
	for _, list := range [][]audit.Finding{tool.Findings, tool.Unjudged, tool.Unmatched, tool.Given} {
		for i := range list {
			list[i].File = show(list[i].File)
		}
	}
	for i := range tool.Exempt {
		tool.Exempt[i].File = show(tool.Exempt[i].File)
	}
}

// showRows makes each row's words what show makes of them: a row quotes a
// folder, a file or an error, and any of them can hold a listed name.
func showRows(rows []model.NotChecked, show func(string) string) {
	for i := range rows {
		rows[i].Msg = show(rows[i].Msg)
	}
}

// notJudged adds to out what of the tool configs was not judged, a finding of
// its own kind, and the exceptions that match no tracked file.
func notJudged(out *model.ProjectCheck, tool audit.Result) {
	for _, f := range tool.Unjudged {
		cf := ConfigFinding(f)
		out.Findings = append(out.Findings, ruleFinding(f.Rule, gateFinding(model.GateNotJudged, cf.where(), cf.File, cf.Line, f.Rule+" ("+f.Tool+" "+f.Key+"): not judged: "+f.Missing, unjudgedFix(f))))
	}
	for _, f := range tool.Unmatched {
		out.Unmatched = append(out.Unmatched, ConfigFinding(f).String())
	}
	for _, f := range tool.Given {
		out.Given = append(out.Given, ConfigFinding(f).String())
	}
}

// exceptLines says each exception of the entries at key, for the config of the
// folder base: what holds there is the entry's own where the exception says
// nothing else.
func exceptLines(tracked audit.TrackedFiles, base, key string, entries []plugin.Entry, sources []string, show func(string) string) []string {
	var out []string
	for _, e := range entries {
		if e.Key != key {
			continue
		}
		for _, x := range e.Except {
			on, severity, value, options := e.On, e.Severity, e.Value, e.Options
			if x.On != nil {
				on = *x.On
			}
			if x.Severity != nil {
				severity = x.Severity
			}
			if x.Value != nil {
				value = x.Value
			}
			if x.Options != nil {
				options = x.Options
			}
			out = append(out, audit.Says(tracked, base, x, sources, setting(on, severity, value, options, show), show))
		}
	}
	return out
}

// boundAt is the rung 0 binding of b's rule, tool and key in book, at a target
// that is served, and whether its entry is on trial.
func boundAt(book model.Book, b audit.Binding, judged func(model.RuleID) bool) (bound model.Binding, trial, ok bool) {
	for _, r := range book.Rules {
		if string(r.ID) != b.Rule {
			continue
		}
		for _, bd := range r.Bindings {
			if bd.Rung < model.MaxRung && bd.Tool == b.Tool && bd.Key == b.Key && servedFor(b, bd) {
				held, trial := behind(book, r.ID, b, bd, judged)
				return link.Joined(bd, held), trial, true
			}
		}
	}
	return model.Binding{}, false, false
}

// behind is the bindings that hold the entry of bd: those of the active and
// trial rules of its tool and key below the review rung, at a target that is
// served (servedFor b), and of its target for a tool whose presets are written
// by hand. The entry is on trial where all of
// those rules at bd's target are, as a build decides by key and target: a rule
// active at another target has its own entry and takes nothing from the trial. A
// rule that is not judged brings no binding, save own, the rule of bd; it still
// counts for the trial.
func behind(book model.Book, own model.RuleID, b audit.Binding, bd model.Binding, judged func(model.RuleID) bool) (out []model.Binding, trial bool) {
	byTarget := slices.Contains(book.Identity.HandWrittenPresets, bd.Tool)
	found, active := false, false
	for _, r := range book.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		for _, o := range r.Bindings {
			if o.Rung < model.MaxRung && o.Tool == bd.Tool && o.Key == bd.Key && servedFor(b, o) && (!byTarget || o.Target == bd.Target) {
				if r.ID == own || judged(r.ID) {
					out = append(out, o)
				}
				found = true
				active = active || r.Status == model.Active && o.Target == bd.Target
			}
		}
	}
	return out, found && !active
}

// setting is what an entry holds, as show makes it for a line.
func setting(on bool, severity *plugin.Severity, value, options canon.Value, show func(string) string) string {
	if !on {
		return "off"
	}
	var out []string
	if severity != nil {
		out = append(out, "severity "+show(string(*severity)))
	}
	for _, m := range []struct {
		name string
		v    canon.Value
	}{{"value", value}, {"options", options}} {
		if m.v == nil {
			continue
		}
		text, err := canon.Encode(m.v, canon.Canonical)
		if err != nil {
			text = []byte("not printable")
		}
		out = append(out, m.name+" "+show(string(text)))
	}
	if len(out) == 0 {
		return "on"
	}
	return strings.Join(out, " ")
}

// bindingSetting is what the binding sets, in the words of setting.
func bindingSetting(bd model.Binding, show func(string) string) string {
	var severity *plugin.Severity
	if bd.Severity != "" {
		s := plugin.Severity(bd.Severity)
		severity = &s
	}
	var value, options canon.Value
	if bd.Value != nil {
		value = boundValue(bd.Value)
	}
	if len(bd.Options) > 0 {
		options = boundValue(bd.Options)
	}
	return setting(true, severity, value, options, show)
}

// boundValue is a value of the book as canon holds it, and says so where canon
// cannot.
func boundValue(v any) canon.Value {
	out, err := link.Canon(v)
	if err != nil {
		return canon.String("not printable")
	}
	return out
}

// trackedFiles is what the repository at root tracks, not Known where its
// history cannot be opened or listed.
func trackedFiles(ctx context.Context, root model.Root, open func() (port.History, error)) audit.TrackedFiles {
	if open == nil {
		return audit.TrackedFiles{}
	}
	h, err := open()
	if err != nil {
		return audit.TrackedFiles{}
	}
	entries, err := h.Files(ctx, root, "")
	if err != nil {
		return audit.TrackedFiles{}
	}
	out := audit.TrackedFiles{Known: true}
	for _, e := range entries {
		switch {
		case e.Submodule:
			out.Submodules = append(out.Submodules, e.Path)
		case !e.Dir:
			out.Paths = append(out.Paths, e.Path)
			if e.Exec {
				out.Runs = append(out.Runs, e.Path)
			}
			if e.Link {
				out.Links = append(out.Links, e.Path)
			}
		}
	}
	return out
}
