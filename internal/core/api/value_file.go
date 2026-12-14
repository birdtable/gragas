package coreapi

import ()

// MostValueFile is the most bytes a binding's value file holds: a value is a
// tool's setting, such as a structural rule, and never a document of its own.
const MostValueFile = 64 << 10
