package audit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// Weigh says how the entry a plugin read stands against a binding: missing is
// what is wrong with it, "" for nothing, and refers is the rules its body
// refers to that it does not define itself.
type Weigh func(b Binding, e plugin.Entry) (missing string, refers []string)

// maxRuleFiles bounds the plugin calls of one config, maxRuleFolders the
// folders looked at for them over all its items, and maxRuleBytes one file.
const (
	maxRuleFiles   = 500
	maxRuleFolders = 2000
	maxRuleBytes   = 1 << 20
)

// ruleRead is what the rule files of one project config hold.
type ruleRead struct {
	// found is each rule's entries and the file of each, by the rule's key.
	found map[string][]ruleEntry
	// unread is each file or folder that was not read, with why.
	unread []string
	// unsure is why no rule is said to be held, "" for no reason.
	unsure string
	// utils is whether the config names folders of rules to refer to.
	utils bool
	// folders is how many folders were looked at.
	folders int
	// unrun and refused are NotRun of the error that left every rule unread.
	unrun, refused bool
	// uninstalled is that the error was of packages in no folder.
	uninstalled bool
}

type ruleEntry struct {
	file  string
	entry plugin.Entry
}

// judgeRuleFiles is judgeSource for a source with rule files: c is the project
// config.
func judgeRuleFiles(ctx context.Context, in Input, c config, bs []Binding, res *Result) {
	read, why, halt := readRuleFiles(ctx, in, c)
	switch {
	case halt != nil:
		res.Halt = errors.Join(res.Halt, halt)
		return
	case why != "":
		res.NotChecked = append(res.NotChecked, NotChecked{Tool: c.Tool, Why: why, Unrun: read.unrun, Refused: read.refused, Uninstalled: read.uninstalled})
		return
	}
	for _, u := range read.unread {
		res.NotChecked = append(res.NotChecked, NotChecked{Tool: c.Tool, Why: u, Partial: true})
	}
	slices.SortStableFunc(bs, func(x, y Binding) int { return strings.Compare(x.Rule, y.Rule) })
	for _, b := range bs {
		// the rule's own setting is Weigh's to judge; its exceptions are held
		// here, from the folder of the project config
		said := saidSoFar(res)
		if hits := read.found[b.Key]; len(hits) == 1 {
			judgeExcepts(in, c, b, hits[0].entry, res)
		}
		missing, file, unjudged := judgeRule(in, c, read, b)
		row := judgedRow(in, Source{Tool: c.Tool}, b, rowRead{missing, file}, said, res)
		if unjudged != "" {
			row.Why = whyUncompared
		}
		res.Judged = append(res.Judged, row)
		switch {
		case unjudged != "":
			res.NotChecked = append(res.NotChecked, NotChecked{Tool: c.Tool, Why: b.Rule + " was not checked: " + unjudged, Partial: true})
		case missing != "":
			f := Finding{Rule: b.Rule, Tool: b.Tool, Key: b.Key, File: file, Missing: missing}
			if until, ok := lookup(in, b.Rule, file); ok {
				res.Exempt = append(res.Exempt, Exempt{f, until})
				continue
			}
			res.Findings = append(res.Findings, f)
		}
	}
}

// judgeRule says of one binding what is missing and in which file, or why it
// cannot be judged; all "" holds.
func judgeRule(in Input, c config, read ruleRead, b Binding) (missing, file, unjudged string) {
	hits := read.found[b.Key]
	switch {
	case len(hits) > 1:
		files := make([]string, len(hits))
		for i, h := range hits {
			files[i] = h.file
		}
		return "", "", b.Key + " is in " + strings.Join(files, " and ") + ", and the tool refuses an id used twice"
	case len(hits) == 0 && len(read.unread) > 0:
		return "", "", b.Key + " was not found, and not every rule file was read"
	case len(hits) == 0 && b.Off:
		return "", "", ""
	case len(hits) == 0 && !c.Present:
		return "there is no " + c.File + ", so " + b.Key + " is not set", c.File, ""
	case len(hits) == 0:
		return "no rule file has the id " + b.Key, c.File, ""
	}
	h := hits[0]
	if b.Off {
		if h.entry.On {
			return b.Key + " is on, and the rulebook binds it off: " + b.Reason, h.file, ""
		}
		return "", "", ""
	}
	missing, refers := in.Weigh(b, h.entry)
	switch {
	case missing != "":
		return missing, h.file, ""
	case read.unsure != "":
		return "", "", read.unsure
	case read.utils && len(refers) > 0:
		return "", "", b.Key + " refers to " + strings.Join(refers, ", ") + ", which " + c.File + " may define in " + c.RuleFiles.Utils
	}
	return "", "", ""
}

