package format

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// InitFiles are the table files init may write, in the order they are written:
// a table with no row has no file.
func InitFiles() []string {
	return []string{RulebookFile,
		"dimensions.jsonl", "tags.jsonl", "tag_relations.jsonl"}
}

// InitRuleFile is the first part's rule file, which init writes empty: the
// part's folder says its layer, so rule new has a place for a first rule.
func InitRuleFile(f model.InitForm) string {
	return path.Join(f.Layer.Slug, f.Part.Slug, "rules", "general.jsonl")
}

// InitProblem is the first thing wrong with the form, "" when there is none.
// It is a sentence for a person that names the flag to change, and it never
// holds an address with a login.
func InitProblem(f model.InitForm) string {
	switch {
	case !slugRE.MatchString(f.Name):
		return "the name " + quoted(f.Name) + " is not a slug such as my-rules (--name)"
	case f.Kind != model.KindBase && f.Kind != model.KindOverlay && f.Kind != model.KindCompanion && f.Kind != model.KindFork:
		return "the kind " + quoted(string(f.Kind)) + " is not base, overlay, companion or fork (--rulebook-kind)"
	case !semverRE.MatchString(f.Version):
		return "the starting version " + quoted(f.Version) + " is not MAJOR.MINOR.PATCH (--version)"
	case f.Language == "" || !langRE.MatchString(f.Language):
		return "the language " + quoted(f.Language) + " is not a language tag such as en (--language)"
	case f.Licences.Rules == "":
		return "the licence of the rules is empty (--licence)"
	case len(f.Owners) == 0:
		return "a rulebook has at least one owner (--owner)"
	case addressProblem(f) != "":
		return addressProblem(f)
	case f.Kind == model.KindOverlay && (f.Extends == nil || f.Extends.Rulebook == "" || f.Extends.Version == ""):
		return "an overlay names its parent and the pin (--parent, --parent-version)"
	case f.Kind == model.KindOverlay && f.Extends.ContentHash == "":
		return "an overlay names the content hash of its parent's release (--parent-hash)"
	case f.Kind != model.KindOverlay && f.Extends != nil:
		return "only an overlay has a parent (--parent)"
	case f.Extends != nil && hasControl(f.Extends.Rulebook):
		return "the parent's name holds a control character (--parent)"
	case f.Extends != nil && !semverRE.MatchString(f.Extends.Version):
		return "the parent's version " + quoted(f.Extends.Version) + " is not MAJOR.MINOR.PATCH (--parent-version)"
	case f.Extends != nil && !digestRE.MatchString(string(f.Extends.ContentHash)):
		return "the parent's content hash " + quoted(string(f.Extends.ContentHash)) + " is not t2: and 64 lowercase hex digits (--parent-hash)"
	case importProblem(f.Imports) != "":
		return importProblem(f.Imports)
	case !slugRE.MatchString(f.Layer.Slug) || !partRE.MatchString(f.Part.Slug):
		return "the first layer is a slug and the first part lowercase letters only (--layer, --part)"
	case f.Layer.Slug == f.Part.Slug:
		return "the first layer and the first part are both " + fmt.Sprintf("%q", f.Part.Slug) + ", and a tag has one name (--layer, --part)"
	}
	return ""
}

// InitEntry is the first history entry of a rulebook: the entity names the
// rulebook at its starting version (S68), and the entry holds the first
// owner.
func InitEntry(f model.InitForm) Entry {
	return Entry{Kind: "init", Entity: "rulebook:" + f.Name + "@" + f.Version, After: model.Lifecycle{Owner: f.Owners[0]}}
}

// InitRecord is the record function of the init: the history line of the
// first yes, read against the history file as it is.
func InitRecord(tree port.Tree, schema port.Schema, root model.Root, f model.InitForm) func(model.Yes) (model.Target, error) {
	return HistoryRecord(tree, schema, root, Loaded{}, InitEntry(f))
}

// InitInputs reads the files init could meet, for the plan's input
// set: the digest of each, the empty digest for one that is not there.
func InitInputs(tree port.Tree, root model.Root, ruleFile string) ([]model.Input, error) {
	var out []model.Input
	for _, p := range append(InitFiles(), ruleFile, AttributesFile, HistoryFile) {
		b, err := tree.Read(root, p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out = append(out, model.Input{Path: p})
		case err != nil:
			return nil, fmt.Errorf("%s could not be read: %w", p, err)
		default:
			out = append(out, model.Input{Path: p, Digest: digestOf(b)})
		}
	}
	return out, nil
}

// quoted is a value of the form in quotes, or why it is not shown for one that
// may hold a login (model.SecretFault).
func quoted(value string) string {
	if why := model.SecretFault(value); why != "" {
		return "(not shown: it " + why + ")"
	}
	return fmt.Sprintf("%q", value)
}

