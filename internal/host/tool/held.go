package tool

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-proc/proc"

	"github.com/birdtable/gragas/internal/exit"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A sandboxed step, and with Config.Block every run that asks a tool its
// version, is started as gragas's own binary, Config.Self,
// with exit.HeldWord and the argv exit.Held writes: the held child, which
// sets go-proc's block with the run's files held to the folders the argv
// names and execs the tool (host/sandbox's Child). It goes through proc.Run
// as every run does, so the run's deadline, cap and memory limit hold the
// child and, once it execs, the tool behind the block. This package imports
// no other adapter and nothing of go-proc's sandbox: the child is the
// product's one caller of the block.
//
// The child answers on a code file the parent makes for the one run,
// exclusive at mode 0600, in a fresh folder of its own outside every granted
// folder (wrap). The parent reads it by the handle it made it with, never
// by its name again, after the run (verdict): exit.HeldArmed is a tool that
// ran, exit.HeldNoBlock a block this machine could not set, and anything
// else, the file empty or longer than one byte among them, a tool that did
// not run. The tool cannot forge the answer toward armed: the file is
// beneath no folder the block grants it, so it cannot reach it by name, and
// the child's descriptor of it is closed at the exec (go-proc closes every
// descriptor above stderr), so it holds none. What it could reach, its own
// output and its exit code, are read only once the file says armed.

// holding is the folders the block of a held run is set with: absolute and
// clean, in this system's form, each named once (sandbox.Folders).
type holding struct{ rw, ro []string }

// heldPrefix starts the name of each held run's own folder.
const heldPrefix = "held-"

// codeName is the code file's name in a held run's own folder.
const codeName = "code"

// wrapper is one held run's own folder and its code file, held open by the
// parent from the moment it made it.
type wrapper struct {
	dir    string
	code   *os.File
	remove func() error
	tool   *Tool // nil in a test of the answer alone
}

// noOpenSSLConf is the file below a held run's Home that OpenSSL is told its
// config is, where gragas makes none.
const noOpenSSLConf = "no-openssl.cnf"

// heldEnv is what a run behind the block is told beside env's names, home
// being its Home: that OpenSSL's config file is one that is not there. A
// program built with OpenSSL reads the machine's at its start, /etc/ssl's on
// most of Linux; behind the block that file is there and may not be read, and
// node then ends with 13 before it reads its script, where it goes on when
// there is no such file. The other way is to grant the machine's folder,
// which holds its keys too, so nothing is granted for this.
//
// It is told too that its certificates are in the file certs of that Home
// (writeNoCerts). A program that reads the machine's finds none behind the
// block, and some end at their start for that though they reach no server. No
// folder is granted for this either. Both come last, so no cache variable of a
// grant replaces them. The start check's run is told of no certificates, certs
// "": its probe reads none, and it has no Home for the file.
func heldEnv(home, certs string) []string {
	below := filepath.FromSlash(home)
	told := []string{envOpenSSLConf + "=" + filepath.Join(below, noOpenSSLConf)}
	if certs != "" {
		told = append(told, envSSLCertFile+"="+filepath.Join(below, certs))
	}
	return told
}

// writeNoCerts writes noCertificate to the file name below
// the Home h, which must not be there yet, at mode 0600, with no link
// followed (confine.Open), and answers the call that removes it.
func writeNoCerts(h, name string) (remove func() error, err error) {
	root, err := os.OpenRoot(filepath.FromSlash(h))
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := confine.Open(root, name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("confine open: %w", err)
	}
	remove = func() error { return removeNoCerts(h, name) }
	_, err = f.WriteString(noCertificate)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, errors.Join(err, remove())
	}
	return remove, nil
}

// removeNoCerts removes the file name below the Home h, with no link followed
// (confine.Remove).
func removeNoCerts(h, name string) (err error) {
	root, err := os.OpenRoot(filepath.FromSlash(h))
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if err := confine.Remove(root, name); err != nil {
		return fmt.Errorf("confine remove: %w", err)
	}
	return nil
}