// readRuleFiles reads the rule files of the project config c. why is the
// reason none of the tool's rules can be judged.
func readRuleFiles(ctx context.Context, in Input, c config) (out ruleRead, why string, halt error) {
	out.found = map[string][]ruleEntry{}
	if in.Entries == nil {
		return out, "no plugin of " + c.Tool + " is there to read its config", nil
	}
	if in.Weigh == nil {
		return out, "its rules cannot be compared here", nil
	}
	call, version, why := in.Entries(c.Tool)
	if why != "" {
		return out, why, nil
	}
	// the folder of the config stands before the name, for the caller: the
	// plugin's packages are looked for from there, and it is handed As alone
	as := path.Join(in.Dir, c.RuleFiles.As)
	ask := func(text string) (plugin.EntriesResponse, error) {
		return call(ctx, plugin.PlanRequest{
			ToolVersion: version, Have: []plugin.Result{}, For: plugin.ForConfig, Target: plugin.TargetSource,
			Config: []plugin.Config{{Path: as, Data: &plugin.Bytes{Text: &text}}},
		})
	}
	// A call over no rule tells a plugin that cannot answer from a project
	// that has no rule.
	switch _, err := ask(""); {
	case errors.Is(err, port.ErrNotHeld):
		return out, "", err
	case err != nil:
		out.unrun, out.refused = NotRun(err)
		out.uninstalled = errors.Is(err, port.ErrNoPackages)
		return out, err.Error(), nil
	}
	if !c.Present {
		return out, "", nil
	}
	dirs, why := ruleDirs(c, &out)
	if why != "" {
		return out, why, nil
	}
	root, base := in.Repo, ""
	if in.Root != nil {
		root, base = in.Root, in.Dir
	}
	files := ruleFilesOf(root, base, dirs, c.RuleFiles.Ext, in.Follow, &out)
	if out.folders > maxRuleFolders {
		return out, fmt.Sprintf("%s names more than %d folders to look at", c.File, maxRuleFolders), nil
	}
	if len(files) > maxRuleFiles {
		return out, fmt.Sprintf("%s names folders with more than %d rule files", c.File, maxRuleFiles), nil
	}
	for _, f := range files {
		if err := readRuleFile(root, f, fromFolder(base, f), ask, &out); err != nil {
			return out, "", err
		}
	}
	return out, "", nil
}

// fromFolder is the path of f, a path from the repository's root, from the
// folder base, as every finding's file is named.
func fromFolder(base, f string) string {
	if base == "" {
		return f
	}
	if below, ok := strings.CutPrefix(f, base+"/"); ok {
		return below
	}
	return strings.Repeat("../", strings.Count(base, "/")+1) + f
}

// readRuleFile adds to out the rules of the file f, named name in a finding,
// as ask reads them; a file it cannot read is one of out's unread.
func readRuleFile(root fs.FS, f, name string, ask func(string) (plugin.EntriesResponse, error), out *ruleRead) error {
	data, err := ruleData(root, f)
	if err != nil {
		out.unread = append(out.unread, f+" was not read: "+err.Error())
		return nil
	}
	text := string(data)
	if strings.ToValidUTF8(text, "") != text {
		out.unread = append(out.unread, f+" was not read: it is not UTF-8 text")
		return nil
	}
	got, err := ask(text)
	switch {
	case errors.Is(err, port.ErrNotHeld):
		return err
	case err != nil:
		out.unread = append(out.unread, f+" was not read: "+err.Error()+sizeAfter(err, len(data)))
		return nil
	}
	for _, e := range got.Entries {
		if e.Key == "" {
			out.unread = append(out.unread, f+" holds a rule with no id")
			continue
		}
		out.found[e.Key] = append(out.found[e.Key], ruleEntry{file: name, entry: e})
	}
	return nil
}

// sizeAfter is, for a read that ran out of time, how large the file of n bytes
// is, and "" for any other failure: a huge file and a slow machine end alike.
func sizeAfter(err error, n int) string {
	limit, ok := errors.AsType[*plugin.LimitError](err)
	switch {
	case !ok || limit.What != plugin.LimitTime:
		return ""
	case n >= 1<<20:
		return fmt.Sprintf(" (the file is %.1f MiB)", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf(" (the file is %d KiB)", (n+1<<10-1)>>10)
	default:
		return fmt.Sprintf(" (the file is %d bytes)", n)
	}
}

// ruleData is the content of the rule file f, refused unread when it is larger
// than maxRuleBytes.
func ruleData(root fs.FS, f string) ([]byte, error) {
	info, err := fs.Stat(root, f)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", f, err)
	}
	if info.Size() > maxRuleBytes {
		return nil, fmt.Errorf("it is larger than %d MiB", maxRuleBytes>>20)
	}
	data, err := fs.ReadFile(root, f)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", f, err)
	}
	return data, nil
}

