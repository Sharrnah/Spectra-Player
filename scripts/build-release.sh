#!/usr/bin/env bash
# Build and test a native target, then package the player and app-local video tools.
set -euo pipefail
cd "$(dirname "$0")/.."

target="${1:-}"
export CGO_ENABLED=1
case "$target" in
  windows-x64)
    platform=Windows-x64
    binary=Spectra-Player.exe
    expected=windows/amd64
    tags=()
    ldflags='-s -w -H windowsgui'
    ;;
  linux-x64 | linux-arm64)
    platform=Linux-x64
    expected=linux/amd64
    if [[ "$target" == linux-arm64 ]]; then
      platform=Linux-ARM64
      expected=linux/arm64
    fi
    binary=spectra-player
    tags=(-tags x11)
    ldflags='-s -w'
    ;;
  *)
    printf 'Usage: %s {windows-x64|linux-x64|linux-arm64}\n' "$0" >&2
    exit 2
    ;;
esac

native="$(go env GOHOSTOS)/$(go env GOHOSTARCH)"
target_env="$(go env GOOS)/$(go env GOARCH)"
if [[ "$native" != "$expected" || "$target_env" != "$expected" ]]; then
  printf 'Expected native %s, got host %s and target %s.\n' "$expected" "$native" "$target_env" >&2
  exit 1
fi

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

go test "${tags[@]}" -buildvcs=false -count=1 -timeout 5m ./...
if [[ "$target" == linux-arm64 ]]; then
  sh scripts/build-linux-arm64.sh "$stage/$binary"
else
  go build "${tags[@]}" -buildvcs=false -trimpath -ldflags="$ldflags" -o "$stage/$binary" ./cmd/spectra-player
fi
bash scripts/build-video-tools.sh "$target" "$stage"
bash scripts/test-video-tools.sh "$stage"
cp LICENSE internal/audiolink/LICENSE.AudioLink "$stage/"
mkdir -p dist
archive="$PWD/dist/Spectra-Player-$platform.zip"
rm -f "$archive"
(cd "$stage" && zip -X -9 -r "$archive" "$binary" LICENSE LICENSE.AudioLink video-tools)

# The decoder source is identical for all platforms. Publish it only from
# the Linux x64 build so there is no collision in the merged artifacts.
if [[ "$target" == linux-x64 ]]; then
  decoder_archives=("$stage"/ffmpeg-*.tar.xz)
  if [[ ${#decoder_archives[@]} != 1 || ! -f ${decoder_archives[0]} ]]; then
    printf '%s\n' 'Expected exactly one verified FFmpeg source archive.' >&2
    exit 1
  fi
  decoder_source=${decoder_archives[0]}
  source_zip="$PWD/dist/Spectra-Player-FFmpeg-Source.zip"
  rm -f "$source_zip"
  zip -X -0 -j "$source_zip" "$decoder_source" "$decoder_source.asc"
  zip -X -9 -j "$source_zip" "$stage/ffmpeg-devel.asc" scripts/build-video-tools.sh docs/video-tools.md
fi