// wrap turns cmd, the tool's run, into the held child's: Config.Self with
// the argv exit.Held writes for l's folders and the tool's path and words.
// It makes the run's own folder (hosttrust.FreshFolder) and refuses it,
// "not run" naming it, when it is beneath a granted folder, since go-proc
// refuses a probe's folder there and the cell would read "sandbox missing"
// for what is the grant's fault; then the code file, exclusive at mode 0600,
// with no link followed (confine.Open). Nothing is started here.
func (t *Tool) wrap(l launch, cmd *proc.Cmd) (*wrapper, error) {
	self := filepath.FromSlash(t.cfg.Self)
	if self == "" || !filepath.IsAbs(self) || filepath.Clean(self) != self {
		return nil, refused(l.asksFor()+", which starts it through gragas's own binary, and this build was given no absolute path to it ("+hosttrust.Quote(t.cfg.Self)+")",
			"run gragas from its installed binary"+l.orIsolated(t.cfg.Block))
	}
	grants := slices.Concat(l.hold.rw, l.hold.ro)
	above := grants
	if l.shape == shapeVersion {
		// A version run's own folder is a fresh one too, so both have one parent:
		// it is left out of what that parent is kept apart from, and apart below
		// holds the new folder to it as to every other grant.
		above = slices.DeleteFunc(slices.Clone(grants), func(p string) bool { return p == filepath.Clean(l.dir) })
	}
	dir, remove, err := t.freshFolder(granted(above), heldPrefix)
	if err != nil {
		return nil, refused(l.heldRun()+" could not be given a temporary folder of its own apart from the folders it is granted: "+err.Error(),
			"set TMPDIR to a folder outside every folder the step is granted")
	}
	if err := apart(dir, grants); err != nil {
		return nil, errors.Join(refused(l.heldRun()+" has its temporary folder "+hosttrust.Quote(dir)+" "+err.Error(),
			"set TMPDIR to a folder outside every folder the step is granted"), cleanup(remove))
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s: its folder %s: %w", l.heldRun(), hosttrust.Quote(dir), err), cleanup(remove))
	}
	code, err := confine.Open(root, codeName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if cerr := root.Close(); err == nil && cerr != nil {
		err = errors.Join(cerr, code.Close())
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s: its code file in %s: %w", l.heldRun(), hosttrust.Quote(dir), err), cleanup(remove))
	}
	names, err := tempNames(dir)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s: its temporary folder %s: %w", l.heldRun(), hosttrust.Quote(dir), err), code.Close(), cleanup(remove))
	}
	h := exit.Held{Code: filepath.Join(dir, codeName), Temp: dir, TempNames: names, ReadWrite: l.hold.rw, ReadOnly: l.hold.ro, Path: cmd.Path, Args: cmd.Args}
	cmd.Path, cmd.Args = self, h.Argv()
	return &wrapper{dir: dir, code: code, remove: remove, tool: t}, nil
}

// freshFolder is hosttrust.FreshFolder, which makes the folder in the
// account's temporary folder the process's variables name, or in a test
// binary the stand-in a test of this package set.
func (t *Tool) freshFolder(apart []hosttrust.Apart, prefix string) (string, func() error, error) {
	if t.fresh != nil && testing.Testing() {
		dirs := make([]string, len(apart))
		for i, a := range apart {
			dirs[i] = a.Dir
		}
		return t.fresh(dirs, prefix)
	}
	dir, remove, err := hosttrust.FreshFolder(apart, t.cfg.Mounts, prefix)
	if err != nil {
		return "", nil, fmt.Errorf("trust fresh folder: %w", err)
	}
	return dir, remove, nil
}

