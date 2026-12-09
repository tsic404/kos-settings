#!/usr/bin/env bash
# Coverage collection and gating for kos-settings.
#
# Both languages use one collection entry and one counting formula so a before
# and an after measurement are comparable:
#   - Go: statement counts from the coverprofile (raw, not the rounded
#     `go tool cover -func` percentage).
#   - Node: line counts from the lcov report. The report only lists modules the
#     suite loaded, so the script compares that file set with
#     `git ls-files -- ':(glob)assets/**/*.js'` and refuses a report that missed
#     or added a source. Node 22 has no `--test-coverage-include-all`
#     (Node 26.7+), so this guard stands in for it.
#
# Usage: hack/coverage.sh go|node|node-check <lcov>
#   node-check checks and counts an existing lcov report, which is how the
#   exact-source guard and the threshold can be exercised in both directions.
# Env:
#   COVERAGE_DIR              report directory (default dist/coverage)
#   COVERAGE_MIN              minimum percentage (default 80)
#   GO_RUN                    -run pattern for the Go unit tests (default .)
#   NODE_TEST_FILES           explicit test files (default: git ls-files tests/unit/**)
#   NODE_NAME_PATTERN         --test-name-pattern for a selected subset
#   NODE_LF_MAP               "path LF" map used only with COVERAGE_LIST_UNLOADED=1
#   COVERAGE_LIST_UNLOADED=1  report a source the suite never loaded as 0/<LF>
#                             instead of failing; never use this for a gate
set -u

root=$(git rev-parse --show-toplevel) || exit 1
cd "$root" || exit 1
out=${COVERAGE_DIR:-dist/coverage}
mkdir -p "$out"
min=${COVERAGE_MIN:-80}
go=${GO:-go}
node=${JS:-node}

# check_node_lcov validates one lcov report against the production source set,
# then counts its raw LH/LF lines. The expected and actual sets must match
# exactly: a missing source would shrink the denominator, and an extra source
# would add lines the repository does not own.
check_node_lcov() {
  report=$1
  expected=$(mktemp)
  actual=$(mktemp)
  missing=$(mktemp)
  unexpected=$(mktemp)
  trap 'rm -f "$expected" "$actual" "$missing" "$unexpected"' EXIT
  git ls-files --cached --others --exclude-standard -- ':(glob)assets/**/*.js' | sort >"$expected"
  sed -n 's/^SF://p' "$report" | sed "s|^$root/||" | sort -u >"$actual"
  comm -23 "$expected" "$actual" >"$missing"
  comm -13 "$expected" "$actual" >"$unexpected"

  if [ -s "$unexpected" ]; then
    echo "node coverage: the report carries sources outside the production set:" >&2
    sed 's/^/  /' "$unexpected" >&2
    exit 1
  fi

  if [ -s "$missing" ]; then
    if [ "${COVERAGE_LIST_UNLOADED:-0}" = "1" ]; then
      [ -n "${NODE_LF_MAP:-}" ] || { echo "node coverage: NODE_LF_MAP is required to list unloaded sources" >&2; exit 1; }
      while read -r source; do
        total=$(awk -v source="$source" '$1 == source {print $2}' "$NODE_LF_MAP")
        [ -n "$total" ] || { echo "node coverage: no line count for unloaded source $source" >&2; exit 1; }
        printf 'SF:%s\nLH:0\nLF:%s\nend_of_record\n' "$source" "$total"
      done <"$missing" >>"$report"
    else
      echo "node coverage: the suite never loaded these production sources:" >&2
      sed 's/^/  /' "$missing" >&2
      exit 1
    fi
  fi

  awk -F: -v min="$min" '
    /^SF:/ {file = $2}
    /^LH:/ {hit = $2}
    /^LF:/ {total = $2; lf += total; lh += hit; printf "  %-40s %5d/%-5d\n", file, hit, total}
    END {
      printf "node lines: %d/%d (%.2f%%), gate %d%%\n", lh, lf, (lf ? 100 * lh / lf : 0), min
      exit !(lf > 0 && lh * 100 >= min * lf)
    }' "$report"
}

case ${1:-} in
go)
  # Only the unit-test packages: `./...` would also run the
  # integration suite and report it as unit coverage.
  "$go" test ./pkg/... ./cmd/... -count=1 -covermode=count -run "${GO_RUN:-.}" \
    -coverprofile="$out/go.out" || exit $?
  awk -v min="$min" 'NR > 1 {total += $2; if ($3 > 0) hit += $2}
    END {
      printf "go statements: %d/%d (%.2f%%), gate %d%%\n", hit, total, (total ? 100 * hit / total : 0), min
      exit !(total > 0 && hit * 100 >= min * total)
    }' "$out/go.out"
  ;;
node)
  if [ -n "${NODE_TEST_FILES:-}" ]; then
    # shellcheck disable=SC2206
    files=(${NODE_TEST_FILES})
  else
    mapfile -t files < <(git ls-files --cached --others --exclude-standard -- ':(glob)tests/unit/**/*.test.js')
  fi
  if [ ${#files[@]} -eq 0 ]; then
    echo "node coverage: no test files selected" >&2
    exit 1
  fi
  args=(--test --experimental-test-coverage --test-coverage-include='assets/**'
    --test-reporter=spec --test-reporter-destination=stdout
    --test-reporter=lcov --test-reporter-destination="$out/node.lcov")
  if [ -n "${NODE_NAME_PATTERN:-}" ]; then
    args+=("--test-name-pattern=$NODE_NAME_PATTERN")
  fi
  "$node" "${args[@]}" "${files[@]}" || exit $?
  check_node_lcov "$out/node.lcov"
  ;;
node-check)
  [ -n "${2:-}" ] || { echo "usage: hack/coverage.sh node-check <lcov>" >&2; exit 2; }
  check_node_lcov "$2"
  ;;
*)
  echo "usage: hack/coverage.sh go|node|node-check <lcov>" >&2
  exit 2
  ;;
esac
