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
)

// readEntryFolders holds a config that names folders of files, one or more
// entries to a file, to the bindings of its tool. The files the tool would load
// from the folders at the Source's Folders key are joined as the documents of
// one YAML file named ReadAs, which the tool's plugin reads as it reads any
// config (readEntries). With no config the file is empty: asked with no config,
// a plugin would read a file of that name at the root, which the tool does not
// load.
//
// The check follows the folders as the tool does: every folder below them but a
// hidden one, the files of the Source's Extensions, hidden ones too. What it
// cannot follow as the tool does is not checked, never passed: a folder that is
// not there or leaves the repository, a symbolic link, an ignore file that may
// leave a file out, and more than one read of files may give (plugin's
// MaxReadFiles, MaxFile and MaxFiles). A config that sets one of the Source's
// Refused keys is not checked either.
func readEntryFolders(ctx context.Context, in Input, c config) (verdict, string, error) {
	text, why := "", ""
	if c.Present {
		text, why = folderFiles(in.Repo, c)
	}
	if why != "" {
		return nil, why, nil
	}
	sent := c
	sent.File, sent.Data, sent.Present = c.ReadAs, []byte(text), true
	on, why, halt := entriesOn(ctx, in, sent)
	if halt != nil {
		return nil, "", halt
	}
	if why != "" {
		if strings.Contains(why, c.ReadAs) {
			why += " (the files in the " + c.Folders + " of " + c.File + " are read as one file, " + c.ReadAs + ")"
		}
		return nil, why, nil
	}
	return func(b Binding) string {
		if _, held := on[b.Key]; !held && !b.Off && c.Present {
			return "no file in the " + c.Folders + " of " + c.File + " holds the entry " + b.Key
		}
		return judgeEntry(on, c, b)
	}, "", nil
}

// folderFiles is the text of every file the folders of the config lead to, as
// one YAML file of documents, or why the check cannot read them.
func folderFiles(repo fs.FS, c config) (string, string) {
	v, err := ordered.ParseAliased(c.Data)
	if err != nil {
		return "", fmt.Sprintf("%s cannot be read as a mapping: %v", c.File, err)
	}
	doc, ok := v.(*ordered.Map)
	if !ok {
		return "", c.File + " is not a mapping"
	}
	for _, key := range c.Refused {
		if _, set := doc.Get(key); set {
			return "", c.File + " sets " + key + ", which has the tool load code, so its files are not read"
		}
	}
	notFolders := "the " + c.Folders + " of " + c.File + " is not a list of folders"
	listed, _ := doc.Get(c.Folders)
	folders, isList := listed.([]any)
	if listed != nil && !isList {
		return "", notFolders
	}
	read := folderRead{repo: repo, extensions: c.Extensions}
	for _, f := range folders {
		name, isName := f.(string)
		if !isName {
			return "", notFolders
		}
		dir := folderPath(name)
		if !fs.ValidPath(dir) || strings.Contains(name, `\`) {
			return "", fmt.Sprintf("%s names %q, which is not a folder inside the repository", c.File, name)
		}
		if why := read.folder(dir); why != "" {
			return "", why
		}
	}
	return strings.Join(read.texts, "\n---\n"), ""
}

// folderPath is name without the "./" it opens with and the "/" it ends on; what
// else is no clean path inside the repository, fs.ValidPath refuses.
func folderPath(name string) string {
	for strings.HasPrefix(name, "./") {
		name = strings.TrimPrefix(name, "./")
	}
	return strings.TrimSuffix(name, "/")
}

// folderRead gathers the files of the folders, within the bounds of a read of
// files.
type folderRead struct {
	repo       fs.FS
	extensions []string
	texts      []string
	bytes      int
}

// folder adds the files of dir, a clean slash path inside the repository, and
// says why it cannot, "" when it did.
func (r *folderRead) folder(dir string) string {
	if why := realFolder(r.repo, dir); why != "" {
		return why
	}
	var why string
	stop := errors.New("stop")
	err := fs.WalkDir(r.repo, dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case p == dir:
			return nil
		}
		why = r.entry(p, d)
		switch {
		case why != "":
			return stop
		case d.IsDir() && hidden(d.Name()):
			return fs.SkipDir
		}
		return nil
	})
	if err != nil && !errors.Is(err, stop) {
		return fmt.Sprintf("the folder %s could not be read: %v", dir, err)
	}
	return why
}

func hidden(name string) bool { return strings.HasPrefix(name, ".") }

// entry adds the file at p, when it is one the tool loads.
func (r *folderRead) entry(p string, d fs.DirEntry) string {
	name := d.Name()
	link := d.Type()&fs.ModeSymlink != 0
	switch {
	case d.IsDir():
		return ""
	case link:
		return p + " is a symbolic link, which check does not follow"
	case name == ".gitignore" || name == ".ignore":
		return ignores(r.repo, p, d)
	case !slices.Contains(r.extensions, path.Ext(name)):
		return ""
	case !d.Type().IsRegular():
		return p + " is not a regular file"
	case len(r.texts) == plugin.MaxReadFiles:
		return fmt.Sprintf("the folders hold more than %d files", plugin.MaxReadFiles)
	}
	data, why := capped(r.repo, p, d)
	if why != "" {
		return why
	}
	if r.bytes += len(data); r.bytes > plugin.MaxFiles {
		return fmt.Sprintf("the files of the folders are over %d bytes in all", plugin.MaxFiles)
	}
	if strings.ToValidUTF8(string(data), "") != string(data) {
		return p + " is not UTF-8 text"
	}
	r.texts = append(r.texts, strings.TrimPrefix(string(data), "\ufeff"))
	return ""
}

// capped is the bytes of the file of d at p, or why it is not read: a file over
// MaxFile is refused by its size, before it is read.
func capped(repo fs.FS, p string, d fs.DirEntry) ([]byte, string) {
	info, err := d.Info()
	if err == nil && info.Size() > plugin.MaxFile {
		return nil, fmt.Sprintf("%s is over %d bytes", p, plugin.MaxFile)
	}
	var data []byte
	if err == nil {
		data, err = fs.ReadFile(repo, p)
	}
	if err != nil {
		return nil, fmt.Sprintf("%s could not be read: %v", p, err)
	}
	return data, ""
}

// ignores says why the ignore file at p keeps the check from knowing what the
// tool loads: any line of it may leave a file out. One of comments leaves none.
func ignores(repo fs.FS, p string, d fs.DirEntry) string {
	data, why := capped(repo, p, d)
	if why != "" {
		return why
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if t := strings.TrimSpace(line); t != "" && !strings.HasPrefix(t, "#") {
			return p + " may leave a file out of what the tool loads, which check does not read"
		}
	}
	return ""
}

// realFolder says why dir is no folder of the repository's own: each name of
// it is there, a folder, and no symbolic link.
func realFolder(repo fs.FS, dir string) string {
	if dir == "." {
		return ""
	}
	at := "."
	for name := range strings.SplitSeq(dir, "/") {
		entries, err := fs.ReadDir(repo, at)
		if err != nil {
			return fmt.Sprintf("the folder %s could not be read: %v", at, err)
		}
		at = path.Join(at, name)
		i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name })
		switch {
		case i < 0:
			return "there is no folder " + at + ", and the tool stops on that"
		case entries[i].Type()&fs.ModeSymlink != 0:
			return at + " is a symbolic link, which check does not follow"
		case !entries[i].IsDir():
			return at + " is no folder"
		}
	}
	return ""
}
