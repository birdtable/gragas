#!/bin/sh
# The packages a build without cgo can hold, one module-relative path (./dir) to a line: every package of the root module but the
# store (internal/host/store/...) and each package that imports it, in its files or its tests. The store links DuckDB through cgo,
# so the legs that build with CGO_ENABLED=0 or for another system (vet, lint, vuln, licences, cross) take this list in place
# of ./..., and the host's own legs run the store with cgo on (lint-store, vuln-store, licences-store, ci-store).
# The set is computed by go list at run time and never listed by hand, so a command that imports the store later (cmd/gragas
# among them) leaves the list on its own. Run it with the leg's GOOS and GOARCH set, so that the files of that system are read.
# The paths are relative, since golangci-lint reads a full import path as a folder.
#   usage: gate/cgo-free.sh
set -eu

module=github.com/birdtable/gragas
store=$module/internal/host/store
# go list runs alone, so that set -e sees its status: in a pipe a failed go list would end the list empty and the legs green.
deps=$(CGO_ENABLED=1 go list -f '{{.ImportPath}} {{join .Deps " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./...)
printf '%s\n' "$deps" |
	awk -v s="$store" -v m="$module" '{
		skip = 0
		for (i = 1; i <= NF; i++) if ($i == s || index($i, s "/") == 1) skip = 1
		if (skip) next
		print ($1 == m) ? "." : "." substr($1, length(m) + 1)
	}'
