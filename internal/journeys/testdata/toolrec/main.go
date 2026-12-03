// Command toolrec stands where a tool's program stands and either runs the
// real program and keeps what it did (record), or does again what a kept run
// did without running anything (replay). The journeys that prove a rulebook
// with a real tool record on CI, with the real program, and every other run
// replays what was recorded there, so no machine but CI's runs the tool.
//
// It names no tool: what it stands for, and how, is in a file beside it, the
// program's own path without its extension and with ".toolrec", one setting a
// line:
//
//	mode record|replay
//	real <the real program>      (record)
//	dir <the recordings folder>
//	misses <a file>              (replay: why a run had no recording)
//	runs <a file>                (a line for each run, record or replay)
//
// A run is keyed by its arguments and by every file of the folder it is run
// in, each by its path and its bytes, with that folder written as the word
// /scratch wherever an argument holds it. A recording holds the key's parts,
// the exit code, standard output and standard error, and the files the run
// wrote or changed in its folder, each with the folder written as the word,
// and a replay writes the folder back in. Nothing else of the machine is in a
// key, so a run recorded on one machine replays on any other.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// word is what the run's folder is written as in a key and a recording.
const word = "/scratch"

// maxFiles bounds the folder a run is keyed by: a folder bigger than this is
// not a tool's scratch folder, and toolrec refuses it.
const maxFiles = 2000

// Exit codes of toolrec's own, outside what a tool exits with.
const (
	codeMiss   = 97 // replay: no recording for this run
	codeBroken = 96 // toolrec could not do what its settings ask
)

// file is one file of the run's folder: its path, slash-separated, below the
// folder, and the sha256 of its bytes.
type file struct {
	Path string `json:"path"`
	Sum  string `json:"sum"`
}

// wrote is one file the run wrote or changed in its folder.
type wrote struct {
	Path string `json:"path"`
	Data string `json:"data"`
}

// recording is one run as kept.
type recording struct {
	Argv   []string `json:"argv"`
	Files  []file   `json:"files"`
	Exit   int      `json:"exit"`
	Stdout string   `json:"stdout"`
	Stderr string   `json:"stderr"`
	Wrote  []wrote  `json:"wrote,omitempty"`
}

func main() { os.Exit(run()) }

func run() int {
	set, err := settings()
	if err != nil {
		return broken(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return broken(err)
	}
	forms := folderForms(cwd)
	argv := make([]string, 0, len(os.Args)-1)
	for _, a := range os.Args[1:] {
		argv = append(argv, argWord(a, forms))
	}
	files, err := listFiles(cwd)
	if err != nil {
		return broken(err)
	}
	key := keyOf(argv, files)
	if err := appendLine(set["runs"], strings.Join(argv, " ")); err != nil {
		return broken(err)
	}
	switch set["mode"] {
	case "record":
		return record(set, cwd, forms, argv, files, key)
	case "replay":
		return replay(set, cwd, argv, files, key)
	}
	return broken(fmt.Errorf("mode is record or replay, not %q", set["mode"]))
}

// settings reads the file beside the program.
func settings() (map[string]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	name := strings.TrimSuffix(exe, filepath.Ext(exe)) + ".toolrec"
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	set := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		if ok {
			set[k] = strings.TrimSpace(v)
		}
	}
	if set["dir"] == "" {
		return nil, fmt.Errorf("%s names no dir", name)
	}
	return set, nil
}

