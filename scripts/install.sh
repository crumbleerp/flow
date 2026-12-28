#!/bin/sh
set -eu

install_flow() {
  base=${1:-https://github.com/crumbleerp/flow/releases/download/@VERSION@}
  dest=${FLOW_DIR:-/opt/flow}
  if [ -e "$dest" ] || [ -L "$dest" ]; then
    echo "$dest already exists. To start an existing installation, run docker compose up -d --wait in that directory." >&2
    return 1
  fi

  docker compose version >/dev/null
  docker buildx version >/dev/null
  docker info >/dev/null
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  echo 'Installing Flow @VERSION@ ...'
  curl -fsSL --retry 3 "$base/flow-server.tar.gz" -o "$work/server.tar.gz"
  actual=$(openssl dgst -sha256 "$work/server.tar.gz")
  if [ "${actual##* }" != '@SHA256@' ]; then
    echo 'Flow archive checksum mismatch.' >&2
    return 1
  fi
  password=$(openssl rand -hex 32)
  mkdir -m 700 "$dest"
  cd "$dest"
  tar -xzf "$work/server.tar.gz" --strip-components=1
  chmod 644 flow.yaml
  (umask 077 && printf 'POSTGRES_PASSWORD=%s\n' "$password" > .env)
  docker compose up -d --build --wait --wait-timeout 120
  url=http://127.0.0.1:8080/graphql
  code=$(curl --retry 5 --retry-connrefused --retry-delay 1 -sS -o /dev/null -w '%{http_code}' \
    -H 'Content-Type: application/json' -d '{"query":"{revision}"}' "$url")
  if [ "$code" != 401 ]; then
    echo "Unexpected GraphQL response ($code). Check docker compose logs in $dest." >&2
    return 1
  fi
  echo "Flow @VERSION@ is running at $url"
  echo "Manage the installation with docker compose in $dest"
}

install_flow "$@" </dev/null
