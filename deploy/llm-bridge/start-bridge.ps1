# 754studio LLM bridge: PC (VPN OK) → SSH reverse tunnel → VPS Docker
# Usage:  powershell -ExecutionPolicy Bypass -File .\start-bridge.ps1
#
# Requires: node, OpenSSH client, key access to root@46.149.68.193

$ErrorActionPreference = "Stop"
$Server = if ($env:DEPLOY_HOST) { $env:DEPLOY_HOST } else { "46.149.68.193" }
$User = if ($env:DEPLOY_USER) { $env:DEPLOY_USER } else { "root" }
$LocalPort = 8787
# Bind on docker bridge so containers can reach the tunnel (not only 127.0.0.1)
$RemoteBind = "172.17.0.1:$LocalPort"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Root

Write-Host "=== 754 LLM bridge ===" -ForegroundColor Cyan
Write-Host "Local proxy : 127.0.0.1:$LocalPort"
Write-Host "SSH reverse : ${User}@${Server} ($RemoteBind -> 127.0.0.1:$LocalPort)"
Write-Host "VPN IP changes are OK — tunnel auto-reconnects."
Write-Host ""

# Start local OpenAI proxy
$bridge = Start-Process -FilePath "node" -ArgumentList "bridge.mjs" -PassThru -NoNewWindow `
  -WorkingDirectory $Root
Start-Sleep -Seconds 1
if ($bridge.HasExited) {
  Write-Host "bridge.mjs failed to start — check LLM_API_KEY in ConsultantV2\.env" -ForegroundColor Red
  exit 1
}

try {
  while ($true) {
    if ($bridge.HasExited) {
      Write-Host "bridge died — restarting..." -ForegroundColor Yellow
      $bridge = Start-Process -FilePath "node" -ArgumentList "bridge.mjs" -PassThru -NoNewWindow `
        -WorkingDirectory $Root
      Start-Sleep -Seconds 1
    }

    Write-Host "$(Get-Date -Format 'HH:mm:ss') connecting SSH tunnel..." -ForegroundColor DarkGray
    # ExitOnForwardFailure + KeepAlive: drop & retry when VPN/IP flips
    & ssh -N `
      -o ExitOnForwardFailure=yes `
      -o ServerAliveInterval=20 `
      -o ServerAliveCountMax=3 `
      -o TCPKeepAlive=yes `
      -o StrictHostKeyChecking=accept-new `
      -R "${RemoteBind}:127.0.0.1:${LocalPort}" `
      "${User}@${Server}"

    $code = $LASTEXITCODE
    Write-Host "$(Get-Date -Format 'HH:mm:ss') tunnel closed (exit $code) — retry in 3s" -ForegroundColor Yellow
    Start-Sleep -Seconds 3
  }
}
finally {
  if ($bridge -and -not $bridge.HasExited) {
    Stop-Process -Id $bridge.Id -Force -ErrorAction SilentlyContinue
  }
}
