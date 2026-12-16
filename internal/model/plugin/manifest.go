package plugin

import "github.com/birdtable/gragas/internal/canon"

// Manifest is a plugin's manifest of either kind, read by its kind: exactly
// one of Tool and Harness is set. The schema's two kinds are the two types
// generated from it, so a manifest of a third kind, or of none, is refused here
// and no other reader decides it.
type Manifest struct {
	Tool    *Tool
	Harness *Harness
}

// FromCanon reads v as a tool's manifest where its kind is tool and as a
// harness's where it is harness, each by the whole of its schema.
func (m *Manifest) FromCanon(v canon.Value) error {
	*m = Manifest{}
	o, ok := v.(canon.Object)
	if !ok {
		return (&Tool{}).FromCanon(v) // its refusal says the value is not an object
	}
	switch o["kind"] {
	case canon.String("tool"):
		var t Tool
		if err := t.FromCanon(v); err != nil {
			return err
		}
		m.Tool = &t
	case canon.String("harness"):
		var h Harness
		if err := h.FromCanon(v); err != nil {
			return err
		}
		m.Harness = &h
	default:
		return fault(pointer("", "kind"), "is not tool or harness")
	}
	return nil
}

// ToCanon is the manifest of the kind it holds.
func (m Manifest) ToCanon() canon.Value {
	if m.Harness != nil {
		return m.Harness.ToCanon()
	}
	if m.Tool != nil {
		return m.Tool.ToCanon()
	}
	return canon.Null{}
}

// Name is the manifest's name, whichever its kind.
func (m Manifest) Name() string {
	if m.Harness != nil {
		return m.Harness.Name
	}
	if m.Tool != nil {
		return m.Tool.Name
	}
	return ""
}

// Version is the manifest's version, whichever its kind.
func (m Manifest) Version() string {
	if m.Harness != nil {
		return m.Harness.Version
	}
	if m.Tool != nil {
		return m.Tool.Version
	}
	return ""
}

// Wasm is the digest of the module the manifest names, whichever its kind.
func (m Manifest) Wasm() string {
	if m.Harness != nil {
		return m.Harness.Wasm
	}
	if m.Tool != nil {
		return m.Tool.Wasm
	}
	return ""
}