// folderForms are the spellings of the run's folder an argument or an output
// may hold, longest first: as given, its links resolved, and each with
// forward slashes.
func folderForms(cwd string) []string {
	forms := []string{cwd, filepath.ToSlash(cwd)}
	if real, err := filepath.EvalSymlinks(cwd); err == nil {
		forms = append(forms, real, filepath.ToSlash(real))
	}
	slices.SortFunc(forms, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(forms)
}

// toWord is s with the run's folder written as the word.
func toWord(s string, forms []string) string {
	for _, f := range forms {
		s = strings.ReplaceAll(s, f, word)
	}
	return s
}

// argWord is an argument with the run's folder written as the word. An
// argument that held the folder is a path below it, so its separators are
// made forward slashes, and it is one text on every system. An output is not
// a path, and keeps its backslashes, which may be a format's escapes.
func argWord(s string, forms []string) string {
	out := toWord(s, forms)
	if out != s {
		out = strings.ReplaceAll(out, `\`, "/")
	}
	return out
}

// fromWord is s with the word written as the run's folder.
func fromWord(s, cwd string) string {
	return strings.ReplaceAll(s, word, filepath.ToSlash(cwd))
}

// listFiles is every regular file below dir, in path order.
func listFiles(dir string) ([]file, error) {
	var out []file
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		if len(out) == maxFiles {
			return fmt.Errorf("%s holds more than %d files", dir, maxFiles)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		out = append(out, file{Path: filepath.ToSlash(rel), Sum: hex.EncodeToString(sum[:])})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

// keyOf is the name of the recording of a run.
func keyOf(argv []string, files []file) string {
	b, err := json.Marshal(struct {
		Argv  []string `json:"argv"`
		Files []file   `json:"files"`
	}{argv, files})
	if err != nil {
		panic(err) // strings alone
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

// record runs the real program as this one was run, keeps what it did, and
// exits as it did.
func record(set map[string]string, cwd string, forms, argv []string, before []file, key string) int {
	if set["real"] == "" {
		return broken(errors.New("record names no real program"))
	}
	var out, errb bytes.Buffer
	c := exec.Command(set["real"], os.Args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, io.MultiWriter(os.Stdout, &out), io.MultiWriter(os.Stderr, &errb)
	err := c.Run()
	var exit *exec.ExitError
	code := 0
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		return broken(err)
	}
	after, err := listFiles(cwd)
	if err != nil {
		return broken(err)
	}
	r := recording{Argv: argv, Files: before, Exit: code, Stdout: toWord(out.String(), forms), Stderr: toWord(errb.String(), forms)}
	had := map[string]string{}
	for _, f := range before {
		had[f.Path] = f.Sum
	}
	for _, f := range after {
		if had[f.Path] == f.Sum {
			continue
		}
		b, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(f.Path)))
		if err != nil {
			return broken(err)
		}
		r.Wrote = append(r.Wrote, wrote{Path: f.Path, Data: toWord(string(b), forms)})
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return broken(err)
	}
	if err := writeAtomic(filepath.Join(set["dir"], key+".json"), append(b, '\n')); err != nil {
		return broken(err)
	}
	return code
}

// replay does again what the recording of this run did.
func replay(set map[string]string, cwd string, argv []string, files []file, key string) int {
	b, err := os.ReadFile(filepath.Join(set["dir"], key+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		miss(set, argv, files)
		fmt.Fprintf(os.Stderr, "toolrec: no recording of this run (%s)\n", key)
		return codeMiss
	}
	if err != nil {
		return broken(err)
	}
	var r recording
	if err := json.Unmarshal(b, &r); err != nil {
		return broken(err)
	}
	for _, w := range r.Wrote {
		p := filepath.Join(cwd, filepath.FromSlash(w.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return broken(err)
		}
		if err := os.WriteFile(p, []byte(fromWord(w.Data, cwd)), 0o600); err != nil {
			return broken(err)
		}
	}
	_, _ = io.WriteString(os.Stdout, fromWord(r.Stdout, cwd))
	_, _ = io.WriteString(os.Stderr, fromWord(r.Stderr, cwd))
	return r.Exit
}

// miss appends to the misses file what this run was, and how it differs from
// each recording of the same arguments, so a journey can say why it missed.
func miss(set map[string]string, argv []string, files []file) {
	if set["misses"] == "" {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "no recording for argv %q over %d files\n", argv, len(files))
	entries, _ := os.ReadDir(set["dir"])
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(set["dir"], e.Name()))
		if err != nil {
			continue
		}
		var r recording
		if json.Unmarshal(data, &r) != nil || !slices.Equal(r.Argv, argv) {
			continue
		}
		fmt.Fprintf(&b, "  %s has these arguments; its files differ:\n", e.Name())
		for _, d := range differ(r.Files, files) {
			fmt.Fprintf(&b, "    %s\n", d)
		}
	}
	_ = appendLine(set["misses"], strings.TrimSuffix(b.String(), "\n"))
}

// differ is each path whose file is in one list and not the other, or in
// both with other bytes.
func differ(kept, now []file) []string {
	k, n := map[string]string{}, map[string]string{}
	for _, f := range kept {
		k[f.Path] = f.Sum
	}
	for _, f := range now {
		n[f.Path] = f.Sum
	}
	var out []string
	for p, s := range k {
		switch t, ok := n[p]; {
		case !ok:
			out = append(out, p+": recorded, not here")
		case t != s:
			out = append(out, p+": other bytes")
		}
	}
	for p := range n {
		if _, ok := k[p]; !ok {
			out = append(out, p+": here, not recorded")
		}
	}
	sort.Strings(out)
	return out
}

// writeAtomic writes data to name by a file beside it and a rename, so two
// runs of one key never leave half a recording.
func writeAtomic(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".toolrec-*")
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}

// broken says why toolrec could not run and exits with its own code.
func broken(err error) int {
	fmt.Fprintln(os.Stderr, "toolrec:", err)
	return codeBroken
}

// appendLine adds line to the file name, made if need be; no name, no line.
func appendLine(name, line string) error {
	if name == "" {
		return nil
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
