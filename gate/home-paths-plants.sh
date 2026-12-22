#!/bin/sh
# sh gate/home-paths-plants.sh (internal/home_paths_test.go): gate/home-paths.sh over repositories made here.
# Each form is red, so is a line or a file added and removed again, a commit message, a merge's
# resolution and a commit a merge brings in; what a merge brings from origin/main, a listed name and a placeholder are green; a list that is not
# read ends with exit 2; and no refusal repeats the name. The paths are
# put together at run time, so this file holds none that the check would refuse.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
base="$(mktemp -d "${TMPDIR:-/tmp}/gragas-home-plants.XXXXXX")"
trap 'find "$base" -depth -delete' EXIT
GIT_AUTHOR_NAME=plant GIT_AUTHOR_EMAIL=plant@example.invalid GIT_COMMITTER_NAME=plant GIT_COMMITTER_EMAIL=plant@example.invalid
export GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
n=nobody-planted
listed=someone
h=/home
u=/Users
b='\'
bad=0

g() { git -C "$repo" -c commit.gpgsign=false -c core.autocrlf=false "$@"; }
commit() { g add -A && g commit -q --allow-empty -m "$1"; }
fresh() {
	repo="$base/$1"
	git init -q -b main "$repo"
	echo base >"$repo/base.txt"
	commit base
	g update-ref refs/remotes/origin/main HEAD
}
list="$here/public-text/patterns.json"
check() { rc=0; sh "$here/home-paths.sh" "$repo" "$list" >"$base/out" 2>&1 || rc=$?; }
fail() {
	echo "home-paths-plants: $1" >&2
	sed 's/^/  /' "$base/out" >&2
	bad=1
}
# red <name of the case> <the place the refusal must name>
red() {
	check
	[ "$rc" -eq 1 ] || fail "$1: exit $rc, not red"
	grep -q -F -- "$2" "$base/out" || fail "$1: the refusal does not name $2"
	if grep -q -F -- "$n" "$base/out"; then
		: >"$base/out"
		fail "$1: the refusal repeats the name"
	fi
}
green() {
	check
	[ "$rc" -eq 0 ] || fail "$1: exit $rc, not green"
}
# form <name of the case> <the line that holds the path>
form() {
	fresh "$1"
	printf 'first\n%s\n' "$2" >"$repo/f.txt"
	commit add
	red "$1" "f.txt:2 in commit"
}

form linux "cd $h/$n/src"
form mac "cd $u/$n/src"
form windows "C:${b}Users${b}$n${b}src"
form escaped "\"C:${b}${b}Users${b}${b}$n${b}${b}src\""
form forward "C:$u/$n/src"
form json-linux "\"$b$h$b/$n$b/src\""
form json-mac "\"$b$u$b/$n\""
form lower-drive "c:${b}users${b}$n"
form no-drive "${b}Users${b}$n${b}src"
form ends-at-name "HOME=$h/$n"
form ends-a-sentence "It is $u/$n."
form file-url "file://$h/$n/a"
form after-a-listed-one "$h/$listed/a:$h/$n/b"
form starts-like-a-listed-one "$h/${listed}-else/a"
form one-letter "$h/m/a"

fresh removed
echo "$h/$n/a" >"$repo/f.txt"
commit add
echo clean >"$repo/f.txt"
commit remove
red removed "f.txt:1 in commit"

fresh deleted
echo "$h/$n/a" >"$repo/f.txt"
commit add
g rm -q f.txt
commit delete
red deleted "f.txt:1 in commit"

fresh attributes
echo 'f.txt -diff' >"$repo/.gitattributes"
echo "$h/$n/a" >"$repo/f.txt"
commit add
red attributes "f.txt:1 in commit"

fresh message
commit "a subject

built in $h/$n/a"
red message "line 3"

fresh merge
g switch -q -c side
echo side >"$repo/s.txt"
commit side
g switch -q main
g merge -q --no-ff --no-commit side >/dev/null 2>&1
echo "$h/$n/a" >"$repo/resolved.txt"
commit merge
red merge "resolved.txt:1 in commit"

# main_moves: origin/main gets a commit whose main.txt holds a path, and the branch work starts below it.
main_moves() {
	g switch -q -c work
	echo work >"$repo/w.txt"
	commit work
	g switch -q main
	echo "$h/$n/a" >"$repo/main.txt"
	commit "main moves"
	g update-ref refs/remotes/origin/main HEAD
	g switch -q work
}
# only <name of the case> <a place the refusal must not name>
only() {
	if grep -q -F -- "$2" "$base/out"; then fail "$1: the refusal names $2"; fi
}

fresh merge-of-main
main_moves
g merge -q --no-ff -m merge main
green merge-of-main

fresh merge-of-main-and-more
main_moves
g merge -q --no-ff --no-commit main >/dev/null 2>&1
echo "$h/$n/b" >"$repo/w.txt"
commit merge
red merge-of-main-and-more "w.txt:1 in commit"
only merge-of-main-and-more main.txt

fresh merge-of-a-side
g switch -q -c side
echo "$h/$n/a" >"$repo/s.txt"
commit side
side="$(g rev-parse --short=12 HEAD)"
g switch -q main
g merge -q --no-ff -m merge side
red merge-of-a-side "s.txt:1 in commit $side"

fresh merge-with-a-conflict
g switch -q -c side
echo side >"$repo/base.txt"
commit side
g switch -q main
echo main >"$repo/base.txt"
commit main
if g merge -q --no-ff -m merge side >/dev/null 2>&1; then fail "merge-with-a-conflict: the merge had no conflict"; fi
echo "$h/$n/a" >"$repo/base.txt"
commit merge
red merge-with-a-conflict "base.txt:1 in commit"

fresh merge-of-three
for side in one two; do
	g switch -q -c "$side" main
	echo "$side" >"$repo/$side.txt"
	commit "$side"
done
g switch -q main
g merge -q --no-ff --no-commit one two >/dev/null 2>&1
echo "$h/$n/a" >"$repo/resolved.txt"
commit merge
[ "$(g log -1 --format=%P | wc -w)" -eq 3 ] || fail "merge-of-three: the merge has not three parents"
red merge-of-three "resolved.txt:1 in commit"

fresh listed
printf '%s\n' "$h/$listed/a" "$u/me" "C:${b}Users${b}test${b}a" "C:${b}${b}Users${b}${b}x" "$u/Me/a" >"$repo/f.txt"
commit "built in $h/$listed/a"
green listed

list="$base/no-list.json"
echo '{"classes": [{"name": "home", "allow": []}]}' >"$list"
check
[ "$rc" -eq 2 ] || fail "no-list: exit $rc, not 2"
list="$here/public-text/patterns.json"

fresh placeholders
printf '%s\n' "$h/<name>/a" "$u/\$USER/a" "$u/.../a" "$u/…/a" "$h/{user}" "$h/*/a" "$h/" "GET /users/$n" >"$repo/f.txt"
commit add
green placeholders

# What origin/main already holds is not this push's.
fresh on-main
echo "$h/$n/a" >"$repo/f.txt"
commit add
g update-ref refs/remotes/origin/main HEAD
echo more >>"$repo/f.txt"
commit more
green on-main

[ "$bad" -eq 0 ]
