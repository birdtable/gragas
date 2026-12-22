package internal

// The bans of gate/os-api.txt that turned on when their last call site went:
// each refuses a planted use, a method on its type, a field on
// its type and as a composite literal's key, and the control, which uses the
// names beside them that stay allowed or later, is refused by none of them
// (gates.plants.1). The plants run the repository's own .golangci.yml with
// the pinned golangci-lint over a module of the standard library alone, so
// they build with no network.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The opening words of each ban's message, as lint/project.yml writes them;
// banOwner's are the shared preset's (presets/golangci-lint/golangci.yml).
const (
	banProc   = "arch.ports.24: a process is started, stopped and waited on through go-proc"
	banLink   = "arch.ports.24: a link, a mode, a rename and a tree's removal differ by system"
	banRun    = "arch.ports.24: a run keeps the folder it started in"
	banTemp   = "arch.ports.24: a temporary folder or file is made by go-files' confine"
	banPath   = "arch.ports.24: a path's separator and volume differ by system"
	banWrite  = "arch.ports.24: what a program writes goes through go-console's streams"
	banSocket = "arch.ports.24: a raw, Unix or file-made socket differs by system"
	banExport = "arch.ports.24: the compiler's export data differs by toolchain and system"
	banBuild  = "arch.ports.24: go/build answers for the system it runs on"
	banSyslog = "arch.ports.24: the system's log differs by system"
	banRPC    = "arch.ports.24: no remote call of the standard library's"
	banUser   = "arch.ports.24: an account and its folders differ by system"
	banUnsafe = "arch.ports.24: unsafe reads memory"
	banOwner  = "arch.ports.24: the meaning of an account's id and of a file's owner differs by system"
	// The bans a test is spared from: product code and a shared test helper
	// are not.
	banMode     = "arch.ports.24: outside a test, no hard link is made and no mode is set by name"
	banReadlink = "arch.ports.24: outside a test, a link's target is read with go-files' confine.Readlink"
	banRemove   = "arch.ports.24: outside a test, a file or a tree is removed with go-files' confine.Remove or RemoveAll"
	banResolve  = "arch.ports.24: a test of host/fs resolves a root with confine.Resolve"
	banChild    = "arch.ports.24: outside a test, a program is run and its environment set through go-proc's proc.Run"
	banScratch  = "arch.ports.24: outside a test, a scratch folder is one the caller gives, not the system's os.TempDir"
)

// osBanPlant is one planted use: the name gate/os-api.txt bans, the imports
// and parameters its function needs, the planted line, and the message and
// linter that must report that line. An import plant has no line: its import
// is the plant.
type osBanPlant struct {
	name, imports, params, line, says, linter string
}

