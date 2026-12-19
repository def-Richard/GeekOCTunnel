param(
    [string]$BuildRoot = 'F:\GeekOCTunnelBuild',
    [switch]$PersistUser
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$repo = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$rustupHome = 'D:\tools\CodexRemoteTauri\rustup'
$toolchainBin = Join-Path $rustupHome 'toolchains\stable-x86_64-pc-windows-msvc\bin'
$rustc = Join-Path $toolchainBin 'rustc.exe'
$cargo = Join-Path $toolchainBin 'cargo.exe'

if (-not (Test-Path -LiteralPath $rustc -PathType Leaf) -or
    -not (Test-Path -LiteralPath $cargo -PathType Leaf)) {
    throw "Rust stable MSVC toolchain was not found under $rustupHome"
}

$absoluteBuildRoot = [IO.Path]::GetFullPath($BuildRoot)
$cargoHome = Join-Path $absoluteBuildRoot 'cargo-home'
$targetDir = Join-Path $absoluteBuildRoot 'target'
foreach ($directory in $absoluteBuildRoot, $cargoHome, $targetDir) {
    New-Item -ItemType Directory -Force -Path $directory | Out-Null
}

$env:RUSTUP_HOME = $rustupHome
$env:CARGO_HOME = $cargoHome
$env:CARGO_TARGET_DIR = $targetDir
$env:RUST_TOOLCHAIN_ROOT = Split-Path -Parent $toolchainBin
$env:Path = $toolchainBin + ';' + $env:Path

if ($PersistUser) {
    [Environment]::SetEnvironmentVariable('CARGO_HOME', $cargoHome, 'User')
    [Environment]::SetEnvironmentVariable('CARGO_TARGET_DIR', $targetDir, 'User')
    [Environment]::SetEnvironmentVariable('RUSTUP_HOME', $rustupHome, 'User')
    [Environment]::SetEnvironmentVariable('RUST_TOOLCHAIN_ROOT', (Split-Path -Parent $toolchainBin), 'User')
}

Write-Output "RUSTC=$rustc"
Write-Output "CARGO_HOME=$env:CARGO_HOME"
Write-Output "CARGO_TARGET_DIR=$env:CARGO_TARGET_DIR"
Write-Output "RUSTUP_HOME=$env:RUSTUP_HOME"
Write-Output "REPOSITORY=$repo"
