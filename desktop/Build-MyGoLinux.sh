#!/usr/bin/env bash
set -euo pipefail
: "${OPENCONNECT_RUNTIME:?Set to the pinned libopenconnect.so.5}"
repo=$(cd "$(dirname "$0")/.." && pwd)
out=${1:-"$repo/build/mygo-linux-release"}
mkdir -p "$out/native"
out=$(realpath "$out")
cmake -S "$repo/desktop" -B "$out/cmake" -DCMAKE_BUILD_TYPE=Release -DOPENCONNECT_INCLUDE_DIR="${OPENCONNECT_INCLUDE_DIR:-/usr/include}"
cmake --build "$out/cmake" --parallel 2
ctest --test-dir "$out/cmake" --output-on-failure
for exe in geekoctunnel-core geekoctunnel-helper geekoctunnel-bridge; do cp "$out/cmake/$exe" "$out/native/"; done
cp "$OPENCONNECT_RUNTIME" "$out/native/libopenconnect.so.5"
cargo build --locked --release --manifest-path "$repo/desktop/mygo-session/Cargo.toml" --target-dir "$out/cargo"
cp "$out/cargo/release/libgeekoctunnel_session.so" "$out/native/"
(cd "$repo/desktop/macos" && CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -X github.com/egoist/mygo.production=1' -o "$out/geekoctunnel" .)
cp "$repo/desktop/Install-Linux.sh" "$repo/desktop/platform/linux/io.github.def-richard.geekoctunnel.connect.policy" "$out/"
cp "$repo/desktop/frontend/public/app-icon.svg" "$out/app-icon.svg"
