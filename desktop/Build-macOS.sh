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
cargo build --manifest-path "$repo/desktop/macos/session/Cargo.toml" --locked --release --target x86_64-apple-darwin --target-dir "$out/rust"
gui=$(mktemp -d "$out/gui.XXXXXX")
stage=$(mktemp -d "$out/stage.XXXXXX")
components="$stage.plist"
trap 'rm -rf "$gui" "$stage"; rm -f "$components"' EXIT
(cd "$repo/desktop/macos" && go mod vendor -o "$gui/vendor")
cp "$repo/desktop/macos/VERSION" "$repo/desktop/macos/"*.go "$repo/desktop/macos/tray-states.png" "$repo/desktop/macos/app-icon.png" "$repo/desktop/macos/"go.{mod,sum} "$gui/"
python3 "$repo/desktop/macos/native-darwin.py" "$gui/vendor/github.com/egoist/mygo/internal/darwin/objc.go"
(
    cd "$gui"
    export CGO_ENABLED=0 GOARCH=amd64
    go test -mod=vendor ./...
    go build -mod=vendor -trimpath -ldflags='-s -w -X github.com/egoist/mygo.production=1' -o "$out/GeekOCTunnel" .
)
python3 -B "$repo/desktop/macos/bundle.py" "$stage" "$out/native" "$SDK_PREFIX" "$OPENCONNECT_RUNTIME" "$out/GeekOCTunnel" "$out/rust/x86_64-apple-darwin/release/libgeekoctunnel_session.dylib"
pkgbuild --analyze --root "$stage" "$components"
/usr/libexec/PlistBuddy -c 'Set :0:BundleIsRelocatable false' "$components"
pkgbuild --root "$stage" --scripts "$repo/desktop/macos/pkg-scripts" --component-plist "$components" --ownership recommended --identifier io.github.def-richard.geekoctunnel.intel --version "$version" --install-location / "$out/GeekOCTunnel-$version-macOS-Intel.pkg"
