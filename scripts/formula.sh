#!/bin/sh
set -eu
version=${1:?version tag required}
dir=${2:-.build/release}
mkdir -p .build/Formula
cat > .build/Formula/harbiz-mcp.rb <<RUBY
class HarbizMcp < Formula
  desc "Read Harbiz training plans from a local MCP client"
  homepage "https://github.com/ppicom/harbiz-mcp"
  version "${version#v}"
  license "MIT"
RUBY
for platform in macos linux; do
  os=$platform
  if [ "$platform" = macos ]; then os=darwin; fi
  echo "  on_$platform do"
  for arch in arm64 amd64; do
    cpu=arm
    if [ "$arch" = amd64 ]; then cpu=intel; fi
    name=harbiz-mcp-$os-$arch.tar.gz
    test -f "$dir/$name" || exit 1
    hash=$(shasum -a 256 "$dir/$name" | cut -d ' ' -f1)
    echo "    on_$cpu do"
    echo "      url \"https://github.com/ppicom/harbiz-mcp/releases/download/$version/$name\""
    echo "      sha256 \"$hash\""
    echo "    end"
  done
  echo "  end"
done >> .build/Formula/harbiz-mcp.rb
cat >> .build/Formula/harbiz-mcp.rb <<'RUBY'

  def install
    bin.install "harbiz-mcp"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/harbiz-mcp version")
  end
end
RUBY
