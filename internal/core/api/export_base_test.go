package coreapi

// BaseFix is the fix where no merge base of the base ref ref was found.
func BaseFix(ref, why string) string { return baseFix(ref, why) }
