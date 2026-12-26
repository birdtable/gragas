// Written by gragas-generate from contract/plugin/v4/lock.schema.json; edits are lost, so edit the source and run task gen.

package plugin

import "github.com/birdtable/gragas/internal/canon"

// LockEntry is a message or part of one of plugin contract 2.
type LockEntry struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Source is where the plugin was added from.
	Source string `json:"source"`
	// Digest is the digest of the bundle's folder.
	Digest string `json:"digest"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x LockEntry) ToCanon() canon.Value {
	o := canon.Object{}
	o["name"] = canon.String(x.Name)
	o["version"] = canon.String(x.Version)
	o["source"] = canon.String(x.Source)
	o["digest"] = canon.String(x.Digest)
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *LockEntry) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *LockEntry) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "name", "version", "source", "digest"); err != nil {
		return err
	}
	{
		m, ok := o["name"]
		if !ok {
			return fault(p, "has no member name")
		}
		s1, err := text(m, pointer(p, "name"), 0, 64, pattern24)
		if err != nil {
			return err
		}
		x.Name = s1
	}
	{
		m, ok := o["version"]
		if !ok {
			return fault(p, "has no member version")
		}
		s1, err := text(m, pointer(p, "version"), 0, 256, pattern30)
		if err != nil {
			return err
		}
		x.Version = s1
	}
	{
		m, ok := o["source"]
		if !ok {
			return fault(p, "has no member source")
		}
		s1, err := text(m, pointer(p, "source"), 1, 4096, pattern10)
		if err != nil {
			return err
		}
		x.Source = s1
	}
	{
		m, ok := o["digest"]
		if !ok {
			return fault(p, "has no member digest")
		}
		s1, err := text(m, pointer(p, "digest"), 0, 71, pattern32)
		if err != nil {
			return err
		}
		x.Digest = s1
	}
	return nil
}

// Lock is a message or part of one of plugin contract 2.
type Lock struct {
	// Plugins is sorted by name and then version, each once; the schema cannot see the order, so the reader holds it.
	Plugins []LockEntry `json:"plugins"`
}

// ToCanon is x as canon's value tree: a member that is optional and not set is
// left out.
func (x Lock) ToCanon() canon.Value {
	o := canon.Object{}
	o["contract"] = canon.Int(4)
	o["plugins"] = listOf(x.Plugins, func(x0 LockEntry) canon.Value { return x0.ToCanon() })
	return o
}

// FromCanon reads v, a document that passed canon.Decode, into x, and refuses
// what the schema refuses that a type can hold: a member of another type, a
// null, a member the object does not have when it is closed, a member it
// requires and lacks, a value outside an enum, a pattern or a bound. The
// *Fault names where, by JSON Pointer.
func (x *Lock) FromCanon(v canon.Value) error { return x.read(v, "") }

func (x *Lock) read(v canon.Value, p string) error {
	o, err := object(v, p)
	if err != nil {
		return err
	}
	if err := known(o, p, "contract", "plugins"); err != nil {
		return err
	}
	{
		m, ok := o["contract"]
		if !ok {
			return fault(p, "has no member contract")
		}
		if m != canon.Int(4) {
			return fault(pointer(p, "contract"), "is not 4")
		}
	}
	{
		m, ok := o["plugins"]
		if !ok {
			return fault(p, "has no member plugins")
		}
		a1, err := array(m, pointer(p, "plugins"), 0, 256)
		if err != nil {
			return err
		}
		x.Plugins = make([]LockEntry, len(a1))
		for i1, e1 := range a1 {
			if err := x.Plugins[i1].read(e1, index(pointer(p, "plugins"), i1)); err != nil {
				return err
			}
		}
	}
	return nil
}
