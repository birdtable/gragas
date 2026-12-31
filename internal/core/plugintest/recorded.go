package plugintest

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// recording is what one entries case of a tool version holds of a run: the run
// results of its have, whether it also held a read, and the files the run was
// made over, which are the case's config and the files of its reads.
type recording struct {
	have  []plugin.Result
	reads bool
	// bare is that the case holds an empty have.
	bare bool
	over map[string]string
	// built is the files of the package the recording was chosen for.
	built []plugin.BuiltFile
}

// recordedRuns is the recording of every entries case of a tool version. One
// that holds a have stands in for the tool's run, which a plugin whose entries
// come from the tool's own output reads. Only the results of running the tool
// are kept: a read result is the recording's read of other files, which a
// plugin that reads files would read in place of the preset's, so a recording
// of reads alone gives the read-back no result. reads is whether that have held
// a read result: the plugin reads files, so the read-back hands it the preset's
// files as a read; a plugin whose recording holds none reads no files, and is
// given the preset in its config alone, once, as a check would, so the preset is
// not counted twice against the entries cap. One whose have is empty stands only
// where the plugin asks no step over its files, as recordedFor finds.
func recordedRuns(b Bundle, version string) []recording {
	var out []recording
	for _, c := range read(b, plugin.OpEntries) {
		req, ok := c.req.(*plugin.EntriesRequest)
		if !ok || req.ToolVersion != version {
			continue
		}
		rec := recording{over: map[string]string{}, bare: len(req.Have) == 0}
		for _, f := range req.Config {
			if f.Data != nil {
				rec.over[f.Path] = textOf(*f.Data)
			}
		}
		for _, r := range req.Have {
			switch r.Kind {
			case plugin.KindRun:
				rec.have = append(rec.have, r)
			case plugin.KindRead:
				rec.reads = true
				for _, f := range r.Files {
					rec.over[f.Path] = textOf(f.Data)
				}
			}
		}
		out = append(out, rec)
	}
	return out
}

// textOf is the text of b. Bytes that are no text are kept apart from every
// text, since a built file is one.
func textOf(b plugin.Bytes) string {
	if b.Text == nil && b.Base64 != nil {
		return "\xff" + *b.Base64
	}
	if b.Text == nil {
		return ""
	}
	return *b.Text
}

// recordedFor is the recording a package with the built files is read back
// with. What a run printed says what the files it was made over ask, so a run
// stands for a package only where those files are the package's, path and
// bytes. A case with an empty have over those files stands for it too, where
// the package has a built file and the plugin's plan for a config asks no step
// over them for any of the targets: there is no run to record. Where no recording of the version holds
// a run, there is no print to hand over, and the first one with a have says
// how the files are read.
func recordedFor(ctx context.Context, p Caller, version string, targets []plugin.Target, runs []recording, built []plugin.BuiltFile) (recording, bool) {
	files := map[string]string{}
	for _, f := range built {
		files[f.Path] = f.Text
	}
	printed := slices.ContainsFunc(runs, func(rec recording) bool { return len(rec.have) > 0 })
	for _, rec := range runs {
		if (len(rec.have) > 0 || rec.bare) && maps.Equal(rec.over, files) && (!rec.bare || asksNoStep(ctx, p, version, targets, built)) {
			rec.built = built
			return rec, true
		}
	}
	if printed {
		return recording{}, false
	}
	first := runs[slices.IndexFunc(runs, hasHave)]
	first.built = built
	return first, true
}

// hasHave is whether the case of rec holds a have; without one in any case of
// a tool version there is nothing to read back with.
func hasHave(rec recording) bool { return !rec.bare }

// asksNoStep is whether the plugin's plan for a config of the built files asks
// no step for any of the targets. A plan that fails says nothing, and neither
// does one over no file, which reads the tool's defaults, or for no target.
func asksNoStep(ctx context.Context, p Caller, version string, targets []plugin.Target, built []plugin.BuiltFile) bool {
	if len(built) == 0 || len(targets) == 0 {
		return false
	}
	for _, t := range targets {
		plan, err := p.Plan(ctx, plugin.PlanRequest{ToolVersion: version, Config: configOf(built), Have: []plugin.Result{}, For: plugin.ForConfig, Target: t})
		if err != nil || len(plan.Steps) > 0 {
			return false
		}
	}
	return true
}

// targetsOf is the targets the entries of the packages are for.
func targetsOf(pkgs ...plugin.BuildPackage) []plugin.Target {
	var out []plugin.Target
	for _, pkg := range pkgs {
		for _, e := range pkg.Entries {
			out = append(out, e.Target)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// builtFor is the files a build golden builds for a package's folder.
func builtFor(r plugin.BuildResponse, folder string) []plugin.BuiltFile {
	var out []plugin.BuiltFile
	for _, f := range r.Files {
		if f.Role == plugin.RoleBuilt && f.Folder == folder {
			out = append(out, f)
		}
	}
	return out
}

// notCompared says that C23 read nothing back for a package of a case.
func notCompared(name, folder, version string) string {
	if folder == "" {
		folder = "."
	}
	return fmt.Sprintf("case %s: %s: not compared, no entries case of tool version %s records a run over these files", name, folder, version)
}

// roundTripResult is C23 of what is wrong, what a read-back left uncompared,
// and the packages no recording stands for, of which there are compared others.
// A count of those packages is in the first line, which is the one the screen
// shows, and they fail nothing: with none compared and nothing wrong the check
// is not asked of these recordings, which is no pass and does not stop a plugin
// ending done.
func roundTripResult(what, said, passed []string, compared int) model.PluginCheck {
	if len(passed) == 0 {
		out := result(23, what)
		// what was not compared is said after what is wrong, and fails nothing
		out.What = append(out.What, said...)
		return out
	}
	count := fmt.Sprintf("not compared: %d of %d packages of the build goldens", len(passed), len(passed)+compared)
	if compared == 0 && len(what) == 0 {
		return notAsked(23, append([]string{count}, passed...)...)
	}
	out := result(23, what)
	if len(what) > 0 {
		out.What = append([]string{what[0] + " (" + count + ")"}, what[1:]...)
	} else {
		out.What = []string{count}
	}
	out.What = append(append(out.What, said...), passed...)
	return out
}
