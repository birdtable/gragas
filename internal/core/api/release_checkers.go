package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// checkersTable is the file of a rulebook folder that names each checker the
// repository holds under checkers/ at its root.
const checkersTable = "checkers.jsonl"

// checkerDirs are what a release takes its checks from: the folders typed for
// --checkers and --go-analyzers, and the base.
type checkerDirs struct {
	built, analyzers string
	taken            takenCode
}

// compiledCheckers reads the checkers the release holds: a folder below dir,
// the one --checkers names, for each row of the rulebook's checkers.jsonl, and
// no other. It answers the folders, and each checker as the changelog lists it.
// The row named go-analyzers is the folder --go-analyzers names, never one
// below dir: it is listed here and not among the folders answered, which the
// owner's inputs already write. A rulebook that holds checkers and is given no
// folder is refused, and so is that row without --go-analyzers, and
// --go-analyzers without the row. So is a folder below dir whose files are not
// those of checkers/<name>/dist at root, which a proof of the checker is keyed
// by.
func compiledCheckers(ctx context.Context, p port.Ports, root model.Root, bookDir string, of checkerDirs) ([]OwnerFolder, []model.CheckerRecord, error) {
	dir, analyzers, taken := of.built, of.analyzers, of.taken
	rows, err := builtCheckerRows(ctx, p, root, bookDir)
	if err != nil {
		return nil, nil, err
	}
	// a check taken from a base is listed, and built by nobody here
	rows = slices.DeleteFunc(rows, func(r model.CheckerRecord) bool {
		return slices.ContainsFunc(taken.rows, func(b model.CheckerRecord) bool { return b.Name == r.Name })
	})
	code, rows, err := analyzersRow(p, rows, analyzers)
	if err != nil {
		return nil, nil, err
	}
	if dir == "" {
		if err := needsNoFolder(p.Tree, root, rows, code, len(taken.rows) > 0); err != nil {
			return nil, nil, err
		}
		return nil, withTaken(code, taken), nil
	}
	built, name, err := builtFolders(p, dir)
	if err != nil {
		return nil, nil, err
	}
	var folders []OwnerFolder
	for _, r := range rows {
		if !built[r.Name] {
			return nil, nil, checkerRefusal("build it into that folder, or take its row out of "+checkersTable,
				"%s names the checker %s, and %s holds no files of it", checkersTable, model.ShownApart(r.Name), name)
		}
		delete(built, r.Name)
		at := path.Join(dir, r.Name)
		if r.Digest, err = provenDigest(p, root, r, at); err != nil {
			return nil, nil, err
		}
		folders, code = append(folders, OwnerFolder{Name: r.Name, Dir: at}), append(code, r)
	}
	if len(built) > 0 {
		extra := slices.Sorted(func(yield func(string) bool) {
			for n := range built {
				if !yield(n) {
					return
				}
			}
		})
		return nil, nil, checkerRefusal("add its row to "+checkersTable+", or take its folder out",
			"%s holds %s, which no row of %s names", name, model.ShownApart(extra[0]), checkersTable)
	}
	return folders, withTaken(code, taken), nil
}

// withTaken is code with the checks taken from a base, by name.
func withTaken(code []model.CheckerRecord, taken takenCode) []model.CheckerRecord {
	code = append(code, taken.rows...)
	slices.SortFunc(code, func(a, b model.CheckerRecord) int { return strings.Compare(a.Name, b.Name) })
	return code
}

// needsNoFolder refuses a rulebook whose checkers, the rows but the analyzers'
// in code, are to be released and are given no --checkers folder.
func needsNoFolder(tree port.Tree, root model.Root, rows, code []model.CheckerRecord, taken bool) error {
	held, err := tree.Stat(root, folderCheckers)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("look for %s: %w", folderCheckers, err)
	}
	// a checkers/ whose one row is the analyzers' needs no --checkers
	if len(rows) > 0 || err == nil && held.Dir && len(code) == 0 && !taken {
		return checkerRefusal("give each checker a row in "+checkersTable+", build the checkers, then give --checkers the folder that holds one folder for each, an empty one where none is to be released",
			"the rulebook holds checkers, and no --checkers folder is given")
	}
	return nil
}

