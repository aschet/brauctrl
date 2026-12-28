<!--
SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>

SPDX-License-Identifier: MIT
-->

# brauctrl

<p align="center">
  <img src="docs/icon.png" alt="brauctrl icon" width="128">
</p>

<p align="center">
  <a href="https://github.com/aschet/brauctrl/actions/workflows/ci.yml"><img src="https://github.com/aschet/brauctrl/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
</p>

brauctrl is a local server that monitors a Speidel Braumeister of Generation 2015 and manages its recipes. It replaces the manufacturer's server: the WiFi module of the Braumeister connects to brauctrl. The user interface is a web page for the browser of a computer or phone.

Unofficial: brauctrl is not published, endorsed or supported by Speidel Tank- und Behälterbau GmbH. Speidel and Braumeister are names of their respective owners and are used only to identify the product.

Safety: brauctrl is not a safety device. It does not supervise or switch off the Braumeister, and messages or alarms can fail to arrive. A brew must not be left unattended. brauctrl provides neither authentication nor encryption and is intended for trusted networks only. It is provided without warranty; use it at your own risk (see [license](LICENSE)).

## Features

- Monitoring of temperature, program step and remaining time in the browser
- Alarm in the open page when the Braumeister requires action
- Recipe editing in the browser and transfer to the Braumeister
- Recipe library with BeerXML import

<p align="center">
  <img src="docs/screenshot.png" alt="Brew page while heating to the next rest, with heating rate, temperature history, program steps and events">
</p>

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

Validation: Tested on a Braumeister BM20 with firmware V1.1.31, the latest version for Generation 2015. Firmware V1.1.27 was tested with the [virtual Braumeister emulator](https://github.com/DanielP-1337/virtual-braumeister-atxmega256a3-emulator). Other sizes and versions are untested. A Braumeister with a higher firmware version is not supported.

## Installation

Requirements:

- A computer that is switched on while the Braumeister is in use
- A fixed IP address for this computer, for example through a DHCP reservation in the router
- Ports reachable in the home network: 80 (TCP) for the Braumeister, 8080 (TCP) for the web interface and 53 (UDP) for the built-in DNS server

### Linux Service

Supported distributions are Raspberry Pi OS, Debian, Ubuntu, Fedora and Arch Linux. The installation script is run in the project folder, as root on systems without sudo:

    sudo ./deploy/install.sh

The script [builds](#build) brauctrl, installs it in /opt/brauctrl and starts it as the systemd service brauctrl. If firewalld or ufw is active, it also opens the ports.

Without Go 1.24 or later on the target computer, the program is built on another computer and copied to bin/brauctrl in the project folder before the script is run. Build command for a 64-bit Raspberry Pi:

    GOOS=linux GOARCH=arm64 go build -o bin/brauctrl ./cmd/brauctrl

To update, fetch the new sources and run the script again. A copied bin/brauctrl must be rebuilt first. Settings and recipes are preserved.

### Linux Manual Start

The program is [built](#build), permitted to use ports 80 and 53, and started. The permission must be granted again after each build.

    sudo setcap cap_net_bind_service=+ep brauctrl
    ./brauctrl

### Windows

brauctrl.exe is [built](#build) on Windows, or cross-compiled with GOOS=windows, and started in PowerShell. When the Windows Firewall prompts, access for private networks must be allowed.

    go build -o brauctrl.exe ./cmd/brauctrl
    .\brauctrl.exe

## Usage

The web interface is available at http://localhost:8080 on the computer running brauctrl, and at port 8080 of its IP address from other devices.

### Connecting the Braumeister

The Braumeister finds brauctrl through name resolution, provided either by the built-in DNS server or by the router. The Settings page of the web interface lists the values to enter.

With the built-in DNS server, the network is configured on the Braumeister:

1. Open "Settings", then "WiFi". If the Braumeister is connected, select "Disconnect".
2. Select "Manual" instead of "DHCP".
3. Enter an unused IP address of the network, the subnet mask, the gateway and, as DNS server, the IP address of the computer running brauctrl.
4. Select "Connect".

With the router, the Braumeister keeps DHCP. Local DNS records in the router resolve api2.myspeidel.com and firmware.myspeidel.com to the computer running brauctrl.

In a container, the built-in DNS server requires host networking, with Docker --network host.

The Connection indicator of the web interface turns green when the Braumeister reports.

### Data

brauctrl stores its data in the folder data below the directory it is started in. The Linux service uses /opt/brauctrl/data.

- settings.json: settings and known Braumeisters
- library.json: recipes
- history.jsonl: temperature history

## Configuration

No configuration is required. The following environment variables override the defaults. For the Linux service, they are set as Environment= lines with sudo systemctl edit brauctrl, followed by sudo systemctl restart brauctrl.

| Variable | Default | Meaning |
|---|---|---|
| BRAUCTRL_PORT | 8080 | Port of the web interface |
| BRAUCTRL_HOST | all addresses | Listen address of the web interface |
| BRAUCTRL_DEVICE_PORT | 80 | Port the Braumeister connects to |
| BRAUCTRL_DEVICE_HOST | all addresses | Listen address for the Braumeister |
| BRAUCTRL_DATA_DIR | data | Data directory |
| BRAUCTRL_DNS | on | 0 disables the built-in DNS server |

## Troubleshooting

The check script tests DNS, HTTP and the web interface from another computer in the same network. SERVER_IP is the IP address of the computer running brauctrl.

    # Windows
    powershell -ExecutionPolicy Bypass -File scripts\check-service.ps1 SERVER_IP
    # Linux, requires curl and dig
    bash scripts/check-service.sh SERVER_IP

A non-default web port is passed with -WebPort or --web-port.

- DNS check reports "no answer": open UDP port 53 and stop any other program that uses it.
- DNS check reports "answers ... instead of SERVER_IP": stop the other DNS server on port 53. In a container, use host networking. With a VPN on the computer running brauctrl, disconnect it.
- HTTP check fails: open TCP port 80 and stop any other web server that uses it.
- Web interface check fails: open TCP port 8080, or the port set as BRAUCTRL_PORT.
- All checks pass, but the Braumeister remains offline: enter the values of the Settings page on the Braumeister and select "Connect".

On Windows, the network profile must be Private, and no firewall rule may block brauctrl.

The Linux service writes its log to the journal, shown with journalctl -u brauctrl -f. Started with -debug, brauctrl also logs the messages to and from the Braumeister to debug.log in the data folder.

## Build

Requirements: Go 1.24 or later, no third-party libraries. The page tests also require Node.js 24 or later.

    go build -o brauctrl ./cmd/brauctrl

Tests:

    go test ./...
    node --test tests/web/*.test.js

## HTTP API

Third-party applications can access brauctrl through its HTTP API, which is defined in the [OpenAPI description](docs/openapi.json). A running brauctrl serves it at /openapi.json.

## Protocol

The Braumeister communicates with brauctrl over plain HTTP, as described in the [network protocol of the Braumeister BM20](docs/DEVICE-PROTOCOL.md).
