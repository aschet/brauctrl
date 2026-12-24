# SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
#
# SPDX-License-Identifier: MIT

<#
.SYNOPSIS
Checks over the network whether DNS, HTTP and web interface of brauctrl answer.
.EXAMPLE
.\check-service.ps1 192.168.0.10 -WebPort 8081
#>
param(
    [Parameter(Mandatory, Position = 0)][string]$Ip,
    [int]$WebPort = 8080
)

$script:failed = 0

function Show-Result([bool]$Ok, [string]$Text) {
    if ($Ok) { Write-Host "[OK  ] $Text" } else { Write-Host "[FAIL] $Text"; $script:failed = 1 }
}

function Test-Http([string]$Url) {
    $request = [System.Net.WebRequest]::Create($Url)
    $request.Proxy = $null # the server is in the home network
    $request.Timeout = 5000
    try { $request.GetResponse().Close(); $true } catch { $false }
}

$answer = @(Resolve-DnsName api2.myspeidel.com -Type A -Server $Ip -DnsOnly -NoHostsFile -QuickTimeout -ErrorAction SilentlyContinue |
    Where-Object { $_.IPAddress } | ForEach-Object { $_.IPAddress })
if ($answer -contains $Ip) { Show-Result $true 'DNS (UDP port 53)' }
elseif ($answer) { Show-Result $false "DNS (UDP port 53): answers $($answer -join ' ') instead of $Ip" }
else { Show-Result $false 'DNS (UDP port 53): no answer' }
Show-Result (Test-Http "http://$Ip/version.txt") 'HTTP (TCP port 80)'
Show-Result (Test-Http "http://${Ip}:$WebPort/") "Web interface (TCP port $WebPort)"
exit $script:failed
