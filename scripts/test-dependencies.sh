#!/usr/bin/env bash
set -euo pipefail

grep -Fxq "  pull_request:" .github/workflows/dependencies.yml || exit 1
export RUNNER_TEMP PR=example HEAD_SHA=reviewed
RUNNER_TEMP=$(mktemp -d)
trap 'rm -rf "$RUNNER_TEMP"' EXIT
sed -n '/^        run: |$/,$p' .github/workflows/dependencies.yml | tail -n +2 > "$RUNNER_TEMP/policy"

gh() {
  case "$*" in
    "pr diff example") printf '%s\n' "$DIFF" ;;
    "pr merge example --auto --squash --match-head-commit reviewed") echo approved ;;
    *) exit 1 ;;
  esac
}
export -f gh
check() {
  local result
  result=$(UPDATES="$1" DIFF="$2" bash -eu "$RUNNER_TEMP/policy")
  [[ "$result" == "$3" ]] || { echo "Unexpected dependency decision for $1"; exit 1; }
}
patch='{"updateType":"version-update:semver-patch"}'
minor='{"updateType":"version-update:semver-minor"}'
major='{"updateType":"version-update:semver-major"}'
check "[$patch]" '+module' approved
check "[$minor,$patch]" '+module' approved
check "[$major,$patch]" '+module' ''
check "[$patch,{}]" '+module' ''
check '[]' '+module' ''
check "[$minor]" '+go 1.28' ''
check "[$patch]" $'-toolchain\tgo1.27.5' ''
