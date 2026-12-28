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
  docker info >/dev/null
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  for file in compose.yaml flow.yaml; do
    curl -fsSL --retry 3 "$base/$file" -o "$work/$file"
  done
  password=$(openssl rand -hex 32)
  (umask 077 && printf 'POSTGRES_PASSWORD=%s\n' "$password" > "$work/.env")
  (cd "$work" && docker compose pull --policy missing)
  mkdir -m 700 "$dest"
  cd "$dest"
  cp "$work/compose.yaml" "$work/flow.yaml" "$work/.env" .
  chmod 644 flow.yaml
  docker compose up -d --pull never --wait --wait-timeout 120
  url=http://127.0.0.1:8080/graphql
  code=$(curl --retry 5 --retry-connrefused --retry-delay 1 -sS -o /dev/null -w '%{http_code}' \
    -H 'Content-Type: application/json' -d '{"query":"{revision}"}' "$url")
  if [ "$code" != 401 ]; then
    echo "Unexpected GraphQL response ($code). Check docker compose logs in $dest." >&2
    return 1
  fi
  echo "Flow is running at $url"
  echo "Manage the installation with docker compose in $dest"
}

install_flow "$@" </dev/null
