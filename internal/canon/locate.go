package canon

// Span is a part of a text: its first byte, and the one behind its last.
type Span struct{ From, To int }

// Member is one member of an object, by where its key and its value stand.
type Member struct {
	Name       string
	Key, Value Span
}

// Located is an object by where it stands in its text: Inside is all that is
// between its braces, and Members are in the order they are written.
type Located struct {
	Inside  Span
	Members []Member
}

// Locate reads where the members of an object stand, for a writer that changes
// a value and leaves every other byte of b: the object that begins at from, or
// behind the white space there. It reads as Decode does and refuses what Decode
// refuses, apart from a key that stands twice in this object, which is two
// members, and from what stands behind the object, which it does not look at.
func Locate(b []byte, from int) (Located, error) {
	d := decoder{b: b, i: from}
	d.space()
	if d.i >= len(b) || b[d.i] != '{' {
		return Located{}, d.refuse(BadSyntax, "an object was due")
	}
	d.i++
	out := Located{Inside: Span{d.i, d.i}}
	d.space()
	for done := d.i < len(b) && b[d.i] == '}'; !done; {
		m, err := d.member()
		if err != nil {
			return Located{}, err
		}
		out.Members = append(out.Members, m)
		if done, err = d.next('}'); err != nil {
			return Located{}, err
		}
		if done {
			d.i--
		}
	}
	out.Inside.To = d.i
	return out, nil
}

// member reads a key and its value.
func (d *decoder) member() (m Member, err error) {
	if d.i >= len(d.b) || d.b[d.i] != '"' {
		return m, d.refuse(BadSyntax, "a key was due")
	}
	m.Key.From = d.i
	if m.Name, err = d.text(); err != nil {
		return m, err
	}
	m.Key.To = d.i
	d.space()
	if d.i >= len(d.b) || d.b[d.i] != ':' {
		return m, d.refuse(BadSyntax, "a colon was due after a key")
	}
	d.i++
	d.space()
	m.Value.From = d.i
	if _, err = d.value(1); err != nil {
		return m, err
	}
	m.Value.To = d.i
	return m, nil
}
