#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
#
# SPDX-License-Identifier: MIT

# Installs brauctrl as a service on a Raspberry Pi / Debian / Ubuntu / Fedora / Arch, and updates it when run again.
# Run in the project folder:  sudo ./deploy/install.sh
# Builds brauctrl with Go 1.25 or later. Without it, bin/brauctrl is installed, built on another computer.
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then echo "Please run with sudo." >&2; exit 1; fi

src="$(cd "$(dirname "$0")/.." && pwd)"
dst=/opt/brauctrl
bin="$src/bin/brauctrl"

# A Go that can build this project, also looked for where sudo does not search.
find_go() {
  local g v
  for g in "$(command -v go || true)" /usr/local/go/bin/go /snap/bin/go; do
    [ -x "$g" ] || continue
    v=$(cd / && "$g" env GOVERSION 2>/dev/null) || continue
    if printf '%s\n' go1.25 "$v" | sort -V -C; then echo "$g"; return; fi
  done
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go=$(find_go)
if [ -n "$go" ]; then
  echo "Building with $go"
  # built aside with root's build cache: no files of root in the project folder or the user's home
  (cd "$src" && HOME=/root CGO_ENABLED=0 "$go" build -buildvcs=false -trimpath -ldflags '-s -w' -o "$tmp/brauctrl" ./cmd/brauctrl)
  bin="$tmp/brauctrl"
elif [ -f "$bin" ]; then
  echo "No Go 1.25 or later found, installing $bin of $(date -r "$bin" '+%Y-%m-%d %H:%M')"
else
  case $(uname -m) in
    aarch64) arch="GOARCH=arm64" ;;
    armv6*) arch="GOARCH=arm GOARM=6" ;;
    arm*) arch="GOARCH=arm GOARM=7" ;;
    x86_64) arch="GOARCH=amd64" ;;
    *) arch="GOARCH=$(uname -m)" ;;
  esac
  echo "Neither Go 1.25 or later nor bin/brauctrl found. Build on a computer with Go and copy the file here:" >&2
  echo "  GOOS=linux $arch CGO_ENABLED=0 go build -trimpath -o bin/brauctrl ./cmd/brauctrl" >&2
  exit 1
fi

id brauctrl >/dev/null 2>&1 || useradd --system --home "$dst" --shell /usr/sbin/nologin brauctrl
mkdir -p "$dst/data"
install -m 755 "$bin" "$dst/brauctrl"
chown -R brauctrl:brauctrl "$dst/data"
chmod 700 "$dst/data"
install -m 644 "$src/deploy/brauctrl.service" /etc/systemd/system/brauctrl.service
systemctl daemon-reload
systemctl enable brauctrl
systemctl restart brauctrl # also after an update
# An active firewall (firewalld on Fedora, ufw on Ubuntu and Mint) blocks these ports for the rest of the network.
opened="Firewall:               ports 80, 8080 (TCP) and 53 (UDP) opened"
if command -v firewall-cmd >/dev/null && firewall-cmd --quiet --state; then
  ports=(--add-port=80/tcp --add-port=8080/tcp --add-port=53/udp)
  firewall-cmd --quiet "${ports[@]}"              # now
  firewall-cmd --quiet --permanent "${ports[@]}" # after a restart
  echo "$opened"
fi
# LC_ALL=C: ufw translates its status.
if command -v ufw >/dev/null && LC_ALL=C ufw status | grep '^Status: active' >/dev/null; then
  for port in 80/tcp 8080/tcp 53/udp; do ufw allow "$port" >/dev/null; done
  echo "$opened"
fi
echo
# The address used towards the network. Not every system has a hostname command.
address=$(ip -4 route get 192.0.2.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' || true)
echo "Running. Web interface: http://${address:-localhost}:8080"
echo "Logs:                   journalctl -u brauctrl -f"