// addressProblem is what is wrong with the address of the pages, or with an
// owner, a licence or the parent's name, which may each be one, "" when they
// may be shown. An owner or a licence is judged only when it is a URL: an
// e-mail address is a right owner.
func addressProblem(f model.InitForm) string {
	named := []struct{ what, flag, value string }{
		{"the licence of the rules", "--licence", f.Licences.Rules}, {"the licence of the presets", "--presets-licence", f.Licences.Presets},
	}
	for _, o := range f.Owners {
		named = append(named, struct{ what, flag, value string }{"an owner", "--owner", o})
	}
	for _, n := range named {
		if urlRE.MatchString(noSpace(n.value)) && AddressLogin(n.value) {
			return n.what + " is an address that holds a user or a password before its host, so it is not shown: write it without one (" + n.flag + ")"
		}
	}
	if AddressLogin(f.DocsURL) {
		return "the address of the published pages holds a user or a password before its host, so it is not shown: write it without one (--docs-url)"
	}
	if f.Extends != nil {
		if _, why := hiddenField(f.Extends.Rulebook, ""); why != "" {
			return "the parent's name " + why + ", so it is not shown (--parent)"
		}
	}
	return ""
}

// importProblem is the first thing wrong with the imports, "" when there is
// none: each names a rulebook, a version, at least one part and a content
// hash of the shape the digest has. It counts the import and quotes nothing of
// it: an address with a login that lacks a version or a part is cut at the
// login's own @ or =, so any of the values may hold a piece of it.
func importProblem(imports []model.Import) string {
	for n, i := range imports {
		nth := fmt.Sprintf("import %d", n+1)
		_, hidden := hiddenField(i.Rulebook, "")
		switch {
		case i.Rulebook == "" || i.Version == "" || len(i.Parts) == 0:
			return nth + " does not name its rulebook, its version and its parts (--import)"
		case hidden != "":
			return "the name of " + nth + " " + hidden + ", so it is not shown (--import)"
		case hasControl(i.Rulebook):
			return "the name of " + nth + " holds a control character (--import)"
		case !semverRE.MatchString(i.Version):
			return "the version of " + nth + " is not MAJOR.MINOR.PATCH (--import)"
		case partProblem(i.Parts) != "":
			return "the parts of " + nth + " " + partProblem(i.Parts) + " (--import)"
		case i.ContentHash == "":
			return nth + " names no content hash (--import)"
		case !digestRE.MatchString(string(i.ContentHash)):
			return "the content hash of " + nth + " is not t2: and 64 lowercase hex digits (--import)"
		}
	}
	return ""
}

// partProblem is what is wrong with the parts of an import, "" when
// nothing: each is lowercase letters only, and none is named twice.
func partProblem(parts []string) string {
	seen := map[string]bool{}
	for _, p := range parts {
		switch {
		case !partRE.MatchString(p):
			return "hold one that is not lowercase letters only"
		case seen[p]:
			return "name one twice"
		}
		seen[p] = true
	}
	return ""
}

// AddressLogin says that docs, the address of a page, holds a user or a
// password before its host. A page's address may hold a query, a
// fragment, a percent sign, and an @ in its path. A character no address
// holds is passed over, as a browser does, and a password with a slash in it
// shows as a port that is no number. One that starts with digits and then a
// slash, as in someone:12/34@host, reads as a port and a path, and passes.
func AddressLogin(docs string) bool {
	host := docsStartRE.ReplaceAllString(noSpace(docs), "")
	if end := strings.IndexAny(host, `/\?#`); end >= 0 {
		host = host[:end]
	}
	_, port, _ := strings.Cut(host[strings.LastIndex(host, "]")+1:], ":")
	return strings.Contains(host, "@") || strings.Trim(port, "0123456789") != ""
}

// noSpace is s without its spaces and control characters.
func noSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// hasControl says s holds a control character, which a name is never given.
func hasControl(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}

// The shapes the schemas hold a name, a version, a language and a part to.
var (
	urlRE    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:[/\\]`)
	slugRE   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	partRE   = regexp.MustCompile(`^[a-z]+$`)
	digestRE = regexp.MustCompile(`^t2:[0-9a-f]{64}$`)
	semverRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	// docsStartRE is what stands before a host: a scheme, and slashes
	docsStartRE = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*:[/\\]|[/\\])[/\\]*`)
	langRE      = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]+)*$`)
)

// ByteTables are the patterns of a rulebook's tables, below its folder: the
// files at its top, and the rules and guide of each part.
func ByteTables() []string {
	return []string{"*.jsonl", RulebookFile, LockFile, "*/*/rules/*.jsonl", "*/*/guide.md"}
}
