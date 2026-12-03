#!/usr/bin/env bash
# Builds swaystat and makes the release files in dist/release/: swaystat_amd64.deb, the Arch package
# swaystat-VERSION-1-x86_64.pkg.tar.zst and SHA256SUMS (signed later, locally, with
# icenux-app-sign-upload.sh; the signing key never reaches GitHub).
#
# Usage: bash packaging/package.sh VERSION     (needs go, the GTK4 + gtk4-layer-shell headers and nfpm in PATH)
set -euo pipefail
umask 022
cd "$(dirname "$0")/.."

VERSION=${1:?usage: packaging/package.sh VERSION}
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "VERSION must be X.Y.Z, got $VERSION" >&2; exit 1; }
export VERSION
out=dist/release
rm -rf dist && mkdir -p dist/build "$out"

CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o dist/build/swaystat ./cmd/swaystat
[ "$(dist/build/swaystat -version)" = "swaystat $VERSION" ]

nfpm package --config packaging/nfpm.yaml --packager deb --target "$out/swaystat_amd64.deb"
nfpm package --config packaging/nfpm.yaml --packager archlinux --target "$out/"
(cd "$out" && sha256sum swaystat_amd64.deb swaystat-*.pkg.tar.zst > SHA256SUMS)
ls -l "$out"
