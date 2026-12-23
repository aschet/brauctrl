#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
#
# SPDX-License-Identifier: MIT

# Installs brauctrl as a service on a Raspberry Pi / Debian / Ubuntu.
# Run in the project folder:  sudo ./deploy/install.sh
# Uses bin/brauctrl if present (build it elsewhere with: CGO_ENABLED=0 go build -o bin/brauctrl ./cmd/brauctrl),
# otherwise it is built here with Go.
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then echo "Please run with sudo." >&2; exit 1; fi

src="$(cd "$(dirname "$0")/.." && pwd)"
dst=/opt/brauctrl
bin="$src/bin/brauctrl"

if [ ! -x "$bin" ]; then
  if ! command -v go >/dev/null; then
    echo "Neither bin/brauctrl nor Go found. Build on a machine with Go and copy the file here:" >&2
    echo "  GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o bin/brauctrl ./cmd/brauctrl" >&2
    exit 1
  fi
  (cd "$src" && CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o "$bin" ./cmd/brauctrl)
fi

id brauctrl >/dev/null 2>&1 || useradd --system --home "$dst" --shell /usr/sbin/nologin brauctrl
mkdir -p "$dst/data"
install -m 755 "$bin" "$dst/brauctrl"
chown -R brauctrl:brauctrl "$dst/data"
chmod 700 "$dst/data"
install -m 644 "$src/deploy/brauctrl.service" /etc/systemd/system/brauctrl.service
systemctl daemon-reload
systemctl enable --now brauctrl
echo
echo "Running. Web interface: http://$(hostname -I | awk '{print $1}'):8080"
echo "Logs:                   journalctl -u brauctrl -f"
