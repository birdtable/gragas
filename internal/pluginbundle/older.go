package pluginbundle

// olderContract is the refusal of a manifest of an earlier contract than this
// gragas reads: check tells a release that old apart by it.
type olderContract struct {
	error
	who string
}

func (o olderContract) Unwrap() error { return o.error }

// OlderThanReads is the plugin refused, its name and version.
func (o olderContract) OlderThanReads() string { return o.who }
