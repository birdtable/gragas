package coreapi

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// installWord is the characters an install word may hold, as the manifest
// schema states them: a filled word is held to them again.
const installWord = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789@._/:,=+-"

// installText is the install line of tool: the manifest's words filled from
// the pin and made into a line, or words for a person where there is no line
// that can be pasted. Where it is the project's package manager that gives no
// line, those words name the packages, if they pass what a line's words pass.
func installText(tool string, words []string, ask ProjectWiringAsk, manager packageManager) (string, error) {
	if ask.peersWaived {
		words = withPeersWaived(words, manager)
	}
	own, unsaid := manager.Install(words)
	if unsaid != "" {
		text := byHand(tool, unsaid, ask)
		packages, why, err := filledWords(namedPackages(words), ask)
		if err == nil && why == "" && len(packages) > 0 && AddressTyped(packages) == "" {
			text += ". Its packages are " + strings.Join(packages, ", ")
		}
		return text, nil
	}
	out, why, err := filledWords(own, ask)
	if err != nil {
		return "", err
	}
	if why != "" {
		return byHand(tool, why, ask), nil
	}
	if why := AddressTyped(out); why != "" {
		return "install " + tool + " by hand, as its plugin's manifest says: in that step, " + modelplugin.Shown(why), nil
	}
	return lineOrWords(ask.Line, out)
}

// peerWaiver is npm's waiver of its peer check.
const peerWaiver = "--legacy-peer-deps"

// waivesPeers says whether installText gives the manager's words, as a line or in words, with npm's waiver of its peer
// check among them. The text does not say it: a shell with no line has each word quoted.
func waivesPeers(words []string, ask ProjectWiringAsk, manager packageManager) bool {
	own, unsaid := manager.Install(words)
	if unsaid != "" {
		return false
	}
	out, why, err := filledWords(own, ask)
	return err == nil && why == "" && AddressTyped(out) == "" && slices.Contains(out, peerWaiver)
}

// anyWaivesPeers says whether the install line of one of tools keeps npm's waiver. npm then asks it of every later
// install, so every npm line of the project carries it, whichever comes first.
func anyWaivesPeers(tools []string, ask ProjectWiringAsk, manager packageManager) bool {
	return slices.ContainsFunc(tools, func(tool string) bool {
		w := ask.Released[tool].Wiring
		return w != nil && waivesPeers(w.Install, ask, manager)
	})
}

// withPeersWaived is words with npm's waiver, where they are an install line that npm runs and lacks it. Another
// manager's line, and words that are no npm install, stand as they are.
func withPeersWaived(words []string, manager packageManager) []string {
	npm := manager.Why == "" && (manager.Name == "" || manager.Name == managerNPM)
	if !npm || len(words) < 2 || words[0] != managerNPM || (words[1] != "install" && words[1] != "i") || slices.Contains(words, peerWaiver) {
		return words
	}
	return slices.Insert(slices.Clone(words), 2, peerWaiver)
}

// filledWords is words with their holes filled from the pin. why is set where a
// filled word cannot stand in a command.
func filledWords(words []string, ask ProjectWiringAsk) (out []string, why string, err error) {
	out = make([]string, len(words))
	for i, w := range words {
		vals := map[string]string{modelplugin.HoleSource: ask.Source, modelplugin.HoleVersion: ask.Version}
		usesSource := strings.Contains(w, "{source}")
		switch {
		case usesSource && ask.Source == "", strings.Contains(w, "{version}") && ask.Version == "":
			why = "gragas read no release to name"
		case strings.Contains(w, "{source}@"):
			// before an @ the source is a module's path, never an address
			path, ok := modulePath(ask.Source)
			major, _, _ := strings.Cut(ask.Version, ".")
			switch {
			case !ok:
				why = "where the release is fetched from names no module"
			case major != "0" && major != "1":
				why = "from major version 2 on the module's path has a suffix gragas cannot know from the source"
			}
			vals[modelplugin.HoleSource] = path
		}
		if out[i], err = modelplugin.Fill(w, vals); err != nil {
			return nil, "", fmt.Errorf("word %d: %w", i, err)
		}
		if why == "" && (out[i] == "" || strings.Trim(out[i], installWord) != "") {
			why = "what the release fills in is no word of a command"
		}
		if why != "" {
			return nil, why, nil
		}
	}
	return out, "", nil
}

// moduleFirst are the steps before an install line that writes into a go.mod of its own, which go does not make: none
// where the file is there or the words name none.
func moduleFirst(tool string, words []string, line LineMaker, files wired) ([]model.WiringLine, error) {
	var out []model.WiringLine
	for _, w := range words {
		file, ok := strings.CutPrefix(w, "-modfile=")
		if !ok || words[0] != "go" || !fs.ValidPath(file) || strings.HasPrefix(file, "-") || strings.Trim(file, installWord) != "" || files.holds(file) {
			continue
		}
		dir := path.Dir(file)
		if dir == "." { // "." is no module path, so go would refuse the line
			continue
		}
		steps := [][]string{{"go", "mod", "init", w, path.Base(dir)}}
		if !files.holds(dir) {
			steps = slices.Insert(steps, 0, []string{"mkdir", "-p", dir})
		}
		for _, argv := range steps {
			text, err := lineOrWords(line, argv)
			if err != nil {
				return nil, fmt.Errorf("the step before the install of %s: %w", tool, err)
			}
			step := model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text}
			out = append(out, atPlace(step, model.WiringPlace{How: model.WiringAsCommand}, "before the install, since "+file+" is not there yet"))
		}
	}
	return out, nil
}

// byHand is the sentence printed for an install line that cannot be pasted:
// what to install, from where, and why there is no line.
func byHand(tool, why string, ask ProjectWiringAsk) string {
	from := ""
	if ask.Source != "" {
		from = " from release " + modelplugin.Shown(ask.Version) + " at " + modelplugin.Shown(ask.Source)
	}
	return "install " + tool + from + " by hand: " + why
}

// modulePath is the module path of the release fetched from source: the host
// and path of its address, without scheme, user, port and .git. A path on a
// disk, or an address with no dotted host, names none.
func modulePath(source string) (string, bool) {
	if !model.PortableSource(source) {
		return "", false
	}
	_, rest, _ := strings.Cut(source, "://")
	host, path, _ := strings.Cut(rest, "/")
	if _, after, user := strings.Cut(host, "@"); user {
		host = after
	}
	host, _, _ = strings.Cut(host, ":")
	if !strings.Contains(host, ".") {
		return "", false
	}
	if path = strings.TrimSuffix(strings.Trim(path, "/"), ".git"); path != "" {
		host += "/" + path
	}
	return host, true
}
