#!/bin/sh
# Generate the Windows executable icon resource before running go build.
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root/packaging/icons"
"${WINDRES:-x86_64-w64-mingw32-windres}" --preprocessor "${WINDRES_CPP:-x86_64-w64-mingw32-gcc}" \
  --preprocessor-arg=-E --preprocessor-arg=-xc --preprocessor-arg=-DRC_INVOKED -i spectra.rc -O coff -o "$root/cmd/spectra-player/icon_windows_amd64.syso"
