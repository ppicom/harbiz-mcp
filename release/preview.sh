#!/usr/bin/env bash
set -euo pipefail
source release/policy.sh

git diff --quiet HEAD -- || { echo "Commit tracked changes before preview"; exit 1; }
untracked=$(git ls-files --others --exclude-standard -- . ':!.agents' ':!.claude' ':!AGENTS.md' ':!CLAUDE.md')
[[ -z $untracked ]] || { echo "Check untracked files before preview"; exit 1; }
[[ $(git rev-parse --is-shallow-repository) == false ]] || { echo "Fetch full history and tags"; exit 1; }
sha=$(git rev-parse HEAD)
previous=$(git tag --merged HEAD --sort=-version:refname | awk '/^v[0-9]+\.[0-9]+\.[0-9]+$/ && !seen++ {print}')
range=${previous:+$previous..}HEAD
git log --no-merges --format=%s "$range" | while IFS= read -r subject; do
  printf '%s\n' "$subject" | .githooks/commit-msg
done
cliff=(git-cliff --no-exec --unreleased --use-branch-tags)
while read -r merge; do
  cliff+=(--skip-commit "$merge")
done < <(git rev-list --merges "$range")
count=$("${cliff[@]}" --context | jq '[.[].commits[]] | length')
if ! release_due "$count" "$previous"; then
  echo "No releasable commits or first publication requires manual approval"
  exit 0
fi
tag=$("${cliff[@]}" --bumped-version)
approve_candidate "$tag" "$sha" || { echo "Check reviewed commit, version and existing tags"; exit 1; }

go mod download
make check
make scan
bash release/package.sh "$tag"
"${cliff[@]}" --tag "$tag" > dist/release/notes.md
cd dist/release
grep -Fxq "## $tag" notes.md
shasum -a 256 notes.md harbiz-mcp.rb >> SHA256SUMS
shasum -a 256 -c SHA256SUMS
[[ $(git rev-parse HEAD) == "$sha" ]] || exit 1
git diff --quiet HEAD --
echo "Verified $tag at $sha"
if [[ -n ${GITHUB_OUTPUT:-} ]]; then
  echo "tag=$tag" >> "$GITHUB_OUTPUT"
  echo "manifest=$(shasum -a 256 SHA256SUMS | cut -d ' ' -f1)" >> "$GITHUB_OUTPUT"
  cat notes.md SHA256SUMS >> "$GITHUB_STEP_SUMMARY"
fi