// granted is each of grants as a folder a run's own folder is kept apart from.
func granted(grants []string) []hosttrust.Apart {
	out := make([]hosttrust.Apart, len(grants))
	for i, g := range grants {
		out[i] = hosttrust.Apart{Name: "a folder the run is granted", Dir: g}
	}
	return out
}

// tempNames is the name of each variable go-proc's proc.TempEnv points at
// dir on this system, which the held child sets for itself so that go-proc
// makes the probe's folder in dir: gragas names none of them.
func tempNames(dir string) ([]string, error) {
	env, err := proc.TempEnv(dir)
	if err != nil {
		return nil, fmt.Errorf("proc temp env: %w", err)
	}
	names := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		names = append(names, k)
	}
	if len(names) == 0 {
		return nil, errors.New("go-proc names no temporary variable on this system")
	}
	return names, nil
}

// apart says, as the rest of a sentence, why dir may not be a held run's
// temporary folder: beneath one of grants, compared by file ID
// (confine.Below), or a grant that cannot be compared; nil when it is apart
// from all of them.
func apart(dir string, grants []string) error {
	for _, g := range grants {
		_, err := confine.Below(g, dir)
		switch {
		case err == nil:
			return fmt.Errorf("beneath the folder %s the step is granted", hosttrust.Quote(g))
		case !errors.Is(err, confine.ErrOutside):
			return fmt.Errorf("and the folder %s the step is granted cannot be compared with it: %w", hosttrust.Quote(g), err)
		}
	}
	return nil
}

// cleanup is remove's fault, said, or nil.
func cleanup(remove func() error) error {
	if err := remove(); err != nil {
		return fmt.Errorf("and the held run's folder could not be removed: %w", err)
	}
	return nil
}

// close closes the code file and removes the run's own folder; a nil
// wrapper, a run with no block, has nothing to close.
func (w *wrapper) close() error {
	if w == nil {
		return nil
	}
	return errors.Join(w.code.Close(), cleanup(w.remove))
}

// The held child's answers as Ran.Held records them.
const (
	HeldArmed      = "armed"
	HeldNoBlock    = "no block"
	HeldNotStarted = "not started"
)

// answer is what the code file says, read by the parent's own handle: one
// of exit's bytes when the file holds that byte and nothing else, and
// HeldNotStarted for any other content, none among it.
func (w *wrapper) answer() string {
	var b [2]byte
	n, err := w.code.ReadAt(b[:], 0)
	if n != 1 || (err != nil && !errors.Is(err, io.EOF)) {
		return HeldNotStarted
	}
	switch b[0] {
	case exit.HeldArmed:
		return HeldArmed
	case exit.HeldNoBlock:
		return HeldNoBlock
	}
	return HeldNotStarted
}

// silent is whether the code file was read and holds nothing: the child
// never answered. A file that could not be read is not silent.
func (w *wrapper) silent() bool {
	var b [1]byte
	n, err := w.code.ReadAt(b[:], 0)
	return n == 0 && errors.Is(err, io.EOF)
}

// blocked is whether the setting netblock holds this run.
func (w *wrapper) blocked() bool { return w.tool != nil && w.tool.cfg.Block }

