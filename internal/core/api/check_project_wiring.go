package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// wiringChecks adds to out which of the hook and CI lines init prints the
// project's files hold. The lines are init's own (ownLines), in plain words as
// a hook or a CI file holds them, and the files they are looked for in are the
// tier table's (wired), under the repository's root and under folder, which
// holds .gragas/. A file is read for the line alone: it is never parsed or
// run, and nothing else of it is said. A line a file holds, outside a line
// that is a comment from its first character, is present. A line no file holds
// is a wiring-missing finding whose fix is the line to paste. When none holds
// it and one could not be read, whether it is there is not known: a row says
// why, and there is no finding. A table with no row for a line reads none.
//
// That is the hook lines'. The CI line is read as a step a workflow runs and
// is held to the merge base besides (ciLine): one that was run there and is not
// now fails, whatever the reason, and so does one found nowhere while a CI file
// git tracks could not be read.
func wiringChecks(ctx context.Context, in wiredProject, tools []model.WiringLine, mask func(string) string, out model.ProjectCheck) model.ProjectCheck {
	words := in.ask.Readers.Words.read
	if words.Missing() != "" {
		return out
	}
	lines, err := ownLines(ProjectWiringAsk{Line: plainWords, Tiers: in.ask.Tiers}, wired{repo: in.repo}, nil)
	if err != nil {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the wiring was not checked: " + err.Error()})
		return out
	}
	for _, wl := range tools {
		place := wired{repo: in.repo}.hook(wl.Tier, wl.Tool, in.ask.Tiers.table.Wired[wl.Tier])
		lines = append(lines, atPlace(wl, place, ""))
	}
	for _, wl := range stopAtTheFirst(lines, words) {
		key, what := wiredAs(wl)
		if places := in.ask.Tiers.table.Wired[key]; len(places) > 0 && !wl.Optional {
			sought := soughtLine{wl, what, mask, places}
			if wl.Kind == model.WiringCI {
				out = ciLine(ctx, in, sought, out)
				continue
			}
			out = wiringLine(in, sought, out)
		}
	}
	return out
}

// plainWords is argv as a hook or a CI file holds it: gragas's own words,
// which need no quoting, whatever shell the run is in.
func plainWords(argv []string) (string, error) { return strings.Join(argv, " "), nil }

// wiredAs is the tier table's key for wl and the name its rows call it by; a
// line that is no hook's and not the CI's has neither.
func wiredAs(wl model.WiringLine) (key, what string) {
	switch wl.Kind {
	case model.WiringHook:
		if wl.Tool != "" {
			return wl.Tier, "the " + wl.Tier + " hook of " + wl.Tool
		}
		return wl.Tier, "the " + wl.Tier + " hook"
	case model.WiringCI:
		return string(wl.Kind), "the CI line"
	default:
		return "", ""
	}
}

// wiredProject is the project whose files are looked in.
type wiredProject struct {
	l    project.Loaded
	ask  ProjectAsk
	repo fs.FS
}

// soughtLine is one wiring line a check looks for, the name its rows call it
// by, the names mask and the places it is looked for in.
type soughtLine struct {
	line   model.WiringLine
	what   string
	mask   func(string) string
	places []string
}

// wiringLine looks for a hook's line in the files its places name and adds
// what it saw.
func wiringLine(in wiredProject, sought soughtLine, out model.ProjectCheck) model.ProjectCheck {
	wl, what, mask := sought.line, sought.what, sought.mask
	files, unread := wiredFiles(in.repo, in.l.Folder, sought.places)
	// the line's own place is read first, and is the one its finding names
	if at := path.Join(in.l.Folder, wl.Place.File); wl.Place.File != "" && slices.Contains(files, at) {
		files = append([]string{at}, slices.DeleteFunc(files, func(f string) bool { return f == at })...)
	}
	var read []string
	for _, file := range files {
		text, err := readCapped(in.repo, file)
		switch {
		case errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(in.repo, file):
		case errors.Is(err, errPastCap):
			unread = append(unread, file+" is larger than the read cap")
		case err != nil:
			unread = append(unread, err.Error())
		case holdsLine(text, wl.Text, in.l.Folder):
			out.Wiring = append(out.Wiring, model.WiringSeen{Line: wl.Text, File: file, Present: true})
			return out
		default:
			read = append(read, file)
		}
	}
	if len(unread) > 0 {
		row := model.NotChecked{Msg: "whether the line of " + what + " is there is not known: " + mask(strings.Join(unread, "; "))}
		// a script's two lines lie in one file and are looked for one after the
		// other: one row says it for both
		out.NotChecked = slices.Compact(append(out.NotChecked, row))
		return out
	}
	if why := unseen(wl.Place); why != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the line of " + what + " was not looked for: " + why})
		return out
	}
	first, msg := "", "no file it is looked for in is there"
	if len(read) > 0 {
		first, msg = read[0], "not in "+strings.Join(read, ", ")
	}
	out.Wiring = append(out.Wiring, model.WiringSeen{Line: wl.Text, File: first})
	f := gateFinding(model.GateWiringMissing, what, first, 0,
		"the line "+strconv.Quote(shownWiring(mask, wl.Text))+" is missing: "+msg,
		"add to "+wl.Where+": "+shownWiring(mask, wl.Text))
	// a hook is each person's own and CI holds, so a missing hook line is printed
	f.Advisory = true
	out.Findings = append(out.Findings, f)
	return out
}

