#!/usr/bin/env bash
set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sed -n '/^        run: |$/,$p' .github/workflows/release.yml | tail -n +2 > "$tmp/publish"
cd "$tmp"
cat > gh <<'MOCK'
#!/usr/bin/env bash
set -eu
case "$1 $2" in
  'api repos/example/repo/releases/latest') echo "${DRAFT:-false}" ;;
  'api repos/example/repo/commits/main') echo "${MAIN:-reviewed}" ;;
  'api repos/example/repo/git/matching-refs/tags/v0.1.0') echo "${EXISTS:-0}" ;;
  'release create')
    [[ $3 == v0.1.0 && $4 == --target && $5 == reviewed && $# == 18 && ${18} == notes.md ]] || exit 1
    echo published > result ;;
  *) exit 1 ;;
esac
MOCK
chmod +x gh
export PATH="$PWD:$PATH" GH_REPO=example/repo TAG=v0.1.0 GITHUB_SHA=reviewed GITHUB_EVENT_NAME=workflow_dispatch
unset GH_TOKEN GITHUB_TOKEN
for file in harbiz-mcp-{darwin,linux,windows}-{amd64,arm64}.tar.gz harbiz-mcp.rb notes.md; do
  echo example > "$file"
done
sha256sum harbiz-mcp* notes.md > SHA256SUMS
MANIFEST=$(sha256sum SHA256SUMS | cut -d ' ' -f1)
export MANIFEST
check() {
  : > result
  local outcome=blocked expected=$1
  shift
  if env "$@" bash -eo pipefail publish >/dev/null 2>&1; then outcome=published; fi
  [[ $outcome == "$expected" ]] || { echo "Expected $expected"; exit 1; }
  if [[ $expected == blocked ]]; then
    [[ ! -s result ]] || exit 1
  else
    grep -Fxq published result
  fi
}
check published
check blocked MAIN=moved
check blocked EXISTS=1
check published GITHUB_EVENT_NAME=schedule
check blocked GITHUB_EVENT_NAME=schedule DRAFT=true
check blocked TAG=invalid
check blocked MANIFEST=invalid
check blocked MANIFEST="$(printf '%064d' 0)"
echo modified >> harbiz-mcp.rb
check blocked
echo "Publication checks passed"
