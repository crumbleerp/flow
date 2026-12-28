#!/usr/bin/env bash
set -euo pipefail

version=${1:?expected vMAJOR.MINOR.PATCH or a prerelease}
if [[ ! $version =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(alpha|beta|rc)\.(0|[1-9][0-9]*))?$ ]]; then
  echo "Invalid release tag $version" >&2
  exit 1
fi

out=${2:-dist}
mkdir -p "$out"
out=$(cd "$out" && pwd)
mkdir "$out/bin" "$out/assets"
export CGO_ENABLED=0
for platform in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  export GOOS=${platform%/*} GOARCH=${platform#*/}
  name=flow
  if [[ $GOOS == windows ]]; then name=flow.exe; fi
  dir="$out/bin/$platform"
  mkdir -p "$dir"
  echo "Building $platform"
  go build -trimpath -ldflags="-s -w -X github.com/crumbleerp/flow/internal/cli.version=$version" -o "$dir/$name" ./cmd/flow
  cp LICENSE "$dir/"
  archive="$out/assets/flow_${version}_${GOOS}_${GOARCH}"
  if [[ $GOOS == windows ]]; then
    (cd "$dir" && zip -q "$archive.zip" "$name" LICENSE)
  else
    tar -czf "$archive.tar.gz" -C "$dir" "$name" LICENSE
  fi
done
