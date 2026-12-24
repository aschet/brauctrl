#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
#
# SPDX-License-Identifier: MIT

# Checks over the network whether DNS, HTTP and web interface of brauctrl answer.
# Usage: check-service.sh IP [--web-port PORT]. Needs curl and dig.

usage() { echo "Usage: $0 IP [--web-port PORT]" >&2; exit 2; }

ip='' web_port=8080
while [ $# -gt 0 ]; do
  case $1 in
    --web-port) [ $# -ge 2 ] || usage; web_port=$2; shift 2 ;;
    -*) usage ;;
    *) ip=$1; shift ;;
  esac
done
[ -n "$ip" ] || usage
for tool in curl dig; do
  command -v "$tool" >/dev/null || { echo "Missing program: $tool (dig: package dnsutils or bind-utils)" >&2; exit 2; }
done

failed=0
ok() { echo "[OK  ] $1"; }
fail() { echo "[FAIL] $1"; failed=1; }
check() { # text command...
  if "${@:2}" >/dev/null 2>&1; then ok "$1"; else fail "$1"; fi
}
# Without a proxy: the server is in the home network.
http() { curl --silent --fail --noproxy '*' --max-time 5 "$1"; }

# the addresses in the answer, on one line; dig writes its own messages to lines starting with ";"
answer=$(dig +short +time=3 +tries=1 @"$ip" api2.myspeidel.com A 2>/dev/null | grep -v '^;' | paste -sd' ' -)
if [[ " $answer " == *" $ip "* ]]; then ok "DNS (UDP port 53)"
elif [ -n "$answer" ]; then fail "DNS (UDP port 53): answers $answer instead of $ip"
else fail "DNS (UDP port 53): no answer"
fi
check "HTTP (TCP port 80)" http "http://$ip/version.txt"
check "Web interface (TCP port $web_port)" http "http://$ip:$web_port/"
exit $failed
