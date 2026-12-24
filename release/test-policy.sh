#!/usr/bin/env bash
set -euo pipefail
source release/policy.sh

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
bump() {
  git-cliff --no-exec --context HEAD..HEAD --with-commit "$1" |
    jq --arg version "$2" '.[0].previous=(.[0] | .version=$version | .commits=[])' > "$tmp/context"
  local result
  result=$(git-cliff --no-exec --from-context "$tmp/context" --bumped-version)
  [[ $result == "$3" ]] || { echo "Unexpected bump for $1 to $result"; exit 1; }
}
bump 'fix: demo' v0.2.3 v0.2.4
bump 'perf: demo' v1.2.3 v1.2.4
bump 'chore(deps): demo' v1.2.3 v1.2.4
bump 'feat: demo' v0.2.3 v0.3.0
bump 'feat!: demo' v0.2.3 v0.3.0
bump 'fix!: demo' v1.2.3 v2.0.0
quiet=$(git-cliff --no-exec --context HEAD..HEAD --with-commit 'docs: demo' | jq '[.[].commits[]] | length')
if release_due "$quiet" v1.2.3; then exit 1; fi
if GITHUB_EVENT_NAME=schedule release_due 1 ''; then exit 1; fi
GITHUB_EVENT_NAME=schedule release_due 1 v0.1.0
GITHUB_EVENT_NAME=workflow_dispatch release_due 1 ''

git() {
  [[ $* == 'tag --list v0.1.0' ]] || return 1
  printf '%s' "${existing:-}"
}
MODE=publish EXPECTED_TAG=v0.1.0 EXPECTED_SHA=reviewed
approve_candidate v0.1.0 reviewed
if approve_candidate v0.1.0 stale; then exit 1; fi
if EXPECTED_TAG=v0.2.0 approve_candidate v0.1.0 reviewed; then exit 1; fi
if existing=v0.1.0 approve_candidate v0.1.0 reviewed; then exit 1; fi
echo "Release policy checks passed"
