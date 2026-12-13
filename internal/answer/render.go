package answer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Text is the answer as text. Under the guard it is each group, with its
// count and description and its rows. Over it, it is every group with its
// description and count first, then the rows that fit, then how many of how
// many and the next command.
func Text(groups []Group, o Options) (string, error) {
	p, err := plan(groups, o, renderText)
	if err != nil {
		return "", err
	}
	return renderText(p), nil
}

func renderText(p page) string {
	var b strings.Builder
	if p.cut {
		fmt.Fprintf(&b, "%d rules in %d groups:\n", p.total, len(p.groups))
		for _, g := range p.groups {
			fmt.Fprintf(&b, "- %s (%d, per %s): %s\n", g.ID, len(g.Rows), g.Level, g.Description)
		}
		if p.to < p.total {
			fmt.Fprintf(&b, "rows %d to %d of %d; the rest are cut: %s\n", p.from+1, p.to, p.total, p.reason())
		} else {
			fmt.Fprintf(&b, "rows %d to %d of %d\n", p.from+1, p.to, p.total)
		}
	}
	start := 0
	for _, g := range p.groups {
		rows := p.shown(g, start)
		start += len(g.Rows)
		if len(rows) == 0 && (p.cut || len(g.Rows) > 0) {
			continue
		}
		fmt.Fprintf(&b, "%s (%d, per %s): %s\n", g.ID, len(g.Rows), g.Level, g.Description)
		if len(g.Tags) > 0 {
			fmt.Fprintf(&b, "  needs: %s\n", strings.Join(g.Tags, ", "))
		}
		for _, r := range rows {
			fmt.Fprintf(&b, "  %s  %s\n", r.ID, r.Text)
		}
	}
	if p.cut && p.to < p.total {
		fmt.Fprintf(&b, "next: %s\n", p.next(p.to))
	}
	return b.String()
}

// JSON is the answer as one document: "groups", a map from each scope that
// held to its level, description, tags, count and rules, written file-level
// groups first; and, when the answer is cut or a continuation, "cut". The
// guard is measured on this text.
func JSON(groups []Group, o Options) ([]byte, error) {
	p, err := plan(groups, o, func(p page) string { return string(renderJSON(p)) })
	if err != nil {
		return nil, err
	}
	return renderJSON(p), nil
}

func renderJSON(p page) []byte {
	var b bytes.Buffer
	b.WriteString(`{"groups":{`)
	start := 0
	for i, g := range p.groups {
		if i > 0 {
			b.WriteByte(',')
		}
		tags := g.Tags
		if tags == nil {
			tags = []string{}
		}
		rows := []map[string]string{}
		for _, r := range p.shown(g, start) {
			rows = append(rows, map[string]string{"id": r.ID, "text": r.Text})
		}
		start += len(g.Rows)
		b.Write(enc(g.ID))
		b.WriteString(`:{"level":`)
		b.Write(enc(g.Level.String()))
		b.WriteString(`,"description":`)
		b.Write(enc(g.Description))
		b.WriteString(`,"tags":`)
		b.Write(enc(tags))
		fmt.Fprintf(&b, `,"count":%d,"rules":`, len(g.Rows))
		b.Write(enc(rows))
		b.WriteByte('}')
	}
	b.WriteByte('}')
	if p.cut {
		fmt.Fprintf(&b, `,"cut":{"from":%d,"to":%d,"of":%d,"limit":%d`, p.from+1, p.to, p.total, p.limit)
		if p.to < p.total {
			b.WriteString(`,"reason":`)
			b.Write(enc(p.reason()))
			b.WriteString(`,"next":`)
			b.Write(enc(p.next(p.to)))
		}
		b.WriteByte('}')
	}
	b.WriteString("}\n")
	return b.Bytes()
}

// enc is v's JSON, with no escaping of <, > and &. Strings, string slices and
// maps of strings cannot fail to encode.
func enc(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return []byte("null") // never: a string, a slice of them and a map of them all encode
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}
