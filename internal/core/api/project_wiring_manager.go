package coreapi

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// The package managers of a node project.
const (
	managerNPM  = "npm"
	managerPNPM = "pnpm"
	managerYarn = "yarn"
	managerBun  = "bun"
)

// PackageManager is what a project's own folder says of its package manager.
type PackageManager struct {
	// Name is npm, pnpm, yarn or bun, "" where nothing says or Why says why not.
	Name string
	// Why is why the one that is there cannot be told: two that disagree, or one
	// gragas does not know. It is never a guess.
	Why string
	// version and workspaces are what package.json says of the two.
	version    string
	workspaces bool
}

// lockSays is the managers whose lock files the folder holds, and the file of each.
func lockSays(files wired) (said, by []string) {
	// each file as its manager's own pages name it; bun.lockb, the older binary file of bun, was not looked up
	for _, l := range []struct{ file, manager string }{
		{"package-lock.json", managerNPM},
		{"npm-shrinkwrap.json", managerNPM},
		{"pnpm-lock.yaml", managerPNPM},
		{"yarn.lock", managerYarn},
		{"bun.lock", managerBun},
		{"bun.lockb", managerBun},
	} {
		if there, _ := files.look(l.file); there && !slices.Contains(said, l.manager) {
			said, by = append(said, l.manager), append(by, l.file)
		}
	}
	return said, by
}

// PackageManagerBelow is PackageManagerOf for a project's folder below its repository's root: where the folder says
// nothing, the lock files at the root count. root is nil where there is no such root. Only npm's line is given then:
// npm's pages say that a line run in a workspace's folder adds there.
func PackageManagerBelow(folder, root fs.FS) PackageManager {
	own := PackageManagerOf(folder)
	if own.Name != "" || own.Why != "" || root == nil {
		return own
	}
	switch said, by := lockSays(wired{repo: root}); {
	case len(said) > 1:
		own.Why = "the repository's root names more than one package manager, by " + strings.Join(by, " and ")
	case len(said) == 1 && said[0] != managerNPM:
		own.Why = "its lock file is at the repository's root, and gragas does not say for " + said[0] + " whether the line is run there or in this folder"
	case len(said) == 1:
		own.Name = managerNPM
	}
	return own
}

// repositoryAbove is the files of the repository's root above folder, nil where folder is that root or no folder above
// it holds .git. A folder that cannot be read ends the search.
func repositoryAbove(tree port.Tree, folder model.Root) fs.FS {
	root, err := tree.Locate(string(folder), ".git")
	if err != nil || root == folder {
		return nil
	}
	files, err := tree.FS(root)
	if err != nil {
		return nil
	}
	return files
}

// PackageManagerOf reads the lock files of repo and the packageManager of its
// package.json.
func PackageManagerOf(repo fs.FS) PackageManager {
	files := wired{repo: repo}
	said, by := lockSays(files)
	var pkg struct {
		PackageManager string          `json:"packageManager"`
		Workspaces     json.RawMessage `json:"workspaces"`
	}
	if there, _ := files.look("package.json"); there {
		data, err := readCapped(repo, "package.json")
		if err != nil || json.Unmarshal([]byte(data), &pkg) != nil {
			return PackageManager{Why: "its package.json cannot be read"}
		}
	}
	name, version, _ := strings.Cut(pkg.PackageManager, "@")
	if pkg.PackageManager != "" {
		if !slices.Contains([]string{managerNPM, managerPNPM, managerYarn, managerBun}, name) {
			return PackageManager{Why: "the packageManager of its package.json is none of npm, pnpm, yarn and bun"}
		}
		if !slices.Contains(said, name) {
			said, by = append(said, name), append(by, "the packageManager of package.json")
		}
	}
	if len(said) > 1 {
		return PackageManager{Why: "the project names more than one package manager, by " + strings.Join(by, " and ")}
	}
	out := PackageManager{version: version, workspaces: pkg.Workspaces != nil}
	if len(said) == 1 {
		out.Name = said[0]
	}
	if there, _ := files.look("pnpm-workspace.yaml"); there && out.Name == managerPNPM {
		out.workspaces = true
	}
	return out
}

// Install is the install line's words in this manager's own, from the words of
// a manifest, which are npm's. Words that are no npm install stand as they are,
// as npm's do in a project that says nothing. why is set where there is no line
// to give.
func (m PackageManager) Install(words []string) (own []string, why string) {
	if len(words) < 2 || words[0] != managerNPM || (words[1] != "install" && words[1] != "i") {
		return words, ""
	}
	if m.Why != "" {
		return nil, m.Why
	}
	if m.Name == "" || m.Name == managerNPM {
		return words, ""
	}
	own = []string{m.Name, "add"}
	for _, w := range words[2:] {
		switch {
		case w == "--legacy-peer-deps" && m.Name == managerPNPM: // npm's waiver of its peer check is left out of pnpm's line
		case w == "--save-dev" || w == "-D":
			own = append(own, "--dev")
			if m.Name == managerPNPM {
				own[len(own)-1] = "--save-dev"
			}
		case w == "--save-exact" || w == "-E":
			own = append(own, "--exact")
			if m.Name == managerPNPM {
				own[len(own)-1] = "--save-exact"
			}
		case strings.HasPrefix(w, "-"):
			return nil, "the manifest's words for npm hold " + modelplugin.Shown(w) + ", which gragas does not put in " + m.Name + "'s"
		default:
			own = append(own, w)
		}
	}
	return m.atWorkspaceRoot(own)
}

// namedPackages is the packages of an npm install line's words, for a person who adds them by hand: every word that is
// no flag, and none at all unless each of them holds its version.
func namedPackages(words []string) []string {
	var out []string
	for _, w := range words[2:] {
		switch {
		case strings.HasPrefix(w, "-"):
		case strings.LastIndex(w, "@") < 1: // a scope's @ is no version
			return nil
		default:
			out = append(out, w)
		}
	}
	return out
}

// atWorkspaceRoot is the line with the word pnpm and Yarn 1 need to add at the
// root of a workspace.
func (m PackageManager) atWorkspaceRoot(own []string) ([]string, string) {
	if !m.workspaces {
		return own, ""
	}
	switch major, _, _ := strings.Cut(m.version, "."); {
	case m.Name == managerPNPM:
		return append(own, "--workspace-root"), ""
	case m.Name == managerYarn && major == "1":
		return append(own, "-W"), ""
	case m.Name == managerYarn && major == "":
		return nil, "the project has workspaces and names no version of yarn, and only Yarn 1 takes -W"
	}
	return own, ""
}
