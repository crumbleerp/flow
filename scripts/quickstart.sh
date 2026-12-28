#!/usr/bin/env bash
set -euo pipefail

version=${1:?expected release version}
linux=${2:-dist/bin/linux}
out=${3:-dist/assets}
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/flow/image"
cp compose.yaml flow.yaml LICENSE "$stage/flow/"
cp Dockerfile "$stage/flow/image/"
for arch in amd64 arm64; do
  mkdir "$stage/flow/image/$arch"
  cp "$linux/$arch/flow" "$linux/$arch/LICENSE" "$stage/flow/image/$arch/"
done
printf '%s\n' "$version" > "$stage/flow/image/VERSION"
cp scripts/start "$stage/flow/"
COPYFILE_DISABLE=1 tar -czf "$out/flow-quickstart.tar.gz" -C "$stage" flow
digest=$(openssl dgst -sha256 "$out/flow-quickstart.tar.gz")
printf '%s  flow-quickstart.tar.gz\n' "${digest##* }" > "$out/flow-quickstart.tar.gz.sha256"
sed "s/@VERSION@/$version/g" scripts/install.sh > "$out/install.sh"
