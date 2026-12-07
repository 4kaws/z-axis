# Builds Z-Axis for this computer as a .vsix (the extension with zaxis
# inside) and installs it in your VS Code, like any extension. Run it again
# to update. Remove it from the Extensions view like any other extension.
# Usage: .\scripts\install-vscode.ps1          (add -NoInstall to only build)
param([switch]$NoInstall)
$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot

function Find-Tool([string]$Name, [string]$Fallback) {
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    if (Test-Path $Fallback) { return $Fallback }
    throw "$Name isn't installed or on PATH"
}
$go = Find-Tool "go" "C:\Program Files\Go\bin\go.exe"

Push-Location $root
try {
    $vsix = & $go run ./scripts/vsix | Select-Object -Last 1
    if ($LASTEXITCODE -ne 0 -or -not $vsix) { throw "building the .vsix failed" }
} finally {
    Pop-Location
}
$vsix = (Resolve-Path (Join-Path $root $vsix)).Path
Write-Host "Built $vsix"
if ($NoInstall) {
    Write-Host "To install it: in VS Code, open the Extensions view, click ... at its top, and choose Install from VSIX..."
    return
}

# VS Code's own command-line tool, not the `code` command, which some setups
# point into WSL.
$cli = @(
    (Join-Path $env:LOCALAPPDATA "Programs\Microsoft VS Code\bin\code.cmd"),
    (Join-Path $env:ProgramFiles "Microsoft VS Code\bin\code.cmd")
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $cli) { $cli = Find-Tool "code.cmd" "C:\no-such-file" }

Remove-Item Env:ELECTRON_RUN_AS_NODE -ErrorAction SilentlyContinue
# Builds before the Marketplace release used the publisher ID "zaxis"; that
# copy would clash with this one (same commands and keys), so it goes.
if (& $cli --list-extensions | Where-Object { $_ -eq "zaxis.zaxis" }) {
    & $cli --uninstall-extension zaxis.zaxis | Out-Null
    Write-Host "Removed the earlier build (zaxis.zaxis)."
}
& $cli --install-extension $vsix --force
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "Installed. In VS Code, reload the window (Ctrl+Shift+P, then Developer: Reload Window) and press Ctrl+Alt+Z in any file."
