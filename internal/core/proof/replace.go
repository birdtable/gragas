package proof

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Own reads a project's own examples: files of the folder Folder below Root,
// by their paths from it. Barred says why a path may not be read, and "" for
// one that may.
type Own struct {
	Tree   port.Tree
	Root   model.Root
	Folder string
	Barred func(path string) string
	// Say has a path as a reason may name it, before it is escaped, nil for as
	// it is.
	Say func(string) string
}

// Replace is pairs with the examples of own in place of each pair of its rule
// whose files have their extension. A rule whose examples cannot stand keeps
// its pairs, and a finding says why.
func (o Own) Replace(pairs []Pair, own map[model.RuleID]model.PinExamples) ([]Pair, []Finding, error) {
	out := slices.Clone(pairs)
	var findings []Finding
	ids := make([]model.RuleID, 0, len(own))
	for id := range own {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		at, why := replaced(out, id, model.ExampleLanguage(own[id].Good))
		var good, bad Example
		var sum bytes.Buffer
		for _, side := range []struct {
			to   *Example
			name string
			from string
		}{{&good, "good", own[id].Good}, {&bad, "bad", own[id].Bad}} {
			if why != "" {
				break
			}
			data, fault, err := o.read(side.from)
			if err != nil {
				return nil, nil, err
			}
			why = fault
			*side.to = Example{Name: side.name + model.ExampleLanguage(side.from), Data: data}
			sum.WriteString(side.to.Name + "\x00" + strconv.Itoa(len(data)) + "\x00")
			sum.Write(data)
		}
		if why != "" {
			findings = append(findings, Finding{Rule: id, Msg: why})
			continue
		}
		for _, i := range at {
			// each keeps the release's file names, by which its tool reads it
			out[i].Good = Example{Name: out[i].Good.Name, Data: good.Data}
			out[i].Bad, out[i].MoreBad = Example{Name: out[i].Bad.Name, Data: bad.Data}, nil
			out[i].Digest = model.Digest(digest.Prefixed(sum.Bytes()))
			examples := own[id]
			out[i].Own = &examples
		}
	}
	return out, findings, nil
}

// replaced are the places in pairs of those of the rule id whose files have
// the extension ext, or why the project's examples can stand for none.
func replaced(pairs []Pair, id model.RuleID, ext string) (at []int, why string) {
	var targets []string
	var trees bool
	for i, p := range pairs {
		switch {
		case p.Rule != id:
		case len(p.Good.Files) > 0:
			trees = true
		case model.ExampleLanguage(p.Good.Name) == ext:
			at = append(at, i)
			if !slices.Contains(targets, string(p.Target)) {
				targets = append(targets, string(p.Target))
			}
		}
	}
	switch {
	case len(targets) > 1:
		slices.Sort(targets)
		return nil, fmt.Sprintf("the rule has %s examples for more than one target (%s), and a line names none", ext, strings.Join(targets, ", "))
	case len(at) == 0 && trees:
		return nil, "the rule's example is a folder, which the project's cannot replace yet"
	case len(at) == 0:
		return nil, fmt.Sprintf("the rule has no %q example to replace", ext)
	}
	return at, ""
}

// read is the content of the example at file, or why it is none.
func (o Own) read(file string) ([]byte, string, error) {
	said := file
	if o.Say != nil {
		said = o.Say(file)
	}
	said = model.Shown(said)
	if why := o.Barred(file); why != "" {
		return nil, said + " " + why, nil
	}
	data, err := o.Tree.ReadWithin(o.Root, path.Join(o.Folder, file), MostExample, port.AnyName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, said + " is not there", nil
	case errors.Is(err, port.ErrLinked):
		return nil, said + " is a link, or lies behind one", nil
	case err != nil:
		return nil, fmt.Sprintf("%s cannot be read as a file of at most %d bytes of the project", said, MostExample), nil
	}
	if !utf8.Valid(data) {
		return nil, said + " is not UTF-8 text", nil
	}
	if _, err := plant(data); err != nil {
		return nil, fmt.Sprintf("%s: %v", said, err), nil
	}
	return data, "", nil
}
