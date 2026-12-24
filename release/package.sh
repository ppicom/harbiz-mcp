#!/usr/bin/env bash
set -euo pipefail

tag=${1:?version required}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1
export RELEASE_VERSION=${tag#v}
sh scripts/licenses.sh
goreleaser check
goreleaser release --snapshot --clean
sh scripts/formula.sh "$tag" dist/release
cp .build/Formula/harbiz-mcp.rb dist/release/
cd dist/release
shasum -a 256 -c SHA256SUMS
[[ $(wc -l < SHA256SUMS) -eq 6 ]] || exit 1
host=$(go env GOHOSTOS)-$(go env GOHOSTARCH)
for os in darwin linux windows; do
  binary=harbiz-mcp
  if [[ $os == windows ]]; then binary+=.exe; fi
  for arch in amd64 arm64; do
    file=harbiz-mcp-$os-$arch.tar.gz
    [[ $(tar -tzf "$file" | LC_ALL=C sort) == "$(printf '%s\n' LICENSE THIRD_PARTY_LICENSES "$binary")" ]] || exit 1
    tar -xzOf "$file" LICENSE | cmp - ../../LICENSE
    tar -xzOf "$file" THIRD_PARTY_LICENSES | cmp - ../../.build/THIRD_PARTY_LICENSES
    sum=$(shasum -a 256 "$file" | cut -d ' ' -f1)
    grep -Fxq "$sum  $file" SHA256SUMS
    if [[ $os != windows ]]; then
      grep -Fq "https://github.com/ppicom/harbiz-mcp/releases/download/$tag/$file" harbiz-mcp.rb
      grep -Fq "$sum" harbiz-mcp.rb
    fi
    if [[ $os-$arch == "$host" ]]; then
      mkdir -p smoke
      tar -xzf "$file" -C smoke "$binary"
      [[ $(smoke/"$binary" version) == "$RELEASE_VERSION" ]] || exit 1
    fi
  done
done
