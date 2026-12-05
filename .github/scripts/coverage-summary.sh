#!/usr/bin/env bash
# Prints a Go coverage profile as a Markdown table, one row per package.
#
#   .github/scripts/coverage-summary.sh coverage.out
set -euo pipefail

# Each line after the first is "<package>/<file>:<range> <statements> <hits>".
awk '
  NR > 1 {
    package = $1
    sub(/\/[^\/]*$/, "", package)
    sub(/^github\.com\/Joh221105\/cubby\//, "", package)
    total[package] += $2
    all += $2
    if ($3 > 0) { hit[package] += $2; allHit += $2 }
  }
  END {
    if (all == 0) { print "The coverage profile is empty."; exit 1 }
    print "| Package | Statements | Covered |"
    print "| --- | ---: | ---: |"
    for (p in total) printf "| `%s` | %d | %.1f%% |\n", p, total[p], 100 * hit[p] / total[p] | "sort"
    close("sort")
    printf "| **Total** | **%d** | **%.1f%%** |\n", all, 100 * allHit / all
  }
' "$1"
