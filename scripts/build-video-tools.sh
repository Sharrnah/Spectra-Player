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
# Explicit chmod via mkdir -m can fail on the MSYS2 runner's temporary
# filesystem. The private mktemp workspace and umask keep this home isolated.
(umask 077; mkdir gnupg)
gpg_home=(--no-options --homedir "$PWD/gnupg" --batch)
gpg "${gpg_home[@]}" --yes --dearmor --output signing-key.gpg ffmpeg-devel.asc
gpg "${gpg_home[@]}" --no-default-keyring --no-autostart \
  --keyring "$PWD/signing-key.gpg" --status-fd 1 --verify "$archive.asc" "$archive" > signing-status
grep -q "^\[GNUPG:\] VALIDSIG $signer " signing-status
tar -xf "$archive"

ext=""
flags=()
case "$target" in
  windows-x64)
    ext=.exe
    flags+=(--arch=x86_64 --target-os=mingw32 --extra-ldflags=-static --disable-x86asm)
    # MinGW's dxva.h expects Win32 declarations, while FFmpeg 9.1 probes
    # that header in isolation. Keep the compatibility header out of FFmpeg's
    # source tree and use it only in this Windows build.
    mkdir -p "$build/mingw-compat"
    printf '%s\n' '#include <windows.h>' '#include_next <dxva.h>' > "$build/mingw-compat/dxva.h"
    flags+=("--extra-cflags=-I$build/mingw-compat")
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
if [[ "$target" == windows-x64 ]]; then
  # FFmpeg 9.1 selects the codec objects through the older D3D11VA
  # component, even when the runtime explicitly requests D3D11 surfaces.
  flags+=(--enable-d3d11va --enable-hwaccel=h264_d3d11va,h264_d3d11va2,hevc_d3d11va,hevc_d3d11va2,vp9_d3d11va,vp9_d3d11va2 --enable-filter=hwdownload)
fi
source_tree="$build/ffmpeg-$version"
dir="$stage/video-tools"
mkdir -p "$dir" "$build/software"

check_components() {
  for feature in "$@"; do
    if ! grep -qx "#define CONFIG_${feature} 1" config_components.h; then
      printf 'Required FFmpeg component unavailable: %s\n' "$feature" >&2
      exit 1
    fi
  done
}

# Use separate build directories. On Linux the primary decoder must not
# acquire a mandatory libva dependency just to fall back to CPU decoding.
cd "$build/software"
"$source_tree/configure" "${flags[@]}"
check_components PCM_S16LE_MUXER RAWVIDEO_MUXER H264_DECODER HEVC_DECODER VP9_DECODER AAC_DECODER MOV_DEMUXER MATROSKA_DEMUXER FPS_FILTER SRT_MUXER SRT_ENCODER SUBRIP_DECODER MOVTEXT_DECODER WEBVTT_DECODER ASS_DECODER
if [[ "$target" == windows-x64 ]]; then
  check_components H264_D3D11VA2_HWACCEL HEVC_D3D11VA2_HWACCEL VP9_D3D11VA2_HWACCEL HWDOWNLOAD_FILTER
fi
make -j"${SPECTRA_BUILD_JOBS:-2}" "ffmpeg$ext" "ffprobe$ext"
cp "ffmpeg$ext" "ffprobe$ext" "$dir/"

va_flags=()
if [[ "$target" == linux-* ]]; then
  if ! pkg-config --exists libva libva-drm; then
    printf '%s\n' 'Building the Linux VA-API sidecar requires the libva and libva-drm development files (libva-dev on Debian).' >&2
    exit 1
  fi
  va_flags=(--enable-vaapi --enable-hwaccel=h264_vaapi,hevc_vaapi,vp9_vaapi --enable-filter=hwdownload)
  mkdir -p "$build/hardware"
  cd "$build/hardware"
  "$source_tree/configure" "${flags[@]}" "${va_flags[@]}"
  check_components H264_VAAPI_HWACCEL HEVC_VAAPI_HWACCEL VP9_VAAPI_HWACCEL HWDOWNLOAD_FILTER
  # The DRM path is needed on headless, Wayland and X11 systems alike.
  grep -qx '#define HAVE_VAAPI_DRM 1' config.h
  make -j"${SPECTRA_BUILD_JOBS:-2}" ffmpeg
  cp ffmpeg "$dir/ffmpeg-hw"
fi

cp "$source_tree/COPYING.LGPLv2.1" "$dir/LICENSE.FFmpeg"
cp "$source_tree/LICENSE.md" "$dir/LICENSE.FFmpeg-upstream.md"
{
  printf 'FFmpeg %s (independent processes; not linked into Spectra Player)\n\n' "$version"
  printf 'Official source: https://ffmpeg.org/releases/%s\n' "$archive"
  printf 'SHA-256: %s\n' "$digest"
  printf 'Release signing key fingerprint: %s\n' "$signer"
  printf 'Packagers: publish this exact unmodified tarball alongside the release.\n'
  printf 'Use scripts/build-video-tools.sh from the matching Spectra Player source.\n\n'
  printf './configure'; printf ' %q' "${flags[@]}"; printf '\n'
  if (( ${#va_flags[@]} )); then
    printf '\nOptional Linux VA-API binary (ffmpeg-hw):\n./configure'
    printf ' %q' "${flags[@]}" "${va_flags[@]}"; printf '\n'
  fi
} > "$dir/SOURCE.FFmpeg.txt"
# Keep the release source material outside the runtime ZIP staging directory.
cp "$build/$archive" "$build/$archive.asc" "$build/ffmpeg-devel.asc" "$stage/"
