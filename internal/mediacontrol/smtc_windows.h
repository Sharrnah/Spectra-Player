#ifndef SPECTRA_SMTC_H
#define SPECTRA_SMTC_H

#include <stdint.h>
#include <wchar.h>

typedef struct spectra_smtc spectra_smtc;

enum spectra_command {
    SPECTRA_PLAY = 1,
    SPECTRA_PAUSE,
    SPECTRA_NEXT,
    SPECTRA_PREVIOUS
};

enum spectra_status {
    SPECTRA_CLOSED,
    SPECTRA_STOPPED,
    SPECTRA_PLAYING,
    SPECTRA_PAUSED
};

int32_t spectra_smtc_open(uintptr_t hwnd, spectra_smtc **out);
int32_t spectra_smtc_metadata(spectra_smtc *control, const wchar_t *title,
                              const wchar_t *artist, const wchar_t *album);
int32_t spectra_smtc_update(spectra_smtc *control, enum spectra_status state,
                            int play, int pause, int next, int previous);
int32_t spectra_smtc_timeline(spectra_smtc *control, int64_t position, int64_t duration);
enum spectra_command spectra_smtc_take(spectra_smtc *control);
void spectra_smtc_close(spectra_smtc *control);

#endif
