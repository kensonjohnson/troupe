#!/usr/bin/env bash
# Check that a release directory has every expected archive and valid checksums.
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <dist-directory>" >&2
  exit 2
fi

dist=$1
[[ -d $dist ]] || { echo "release directory does not exist: $dist" >&2; exit 1; }
[[ -f $dist/SHA256SUMS ]] || { echo "missing SHA256SUMS" >&2; exit 1; }

expected=(
  'troupe_v*_darwin_amd64.tar.gz'
  'troupe_v*_darwin_arm64.tar.gz'
  'troupe_v*_linux_amd64.tar.gz'
  'troupe_v*_linux_arm64.tar.gz'
)

shopt -s nullglob
archives=("$dist"/troupe_v*_{darwin,linux}_{amd64,arm64}.tar.gz)
shopt -u nullglob
if [[ ${#archives[@]} -ne 4 ]]; then
  echo "expected exactly four darwin/linux amd64/arm64 archives" >&2
  exit 1
fi
for pattern in "${expected[@]}"; do
  matches=("$dist"/$pattern)
  if [[ ${#matches[@]} -ne 1 ]]; then
    echo "missing or duplicate archive matching $pattern" >&2
    exit 1
  fi
  tar -tzf "${matches[0]}" | grep -qx 'troupe' || {
    echo "archive does not contain troupe: ${matches[0]}" >&2
    exit 1
  }
done

while read -r checksum filename; do
  [[ -n ${checksum:-} && -n ${filename:-} ]] || continue
  filename=${filename#\*}
  [[ -f "$dist/$filename" ]] || { echo "checksum references missing file: $filename" >&2; exit 1; }
  if command -v sha256sum >/dev/null; then
    actual=$(sha256sum "$dist/$filename" | awk '{print $1}')
  else
    actual=$(shasum -a 256 "$dist/$filename" | awk '{print $1}')
  fi
  [[ $actual == "$checksum" ]] || { echo "checksum mismatch: $filename" >&2; exit 1; }
done < "$dist/SHA256SUMS"

if [[ $(grep -cve '^[[:space:]]*$' "$dist/SHA256SUMS") -ne 4 ]]; then
  echo "SHA256SUMS must contain exactly four checksums" >&2
  exit 1
fi
