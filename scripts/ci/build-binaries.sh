#!/bin/bash
set -euo pipefail

# Builds a static binary for each Linux architecture into dist/, with a checksums file beside them.
# rofi and gtk-launch run only on Linux, so no other system is built.

mkdir -p dist
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -o "dist/rofi-apps-linux-$arch" .
done

(cd dist && sha256sum rofi-apps-* > checksums.txt)
