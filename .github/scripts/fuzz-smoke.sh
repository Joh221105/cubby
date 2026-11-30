#!/usr/bin/env bash
# Runs every fuzz target in the core packages for a short time.
#
#   FUZZTIME=20s .github/scripts/fuzz-smoke.sh [packages...]
#
# Targets are discovered by asking the Go toolchain, so a new FuzzXxx function
# is picked up without touching CI. No targets is not a failure; a package that
# doesn't compile is. Works with the bash 3.2 that macOS ships.
set -euo pipefail

fuzztime="${FUZZTIME:-20s}"
if [ "$#" -eq 0 ]; then
  set -- ./internal/...
fi

# go test -list prints each package's matching tests and then a line ending
# the package: "ok <package> <time>" or "? <package> [no test files]".
if ! listing="$(go test -list '^Fuzz' "$@")"; then
  printf '%s\n' "$listing"
  echo "fuzz-smoke: listing the fuzz targets failed" >&2
  exit 1
fi
targets="$(printf '%s\n' "$listing" | awk '
  /^Fuzz[^ \t]*$/ { names[n++] = $1; next }
  $1 == "ok"      { for (i = 0; i < n; i++) print $2, names[i] }
                  { n = 0 }
')"

if [ -z "$targets" ]; then
  echo "fuzz-smoke: no fuzz targets found in $*"
  exit 0
fi
count="$(printf '%s\n' "$targets" | wc -l | tr -d ' ')"
echo "fuzz-smoke: running $count target(s) for $fuzztime each"

# Keep going after a failure, so one run reports every broken target.
failed=""
while read -r package name; do
  echo
  echo "=== $package $name"
  if ! go test -run '^$' -fuzz "^${name}\$" -fuzztime "$fuzztime" "$package" </dev/null; then
    failed="$failed $name"
  fi
done <<<"$targets"

if [ -n "$failed" ]; then
  echo
  echo "fuzz-smoke: failed:$failed" >&2
  exit 1
fi
