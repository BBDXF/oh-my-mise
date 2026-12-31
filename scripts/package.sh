#!/usr/bin/env bash
# Build one release archive: scripts/package.sh <goos> <goarch> <version> <outdir> [gui]
#   gui = try `-tags gui` (native window via cgo; needs a native toolchain + webkit2gtk-4.1 on Linux),
#         falling back to the pure-Go build if that does not compile.
# The archive unpacks to omm-<version>-<os>-<arch>/ with the binary, QUICKSTART.txt, LICENSE and an
# omm-data/ directory (its presence switches omm to portable mode).
set -euo pipefail
GOOS=$1 GOARCH=$2 VERSION=$3 OUT=$4 GUI=${5:-}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
NAME="omm-${VERSION}-${GOOS}-${GOARCH}"
STAGE="$OUT/$NAME"
EXT=""; [ "$GOOS" = windows ] && EXT=".exe"
rm -rf "$STAGE"; mkdir -p "$STAGE/omm-data" "$OUT"
LD="-s -w -X github.com/BBDXF/oh-my-mise/internal/cli.Version=${VERSION} -X github.com/BBDXF/oh-my-mise/internal/cli.Commit=$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
cd "$ROOT"
build() { GOOS=$GOOS GOARCH=$GOARCH go build -trimpath "$@"; }
# Linux: `omm` stays pure Go (runs without webkit); the native window lives in a separate omm-gui that links
# webkit2gtk. macOS: the system WebKit is always there, so `omm` itself gets the window.
if [ "$GUI" = gui ] && [ "$GOOS" = darwin ]; then
  if CGO_ENABLED=1 build -tags gui -ldflags "$LD" -o "$STAGE/omm$EXT" ./cmd/omm; then
    echo "built with native window support (-tags gui)"
    # tray + window launcher (cgo: Cocoa status item)
    CGO_ENABLED=1 build -tags gui -ldflags "$LD" -o "$STAGE/omm-gui" ./cmd/omm-gui \
      || echo "::warning::omm-gui (tray) build failed for darwin/$GOARCH"
  else
    echo "::warning::gui build failed for $GOOS/$GOARCH, falling back to the pure-Go build (browser GUI)"
    CGO_ENABLED=0 build -ldflags "$LD" -o "$STAGE/omm$EXT" ./cmd/omm
  fi
else
  CGO_ENABLED=0 build -ldflags "$LD" -o "$STAGE/omm$EXT" ./cmd/omm
  if [ "$GUI" = gui ] && [ "$GOOS" = linux ]; then
    if CGO_ENABLED=1 build -tags gui -ldflags "$LD" -o "$STAGE/omm-gui" ./cmd/omm-gui; then
      echo "built omm-gui (tray + native window, needs libwebkit2gtk-4.1 at run time)"
    else
      echo "::warning::omm-gui build failed for linux/$GOARCH; the GUI opens in the browser"
    fi
  fi
fi
if [ "$GOOS" = windows ]; then
  CGO_ENABLED=0 build -ldflags "$LD -H=windowsgui" -o "$STAGE/omm-gui.exe" ./cmd/omm-gui
fi
cp dist/QUICKSTART.txt dist/THIRD-PARTY.txt "$STAGE/"
[ -f LICENSE ] && cp LICENSE "$STAGE/" || true
[ -f dist/config.toml ] && cp dist/config.toml "$STAGE/omm-data/config.toml"
cat > "$STAGE/omm-data/README.txt" <<'EOF'
Portable data directory of omm. Keep it next to omm; delete it to use ~/.oh-my-mise instead.
EOF
cd "$OUT"
if [ "$GOOS" = windows ]; then
  (command -v zip >/dev/null && zip -qr "$NAME.zip" "$NAME") || 7z a -bso0 "$NAME.zip" "$NAME"
  echo "$OUT/$NAME.zip"
else
  tar -czf "$NAME.tar.gz" "$NAME"
  echo "$OUT/$NAME.tar.gz"
fi
