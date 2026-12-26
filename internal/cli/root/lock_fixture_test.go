package root

// demoLock is the lock beside a pin of release 1.0.0 of demo, which holds it to
// the fingerprint hash. files and plugins are the rows of those lists.
func demoLock(commit, hash, files, plugins string) string {
	return `{"commit":"` + commit + `","files":[` + files + `],"fingerprint":"` + hash + `","format":3,"package":"","plugins":[` + plugins +
		`],"release":"demo","tools":[],"version":"1.0.0","written":[]}` + "\n"
}
