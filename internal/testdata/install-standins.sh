# curl -fsSL -o <file> <address>: says the address, then gives the test's archive.
curl() {
  [ "$1 $2" = "-fsSL -o" ] && [ "$#" -eq 4 ] || return 2
  echo "$4" > "$STUBS/asked"
  [ -z "$NO_NETWORK" ] || return 22
  cp "$STUBS/archive" "$3"
}
uname() { case "$1" in -s) echo "${RUNNER% *}" ;; -m) echo "${RUNNER#* }" ;; esac; }