// osBanPlants is a plant of each ban that turned on, and of the forms a
// method, a field and a composite literal's key take. The account and owner
// calls are the shared preset's row, which the repository's config carries.
func osBanPlants() []osBanPlant {
	return []osBanPlant{
		{"os.Process.Pid", `"os"`, "p *os.Process", "_ = p.Pid", banProc, "forbidigo"},
		{"os.Process.Release", `"os"`, "p *os.Process", "_ = p.Release", banProc, "forbidigo"},
		{"os.Process.Signal", `"os"`, "p *os.Process", "_ = p.Signal", banProc, "forbidigo"},
		{"os.Process.Signal", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.Process.Signal // plant", banProc, "forbidigo"},
		{"os.Process.Wait", `"os"`, "p *os.Process", "_ = p.Wait", banProc, "forbidigo"},
		{"os.Process.WithHandle", `"os"`, "p *os.Process", "_ = p.WithHandle", banProc, "forbidigo"},
		{"os.File.Chmod", `"os"`, "f *os.File", "_ = f.Chmod", banLink, "forbidigo"},
		{"os/exec.Cmd.Environ", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.Environ // plant", banProc, "forbidigo"},
		{"os/exec.Cmd.Start", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.Start // plant", banProc, "forbidigo"},
		{"os.ProcessState", `"os"`, "", "var _ *os.ProcessState", banProc, "forbidigo"},
		{"os.ProcessState.String", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.ProcessState.String // plant", banProc, "forbidigo"},
		{"os.ProcessState.Sys", `"os/exec"`, "e *exec.ExitError", "_ = e.Sys", banProc, "forbidigo"},
		{"os.ProcessState.SysUsage", `"os/exec"`, "e *exec.ExitError", "_ = e.SysUsage", banProc, "forbidigo"},
		{"os.ProcessState.SystemTime", `"os/exec"`, "e *exec.ExitError", "_ = e.SystemTime", banProc, "forbidigo"},
		{"os.ProcessState.UserTime", `"os/exec"`, "e *exec.ExitError", "_ = e.UserTime", banProc, "forbidigo"},
		{"os.ProcessState.String", `"os/exec"`, "e *exec.ExitError", "_ = e.String", banProc, "forbidigo"},
		{"os.ProcAttr", `"os"`, "", "var _ *os.ProcAttr", banProc, "forbidigo"},
		{"os.ProcAttr.Files", `"os"`, "a *os.ProcAttr", "_ = a.Files", banProc, "forbidigo"},
		{"os.ProcAttr.Sys", `"os"`, "a *os.ProcAttr", "_ = a.Sys", banProc, "forbidigo"},
		{"os/exec.Cmd.ExtraFiles", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.ExtraFiles // plant", banProc, "forbidigo"},
		{"os/exec.Cmd.SysProcAttr", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.SysProcAttr // plant", banProc, "forbidigo"},
		{"os/exec.Cmd.ExtraFiles", `"os/exec"`, "", "_ = &exec.Cmd{\n\tExtraFiles: nil, // plant\n}", banProc, "forbidigo"},
		{"os/exec.Cmd.SysProcAttr", `"os/exec"`, "", "_ = &exec.Cmd{\n\tSysProcAttr: nil, // plant\n}", banProc, "forbidigo"},
		{"os.Kill", `"os"`, "", "_ = os.Kill", banProc, "forbidigo"},
		{"os.Symlink", `"os"`, "", "_ = os.Symlink", banLink, "forbidigo"},
		{"os.Root.Chmod", `"os"`, "r *os.Root", "_ = r.Chmod", banLink, "forbidigo"},
		{"os.Root.Link", `"os"`, "r *os.Root", "_ = r.Link", banLink, "forbidigo"},
		{"os.Root.Readlink", `"os"`, "r *os.Root", "_ = r.Readlink", banLink, "forbidigo"},
		{"os.Root.RemoveAll", `"os"`, "r *os.Root", "_ = r.RemoveAll", banLink, "forbidigo"},
		{"os.Root.Rename", `"os"`, "r *os.Root", "_ = r.Rename", banLink, "forbidigo"},
		{"os.Root.Symlink", `"os"`, "r *os.Root", "_ = r.Symlink", banLink, "forbidigo"},
		{"os.Link", `"os"`, "", "_ = os.Link", banMode, "forbidigo"},
		{"os.Chmod", `"os"`, "", "_ = os.Chmod", banMode, "forbidigo"},
		{"os.Readlink", `"os"`, "", "_ = os.Readlink", banReadlink, "forbidigo"},
		{"path/filepath.EvalSymlinks", `"path/filepath"`, "", "_ = filepath.EvalSymlinks", banResolve, "forbidigo"},
		{"os.Remove", `"os"`, "", "_ = os.Remove", banRemove, "forbidigo"},
		{"os.RemoveAll", `"os"`, "", "_ = os.RemoveAll", banRemove, "forbidigo"},
		{"os.TempDir", `"os"`, "", "_ = os.TempDir", banScratch, "forbidigo"},
		{"os/exec.Cmd.CombinedOutput", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.CombinedOutput // plant", banChild, "forbidigo"},
		{"os/exec.Cmd.Env", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.Env // plant", banChild, "forbidigo"},
		{"os/exec.Cmd.Output", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.Output // plant", banChild, "forbidigo"},
		{"os/exec.Cmd.Run", `"os/exec"`, "", "var c *exec.Cmd\n_ = c.Run // plant", banChild, "forbidigo"},
		{"os/exec.Cmd.Env", `"os/exec"`, "", "_ = &exec.Cmd{\n\tEnv: nil, // plant\n}", banChild, "forbidigo"},
		{"os.Chdir", `"os"`, "", "_ = os.Chdir", banRun, "forbidigo"},
		{"os.File.Chdir", `"os"`, "f *os.File", "_ = f.Chdir", banRun, "forbidigo"},
		{"os.Clearenv", `"os"`, "", "_ = os.Clearenv", banRun, "forbidigo"},
		{"os.ExpandEnv", `"os"`, "", "_ = os.ExpandEnv", banRun, "forbidigo"},
		{"os.Hostname", `"os"`, "", "_ = os.Hostname", banRun, "forbidigo"},
		{"os.Hostname", `"os"`, "", "_ = os.Hostname //permit:os.Hostname", banRun, "forbidigo"},
		{"os.Unsetenv", `"os"`, "", "_ = os.Unsetenv", banRun, "forbidigo"},
		{"io/ioutil.TempDir", `"io/ioutil"`, "", "_ = ioutil.TempDir", banTemp, "forbidigo"},
		{"io/ioutil.TempFile", `"io/ioutil"`, "", "_ = ioutil.TempFile", banTemp, "forbidigo"},
		{"os.IsPathSeparator", `"os"`, "", "_ = os.IsPathSeparator", banPath, "forbidigo"},
		{"os.PathSeparator", `"os"`, "", "_ = os.PathSeparator", banPath, "forbidigo"},
		{"path/filepath.HasPrefix", `"path/filepath"`, "", "_ = filepath.HasPrefix", banPath, "forbidigo"},
		{"path/filepath.Match", `"path/filepath"`, "", "_ = filepath.Match", banPath, "forbidigo"},
		{"path/filepath.Separator", `"path/filepath"`, "", "_ = filepath.Separator", banPath, "forbidigo"},
		{"path/filepath.VolumeName", `"path/filepath"`, "", "_ = filepath.VolumeName", banPath, "forbidigo"},
		{"html/template.ParseGlob", `"html/template"`, "", "_ = template.ParseGlob", banPath, "forbidigo"},
		{"html/template.Template.ParseGlob", `"html/template"`, "t *template.Template", "_ = t.ParseGlob", banPath, "forbidigo"},
		{"text/template.ParseGlob", `"text/template"`, "", "_ = template.ParseGlob", banPath, "forbidigo"},
		{"text/template.Template.ParseGlob", `"text/template"`, "t *template.Template", "_ = t.ParseGlob", banPath, "forbidigo"},
		{"log.Default", `"log"`, "", "_ = log.Default", banWrite, "forbidigo"},
		{"log.Output", `"log"`, "", "_ = log.Output", banWrite, "forbidigo"},
		{"log.Panic", `"log"`, "", "_ = log.Panic", banWrite, "forbidigo"},
		{"log.Panicf", `"log"`, "", "_ = log.Panicf", banWrite, "forbidigo"},
		{"log.Panicln", `"log"`, "", "_ = log.Panicln", banWrite, "forbidigo"},
		{"log.Print", `"log"`, "", "_ = log.Print", banWrite, "forbidigo"},
		{"log.Printf", `"log"`, "", "_ = log.Printf", banWrite, "forbidigo"},
		{"log.Println", `"log"`, "", "_ = log.Println", banWrite, "forbidigo"},
		{"log.Logger.Fatal", `"log"`, "l *log.Logger", "_ = l.Fatal", banWrite, "forbidigo"},
		{"log.Logger.Fatalf", `"log"`, "l *log.Logger", "_ = l.Fatalf", banWrite, "forbidigo"},
		{"log.Logger.Fatalln", `"log"`, "l *log.Logger", "_ = l.Fatalln", banWrite, "forbidigo"},
		{"go/ast.Print", `"go/ast"`, "", "_ = ast.Print", banWrite, "forbidigo"},
		{"runtime/debug.PrintStack", `"runtime/debug"`, "", "_ = debug.PrintStack", banWrite, "forbidigo"},
		{"net.DialIP", `"net"`, "", "_ = net.DialIP", banSocket, "forbidigo"},
		{"net.DialUnix", `"net"`, "", "_ = net.DialUnix", banSocket, "forbidigo"},
		{"net.Dialer.DialIP", `"net"`, "d *net.Dialer", "_ = d.DialIP", banSocket, "forbidigo"},
		{"net.Dialer.DialUnix", `"net"`, "d *net.Dialer", "_ = d.DialUnix", banSocket, "forbidigo"},
		{"net.FileConn", `"net"`, "", "_ = net.FileConn", banSocket, "forbidigo"},
		{"net.FileListener", `"net"`, "", "_ = net.FileListener", banSocket, "forbidigo"},
		{"net.FilePacketConn", `"net"`, "", "_ = net.FilePacketConn", banSocket, "forbidigo"},
		{"net.ListenIP", `"net"`, "", "_ = net.ListenIP", banSocket, "forbidigo"},
		{"net.ListenUnix", `"net"`, "", "_ = net.ListenUnix", banSocket, "forbidigo"},
		{"net.ListenUnixgram", `"net"`, "", "_ = net.ListenUnixgram", banSocket, "forbidigo"},
		{"net.UDPConn.ReadMsgUDP", `"net"`, "c *net.UDPConn", "_ = c.ReadMsgUDP", banSocket, "forbidigo"},
		{"net/http/fcgi.Serve", `"net/http/fcgi"`, "", "_ = fcgi.Serve", banSocket, "forbidigo"},
		{"go/importer.Default", `"go/importer"`, "", "_ = importer.Default", banExport, "forbidigo"},
		{"go/importer.For", `"go/importer"`, "", "_ = importer.For", banExport, "forbidigo"},
		{"os.Getuid", `"os"`, "", "_ = os.Getuid()", banOwner, "forbidigo"},
		{"os.Geteuid", `"os"`, "", "_ = os.Geteuid()", banOwner, "forbidigo"},
		{"os.Getgid", `"os"`, "", "_ = os.Getgid()", banOwner, "forbidigo"},
		{"os.Getegid", `"os"`, "", "_ = os.Getegid()", banOwner, "forbidigo"},
		{"os.Getgroups", `"os"`, "", "_, _ = os.Getgroups()", banOwner, "forbidigo"},
		{"os.Chown", `"os"`, "", "_ = os.Chown(\"a\", 0, 0)", banOwner, "forbidigo"},
		{"os.Lchown", `"os"`, "", "_ = os.Lchown(\"a\", 0, 0)", banOwner, "forbidigo"},
		{"os.Root.Chown", `"os"`, "r *os.Root", "_ = r.Chown(\"a\", 0, 0)", banOwner, "forbidigo"},
		{"os.Root.Lchown", `"os"`, "r *os.Root", "_ = r.Lchown(\"a\", 0, 0)", banOwner, "forbidigo"},
		{"os.Chown", `"os"`, "", "_ = os.Chown // a use that is no call", banOwner, "forbidigo"},
		{"go/build.*", `_ "go/build"`, "", "", banBuild, "depguard"},
		{"log/syslog.*", `_ "log/syslog"`, "", "", banSyslog, "depguard"},
		{"net/rpc.*", `_ "net/rpc"`, "", "", banRPC, "depguard"},
		{"net/rpc/jsonrpc.*", `_ "net/rpc/jsonrpc"`, "", "", banRPC, "depguard"},
		{"os/user.*", `_ "os/user"`, "", "", banUser, "depguard"},
		{"unsafe.*", `_ "unsafe"`, "", "", banUnsafe, "depguard"},
	}
}

// osBanControl uses the names beside the bans that stay allowed or later:
// go/build/constraint under go/build's exact deny, a process's Kill, by its
// type and through a command's field, the exit code an
// exec.ExitError has of its os.ProcessState, log's own settings, the root's
// Remove and filepath.Split.
const osBanControl = `// Package control is the control of the os-api plants.
package control

import (
	"go/build/constraint"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

// Control reports nothing of the plants' bans.
func Control(p *os.Process, c *exec.Cmd, e *exec.ExitError, r *os.Root) {
	_ = constraint.IsGoBuild("x")
	log.SetFlags(0)
	_ = p.Kill
	_ = c.Process.Kill
	_ = e.ExitCode
	_ = r.Remove
	_, _ = filepath.Split("a/b")
}
`

// osBanFile is a plant's file and the line, from 1, that must be reported:
// the import, for an import plant; else the body's line marked "// plant",
// or its first.
func osBanFile(i int, p osBanPlant) (string, int) {
	lines := []string{"// Package plants holds one plant a file.", "package plants", "", "import (", "\t" + p.imports, ")"}
	at := len(lines) - 1
	if p.line != "" {
		lines = append(lines, "", fmt.Sprintf("// P%d is a plant of %s.", i, p.name), fmt.Sprintf("func P%d(%s) {", i, p.params))
		at = len(lines) + 1
		for k, l := range strings.Split(p.line, "\n") {
			lines = append(lines, "\t"+l)
			if k > 0 && strings.Contains(l, "// plant") {
				at = len(lines)
			}
		}
		lines = append(lines, "}")
	}
	return strings.Join(lines, "\n") + "\n", at
}

// osBanModule is the plants and the control as a module, and the line of
// each plant that must be reported.
func osBanModule(t *testing.T, plants []osBanPlant) (map[string]string, []int) {
	t.Helper()
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goLine := ""
	for l := range strings.SplitSeq(string(mod), "\n") {
		if strings.HasPrefix(l, "go ") {
			goLine = l
		}
	}
	if goLine == "" {
		t.Fatal("go.mod names no go version")
	}
	files := map[string]string{
		".golangci.yml":      lintConfig(t),
		"go.mod":             "module example.com/planted\n\n" + goLine + "\n",
		"control/control.go": osBanControl,
	}
	lines := make([]int, len(plants))
	for i, p := range plants {
		text, line := osBanFile(i, p)
		files[fmt.Sprintf("plants/p%02d.go", i)] = text
		lines[i] = line
	}
	return files, lines
}

// TestEachOsBanThatTurnedOnFiresOnItsPlant runs the pinned golangci-lint
// with the repository's .golangci.yml over a plant of each ban that turned
// on and a control. Each plant's line is reported by its
// linter with its ban's message, a //permit: comment silencing nothing; the
// control, beside them, is reported with none of their messages. Each
// plant's name is a ban of gate/os-api.txt under arch.ports.24.
// Planted failure: the plants are the failure; a row dropped, narrowed past
// a form or given another message leaves its plant unreported.
func TestEachOsBanThatTurnedOnFiresOnItsPlant(t *testing.T) {
	t.Parallel()
	list, err := os.ReadFile(filepath.Join(root, "gate", "os-api.txt"))
	if err != nil {
		t.Fatal(err)
	}
	bans := strings.Split(string(list), "\n")
	plants := osBanPlants()
	for _, p := range plants {
		if !slices.Contains(bans, p.name+" ban arch.ports.24") {
			t.Errorf("%s has a plant here and no line %q in gate/os-api.txt", p.name, p.name+" ban arch.ports.24")
		}
	}
	files, lines := osBanModule(t, plants)
	bin := pinnedLint(t)
	dir := writeModule(t, files)
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=depguard,forbidigo", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("no plant is reported:\n%s", out)
	}
	report := strings.Split(out, "\n")
	for i, p := range plants {
		at := fmt.Sprintf("plants/p%02d.go:%d:", i, lines[i])
		if !slices.ContainsFunc(report, func(l string) bool {
			return strings.HasPrefix(l, at) && strings.Contains(l, p.says) && strings.HasSuffix(strings.TrimSpace(l), "("+p.linter+")")
		}) {
			t.Errorf("the plant of %s (%q) is not reported at %s with %q by %s", p.name, p.line+p.imports, at, p.says, p.linter)
		}
	}
	all := []string{banProc, banLink, banRun, banTemp, banPath, banWrite, banSocket, banExport, banBuild, banSyslog, banRPC, banUser, banUnsafe, banOwner, banMode, banReadlink, banResolve, banRemove, banChild, banScratch}
	for _, l := range report {
		if !strings.HasPrefix(l, "control/") {
			continue
		}
		for _, says := range all {
			if strings.Contains(l, says) {
				t.Errorf("the control is reported by a ban that turned on: %s", l)
			}
		}
	}
	if t.Failed() {
		t.Logf("the lint said:\n%s", out)
	}
}

// TestASeparatorInAPathFires runs the pinned golangci-lint with the
// repository's .golangci.yml over a separator written inside a filepath.Join
// argument and one joined on by hand, beside a control that joins the parts.
// Planted failure: the two files are the failure; a check taken out of
// gocritic's enabled-checks leaves its plant unreported.
func TestASeparatorInAPathFires(t *testing.T) {
	t.Parallel()
	const head = "package p\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n)\n\n"
	files, _ := osBanModule(t, nil)
	files["join/join.go"] = head + "// Join writes a separator.\nfunc Join(a string) string { return filepath.Join(a, \"b/c\") }\n\nvar _ = os.Args\n"
	files["hand/hand.go"] = head + "// Hand joins by hand.\nfunc Hand(a, b string) string { return a + string(os.PathSeparator) + b }\n\nvar _ = filepath.Base\n"
	files["parts/parts.go"] = head + "// Parts joins the parts.\nfunc Parts(a string) string { return filepath.Join(a, \"b\", \"c\") }\n\nvar _ = os.Args\n"
	bin := pinnedLint(t)
	out, ok := lint(t, bin, writeModule(t, files), exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=gocritic", "--max-issues-per-linter=0", "--max-same-issues=0", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("no plant is reported:\n%s", out)
	}
	report := strings.Split(out, "\n")
	reported := func(file, check string) bool {
		return slices.ContainsFunc(report, func(l string) bool {
			return strings.HasPrefix(l, file+":") && strings.Contains(l, check+": ")
		})
	}
	if !reported("join/join.go", "filepathJoin") {
		t.Errorf("a separator inside a filepath.Join argument is not reported:\n%s", out)
	}
	if !reported("hand/hand.go", "preferFilepathJoin") {
		t.Errorf("a separator joined on by hand is not reported:\n%s", out)
	}
	if reported("parts/parts.go", "filepathJoin") || reported("parts/parts.go", "preferFilepathJoin") {
		t.Errorf("the control is reported:\n%s", out)
	}
}

// TestAnExclusionThatSparesNothingIsNamed runs the pinned golangci-lint with
// the repository's .golangci.yml over a module no rule of its exclusions
// matches: warn-unused names a rule that skipped no issue, so a rule left
// behind shows in a lint run's output.
// Planted failure: the module is the failure, every rule unused in it; the
// setting taken out leaves no rule named.
func TestAnExclusionThatSparesNothingIsNamed(t *testing.T) {
	t.Parallel()
	files, _ := osBanModule(t, nil)
	out, _ := lint(t, pinnedLint(t), writeModule(t, files), exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=forbidigo", "--allow-parallel-runners", "./..."))
	// The line names a rule by its path pattern, whose separator is written as the system's own, escaped, so the folders are
	// read by name.
	if !slices.ContainsFunc(strings.Split(out, "\n"), func(l string) bool {
		return strings.Contains(l, "Skipped 0 issues by rules") && strings.Contains(l, "ordered") && strings.Contains(l, "encode")
	}) {
		t.Errorf("an exclusion rule that spares nothing is not named:\n%s", out)
	}
}

// TestTheAccountBanSparesNoFile holds that the account and owner ban has no
// exclusion: os.Chown is reported in two tests of internal/host/trust, in the
// package's own code, in another folder of the host layer and in the core.
// Planted failure: the five files are the failure; an exclusion of a file, of
// the folder, of the host layer or of every test leaves one of them unreported.
func TestTheAccountBanSparesNoFile(t *testing.T) {
	const call = "\n\nimport \"os\"\n\n// Own gives a file to an account.\nfunc Own() error { return os.Chown(\"a\", 0, 0) }\n"
	refused := []string{"internal/host/trust/trust_test.go", "internal/host/trust/second_test.go", "internal/host/trust/trust.go", "internal/host/fs/fs.go", "internal/core/proof/proof.go"}
	files, _ := osBanModule(t, nil)
	files[refused[0]] = "package trust" + strings.Replace(call, "Own", "own", 2)
	files[refused[1]] = "package trust" + strings.ReplaceAll(call, "Own", "ownSecond")
	files[refused[2]] = "package trust" + call
	files[refused[3]] = "package fs" + call
	files[refused[4]] = "package proof" + call
	bin := pinnedLint(t)
	out, ok := lint(t, bin, writeModule(t, files), exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=forbidigo", "--max-issues-per-linter=0", "--max-same-issues=0", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("no plant is reported:\n%s", out)
	}
	reported := func(file string) bool {
		return slices.ContainsFunc(strings.Split(out, "\n"), func(l string) bool {
			return strings.HasPrefix(l, file+":") && strings.Contains(l, banOwner)
		})
	}
	for _, file := range refused {
		if !reported(file) {
			t.Errorf("os.Chown in %s is not reported:\n%s", file, out)
		}
	}
}

// TestTheBansOutsideATestSpareATestAlone holds the exclusion of each ban a
// test is spared from: a test file makes every one of the calls and is not
// reported, and the same calls are reported in the package's own code, in a
// product file whose name ends in test.go and in a shared test helper. A test
// of host/fs is spared all but EvalSymlinks.
// Planted failure: the files are the failure; an exclusion widened past
// the test files leaves a plant unreported, and one dropped reports the test.
func TestTheBansOutsideATestSpareATestAlone(t *testing.T) {
	const calls = "\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"path/filepath\"\n)\n\n// Use makes the calls.\nfunc Use() {\n" +
		"\t_ = os.Link\n\t_ = os.Chmod\n\t_ = os.Readlink\n\t_ = filepath.EvalSymlinks\n\t_ = os.RemoveAll\n" +
		"\t_ = os.TempDir\n\tvar c exec.Cmd\n\t_ = c.Run\n}\n"
	const spared, fsTest = "internal/core/proof/proof_test.go", "internal/host/fs/fs_test.go"
	refused := []string{"internal/core/proof/proof.go", "internal/core/proof/latest.go", "internal/repo/repotest/repotest.go"}
	files, _ := osBanModule(t, nil)
	files[spared] = "package proof" + strings.Replace(calls, "Use", "use", 2)
	files[fsTest] = "package fs" + calls
	files[refused[0]] = "package proof" + calls
	files[refused[1]] = "package proof" + strings.Replace(calls, "Use", "latest", 2)
	files[refused[2]] = "package repotest" + calls
	bin := pinnedLint(t)
	out, ok := lint(t, bin, writeModule(t, files), exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=forbidigo", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("no plant is reported:\n%s", out)
	}
	reported := func(file, says string) bool {
		return slices.ContainsFunc(strings.Split(out, "\n"), func(l string) bool {
			return strings.HasPrefix(l, file+":") && strings.Contains(l, says)
		})
	}
	for _, says := range []string{banMode, banReadlink, banResolve, banRemove, banChild, banScratch} {
		for _, file := range refused {
			if !reported(file, says) {
				t.Errorf("%s does not report %q:\n%s", file, says, out)
			}
		}
		if reported(spared, says) {
			t.Errorf("%s reports %q, and a test is spared from it:\n%s", spared, says, out)
		}
		if reported(fsTest, says) != (says == banResolve) {
			t.Errorf("a test of host/fs is refused EvalSymlinks alone, and %q is not so:\n%s", says, out)
		}
	}
}
