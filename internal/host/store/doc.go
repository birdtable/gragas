// Package store is the adapter of port.Store: the one place the published
// tables become SQL. It creates the tables it is handed, loads the rows of the
// files, runs the checks and the named SELECTs, and answers a protected SELECT
// with bound params. It reads no folder and takes no path. The adapter itself
// is built in a later change; this package holds its place in layers.yaml.
package store