// verdict is the held run's answer once proc.Run returned res: nil when the
// tool ran, and the error that is the step's otherwise. A block this
// machine could not set is the sandbox missing (noBlock), with the child's
// line as the hint; any other answer is not run. The child's output is
// read only as the hint: never as the answer.
func (w *wrapper) verdict(l launch, said string, res proc.Result, say func(string) string) error {
	switch said {
	case HeldArmed:
		return nil
	case HeldNoBlock:
		return &noBlock{StepNotReady{Says: l.asksFor() + ", and this machine could not set the block: " + childLine(say, res.Stderr), Fix: fixOfNoBlock(w.blocked() && l.shape != shapeClaim)}}
	}
	why, fix := "", "a tool that needs a folder the step is not granted is not run behind the block; run the step at the isolated level"
	if w.blocked() {
		fix = "a tool that needs a folder the step is not granted is not run behind the block. Or: " + model.WithoutBlock
	}
	if l.shape == shapeVersion {
		fix = "install " + l.name + " so that it says its version with no file outside its own folder and its packages"
	}
	if l.shape == shapeClaim {
		fix = "the command of a claim is given its scratch folder and its Home alone; name a program that needs no other folder"
	}
	switch {
	case !isScript(l.path):
	case l.script:
		why = "; the interpreter at " + hosttrust.Quote(l.path) + " is a script itself, as a version manager's shim is, and the block may start none: put the folder of the interpreter's own program first on the PATH gragas runs with"
		fix = "put the folder of the interpreter's own program first on the PATH gragas runs with"
	case l.shape == shapeClaim:
		// a claim has no plugin's grant, and the fix above holds for it
		why = "; " + hosttrust.Quote(l.path) + " is a script, and the block may start none but one whose first line names its interpreter, with no option"
	case l.runs == "":
		why = "; " + hosttrust.Quote(l.path) + " is a script, and the plugin's grant names no interpreter for " + l.name + ", so the block may start no script in its place: name " + l.name + "'s own program, not a script"
		fix = "name " + l.name + "'s own program, not a script, where the settings or the tools file name " + l.name + l.orIsolated(w.blocked())
	default:
		why = "; " + hosttrust.Quote(l.path) + " is a script, and the block may start none but one whose first line names, with no option, the interpreter the plugin's grant names: name the package's own script, the file its package.json names under bin, not a shim"
		fix = "name the package's own script where the settings or the tools file name " + l.name + l.orIsolated(w.blocked())
	}
	started := l.name + " was not started behind the block"
	if l.shape == shapeVersion {
		started = l.name + " was not started when it was asked its version behind the block"
	}
	may := ""
	if w.blocked() && l.shape != shapeClaim {
		may = "; " + model.MayBeTheBlock
	}
	return refused(started+" (the held child answered "+said+"): "+childLine(say, res.Stderr)+why+may, fix)
}

// asksFor is how a refusal of l's held run begins: why the block is set, for a
// step by its level and for a version run by the sandbox setting (Config.Block).
func (l launch) asksFor() string {
	if l.shape == shapeVersion {
		return l.name + " is asked its version behind the block, as the sandbox setting says"
	}
	if l.shape == shapeClaim {
		return l.name + " is run behind the block, as the command of a claim always is"
	}
	return l.name + " asks for the sandboxed level"
}

// behind is what a refusal of a version run that was held adds of where the
// tool was asked, since the same line typed by hand has no block; "" for every
// other run.
func (l launch) behind() string {
	if l.shape == shapeVersion && l.hold != nil {
		return " when asked its version behind the block"
	}
	return ""
}

// heldRun names l's held run in a refusal of the folder made for it.
func (l launch) heldRun() string {
	if l.shape == shapeVersion {
		return "the run in which " + l.name + " is asked its version behind the block"
	}
	return l.name + "'s held run"
}

// orIsolated is the end of a fix that a step has and others have not:
// the setting has the block set for every version run, whatever the level of
// its step. blocked is that setting (Config.Block), and then the way out is the
// setting's, for every shape but a claim's, which has none.
func (l launch) orIsolated(blocked bool) string {
	if blocked && l.shape != shapeClaim {
		// no level is below the block with the setting netblock
		return ". Or: " + model.WithoutBlock
	}
	if l.shape == shapeVersion || l.shape == shapeClaim {
		return ""
	}
	return ", or run the step at the isolated level"
}

// childLine is the held child's last line on stderr, quoted and clipped,
// or a word that says there was none. say, the adapter's Config.Say, is laid
// on the text whole, before it is cut; nil says it as it is.
func childLine(say func(string) string, stderr []byte) string {
	s := strings.TrimSpace(string(stderr))
	if say != nil {
		s = say(s)
	}
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	if s == "" {
		return "it said nothing"
	}
	return hosttrust.Quote(model.CutWords(s, 400, "…"))
}