// unseen says why a line that no file holds is not known to be missing, "" where it is: its place is in no file
// gragas knows, or in git's own hook, which is no part of the repository.
func unseen(p model.WiringPlace) string {
	if p.Unknown != "" {
		return p.Unknown
	}
	if path.Dir(p.File) == gitHooks {
		return "git's own hook is not in the repository"
	}
	return ""
}

// wiredFiles are the files places name under the repository's root and under
// folder, which is a clean slash path. A place is a file, or a folder and a
// name pattern, whose matches are the folder's. unread says why a folder could
// not be listed.
func wiredFiles(repo fs.FS, folder string, places []string) (files, unread []string) {
	roots := []string{"."}
	if folder != "" && folder != "." {
		roots = append(roots, folder)
	}
	for _, root := range roots {
		for _, place := range places {
			at := path.Join(root, place)
			if !strings.Contains(path.Base(at), "*") {
				files = append(files, at)
				continue
			}
			found, err := matching(repo, path.Dir(at), path.Base(at))
			if err != nil {
				unread = append(unread, err.Error())
			}
			files = append(files, found...)
		}
	}
	return slices.Compact(files), unread
}

// matching are the files of dir whose names the pattern holds, none when dir
// is not there.
func matching(repo fs.FS, dir, pattern string) ([]string, error) {
	entries, err := fs.ReadDir(repo, dir)
	if errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(repo, path.Join(dir, pattern)) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	var out []string
	for _, e := range entries {
		ok, err := pathglob.Matches(pattern, e.Name())
		if err != nil {
			return nil, fmt.Errorf("the pattern %s: %w", pattern, err)
		}
		if ok {
			out = append(out, path.Join(dir, e.Name()))
		}
	}
	return out, nil
}

// underAFile says whether a part of name's path above it is a regular file, so
// that nothing is at name: .git is a file in a linked worktree.
func underAFile(repo fs.FS, name string) bool {
	for dir := name; dir != "."; dir = path.Dir(dir) {
		info, err := fs.Stat(repo, path.Dir(dir))
		if err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// tried is whether a line holds --try-rulebook, with its value after a blank or
// a =. The quotes of a shell or a CI file are no part of the flag.
func tried(line string) bool {
	line = strings.ReplaceAll(strings.ReplaceAll(line, `"`, ""), `'`, "")
	for _, rest := range strings.Split(line, "--try-rulebook")[1:] {
		if rest == "" || strings.ContainsRune(" \t=", rune(rest[0])) {
			return true
		}
	}
	return false
}

// holdsLine says whether a line of text holds want as written, a line that
// starts with # aside: a hook's or a CI file's comment runs nothing. A command
// with --try-rulebook aside too, on whichever of its lines, those a \ joins,
// the flag is: it judges by a rulebook nobody released. A check that names a
// folder counts where that folder, from the repository's root, is folder, the
// project's own.
func holdsLine(text, want, folder string) bool {
	var command strings.Builder
	held := false // a line of the command holds want
	for l := range strings.SplitSeq(text, "\n") {
		comment := strings.HasPrefix(strings.TrimSpace(l), "#")
		held = held || !comment && strings.Contains(l, want)
		part, goesOn := strings.CutSuffix(l, `\`)
		command.WriteString(part)
		if goesOn && !comment {
			continue
		}
		if held && !tried(command.String()) && onProject(command.String(), want, folder) {
			return true
		}
		held = false
		command.Reset()
	}
	return held && !tried(command.String()) && onProject(command.String(), want, folder)
}

// onProject says whether command, which holds want, runs it on the project in
// folder. Only gragas's own check takes a folder.
func onProject(command, want, folder string) bool {
	if want != "gragas check" {
		return true
	}
	if folder == "" {
		folder = "."
	}
	// the quotes, and every argument of the hook's own, name no folder
	command = strings.NewReplacer(`"`, "", `'`, "", "${@}", "", "${*}", "").Replace(command)
	for _, rest := range strings.Split(command, want)[1:] {
		if named := folderNamed(rest); named == "" || path.Join(named) == folder {
			return true
		}
	}
	return false
}

// folderNamed is the folder the words after a check name, "" where they name
// none. The words end where a shell or a list in a CI file ends the command.
func folderNamed(rest string) string {
	if i := strings.IndexAny(rest, ";&|<>#()[]{},`"); i >= 0 {
		// the number of a redirected stream is no word of the command
		if rest[i] == '<' || rest[i] == '>' {
			rest = strings.TrimRight(rest[:i], "0123456789")
		} else {
			rest = rest[:i]
		}
	}
	words := strings.Fields(rest)
	for i := 0; i < len(words); i++ {
		switch word := words[i]; {
		case word == "--config" || word == "--run-point" || word == "--fail-on":
			i++
		case strings.HasPrefix(word, "-") || word == "$@" || word == "$*":
		default:
			return word
		}
	}
	return ""
}
