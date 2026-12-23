#!/bin/sh
# Whether a per-system leg runs here. The store links DuckDB through cgo, which has no cross build, so a leg runs over the
# whole tree with CGO_ENABLED=1 on the host's own system alone. A foreign system is not run here: it ends green and named
# only when gate/cgo-covered.txt names the engine row of the release that builds it with cgo on a runner of its own system,
# and the line printed on stderr says that row; a system no row covers ends red. On a host that is no system of the file
# every leg is skipped and nothing is read, so a second line starts "<leg>: not run".
#   usage: gate/cgo-system.sh <leg> <GOOS/GOARCH>   (CGO_SYSTEM stands for the system when no second argument is given)
#   prints "run" on stdout when the leg runs here, "skip" when a row covers the system; exits 1 when none does.
# CGO_HOST_SYSTEM replaces the host's own GOOS/GOARCH, for a test that plants a host.
set -eu

leg=$1
system=${2:-${CGO_SYSTEM:?no system}}
host=${CGO_HOST_SYSTEM:-$(go env GOOS)/$(go env GOARCH)}
if [ "$system" = "$host" ]; then
	echo run
	exit 0
fi
here=$(dirname "$0")
row=$(awk -v s="$system" '$1 == s { print $2 }' "$here/cgo-covered.txt")
if [ -z "$row" ]; then
	echo "$leg: $system is not the host's system ($host) and no row of gate/cgo-covered.txt covers it: it has no cgo toolchain here" >&2
	exit 1
fi
echo "$leg: $system is not run here: the engine row $row builds it with cgo on a runner of its own system" >&2
if [ -z "$(awk -v s="$host" '$1 == s { print $2 }' "$here/cgo-covered.txt")" ]; then
	echo "$leg: not run: this host ($host) is no system of gate/cgo-covered.txt, so no leg reads anything here" >&2
fi
echo skip