// analyzersRow holds --go-analyzers and the row named go-analyzers to each
// other. It answers that row with its digest, and the rows without it.
func analyzersRow(p port.Ports, rows []model.CheckerRecord, analyzers string) (code, rest []model.CheckerRecord, err error) {
	at := slices.IndexFunc(rows, func(r model.CheckerRecord) bool { return r.Name == release.GoAnalyzers })
	switch {
	case at < 0 && analyzers != "":
		return nil, nil, checkerRefusal("add the row "+release.GoAnalyzers+" to "+checkersTable+", or leave --go-analyzers out",
			"--go-analyzers is given, and no row of %s is named %s", checkersTable, release.GoAnalyzers)
	case at >= 0 && analyzers == "":
		return nil, nil, checkerRefusal("give --go-analyzers the folder of the analyzers, or take the row out of "+checkersTable,
			"%s names %s, and no --go-analyzers folder is given", checkersTable, release.GoAnalyzers)
	case at >= 0:
		r := rows[at]
		if r.Digest, _, err = checkerDigest(p, r.Name, analyzers); err != nil {
			return nil, nil, err
		}
		return []model.CheckerRecord{r}, slices.Delete(rows, at, at+1), nil
	}
	return nil, rows, nil
}

// builtFolders are the names of the folders the checkers folder dir holds,
// and the name it is shown by.
func builtFolders(p port.Ports, dir string) (map[string]bool, string, error) {
	top, name, err := openTyped(p.Tree, "checkers folder", dir)
	if err != nil {
		return nil, "", err
	}
	entries, err := p.Tree.List(top, "", model.Every)
	if err != nil {
		return nil, "", fmt.Errorf("list the checkers folder %s: %w", name, folderCause(dir, err))
	}
	built := map[string]bool{}
	for _, e := range entries {
		head, _, below := strings.Cut(e.Path, "/")
		if !below && !e.Dir {
			return nil, "", checkerRefusal("give a folder that holds one folder for each checker, and nothing else",
				"the checkers folder %s holds the file %s", name, model.ShownApart(e.Path))
		}
		built[head] = true
	}
	if built[release.GoAnalyzers] {
		return nil, "", checkerRefusal("take that folder out, and give the analyzers by --go-analyzers",
			"%s holds %s, which is given by --go-analyzers and not here", name, release.GoAnalyzers)
	}
	return built, name, nil
}

// checkerRefusal is a refusal of the checkers to release, and what to do about
// it.
func checkerRefusal(hint, format string, args ...any) error {
	return &release.Refusal{Msg: fmt.Sprintf(format, args...), Hint: hint, Advice: true}
}

// checkerDigest is the digest of the files of the checker name in the folder
// typed, which holds no .git, and those files.
func checkerDigest(p port.Ports, name, typed string) (string, []model.File, error) {
	root, shown, err := openTyped(p.Tree, "checker folder", typed)
	if err != nil {
		return "", nil, err
	}
	if err := holdsNoGit(p, root, typed, shown); err != nil {
		return "", nil, err
	}
	files, err := filesBelow(p, root, "", "")
	if err != nil {
		return "", nil, fmt.Errorf("read the checker folder %s: %w", shown, folderCause(typed, err))
	}
	d, err := release.CodeDigest(files)
	if err != nil {
		return "", nil, &release.Refusal{Msg: fmt.Sprintf("the checker %s: %s", model.ShownApart(name), err), Hint: "give the checker's built files", Advice: true}
	}
	return d, files, nil
}

// checkerRowNames are the names the rows of checkers.jsonl at the root give,
// none when it has none. A line that names no checker names nothing here: the
// release refuses it.
func checkerRowNames(tree port.Tree, root model.Root) ([]string, error) {
	data, err := tree.Read(root, checkersTable)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", checkersTable, err)
	}
	var out []string
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		doc, err := ordered.ParseJSON(line)
		if row, ok := doc.(*ordered.Map); err == nil && ok && checkerName(row.Str("name")) {
			out = append(out, row.Str("name"))
		}
	}
	return out, nil
}

