#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
if [[ $EUID -ne 0 ]]; then echo "Run with sudo" >&2; exit 1; fi
command -v dockerd >/dev/null
command -v systemctl >/dev/null
docker build -t stackkeeper-proxy-build:local .
id=$(docker create stackkeeper-proxy-build:local)
tmp=$(mktemp -d)
cleanup() {
  docker rm "$id" >/dev/null
  rm -f "$tmp/stackkeeper"
  rmdir "$tmp"
}
trap cleanup EXIT
docker cp "$id:/usr/local/bin/stackkeeper" "$tmp/stackkeeper"
mkdir -p /etc/docker
install -D -m 0755 "$tmp/stackkeeper" /usr/local/libexec/stackkeeper-proxy
install -m 0644 stackkeeper-proxy.service /etc/systemd/system/stackkeeper-proxy.service
systemctl daemon-reload
systemctl enable stackkeeper-proxy.service
systemctl restart stackkeeper-proxy.service
systemctl is-active stackkeeper-proxy.service
