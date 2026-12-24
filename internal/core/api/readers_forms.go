package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pathglob"
)

// kindCountOnly is a row that reads no config: it holds a tool's ignore
// comments for the counts alone, so the tool's rules stay not checked.
const kindCountOnly = "count-only"

const (
	maxForms = 16
	maxFiles = 32
)

// countOnly holds a count-only row to its shape.
func countOnly(r Reader) error {
	// The keys of a config are counted in the files the row names.
	keyed := len(r.Exclusions) > 0 || len(r.Loosening) > 0 || r.sets != nil
	counted := keyed || len(r.Forms) > 0 || r.Directive != "" || len(r.Ignores) > 0 || len(r.IgnoreFlags) > 0 || r.Patterns.named()
	if r.Tool == "" || !counted || keyed != (len(r.Files) > 0) || r.Host != "" || len(r.Slots) > 0 || r.SlotKind != "" || r.RuleFiles != nil || r.Project || len(r.Beside) > 0 || r.Target != "" {
		return fmt.Errorf("a row of the kind %s names a tool and what is counted, with files where a config's keys are, and nothing else", r.Kind)
	}
	return rootNames(r.Files)
}

// rootNames refuses a file that is not a name at the root.
func rootNames(files []string) error {
	for _, f := range files {
		if f == "" || f == "." || f == ".." || strings.ContainsAny(f, `/\`) {
			return fmt.Errorf("the file %q is not a name at the root", f)
		}
	}
	return nil
}

// formsOf is the forms of counted.directives: one to 16 mappings of kind,
// words, after and files, the narrowings of model.CommentForm, and nothing
// else.
func formsOf(items []any) ([]model.CommentForm, error) {
	if len(items) == 0 || len(items) > maxForms {
		return nil, fmt.Errorf("counted.directives holds %d forms, and holds one to %d", len(items), maxForms)
	}
	var out []model.CommentForm
	for i, it := range items {
		m, isMap := it.(*ordered.Map)
		if !isMap || slices.ContainsFunc(m.Keys(), func(k string) bool {
			return !slices.Contains([]string{"kind", "words", "after", "files", "any_case", "between", "whole_word", "closed", "leading"}, k)
		}) {
			return nil, fmt.Errorf("counted.directives[%d] is not a mapping of kind, words, after, files and their narrowings", i)
		}
		kind, isText := m.Val("kind").(string)
		words, wordsOK := formStrings(m.List("words"), maxValues)
		after, afterOK := formStrings(m.List("after"), len(audit.AfterValues()))
		files, filesOK := formStrings(m.List("files"), maxFiles)
		between, betweenText := m.Val("between").(string)
		if _, has := m.Get("between"); has && (!betweenText || !slices.Contains([]string{audit.BetweenSpace, audit.BetweenStars, audit.BetweenNonLetter}, between)) {
			return nil, fmt.Errorf("counted.directives[%d].between is not space, stars or non-letters", i)
		}
		flags := map[string]bool{}
		for _, k := range []string{"any_case", "whole_word", "closed", "leading"} {
			on, isBool := m.Val(k).(bool)
			if _, has := m.Get(k); has && !isBool {
				return nil, fmt.Errorf("counted.directives[%d].%s is not true or false", i, k)
			}
			flags[k] = on
		}
		if !isText || kind == "" || len(kind) > maxDirective || !wordsOK || !afterOK || !filesOK ||
			slices.ContainsFunc(after, func(a string) bool { return !slices.Contains(audit.AfterValues(), a) }) ||
			slices.ContainsFunc(files, func(p string) bool { _, err := pathglob.Matches(p, ""); return err != nil }) {
			return nil, fmt.Errorf("counted.directives[%d] wants a kind, and lists of words, of after values and of file patterns", i)
		}
		out = append(out, model.CommentForm{Kind: kind, Words: words, After: after, Files: files, AnyCase: flags["any_case"],
			Between: between, WholeWord: flags["whole_word"], Closed: flags["closed"], Leading: flags["leading"]})
	}
	return out, nil
}

// formStrings is a form's list: one to limit strings, none empty or blank.
func formStrings(items []any, limit int) ([]string, bool) {
	var out []string
	for _, it := range items {
		s, ok := it.(string)
		if !ok || strings.TrimSpace(s) == "" || len(s) > maxSegment {
			return nil, false
		}
		out = append(out, s)
	}
	return out, len(out) > 0 && len(out) <= limit
}

// ignoreFilesOf is the names of counted.ignore_files: one to 16 file names,
// none a path.
func ignoreFilesOf(items []any) ([]string, error) {
	if len(items) == 0 || len(items) > maxValues {
		return nil, fmt.Errorf("counted.ignore_files holds %d names, and holds one to %d", len(items), maxValues)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		name, ok := item.(string)
		if !ok || len(name) > maxSegment {
			return nil, fmt.Errorf("counted.ignore_files has a value that is not a file name of at most %d bytes", maxSegment)
		}
		out = append(out, name)
	}
	return out, rootNames(out)
}

// patternFiles are a row's ignore files of patterns, written as git writes
// .gitignore: Files are read at the project's folder alone, Nested in every
// folder.
type patternFiles struct{ Files, Nested []string }

// named says whether the row names any.
func (p patternFiles) named() bool { return len(p.Files) > 0 || len(p.Nested) > 0 }

// patternListsOf reads counted.ignore_patterns and counted.nested_patterns
// of c into r, each as ignore_files is written.
func patternListsOf(r *Reader, c *ordered.Map) error {
	for key, to := range map[string]*[]string{"ignore_patterns": &r.Patterns.Files, "nested_patterns": &r.Patterns.Nested} {
		if _, has := c.Get(key); !has {
			continue
		}
		names, err := ignoreFilesOf(c.List(key))
		if err != nil {
			return fmt.Errorf("counted.%s: %w", key, err)
		}
		*to = names
	}
	return nil
}

// ignoreFlagsOf is the flags of counted.ignore_flags: one to 16 of them, each
// "-" and a letter, or "--" and a word.
func ignoreFlagsOf(items []any) ([]string, error) {
	if len(items) == 0 || len(items) > maxValues {
		return nil, fmt.Errorf("counted.ignore_flags holds %d flags, and holds one to %d", len(items), maxValues)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		flag, ok := item.(string)
		long, isLong := strings.CutPrefix(flag, "--")
		short, isShort := strings.CutPrefix(flag, "-")
		named := isLong && isDirectiveWord(long) || isShort && len(short) == 1 && isDirectiveWord(short)
		if !ok || !named || len(flag) > maxSegment {
			return nil, fmt.Errorf("counted.ignore_flags has a value that is not a flag")
		}
		out = append(out, flag)
	}
	return out, nil
}
