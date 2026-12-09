param([Parameter(Mandatory)][string]$NativeDirectory,[Parameter(Mandatory)][string]$OutputDirectory)
Set-StrictMode -Version Latest
$ErrorActionPreference='Stop'
$out=[IO.Path]::GetFullPath($OutputDirectory)
$payload=Join-Path $out ('payload-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force $payload | Out-Null
foreach($item in Get-ChildItem -File -LiteralPath $NativeDirectory){if($item.Extension -in '.exe','.dll'){Copy-Item -LiteralPath $item.FullName -Destination $payload -Force}}
foreach($required in 'geekoctunnel-core.exe','geekoctunnel-helper.exe','geekoctunnel-bridge.exe','wintun.dll'){if(!(Test-Path -LiteralPath (Join-Path $payload $required))){throw "Missing $required"}}
$icon=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot 'frontend/src-tauri/icons/icon.ico')).Path.Replace('\','/')
$resource=Join-Path $payload 'app-icon.rc'
('1 ICON "'+$icon+'"') | Set-Content -Encoding ascii -LiteralPath $resource
$object=Join-Path $PSScriptRoot 'macos/app-icon_windows_amd64.syso'
if(Test-Path -LiteralPath $object){throw 'Another Windows resource build is in progress'}
$module=Join-Path $PSScriptRoot 'macos'
$env:CGO_ENABLED='0'
try {
windres -F pe-x86-64 -i $resource -O coff -o $object
if($LASTEXITCODE){throw "Icon compilation failed"}
go -C $module test ./...
if($LASTEXITCODE){throw 'MyGo Windows tests failed'}
go -C $module build -trimpath -ldflags '-s -w -H windowsgui -X github.com/egoist/mygo.production=1' -o (Join-Path $payload 'GeekOCTunnel-UI.exe') .
if($LASTEXITCODE){throw 'MyGo Windows build failed'}
} finally {if(Test-Path -LiteralPath $object){Remove-Item -LiteralPath $object}}
$env:GEEKOC_ICON_RES=Join-Path $out 'app-icon.res'
windres -i $resource -O res -o $env:GEEKOC_ICON_RES
if($LASTEXITCODE){throw 'Portable icon compilation failed'}
Remove-Item -LiteralPath $resource
$target=Join-Path $out 'rust'
cargo build --locked --release --manifest-path (Join-Path $PSScriptRoot 'mygo-session/Cargo.toml') --target-dir $target
if($LASTEXITCODE){throw 'Session library build failed'}
Copy-Item -LiteralPath (Join-Path $target 'release/geekoctunnel_session.dll') -Destination $payload -Force
$env:GEEKOC_NATIVE_DIR=$payload
cargo build --locked --release --manifest-path (Join-Path $PSScriptRoot 'mygo-launcher/Cargo.toml') --target-dir $target
if($LASTEXITCODE){throw 'Portable build failed'}
Copy-Item -LiteralPath (Join-Path $target 'release/geekoctunnel-portable.exe') -Destination (Join-Path $out 'GeekOCTunnel.exe') -Force


# Only remove the private staging directory created by this invocation.
if ((Split-Path ([IO.Path]::GetFullPath($payload)) -Parent) -ne $out) {throw 'Unexpected payload path'}
Remove-Item -LiteralPath $payload -Recurse -Force
