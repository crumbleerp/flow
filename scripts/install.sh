#!/bin/sh
set -eu

install_flow() {
  base=${1:-https://github.com/crumbleerp/flow/releases/download/@VERSION@}
  archive=flow-quickstart.tar.gz
  if [ -e flow-demo ] || [ -L flow-demo ]; then
    echo 'flow-demo already exists. Run (cd flow-demo && ./start) to resume.' >&2
    return 1
  fi
  docker compose version >/dev/null
  docker buildx version >/dev/null
  docker info >/dev/null
  work=$(mktemp -d ./flow-install.XXXXXXXX)
  trap 'rm -rf "$work"' EXIT
  echo 'Downloading Flow @VERSION@ ...'
  curl -fsSL --retry 3 "$base/$archive.sha256" -o "$work/checksum"
  curl -fsSL --retry 3 "$base/$archive" -o "$work/$archive"
  expected=$(awk 'NR == 1 {print $1}' "$work/checksum")
  actual=$(openssl dgst -sha256 "$work/$archive")
  if [ -z "$expected" ] || [ "${actual##* }" != "$expected" ]; then
    echo 'Flow archive checksum mismatch.' >&2
    return 1
  fi
  mkdir flow-demo
  tar -xzf "$work/$archive" -C flow-demo --strip-components=1
  (
    cd flow-demo
    ./start
    docker compose exec -T flow /flow records create sales --set name=Alex --set amount=250
  )
  echo 'Try another lead: (cd flow-demo && docker compose exec flow /flow records create sales --set name=Sam)'
  echo 'Stop Flow: (cd flow-demo && docker compose down)'
}

install_flow "$@" </dev/null