// noBlock is a held run this machine could not set the block for:
// its step is not ready, and the cell is "sandbox missing", told by
// port.ErrUnavailable as the core tells it of Prepare.
type noBlock struct{ StepNotReady }

// Is makes a noBlock match port.ErrUnavailable and port.ErrStepNotReady.
func (e *noBlock) Is(target error) bool {
	return target == port.ErrUnavailable || target == port.ErrStepNotReady
}

// holding is the folders a step at the sandboxed level is held to, and
// nothing above them: read-write, the scratch
// folder, the run's Home, each cache variable's folder of the grant and the
// Home's kept cache; read-only, the folders of its program
// (programFolders), and the folder linked into the
// scratch folder and those above it (linked, as stillLinked answers them). go-proc
// adds the loader's and the libraries' folders and nothing else. A tool
// that needs more is not run, never given more.
func (b *bound) holding(l launch, f model.Found, linked []string) (*holding, error) {
	rw := []string{l.dir, cmp.Or(l.home, b.t.cfg.Home)}
	for _, v := range l.cache {
		if _, dir, ok := strings.Cut(v, "="); ok {
			rw = append(rw, dir)
		}
	}
	ro, err := b.t.programFolders(l, f)
	if err != nil {
		return nil, err
	}
	// A step that runs in a folder of the made one reads the made folder, so
	// what is linked at its top lies beneath a granted folder, and writes the
	// folder it runs in alone.
	return heldIn(append(rw, l.homeCache), slices.Concat(ro, []string{b.scope.Scratch.Made}, linked)), nil
}

// blockWorks is nil once the start check of the sandboxed level passed in this
// process (Config.BlockWorks): on a system whose block has no probe of its own
// that check is what proves it, so the held child's word is not enough for a
// version run, as it is not for a step. Any other answer, no check wired among
// them, is the sandbox missing, and name is not asked its version. The
// caller's cancel is itself.
func (t *Tool) blockWorks(ctx context.Context, name, shape string) error {
	err := errors.New("this build wires no start check")
	if t.cfg.BlockWorks != nil {
		err = t.cfg.BlockWorks(ctx)
	}
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return &noBlock{StepNotReady{Says: launch{name: name, shape: shape}.asksFor() + ", and the start check did not pass: " + err.Error(), Fix: fixOfNoBlock(t.cfg.Block && shape != shapeClaim)}}
	}
	return nil
}

// blockFix is the fix line of a block this machine does not give.
const blockFix = "see docs/checks.md, The sandboxed level, for what go-proc's block needs on this system"

// fixOfNoBlock is blockFix, and where blocked says so the way out of the
// setting netblock.
func fixOfNoBlock(blocked bool) string {
	if blocked {
		return blockFix + ". Or: " + model.WithoutBlock
	}
	return blockFix
}

// versionHolding is the folders the block of the run that asks f its version is
// set with:
// read-write, the empty folder made for it and its Home; read-only, the
// folders of its program (programFolders). No folder of the step it is asked
// for is among them, and no cache.
func (t *Tool) versionHolding(l launch, f model.Found) (*holding, error) {
	ro, err := t.programFolders(l, f)
	if err != nil {
		return nil, err
	}
	return heldIn([]string{l.dir, cmp.Or(l.home, t.cfg.Home)}, ro), nil
}

// heldIn is the holding of rw and ro, "" passed over: a folder named twice is
// named once, read-write when it is both, and go-proc refuses a read-only
// folder beneath a read-write one, so the run is then not made.
func heldIn(rw, ro []string) *holding {
	var h holding
	add := func(list *[]string, paths []string) {
		for _, p := range paths {
			if p == "" {
				continue
			}
			p = filepath.Clean(filepath.FromSlash(p))
			if !slices.Contains(h.rw, p) && !slices.Contains(*list, p) {
				*list = append(*list, p)
			}
		}
	}
	add(&h.rw, rw)
	add(&h.ro, ro)
	return &h
}

