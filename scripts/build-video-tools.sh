#!/usr/bin/env bash
# Build the app-local LGPL decoder pair without third-party binaries.
set -euo pipefail

version=9.1
digest=1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433
signer=FCF986EA15E6E293A5644F10B4322F04D67658D8
if [[ $# != 2 ]]; then
  printf 'Usage: %s <windows-x64|linux-x64|linux-arm64> <staging-directory>\n' "$0" >&2
  exit 2
fi
target=$1
mkdir -p "$2"
stage=$(cd "$2" && pwd)
source_dir=""
if [[ -n ${SPECTRA_FFMPEG_SOURCE_DIR:-} ]]; then source_dir=$(cd "$SPECTRA_FFMPEG_SOURCE_DIR" && pwd); fi
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
cd "$build"
archive=ffmpeg-$version.tar.xz
fetch() { curl --fail --silent --show-error --location --retry 3 --connect-timeout 15 --max-time 180 "$1" --output "$2"; }
if [[ -n "$source_dir" ]]; then
  # Allows an offline build from original files already fetched by this script.
  for f in "$archive" "$archive.asc" ffmpeg-devel.asc; do cp "$source_dir/$f" .; done
else
  fetch "https://ffmpeg.org/releases/$archive" "$archive"
  fetch "https://ffmpeg.org/releases/$archive.asc" "$archive.asc"
  fetch "https://ffmpeg.org/ffmpeg-devel.asc" ffmpeg-devel.asc
fi
printf '%s  %s\n' "$digest" "$archive" | sha256sum --check -
gpg --batch --yes --dearmor --output signing-key.gpg ffmpeg-devel.asc
mkdir -m 700 gnupg
gpg --no-options --homedir "$PWD/gnupg" --no-default-keyring --no-autostart --batch \
  --keyring "$PWD/signing-key.gpg" --status-fd 1 --verify "$archive.asc" "$archive" > signing-status
grep -q "^\[GNUPG:\] VALIDSIG $signer " signing-status
tar -xf "$archive"

ext=""
flags=()
case "$target" in
  windows-x64)
    ext=.exe
    flags+=(--arch=x86_64 --target-os=mingw32 --extra-ldflags=-static --disable-x86asm)
    ;;
  linux-x64)
    flags+=(--arch=x86_64 --target-os=linux --disable-x86asm)
    ;;
  linux-arm64)
    flags+=(--arch=aarch64 --target-os=linux)
    ;;
  *) printf 'Unsupported target: %s\n' "$target" >&2; exit 2 ;;
esac
# By default compile natively in the existing release runners. Cross-builders
# must supply their architecture-matched toolchain and SPECTRA_FFMPEG_CROSS=1.
if [[ ${SPECTRA_FFMPEG_CROSS:-0} == 1 ]]; then
  : "${CC:?Cross build requires CC}"
  flags+=(--enable-cross-compile "--cc=$CC")
  for tool in AR NM RANLIB STRIP; do
    if [[ -v "$tool" ]]; then flags+=("--${tool,,}=${!tool}"); fi
  done
fi

flags+=(
  --disable-autodetect --disable-network --disable-debug --disable-doc
  --disable-gpl --disable-version3 --disable-nonfree --disable-shared --enable-static
  --disable-everything --disable-ffplay --disable-avdevice
  --enable-ffmpeg --enable-ffprobe --enable-avcodec --enable-avformat --enable-avfilter
  --enable-swscale --enable-swresample
  --enable-protocol=file,pipe
  --enable-demuxer=mov,matroska
  --enable-parser=aac,ac3,flac,h264,hevc,mjpeg,mpeg4video,mpegaudio,opus,vorbis,vp8,vp9
  --enable-decoder=aac,ac3,alac,eac3,flac,h264,hevc,mjpeg,mpeg4,mp3,opus,pcm_f32le,pcm_s16be,pcm_s16le,pcm_s24be,pcm_s24le,pcm_s32le,prores,vorbis,vp8,vp9,ass,ssa,movtext,subrip,webvtt,text
  --enable-encoder=pcm_s16le,rawvideo,srt
  --enable-muxer=rawvideo,pcm_s16le,srt
  --enable-filter=aformat,anull,apad,aresample,atrim,format,fps,hflip,null,rotate,scale,setsar,transpose,trim,vflip
)
cd "ffmpeg-$version"
# The upstream archive and recipe are the corresponding source. Keep the
# one remaining machine-dependent setting (toolchain) in an audit record.
./configure "${flags[@]}"
for feature in PCM_S16LE_MUXER RAWVIDEO_MUXER H264_DECODER HEVC_DECODER VP9_DECODER AAC_DECODER MOV_DEMUXER MATROSKA_DEMUXER FPS_FILTER SRT_MUXER SRT_ENCODER SUBRIP_DECODER MOVTEXT_DECODER WEBVTT_DECODER ASS_DECODER; do
  grep -qx "#define CONFIG_${feature} 1" config_components.h
done
make -j"${SPECTRA_BUILD_JOBS:-2}" "ffmpeg$ext" "ffprobe$ext"
dir="$stage/video-tools"
mkdir -p "$dir"
cp "ffmpeg$ext" "ffprobe$ext" "$dir/"
cp COPYING.LGPLv2.1 "$dir/LICENSE.FFmpeg"
cp LICENSE.md "$dir/LICENSE.FFmpeg-upstream.md"
{
  printf 'FFmpeg %s (independent processes; not linked into Spectra Player)\n\n' "$version"
  printf 'Official source: https://ffmpeg.org/releases/%s\n' "$archive"
  printf 'SHA-256: %s\n' "$digest"
  printf 'Release signing key fingerprint: %s\n' "$signer"
  printf 'Packagers: publish this exact unmodified tarball alongside the release.\n'
  printf 'Use scripts/build-video-tools.sh from the matching Spectra Player source.\n\n'
  printf './configure'; printf ' %q' "${flags[@]}"; printf '\n'
} > "$dir/SOURCE.FFmpeg.txt"
# Keep the release source material outside the runtime ZIP staging directory.
cp "../$archive" "../$archive.asc" ../ffmpeg-devel.asc "$stage/"
