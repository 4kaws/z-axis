# Builds zaxis and opens Neovim with this checkout's plugin, leaving your own
# Neovim config alone. Usage: .\scripts\try-nvim.ps1 ["your question"]
param([string]$Question = "how do I reverse a list")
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
$nvim = Find-Tool "nvim" "C:\Program Files\Neovim\bin\nvim.exe"

& $go -C $root build -o $bin ./cmd/zaxis
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$plugin = (Join-Path $root "editors\nvim") -replace '\\', '/'
$zaxis = $bin -replace '\\', '/'
$nvimArgs = @(
    "--clean",
    "--cmd", "set rtp^=$plugin",
    "-c", "lua require('zaxis').setup({ cmd = '$zaxis' })",
    "-c", "set filetype=python"
)
if ($Question) { $nvimArgs += @("-c", "ZAxis $Question") }
& $nvim @nvimArgs