// plannedCheckers is compiledCheckers for the plan of ask, with the history
// ask opens where a row of the rulebook's checkers.jsonl names tests.
func plannedCheckers(ctx context.Context, p port.Ports, ask ReleaseAsk, bookDir string, taken takenCode) ([]OwnerFolder, []model.CheckerRecord, error) {
	if ask.OpenHistory != nil {
		named, err := rowsNameTests(p.Tree, ask.Root, bookDir)
		if err != nil {
			return nil, nil, err
		}
		if named {
			p.History = ask.OpenHistory()
		}
	}
	return compiledCheckers(ctx, p, ask.Root, bookDir, checkerDirs{built: ask.Inputs.CheckersDir, analyzers: ask.Inputs.GoAnalyzers, taken: taken})
}

// rowsNameTests says whether a row of the rulebook's checkers.jsonl names
// tests. A line that names no checker is left to the reading that refuses it.
func rowsNameTests(tree port.Tree, root model.Root, bookDir string) (bool, error) {
	at := below(bookDir, checkersTable)
	data, err := tree.Read(root, at)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", at, err)
	}
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		doc, err := ordered.ParseJSON(line)
		if row, ok := doc.(*ordered.Map); err == nil && ok && row.Str("tests") != "" {
			return true, nil
		}
	}
	return false, nil
}

// builtCheckerRows are the rows of the rulebook's checkers.jsonl, none when it has
// no such file. A name that is not one path segment is refused.
func builtCheckerRows(ctx context.Context, p port.Ports, root model.Root, bookDir string) ([]model.CheckerRecord, error) {
	at := below(bookDir, checkersTable)
	data, err := p.Tree.Read(root, at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", at, err)
	}
	var out []model.CheckerRecord
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		doc, err := ordered.ParseJSON(line)
		row, ok := doc.(*ordered.Map)
		if err != nil || !ok || !checkerName(row.Str("name")) {
			return nil, &release.Refusal{Msg: at + " holds a line that names no checker a release can hold", Hint: "run gragas check", Advice: true}
		}
		r := model.CheckerRecord{Name: row.Str("name"), Tool: row.Str("tool"), Publisher: row.Str("publisher"), Licence: row.Str("licence"), From: row.Str("from")}
		if r.TestsPresent, err = rowTested(ctx, p.History, root, r.Name, row.Str("tests")); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b model.CheckerRecord) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// rowTested says whether tests, the path a row of checkers.jsonl names below
// the folder of the checker name at the repository's root, holds a committed
// file with more than white space in it, as HEAD has it. "" names none, and a
// path that is not below that folder is refused.
func rowTested(ctx context.Context, h port.History, root model.Root, name, tests string) (bool, error) {
	if tests == "" {
		return false, nil
	}
	clean := strings.TrimSuffix(tests, "/")
	if clean == "." || !fs.ValidPath(clean) {
		return false, checkerRefusal("name the tests by a path below the checker's folder",
			"%s gives the checker %s the tests %s, which is no path below %s/%s", checkersTable, model.ShownApart(name), model.ShownApart(tests), folderCheckers, name)
	}
	base := path.Join(folderCheckers, name)
	files, err := h.Files(ctx, root, "HEAD")
	if errors.Is(err, port.ErrNoRev) {
		return false, nil // nothing is committed yet
	}
	if err != nil {
		return false, fmt.Errorf("list the committed files of %s: %w", base, err)
	}
	at := path.Join(base, clean)
	for _, e := range files {
		if e.Link || e.Submodule || e.Path != at && !strings.HasPrefix(e.Path, at+"/") {
			continue
		}
		data, err := h.Blob(ctx, root, "HEAD", e.Path)
		if errors.Is(err, port.ErrPastCap) {
			return true, nil
		}
		if err != nil {
			return false, fmt.Errorf("read %s at HEAD: %w", e.Path, err)
		}
		if len(bytes.TrimSpace(data)) > 0 {
			return true, nil
		}
	}
	return false, nil
}
