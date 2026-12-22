package coreapi

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// installWord is the characters an install word may hold, as the manifest
// schema states them: a filled word is held to them again.
const installWord = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789@._/:,=+-"

// installText is the install line of tool: the manifest's words filled from
// the pin and made into a line, or words for a person where the pin's release
// fills no line that can be pasted.
func installText(tool string, words []string, ask ProjectWiringAsk) (string, error) {
	out := make([]string, len(words))
	for i, w := range words {
		vals := map[string]string{modelplugin.HoleSource: ask.Source, modelplugin.HoleVersion: ask.Version}
		usesSource := strings.Contains(w, "{source}")
		why := ""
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
		var err error
		if out[i], err = modelplugin.Fill(w, vals); err != nil {
			return "", fmt.Errorf("word %d: %w", i, err)
		}
		if why == "" && (out[i] == "" || strings.Trim(out[i], installWord) != "") {
			why = "what the release fills in is no word of a command"
		}
		if why != "" {
			return byHand(tool, why, ask), nil
		}
	}
	if why := AddressTyped(out); why != "" {
		return "install " + tool + " by hand, as its plugin's manifest says: in that step, " + modelplugin.Shown(why), nil
	}
	return lineOrWords(ask.Line, out)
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
