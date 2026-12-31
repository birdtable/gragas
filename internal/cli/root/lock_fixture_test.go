package root

// demoLock is the lock beside a pin of release 1.0.0 of demo, which holds it to
// the fingerprint hash. files and plugins are the rows of those lists.
func demoLock(commit, hash, files, plugins string) string {
	return `{"format":5,"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},"rulebooks":[{"commit":"` + commit + `","files":[` + files + `],"fingerprint":"` + hash + `","package":"","plugins":[` + plugins +
		`],"release":"demo","version":"1.0.0"}],"tools":[],"written":[]}` + "\n"
}
