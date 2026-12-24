<!--
SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>

SPDX-License-Identifier: MIT
-->

# brauctrl

Web interface to monitor a Speidel Braumeister BM20 of the second generation and to manage its recipes, on desktop and phone. It needs the additional WiFi module, which does not come with the Braumeister. brauctrl is one program: the module connects to it instead of to the manufacturer's server, and the browser shows its web interface.

Not a Speidel product. This software is not published, endorsed or supported by Speidel. Speidel and Braumeister are names of their respective owners and are used only to identify the product.

Tested mainly with firmware V1.1.31 on a Braumeister BM20. Other firmware versions and models are untested.

No safety or security functions. brauctrl is not a safety device. It does not watch over or switch off the Braumeister, and a message or alarm can fail to arrive, so do not leave a brew unattended. There is no login; run it only in a trusted network.

## Features

- Follow the brew on phone or computer: temperature, program step and time left
- Get an alarm when the Braumeister needs you, while the page is open
- Write recipes on a keyboard and send them to the Braumeister
- Keep your own recipe library, with BeerXML import

<p align="center">
  <img src="docs/screenshot.png" alt="Brew page while heating to the next rest, with heating rate, temperature history, program steps and events">
</p>

## Installation

Run brauctrl on a computer that is switched on whenever the Braumeister is in use. Give it a fixed address, as the Braumeister or the router stores it. These ports must be reachable in the home network: 80 (TCP), 8080 (TCP) and, for the built-in DNS server, 53 (UDP).

### Linux Service

For Raspberry Pi OS, Debian or Ubuntu, run in the project folder:

    sudo ./deploy/install.sh

Where sudo does not exist, as in many containers, run the script as root without it.

The script needs Go 1.25 or later to build brauctrl. On a computer without it, build the program on another computer, copy it to bin/brauctrl in the project folder and then run the script. For a 64-bit Raspberry Pi:

    GOOS=linux GOARCH=arm64 go build -o bin/brauctrl ./cmd/brauctrl

To update, get the new sources and run the script again; a copied bin/brauctrl has to be built anew first. Settings and recipes are kept.

### Linux Manual Start

After [building](#build), an unprivileged user needs a one-time permission for ports 80 and 53:

    sudo setcap cap_net_bind_service=+ep brauctrl

Start the program:

    ./brauctrl

### Windows

[Build](#build) the program, or cross-compile it on another computer with GOOS=windows:

    go build -o brauctrl.exe ./cmd/brauctrl

Start it in PowerShell and allow access for private networks when the Windows Firewall asks:

    .\brauctrl.exe

## Usage

1. Open http://localhost:8080.
2. Connect the Braumeister to brauctrl with one of two methods. The Settings page lists the values to enter.
   - Built-in DNS server: configure the network manually on the Braumeister. It starts by itself if port 53 is free. In a Docker container it needs the network of the host (--network host), otherwise it answers with the address of the container.
   - Router: add local DNS records for the manufacturer's host names.

Data is stored in three files:

- settings.json: settings, known Braumeisters and the last five overwritten recipe lists
- library.json: recipes
- history.jsonl: temperature history

The files are in the folder data below the start directory. The service uses /opt/brauctrl/data.

Started as brauctrl -debug, it also logs the messages to and from the Braumeister and writes the log to debug.log in the same folder.

## Configuration

Nothing has to be set. These environment variables change the defaults. For the Linux service, enter them as Environment= lines with sudo systemctl edit brauctrl.

| Variable | Default | Meaning |
|---|---|---|
| BRAUCTRL_PORT | 8080 | Port of the web interface |
| BRAUCTRL_HOST | all addresses | Listen address of the web interface |
| BRAUCTRL_DEVICE_PORT | 80 | Port the Braumeister connects to |
| BRAUCTRL_DEVICE_HOST | all addresses | Listen address for the Braumeister |
| BRAUCTRL_DATA_DIR | data | Data directory |
| BRAUCTRL_DNS | on | 0 switches the built-in DNS server off |

## Troubleshooting

Run the check script on another computer in the same network. Replace SERVER_IP with the address of the computer running brauctrl:

    # Windows
    powershell -ExecutionPolicy Bypass -File scripts\check-service.ps1 SERVER_IP
    # Linux, needs curl and dig
    bash scripts/check-service.sh SERVER_IP

If you changed the web port, add -WebPort or --web-port and the port.

- DNS without an answer: check that UDP port 53 is open and no other program uses it.
- DNS answers with another address: another DNS server uses port 53, or brauctrl runs in a container or behind a VPN.
- HTTP fails: check that TCP port 80 is open and no other web server uses it.
- Web interface fails: check the port and the firewall.
- On Windows, set the network to Private and remove firewall rules that block brauctrl.
- All checks pass, but the Braumeister stays offline: enter the values from the Settings page on the Braumeister and choose Connect.
- For more detail, start brauctrl with -debug and read data/debug.log.

## Build

Go 1.25 or later, no third-party libraries.

    go build -o brauctrl ./cmd/brauctrl

Tests:

    go test ./...
    node --test tests/web/*.test.js

## Protocol

The Braumeister communicates with brauctrl over plain HTTP: [network protocol of the Braumeister BM20](docs/DEVICE-PROTOCOL.md).
