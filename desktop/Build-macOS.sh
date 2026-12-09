#!/usr/bin/env bash
set -euo pipefail
[[ "$(uname -sm)" == 'Darwin x86_64' ]] || { echo 'Run on an Intel Mac.' >&2; exit 1; }
: "${SDK_PREFIX:?Set SDK_PREFIX to the Qt 6 and OpenConnect dependency prefix}"
: "${OPENCONNECT_RUNTIME:?Set OPENCONNECT_RUNTIME to the patched Intel libopenconnect.5.dylib}"
repo=$(cd "$(dirname "$0")/.." && pwd)
out="$repo/build/macos-intel"
mkdir -p "$out"
version=$(cat "$repo/desktop/macos/VERSION")
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1
cmake -S "$repo/desktop" -B "$out/native" -DCMAKE_PREFIX_PATH="$SDK_PREFIX" -DCMAKE_OSX_ARCHITECTURES=x86_64 -DCMAKE_BUILD_TYPE=Release -DOPENCONNECT_INCLUDE_DIR="${OPENCONNECT_INCLUDE_DIR:-$SDK_PREFIX/include}"
cmake --build "$out/native" --parallel 4
ctest --test-dir "$out/native" --output-on-failure
(cd "$repo/desktop/frontend" && npm ci && npm test && VITE_MACOS_VERSION="$version" npm run build)
cargo build --manifest-path "$repo/desktop/macos/session/Cargo.toml" --locked --release --target x86_64-apple-darwin --target-dir "$out/rust"
(cd "$repo/desktop/macos" && CGO_ENABLED=0 GOARCH=amd64 go build -mod=readonly -trimpath -ldflags='-s -w -X github.com/egoist/mygo.production=1' -o "$out/GeekOCTunnel" .)
stage=$(mktemp -d "$out/stage.XXXXXX")
trap 'rm -rf "$stage"' EXIT
python3 "$repo/desktop/macos/bundle.py" "$stage" "$out/native" "$SDK_PREFIX" "$OPENCONNECT_RUNTIME" "$out/GeekOCTunnel" "$out/rust/x86_64-apple-darwin/release/libgeekoctunnel_session.dylib"
components="$stage.plist"
trap 'rm -rf "$stage"; rm -f "$components"' EXIT
pkgbuild --analyze --root "$stage" "$components"
/usr/libexec/PlistBuddy -c 'Set :0:BundleIsRelocatable false' "$components"
pkgbuild --root "$stage" --scripts "$repo/desktop/macos/pkg-scripts" --component-plist "$components" --ownership recommended --identifier io.github.def-richard.geekoctunnel.intel --version "$version" --install-location / "$out/GeekOCTunnel-$version-macOS-Intel.pkg"
