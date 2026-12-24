#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
#
# SPDX-License-Identifier: MIT

# Installs brauctrl as a service on a Raspberry Pi / Debian / Ubuntu, and updates it when run again.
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
  case $(dpkg --print-architecture) in
    arm64) arch="GOARCH=arm64" ;;
    armhf) arch="GOARCH=arm GOARM=7" ;;
    *) arch="GOARCH=$(dpkg --print-architecture)" ;;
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
echo
echo "Running. Web interface: http://$(hostname -I | awk '{print $1}'):8080"
echo "Logs:                   journalctl -u brauctrl -f"