// programFolders is the folders a held run of f reads its program from, for a
// step and a version run alike: the folder of the program's real path, and that
// of its script's packages (packagesOf). A program's or a script's folder that
// is the root of its volume, that holds the project root or the account's
// home, or that lies in the project is refused (tooWide), and so is a script's
// that the trust walk refuses.
func (t *Tool) programFolders(l launch, f model.Found) ([]string, error) {
	var dirs []string
	for _, p := range []string{f.Path, f.Script} {
		if p == "" {
			continue
		}
		real, err := confine.Resolve(filepath.FromSlash(p))
		if err != nil {
			return nil, refused(l.asksFor()+", and its program "+hosttrust.Quote(p)+" could not be resolved to the folder it is granted read-only: "+err.Error(),
				"give the grant a program that is there")
		}
		dir := filepath.Dir(real)
		if p == f.Script {
			dir = packagesOf(real)
			if _, err := trust(packageSubject(hosttrust.Folder), filepath.ToSlash(dir), t.cfg.Mounts); err != nil {
				return nil, refused(l.asksFor()+", and the folder "+hosttrust.Quote(dir)+" of its script's packages, which would be granted read-only, is not trusted: "+err.Error(),
					"install the tool in a folder that root or this account alone can write")
			}
		}
		if err := tooWide(dir, filepath.FromSlash(l.root), filepath.FromSlash(t.cfg.AccountHome)); err != nil {
			// said in the words too, since a report may keep them without the fix
			way := ""
			if t.cfg.Block && l.shape != shapeClaim {
				way = "; " + model.WithoutBlock
			}
			return nil, refused(l.asksFor()+", and its program "+hosttrust.Quote(p)+" is in the folder "+hosttrust.Quote(dir)+", which would be granted read-only and "+err.Error()+way,
				"install the program in a folder of its own, apart from the project and the home"+l.orIsolated(t.cfg.Block))
		}
		dirs = append(dirs, dir)
	}
	return dirs, nil
}

// A linked folder is granted by where it really is, and what stands at its path
// can change after the runner is bound. So Bind keeps each one's real path, and
// a step is granted that path only while the folder still has it.

// linkedReal is the real path of each folder linked into the scratch folder, by
// the path it was linked by; "" for one that does not resolve.
func linkedReal(sc model.Scratch) map[string]string {
	real := map[string]string{}
	for _, p := range append([]string{sc.Linked}, sc.LinkedAbove...) {
		if p == "" {
			continue
		}
		at, err := realPath(p)
		if err != nil {
			at = ""
		}
		real[p] = at
	}
	return real
}

// realPath is the path p leads to, in either slash form, with every link
// followed.
func realPath(p string) (string, error) {
	at, err := confine.Resolve(filepath.FromSlash(p))
	if err != nil {
		return "", fmt.Errorf("its real path: %w", err)
	}
	return at, nil
}

// stillLinked is the real path of each linked folder of paths, the one it had
// at Bind, "" passed over; one that has another now, or none, is refused by its
// path, for the step of the grant name.
func (b *bound) stillLinked(name string, paths []string) ([]string, error) {
	var reals []string
	for _, p := range paths {
		if p == "" {
			continue
		}
		at, err := realPath(p)
		if err != nil || at != b.linked[p] {
			return nil, refused(name+" asks for the sandboxed level, and the linked folder "+hosttrust.Quote(p)+" no longer has the real path it had when the runner was bound",
				"run the command again")
		}
		reals = append(reals, at)
	}
	return reals, nil
}

// packages is the folder a node package manager installs packages in, the one
// name a script's packages are looked for by.
const packages = "node_modules"

