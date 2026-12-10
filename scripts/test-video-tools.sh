#!/usr/bin/env bash
# Run real probe/audio/frames and Fyne test-driver playback using the
# app-local pair, without a decoder on PATH.
set -euo pipefail
cd "$(dirname "$0")/.."
worktree="$PWD"
if [[ $# != 1 ]]; then
  printf 'Usage: %s <staging-directory>\n' "$0" >&2
  exit 2
fi
stage=$(cd "$1" && pwd)
ext=""
test_tags=ci
case "$(go env GOOS)" in
  windows) ext=.exe ;;
  # Match build-release.sh: do not make GLFW pull in Wayland on the X11 release baseline.
  linux) test_tags=ci,x11 ;;
esac
# Use standard paths understood by both MSYS and the native Windows test executable.
fixture="$worktree/internal/videomedia/testdata/playback.mp4"
muted="$worktree/internal/videomedia/testdata/silent.webm"
multitrack="$worktree/internal/videomedia/testdata/audio-tracks.mkv"
subtitles="$worktree/internal/videomedia/testdata/subtitles.mkv"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
cp -R "$stage/video-tools" "$scratch/"
go test -c -tags "$test_tags" -o "$scratch/player-video-test$ext" ./internal/player
go test -c -tags "$test_tags" -o "$scratch/ui-video-test$ext" ./cmd/spectra-player
# Keep the verified binaries next to the test executables and nowhere on PATH.
if [[ -n "$ext" ]]; then
  fixture=$(cygpath -w "$fixture")
  muted=$(cygpath -w "$muted")
  multitrack=$(cygpath -w "$multitrack")
  subtitles=$(cygpath -w "$subtitles")
  test_path="$(cygpath -w "$scratch")"
else
  test_path="$scratch"
fi
(cd internal/player; PATH="$test_path" SPECTRA_TEST_VIDEO="$fixture" SPECTRA_TEST_SILENT_VIDEO="$muted" SPECTRA_TEST_MULTITRACK_VIDEO="$multitrack" "$scratch/player-video-test$ext" -test.run '^TestVideo(MediaTransport|AudioTrackSwitch)$' -test.v)
(cd cmd/spectra-player; PATH="$test_path" SPECTRA_TEST_VIDEO="$fixture" "$scratch/ui-video-test$ext" -test.run '^(TestVideoCanvasesSwitchIndependently|TestVideoSeekRetainsFrame|TestVideoHardwareToggleKeepsAudioAndPictures)$' -test.v)
(cd cmd/spectra-player; PATH="$test_path" SPECTRA_TEST_VIDEO="$muted" "$scratch/ui-video-test$ext" -test.run '^(TestVideoCanvasesSwitchIndependently|TestVideoSeekRetainsFrame|TestVideoHardwareToggleKeepsAudioAndPictures)$' -test.v)
(cd cmd/spectra-player; PATH="$test_path" SPECTRA_TEST_SUBTITLE_VIDEO="$subtitles" "$scratch/ui-video-test$ext" -test.run '^TestVideoSubtitlesFixture$' -test.v)
