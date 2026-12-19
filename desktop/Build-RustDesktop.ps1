param(
    [ValidateSet('Debug', 'Release')]
    [string]$Configuration = 'Release',
    [switch]$SkipTests
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$repo = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
. (Join-Path $repo 'scripts/Initialize-RustBuild.ps1')

$manifest = Join-Path $PSScriptRoot 'rust/Cargo.toml'
$cargoArgs = @('--manifest-path', $manifest)
if ($Configuration -eq 'Release') {
    $cargoArgs += '--release'
}

if (-not $SkipTests) {
    & cargo test @cargoArgs --workspace --locked
    if ($LASTEXITCODE -ne 0) { throw 'Rust workspace tests failed' }
}

& cargo build @cargoArgs --package geekoctunnel-app --locked
if ($LASTEXITCODE -ne 0) { throw 'GPUI application build failed' }

$profile = $Configuration.ToLowerInvariant()
$artifact = Join-Path $env:CARGO_TARGET_DIR "$profile/geekoctunnel-app.exe"
if (-not (Test-Path -LiteralPath $artifact -PathType Leaf)) {
    throw "Rust application artifact was not produced: $artifact"
}

$output = Join-Path $env:CARGO_TARGET_DIR 'geekoctunnel-rust-desktop'
New-Item -ItemType Directory -Force -Path $output | Out-Null
Copy-Item -LiteralPath $artifact -Destination (Join-Path $output 'GeekOCTunnel.exe') -Force
Write-Output "Rust desktop artifact=$output/GeekOCTunnel.exe"
Write-Output "Rust build target=$env:CARGO_TARGET_DIR"