// ruleDirs is the folders the project config names, as it writes them, and
// what of the config makes a held rule unsure.
func ruleDirs(c config, out *ruleRead) (dirs []string, why string) {
	v, err := ordered.ParseAliased(c.Data)
	doc, ok := v.(*ordered.Map)
	if v == nil && err == nil {
		return nil, ""
	}
	if err != nil || !ok {
		return nil, fmt.Sprintf("%s is not a mapping that can be read: %v", c.File, err)
	}
	for _, key := range c.RuleFiles.Unsure {
		if _, set := doc.Get(key); set {
			out.unsure = c.File + " sets " + key + ", which changes what a rule is run on"
			break
		}
	}
	_, out.utils = doc.Get(c.RuleFiles.Utils)
	list, set := doc.Get(c.RuleFiles.Dirs)
	if !set {
		return nil, ""
	}
	items, ok := list.([]any)
	if !ok {
		return nil, c.File + ": " + c.RuleFiles.Dirs + " is not a list"
	}
	for _, item := range items {
		d, ok := item.(string)
		if !ok || d == "" {
			return nil, c.File + ": " + c.RuleFiles.Dirs + " holds an item that is no folder"
		}
		dirs = append(dirs, d)
	}
	return dirs, ""
}

// ruleFilesOf is the rule files below dirs, each a path from root, in the
// order of dirs and then by name. base is the folder of the project config. A
// link on the way to a folder of dirs is followed by follow, as a package
// manager links its packages; one below the folder is not.
func ruleFilesOf(root fs.FS, base string, dirs, ext []string, follow func(string) (string, error), out *ruleRead) []string {
	var files []string
	for _, d := range dirs {
		if climbsPastAName(d) {
			out.unread = append(out.unread, "the folder "+d+" was not read: it has .. after a name, which the tool follows through a link")
			continue
		}
		full := path.Join(base, d)
		if strings.HasPrefix(d, "/") || strings.Contains(d, `\`) || !fs.ValidPath(full) {
			out.unread = append(out.unread, "the folder "+d+" was not read: it is not a folder inside the project, written with /")
			continue
		}
		// plainFolder lists one folder to each name of the path.
		if out.folders += strings.Count(full, "/") + 1; out.folders > maxRuleFolders {
			break
		}
		full, why := followed(follow, full)
		if why == "" {
			why = plainFolder(root, full)
		}
		if why != "" {
			out.unread = append(out.unread, "the folder "+d+" was not read: "+why)
			continue
		}
		files = walkRules(root, full, ext, files, out)
		if len(files) > maxRuleFiles || out.folders > maxRuleFolders {
			break
		}
	}
	return files
}

// followed is the folder dir as follow leads to it, and why it cannot be read,
// "" when it can.
func followed(follow func(string) (string, error), dir string) (at, why string) {
	if follow == nil {
		return dir, ""
	}
	at, err := follow(dir)
	if err != nil {
		return dir, "the links on the way to it cannot be followed inside the project: " + err.Error()
	}
	return at, ""
}

// climbsPastAName is whether d has a ".." after a name. The system goes
// through that name, a link too, before it goes up, and path.Join would drop
// both on paper.
func climbsPastAName(d string) bool {
	named := false
	for s := range strings.SplitSeq(d, "/") {
		switch s {
		case "..":
			if named {
				return true
			}
		case "", ".":
		default:
			named = true
		}
	}
	return false
}

// plainFolder is why dir is no folder reached by folders alone, "" when it is.
// Each name is looked up as written, so a host that folds case answers as one
// that keeps it.
func plainFolder(root fs.FS, dir string) string {
	if dir == "." {
		return ""
	}
	at := "."
	for name := range strings.SplitSeq(dir, "/") {
		es, err := fs.ReadDir(root, at)
		if err != nil {
			return err.Error()
		}
		i := slices.IndexFunc(es, func(e fs.DirEntry) bool { return e.Name() == name })
		at = path.Join(at, name)
		switch {
		case i < 0:
			return "there is no folder " + at
		case es[i].Type()&fs.ModeSymlink != 0:
			return at + " is a link"
		case !es[i].IsDir():
			return at + " is not a folder"
		}
	}
	return ""
}

// walkRules adds to files the rule files of dir and below that the tool reads.
func walkRules(root fs.FS, dir string, ext, files []string, out *ruleRead) []string {
	if out.folders++; out.folders > maxRuleFolders {
		return files
	}
	es, err := fs.ReadDir(root, dir)
	if err != nil {
		out.unread = append(out.unread, "the folder "+dir+" was not read: "+err.Error())
		return files
	}
	for _, e := range es {
		// The files by which the tool passes over others.
		if strings.EqualFold(e.Name(), ".gitignore") || strings.EqualFold(e.Name(), ".ignore") {
			out.unread = append(out.unread, "the folder "+dir+" was not read: it holds "+e.Name()+", which can hide a rule file from the tool")
			return files
		}
	}
	for _, e := range es {
		name := e.Name()
		switch {
		// The tool passes over a hidden folder, and reads a hidden file of
		// its endings.
		case e.IsDir() && strings.HasPrefix(name, "."):
		// The tool passes over a link.
		case e.Type()&fs.ModeSymlink != 0:
			out.unread = append(out.unread, path.Join(dir, name)+" was not read: it is a link")
		case e.IsDir():
			if len(files) <= maxRuleFiles {
				files = walkRules(root, path.Join(dir, name), ext, files, out)
			}
		case e.Type().IsRegular() && slices.Contains(ext, path.Ext(name)):
			files = append(files, path.Join(dir, name))
		}
	}
	return files
}
