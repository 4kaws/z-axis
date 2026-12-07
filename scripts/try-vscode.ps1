# Builds zaxis and opens VS Code with this checkout's extension loaded, in an
# "Extension Development Host" window. Nothing gets installed, and your own
# extensions and settings stay as they are. Usage: .\scripts\try-vscode.ps1
$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$bin = Join-Path $root "bin\zaxis.exe"

function Find-Tool([string]$Name, [string]$Fallback) {
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    if (Test-Path $Fallback) { return $Fallback }
    throw "$Name isn't installed or on PATH"
}
$go = Find-Tool "go" "C:\Program Files\Go\bin\go.exe"
# VS Code's own Windows program, not the `code` command, which some setups
# point into WSL.
$code = @(
    (Join-Path $env:LOCALAPPDATA "Programs\Microsoft VS Code\Code.exe"),
    (Join-Path $env:ProgramFiles "Microsoft VS Code\Code.exe")
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $code) { $code = Find-Tool "code" "C:\no-such-file" }

& $go -C $root build -o $bin ./cmd/zaxis
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$dir = Join-Path $env:TEMP "zaxis-try"
New-Item -ItemType Directory -Force $dir | Out-Null
$sample = Join-Path $dir "try.py"
Set-Content -Path $sample -Encoding utf8 -Value @'
# Try Z-Axis: put the cursor on the empty line below and press Ctrl+Alt+Z
# (or Ctrl+Shift+P, then "Z-Axis: Find code on the web").
# Ask something like "reverse a list", move through the results to see each
# one beside this file, and press Enter to insert it.

'@

$ext = Join-Path $root "editors\vscode"
# Set inside some tools' terminals, this would make VS Code run as plain Node.
Remove-Item Env:ELECTRON_RUN_AS_NODE -ErrorAction SilentlyContinue
Start-Process -FilePath $code -ArgumentList @("--new-window", "--extensionDevelopmentPath=`"$ext`"", "`"$sample`"")
Write-Host "Opening VS Code with Z-Axis loaded. In the new window, press Ctrl+Alt+Z."
