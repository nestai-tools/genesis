[CmdletBinding()]
param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Programs\Genesis'),
    [switch]$NoPath
)
$ErrorActionPreference = 'Stop'
$sourceDir = $PSScriptRoot
if (-not (Test-Path -LiteralPath (Join-Path $sourceDir 'genesis.exe') -PathType Leaf)) {
    $arch = $env:PROCESSOR_ARCHITEW6432
    if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
    if ($arch -notin @('AMD64', 'ARM64')) { throw 'Unsupported CPU.' }
    $sourceDir = Join-Path $sourceDir ('dist\genesis-windows-' + $arch.ToLowerInvariant())
}
$manifest = Join-Path $sourceDir 'SHA256SUMS'
if (-not (Test-Path -LiteralPath $manifest)) {
    throw 'Extract a Genesis Windows release first, or build it with make release.'
}
$hashLine = Get-Content -LiteralPath $manifest | Where-Object { $_ -match '^[a-f0-9]{64}  genesis\.exe$' }
if (-not $hashLine) { throw 'Missing Genesis checksum.' }
$InstallDir = [IO.Path]::GetFullPath($InstallDir)
if ($InstallDir.Contains(';')) { throw 'The installation path cannot contain a semicolon.' }
[IO.Directory]::CreateDirectory($InstallDir) | Out-Null
$dest = Join-Path $InstallDir 'genesis.exe'
$temp = Join-Path $InstallDir ([IO.Path]::GetRandomFileName())
try {
    Copy-Item -LiteralPath (Join-Path $sourceDir 'genesis.exe') -Destination $temp
    if ((Get-FileHash -LiteralPath $temp -Algorithm SHA256).Hash -ne $hashLine.Substring(0,64)) {
        throw 'Genesis checksum mismatch.'
    }
    if ([IO.File]::Exists($dest)) {
        $backup = Join-Path $InstallDir ([IO.Path]::GetRandomFileName())
        [IO.File]::Replace($temp, $dest, $backup)
        Remove-Item -LiteralPath $backup -Force
    }
    else { [IO.File]::Move($temp, $dest) }
} finally {
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force }
}
if (-not $NoPath) {
    $path = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($path -split ';') -notcontains $InstallDir) {
        $path = (@($path, $InstallDir) | Where-Object { $_ }) -join ';'
        [Environment]::SetEnvironmentVariable('Path', $path, 'User')
    }
    if (($env:Path -split ';') -notcontains $InstallDir) { $env:Path += ";$InstallDir" }
}
Write-Output "Installed $dest"
