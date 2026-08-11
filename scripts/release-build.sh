#!/usr/bin/env bash
# Build portable release archives for all supported target platforms.
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <go-semver-tag>" >&2
  exit 2
fi

version=$1
if [[ ! $version =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$ ]]; then
  echo "release version must be a Go-semver-compatible tag, got: $version" >&2
  exit 2
fi

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

source_date_epoch=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || date -u +%s)}
dist=dist
stage="$dist/.stage"
rm -rf "$dist"
mkdir -p "$stage"

targets=(
  darwin/amd64
  darwin/arm64
  linux/amd64
  linux/arm64
)
archives=()
for target in "${targets[@]}"; do
  IFS=/ read -r goos goarch <<<"$target"
  archive="troupe_${version}_${goos}_${goarch}.tar.gz"
  binary_dir="$stage/${goos}_${goarch}"
  mkdir -p "$binary_dir"
  CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build \
    -buildvcs=false -trimpath \
    -ldflags "-s -w -X main.version=$version" \
    -o "$binary_dir/troupe" .
  go run ./scripts/release-archive.go "$binary_dir/troupe" "$dist/$archive" "$source_date_epoch"
  archives+=("$archive")
done

(
  cd "$dist"
  if command -v sha256sum >/dev/null; then
    sha256sum "${archives[@]}" > SHA256SUMS
  else
    shasum -a 256 "${archives[@]}" > SHA256SUMS
  fi
)
rm -rf "$stage"
"$root/scripts/release-check.sh" "$dist"