// packagesOf is the folder a script is granted read-only, real being its path
// with every link followed: the outermost node_modules it lies in, so it loads
// its own files and the packages installed beside it, and nothing beside that
// folder; or its own folder when it lies in none.
func packagesOf(real string) string {
	dir := filepath.Dir(real)
	for d := dir; filepath.Dir(d) != d; d = filepath.Dir(d) {
		if filepath.Base(d) == packages {
			dir = d
		}
	}
	return dir
}

// tooWide says, as the rest of a sentence, why dir may not be granted
// read-only as the folder of a held run's program: it is the root of
// its volume, or it holds the project root or the account's home, or it is the
// project root or lies in it (compared by file ID, confine.Below), or one of
// them cannot be compared with it; nil otherwise. root or home empty is not
// compared. A program installed there
// would hand the step a read of the whole project, or of every file of the
// account, through its own folder.
func tooWide(dir, root, home string) error {
	if filepath.Dir(dir) == dir {
		return errors.New("is the root of its volume")
	}
	for _, held := range []struct{ what, p string }{{"the project root", root}, {"the account's home", home}} {
		if held.p == "" {
			continue
		}
		_, err := confine.Below(dir, held.p)
		switch {
		case err == nil:
			return fmt.Errorf("holds %s %s", held.what, hosttrust.Quote(held.p))
		case !liesApart(err):
			return fmt.Errorf("cannot be compared with %s %s: %w", held.what, hosttrust.Quote(held.p), err)
		}
	}
	if root == "" {
		return nil
	}
	switch _, err := confine.Below(root, dir); {
	case err == nil:
		return fmt.Errorf("lies in the project root %s", hosttrust.Quote(root))
	case !errors.Is(err, confine.ErrOutside):
		return fmt.Errorf("cannot be compared with the project root %s: %w", hosttrust.Quote(root), err)
	}
	return nil
}

// liesApart is whether err, a refusal of confine.Below's, says that the path
// does not lie in the folder, so it is apart from it: it matches
// confine.ErrOutside with no other error beside that. A path the system could
// not look at is not apart, since Below puts the system's error beside
// ErrOutside, whatever that error is: on Windows a file link to what is now a
// folder gives one, and so does a link of a kind that is switched off. The
// account's home is the one path here that may hold a link.
func liesApart(err error) bool {
	_, beside := errors.AsType[severalErrors](err)
	return errors.Is(err, errBelowOutside) && !beside
}

// severalErrors is an error that wraps more than one.
type severalErrors interface {
	error
	Unwrap() []error
}

// errBelowOutside is what confine.Below's refusal of a path outside matches.
var errBelowOutside = confine.ErrOutside

// probeWait is how long the start check's run may take.
const probeWait = 30 * time.Second

