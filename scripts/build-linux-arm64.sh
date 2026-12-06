#!/bin/sh
# Native ARM64: provide a C toolchain, pkg-config and the GL/X11/ALSA development libraries.
# Cross build: point CC and pkg-config to an ARM64 toolchain and sysroot, not the host.
set -eu
cd "$(dirname "$0")/.."
if [ "$(uname -m)" != aarch64 ] && [ -z "${CC:-}" ]; then
	printf '%s\n' 'Set CC to an ARM64 cross compiler and configure target pkg-config first.' >&2
	exit 1
fi
export GOOS=linux GOARCH=arm64 CGO_ENABLED=1
go build -tags x11 -buildvcs=false -trimpath -ldflags="-s -w" -o "${1:-spectra-player-arm64}" ./cmd/spectra-player
