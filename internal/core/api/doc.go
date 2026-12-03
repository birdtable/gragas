// Package coreapi is the operations every client calls, and the JSON result
// types they answer with (internal/core/api in the template of go.layout.1):
// load, plan, apply and count, and the one place the contexts meet. It
// reaches the world only through the ports cmd/gragas fills. The folder is
// the template's; the package is not named api, which the lint's
// package-naming rule, arch.structure.7's check, refuses.
package coreapi
