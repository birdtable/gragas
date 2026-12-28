package coreapi

import "github.com/birdtable/gragas/internal/model"

// BaseFix is the fix where no merge base of the base ref ref was found.
func BaseFix(ref, why string) string { return baseFix(ref, why) }

// GitRefusal is gitRefusal.
func GitRefusal(err error, ref string) (*model.Refusal, bool) { return gitRefusal(err, ref) }
