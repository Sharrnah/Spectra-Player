# App-local video tools

Spectra Player runs FFmpeg and ffprobe as independent, replaceable
processes. They are not linked to the Spectra Player executable. The app
finds the pair under `video-tools/` next to the executable, independent of
the current directory. It does not install or download a decoder or search
PATH in a regular build. Neither process runs for ordinary music playback.
On Linux, `video-tools/ffmpeg-hw` is a separate optional VA-API decoder.
The primary `ffmpeg` and `ffprobe` never link libva, so opening videos and
falling back to the CPU still work on systems without it.

## Build and smoke-test

1. On the existing native release targets (Windows UCRT64, or Linux x64 and
   ARM64 on Debian Bullseye for its glibc 2.31 baseline), use the existing
   application build prerequisites plus `curl`, `gpg`, `sha256sum`, `xz`,
   `make` and GCC. On Linux the hardware sidecar also needs `pkg-config` and
   `libva-dev`. No additional codec or player binaries are downloaded.
2. Run `bash scripts/build-video-tools.sh TARGET STAGING_DIRECTORY`.
   It verifies the official FFmpeg release signing fingerprint and pins the
   SHA-256 of the unmodified upstream tarball. For an offline rebuild, point
   `SPECTRA_FFMPEG_SOURCE_DIR` at that tarball, its signature and the upstream
   public key (`ffmpeg-devel.asc`). The recipe disables automatic dependency
   discovery, GPL/nonfree components and networking; check `ffmpeg -L` and
   dynamic imports when changing target flags or toolchains. This pins source
   and components, not byte-identical output across toolchains. Record the
   runner/compiler versions for releases alongside their checksums.
3. Run `bash scripts/test-video-tools.sh STAGING_DIRECTORY` on each target.
   It uses the decoded PCM transport and both Fyne canvases with a generated
   H.264/AAC MP4 and a silent VP9 WebM. It puts neither decoder on PATH.
   This is a headless integration check, not a physical audio/GPU/UI test.
4. `scripts/build-release.sh` runs the decoder build and smoke test before
   it packages each platform ZIP with `video-tools/`. The Linux x64 job
   additionally packages the exact verified upstream source, signature,
   public key and build recipe in `Spectra-Player-FFmpeg-Source.zip`. GitHub
   Actions includes all four ZIPs in `SHA256SUMS.txt` and only publishes on
   a version-tag push. For a trial without publishing, run **Release builds**
   from **Actions** using **Run workflow**. Linux jobs retain the Bullseye
   glibc 2.31 baseline.

Under source development only, `go run -tags spectra_dev_ffmpeg
./cmd/spectra-player` may explicitly opt into using system tools (absolute
PATH results only) when no app-local pair exists.

## Scope and distribution

Only a subset of FFmpeg's codecs and media containers is enabled. Spectra
tries hardware decoding by default using D3D11VA on Windows or VA-API on
Linux for supported H.264, HEVC and VP9 streams. Users can turn it off in
the Visuals menu, and the app remembers that choice. On Linux the graphics driver must
provide a usable VA-API device (usually through a DRM render node); a
missing library, permission, codec profile or GPU falls back to software
automatically. Frames are still copied to memory and passed to Fyne, so
this is not zero-copy presentation and is not guaranteed to be faster.
Transcoding is not included. The player can switch audio streams and read
supported text subtitle streams or
a same-name SRT file. Styled tracks are rendered as plain text; bitmap
tracks are not decoded. Given decoder patents and distribution conditions
may vary by jurisdiction, the build's LGPL result is not in itself a
patent clearance or release sign-off.

See [FFmpeg license and legal considerations](https://ffmpeg.org/legal.html)
and the accompanying upstream source/license files. FFmpeg source and
public verification material come from [ffmpeg.org](https://ffmpeg.org/download.html).
