#!/bin/sh
set -eu
version=${1:-dev}
mkdir -p .build/release
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/harbiz-mcp > .build/deps
sort -u .build/deps > .build/modules
{
  cat "$(go env GOROOT)/LICENSE"
  while read -r module dir; do
    for license in "$dir"/LICENSE*; do
      test -f "$license" || continue
      printf '\n%s (%s)\n' "$module" "${license##*/}"
      cat "$license"
    done
  done < .build/modules
} > .build/THIRD_PARTY_LICENSES
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  file=harbiz-mcp
  if [ "$os" = windows ]; then file=$file.exe; fi
  name=harbiz-mcp-$os-$arch
  mkdir -p ".build/$name"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -buildvcs=false -trimpath -ldflags "-X main.version=$version" -o ".build/$name/$file" ./cmd/harbiz-mcp
  tar -czf ".build/release/$name.tar.gz" -C ".build/$name" "$file" -C "$PWD" LICENSE -C "$PWD/.build" THIRD_PARTY_LICENSES
done
(cd .build/release && shasum -a 256 ./*.tar.gz > SHA256SUMS)
