# install.ps1 - Install claude-bridge hooks for Windows

$ErrorActionPreference = "Stop"

Write-Host "Installing claude-bridge hooks..." -ForegroundColor Cyan

$HomeDir = [System.Environment]::GetFolderPath("UserProfile")
$ClaudeHooksDir = Join-Path $HomeDir ".claude\hooks"
$BridgeHooksDir = Join-Path $PSScriptRoot "..\hooks"

if (-not (Test-Path $ClaudeHooksDir)) {
    New-Item -ItemType Directory -Path $ClaudeHooksDir -Force
}

# Copy push_output.py
$Src = Join-Path $BridgeHooksDir "push_output.py"
$Dst = Join-Path $ClaudeHooksDir "push_output.py"
Copy-Item -Path $Src -Destination $Dst -Force
Write-Host "Copied hook to: $Dst" -ForegroundColor Green

# Show settings.json instructions
$SettingsSrc = Join-Path $BridgeHooksDir "settings.json"
Write-Host "`nMerge the following into your $HomeDir\.claude\settings.json:`n" -ForegroundColor Yellow
Get-Content $SettingsSrc
Write-Host "`nInstallation complete!" -ForegroundColor Cyan
