<!--
SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>

SPDX-License-Identifier: MIT
-->

# brauctrl

brauctrl is a local server for monitoring a Speidel Braumeister of Generation 2015 and for managing its recipes. It replaces the manufacturer's server: the WiFi module of the Braumeister connects to brauctrl. It is operated through a web page in the browser of a computer or phone.

Unofficial: brauctrl is not published, endorsed or supported by Speidel. Speidel and Braumeister are names of their respective owners and are used only to identify the product.

Safety: brauctrl is not a safety device. It does not supervise or switch off the Braumeister, and messages or alarms can fail to arrive. A brew must not be left unattended. brauctrl has no login and is intended for trusted networks only.

## Compatibility

Supported:

- Braumeister Generation 2015 (four keys) with the WiFi module BRAUMEISTERmobil (art. no. 77455), as in the picture below:

<p align="center">
  <img src="docs/braumeister-2015.png" width="280" alt="Braumeister BM20 with the controller of Generation 2015: small display, four round keys and the antenna of the WiFi module at the left">
</p>

Not supported:

- Newer controller with touch screen, including Update Set - Steuerung BM20
- Controllers older than Generation 2015

The suffix PLUS in a model name denotes the double jacket and occurs with both controllers.

Validation: Tested on a Braumeister BM20 with firmware V1.1.31, the latest version for Generation 2015. Firmware V1.1.27 is tested with the [virtual Braumeister emulator](https://github.com/DanielP-1337/virtual-braumeister-atxmega256a3-emulator): recipe transfer, mashing, wort boiling and hop additions. Other sizes and versions are untested. A Braumeister with a higher firmware version is not supported.

## Features

- Monitoring of temperature, program step and remaining time in the browser
- Alarm when the Braumeister requires action, while the page is open
- Recipe editing on a keyboard and transfer to the Braumeister
- Recipe library with BeerXML import

<p align="center">
  <img src="docs/screenshot.png" alt="Brew page while heating to the next rest, with heating rate, temperature history, program steps and events">
</p>

## Installation

The computer running brauctrl must be switched on while the Braumeister is in use. It requires a fixed address, which is stored on the Braumeister or in the router. Ports 80 (TCP), 8080 (TCP) and, for the built-in DNS server, 53 (UDP) must be reachable in the home network.

### Linux Service

Supported systems are Raspberry Pi OS, Debian, Ubuntu, Fedora and Arch Linux. The installation script is run in the project folder, as root on systems without sudo. If firewalld or ufw is active, the script opens the required ports.

    sudo ./deploy/install.sh

The script [builds](#build) brauctrl. If Go is not installed, the program must first be built on another computer and copied to bin/brauctrl in the project folder; then the script is run. Build command for a 64-bit Raspberry Pi:

    GOOS=linux GOARCH=arm64 go build -o bin/brauctrl ./cmd/brauctrl

An update consists of fetching the new sources and running the script again. A copied bin/brauctrl must be rebuilt first. Settings and recipes are preserved.

### Linux Manual Start

The program is [built](#build), granted the permission for ports 80 and 53 once, and started:

    sudo setcap cap_net_bind_service=+ep brauctrl
    ./brauctrl

### Windows

brauctrl.exe is [built](#build) on Windows or cross-compiled with GOOS=windows, and started in PowerShell. Access for private networks must be allowed when the Windows Firewall prompts for it.

    go build -o brauctrl.exe ./cmd/brauctrl
    .\brauctrl.exe

## Usage

1. The web interface is available at http://localhost:8080.
2. The Braumeister is connected by one of the following methods. The Settings page lists the required values.
   - Built-in DNS server: the network is configured manually on the Braumeister. The DNS server starts automatically if port 53 is free. A Docker container requires --network host.
   - Router: local DNS records are added for the manufacturer's host names.

Data is stored in the folder data below the start directory; the service uses /opt/brauctrl/data.

- settings.json: settings and known Braumeisters
- library.json: recipes
- history.jsonl: temperature history

## Configuration

No configuration is required. The following environment variables override the defaults. For the Linux service, they are set as Environment= lines with sudo systemctl edit brauctrl.

| Variable | Default | Meaning |
|---|---|---|
| BRAUCTRL_PORT | 8080 | Port of the web interface |
| BRAUCTRL_HOST | all addresses | Listen address of the web interface |
| BRAUCTRL_DEVICE_PORT | 80 | Port the Braumeister connects to |
| BRAUCTRL_DEVICE_HOST | all addresses | Listen address for the Braumeister |
| BRAUCTRL_DATA_DIR | data | Data directory |
| BRAUCTRL_DNS | on | 0 disables the built-in DNS server |

## Troubleshooting

The check script runs on another computer in the same network. SERVER_IP is the address of the computer running brauctrl.

    # Windows
    powershell -ExecutionPolicy Bypass -File scripts\check-service.ps1 SERVER_IP
    # Linux, requires curl and dig
    bash scripts/check-service.sh SERVER_IP

A non-default web port is passed with -WebPort or --web-port.

- No DNS answer: open UDP port 53; no other program may use it.
- DNS answers with a different address: another DNS server uses port 53, or brauctrl runs in a container or behind a VPN.
- HTTP check fails: open TCP port 80; no other web server may use it.
- Web interface check fails: verify the port and the firewall.
- Windows: set the network profile to Private and remove firewall rules that block brauctrl.
- All checks pass, Braumeister remains offline: enter the values from the Settings page on the Braumeister and choose Connect.

For detailed analysis, brauctrl is started with -debug. It then logs the messages to and from the Braumeister to debug.log in the data folder.

## Build

Requirements: Go 1.24 or later, no third-party libraries.

    go build -o brauctrl ./cmd/brauctrl

Tests:

    go test ./...
    node --test tests/web/*.test.js

## HTTP API

Third-party applications can access brauctrl through its HTTP API, which is defined in the [OpenAPI description](docs/openapi.json). A running brauctrl serves it at /openapi.json.

## Protocol

The Braumeister communicates with brauctrl over plain HTTP, as described in the [network protocol of the Braumeister BM20](docs/DEVICE-PROTOCOL.md).
