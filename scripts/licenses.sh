#!/bin/sh
set -eu
mkdir -p .build
for os in darwin linux windows; do
  for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/harbiz-mcp
  done
done > .build/deps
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