// StartCheck is the start check of the sandboxed level (host/sandbox's
// Config.StartCheck): gragas's own binary is run twice as the
// probe (exit.ProbeWord), with a nonce, the address of a listener the parent
// opened on this machine's loopback and a file the parent made outside every
// folder the probe is granted. First with no block, the control: it must
// reach both, and the listener must take its one connection, or the host
// refuses on its own and the block's refusals could not be told from it.
// Then behind the block through the held child, dir granted read-write and
// the binary's folder read-only: both must be denied (EPERM or EACCES), and
// the listener must take nothing. It proves the chain on this machine (the
// wrapper, the limit, the folders, the exec) and that the block refuses
// the network and a file outside the grants; go-proc's own probe proves the
// block on every run. Every other answer, of either run, is
// port.ErrUnavailable, so the cell is "sandbox missing", with the reason as
// the hint line.
func (t *Tool) StartCheck(ctx context.Context, dir string) (err error) {
	real, nonce, err := t.probeSelf()
	if err != nil {
		return err
	}
	ln, err := listen(ctx)
	if err != nil {
		return notPassed("its listener on this machine's loopback could not be opened", err)
	}
	defer func() { err = errors.Join(err, closed("its listener", ln.close())) }()
	at, err := standing("its folder", dir)
	if err != nil {
		return notPassed("the folder it runs in could not be read", err)
	}
	hold := &holding{rw: []string{at.path}, ro: []string{filepath.Dir(real)}}
	file, remove, err := outsideFile(t.cfg.Mounts, slices.Concat(hold.rw, hold.ro))
	if err != nil {
		return notPassed("its file outside every granted folder could not be made", err)
	}
	defer func() { err = errors.Join(err, closed("its file's folder", remove())) }()
	l := launch{name: "gragas's start check", shape: "probe", path: filepath.ToSlash(real), argv: []string{exit.ProbeWord, nonce, ln.addr(), file},
		dir: filepath.ToSlash(dir), env: t.cfg.Path, wait: probeWait, max: 256, stood: []stood{at}, noCerts: true}
	if err := t.probe(ctx, l, ln, exit.ProbeReached, 1); err != nil {
		return notPassed("the control, gragas's own binary with no block, did not reach the listener and the file", err)
	}
	if by := t.leaver(); by != (leaver{}) {
		return notPassed("the control, gragas's own binary with no block", errors.New("it "+by.says+"; "+by.fix))
	}
	l.hold = hold
	if err := t.probe(ctx, l, ln, exit.ProbeDenied, 0); err != nil {
		return notPassed("gragas's own binary behind the block was not denied the listener and the file", err)
	}
	return nil
}

// probeSelf is the start check's program, gragas's own binary resolved to
// its real path, and a fresh nonce of 32 lower-case hex digits.
func (t *Tool) probeSelf() (real, nonce string, err error) {
	self := filepath.FromSlash(t.cfg.Self)
	if self == "" || !filepath.IsAbs(self) || filepath.Clean(self) != self {
		return "", "", fmt.Errorf("the start check of the sandboxed level runs gragas's own binary, and this build was given no absolute path to it: %w", port.ErrUnavailable)
	}
	if real, err = confine.Resolve(self); err != nil {
		return "", "", fmt.Errorf("the start check: gragas's own binary %s: %w: %w", hosttrust.Quote(self), err, port.ErrUnavailable)
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", fmt.Errorf("the start check could not draw its nonce: %w: %w", err, port.ErrUnavailable)
	}
	return real, hex.EncodeToString(raw[:]), nil
}

// probe runs l, the probe with no block or behind it, and wants its line
// to say met of both the dial and the read, its exit to be Done and the
// listener to have taken reaches connections of it. l.argv[1] is the nonce.
func (t *Tool) probe(ctx context.Context, l launch, ln *listener, met string, reaches int) error {
	out, err := t.start(ctx, l)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	want := exit.ProbeLine(l.argv[1], met, met)
	if out.Code != exit.Done || string(out.Stdout) != want+"\n" {
		return fmt.Errorf("it exited %d and answered %s, not %s (%s)", out.Code, childLine(t.cfg.Say, out.Stdout), hosttrust.Quote(want), childLine(t.cfg.Say, out.Stderr))
	}
	n, err := ln.reached(ctx)
	if err != nil {
		return err
	}
	if n != reaches {
		return fmt.Errorf("the listener was reached %d times, not %d", n, reaches)
	}
	return nil
}

// notPassed is the start check not passed for what, with err: the sandbox
// missing (port.ErrUnavailable), and the caller's cancel as itself.
func notPassed(what string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("the start check of the sandboxed level did not pass: %s: %w: %w", what, err, port.ErrUnavailable)
}

// closed is the fault of closing what at the start check's end, said, or nil.
func closed(what string, err error) error {
	if err != nil {
		return fmt.Errorf("the start check could not close %s: %w: %w", what, err, port.ErrUnavailable)
	}
	return nil
}

// made is the folder the Sandbox made for s.
func made(s model.Scratch) string { return cmp.Or(s.Made, s.Dir) }
