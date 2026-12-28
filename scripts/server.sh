#!/usr/bin/env bash
set -euo pipefail

version=${1:?expected release version}
linux=${2:-dist/bin/linux}
out=${3:-dist/assets}
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/flow/image"
cp flow.yaml LICENSE "$stage/flow/"
# The standalone distribution builds from the verified release binaries.
sed 's|^  image: .*|  build: ./image|' compose.yaml > "$stage/flow/compose.yaml"
cp Dockerfile "$stage/flow/image/"
for arch in amd64 arm64; do
  mkdir "$stage/flow/image/$arch"
  cp "$linux/$arch/flow" "$linux/$arch/LICENSE" "$stage/flow/image/$arch/"
done
printf '%s\n' "$version" > "$stage/flow/image/VERSION"

COPYFILE_DISABLE=1 tar -czf "$out/flow-server.tar.gz" -C "$stage" flow
digest=$(openssl dgst -sha256 "$out/flow-server.tar.gz")
printf '%s  flow-server.tar.gz\n' "${digest##* }" > "$out/flow-server.tar.gz.sha256"
sed "s/@VERSION@/$version/g; s/@SHA256@/${digest##* }/g" scripts/install.sh > "$out/install.sh"
