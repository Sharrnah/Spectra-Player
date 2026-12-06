/*
 * ABI subset from Microsoft's Windows SDK Windows.Media definitions.
 * MinGW ships the base SMTC interface but omits the timeline interfaces.
 * Reference: microsoft/win32metadata, RecompiledIdlHeaders/winrt/windows.media.h.
 * Both interfaces inherit the six IInspectable slots explicitly listed here.
 */
#ifndef SPECTRA_TIMELINE_WINDOWS_ABI_H
#define SPECTRA_TIMELINE_WINDOWS_ABI_H

typedef struct spectra_smtc2 spectra_smtc2;
typedef struct spectra_timeline_props spectra_timeline_props;
typedef struct { INT64 Duration; } spectra_timespan;

#define SPECTRA_INSPECTABLE(T) \
    HRESULT (STDMETHODCALLTYPE *QueryInterface)(T *, REFIID, void **); \
    ULONG (STDMETHODCALLTYPE *AddRef)(T *); \
    ULONG (STDMETHODCALLTYPE *Release)(T *); \
    HRESULT (STDMETHODCALLTYPE *GetIids)(T *, ULONG *, IID **); \
    HRESULT (STDMETHODCALLTYPE *GetRuntimeClassName)(T *, HSTRING *); \
    HRESULT (STDMETHODCALLTYPE *GetTrustLevel)(T *, TrustLevel *)

typedef struct {
    SPECTRA_INSPECTABLE(spectra_smtc2);
    HRESULT (STDMETHODCALLTYPE *get_AutoRepeatMode)(spectra_smtc2 *, int *);
    HRESULT (STDMETHODCALLTYPE *put_AutoRepeatMode)(spectra_smtc2 *, int);
    HRESULT (STDMETHODCALLTYPE *get_ShuffleEnabled)(spectra_smtc2 *, boolean *);
    HRESULT (STDMETHODCALLTYPE *put_ShuffleEnabled)(spectra_smtc2 *, boolean);
    HRESULT (STDMETHODCALLTYPE *get_PlaybackRate)(spectra_smtc2 *, DOUBLE *);
    HRESULT (STDMETHODCALLTYPE *put_PlaybackRate)(spectra_smtc2 *, DOUBLE);
    HRESULT (STDMETHODCALLTYPE *UpdateTimelineProperties)(spectra_smtc2 *, spectra_timeline_props *);
} spectra_smtc2_vtbl;
struct spectra_smtc2 { const spectra_smtc2_vtbl *lpVtbl; };

#define SPECTRA_TIMESPAN_PROPERTY(name) \
    HRESULT (STDMETHODCALLTYPE *get_##name)(spectra_timeline_props *, spectra_timespan *); \
    HRESULT (STDMETHODCALLTYPE *put_##name)(spectra_timeline_props *, spectra_timespan)

typedef struct {
    SPECTRA_INSPECTABLE(spectra_timeline_props);
    SPECTRA_TIMESPAN_PROPERTY(StartTime);
    SPECTRA_TIMESPAN_PROPERTY(EndTime);
    SPECTRA_TIMESPAN_PROPERTY(MinSeekTime);
    SPECTRA_TIMESPAN_PROPERTY(MaxSeekTime);
    SPECTRA_TIMESPAN_PROPERTY(Position);
} spectra_timeline_props_vtbl;
struct spectra_timeline_props { const spectra_timeline_props_vtbl *lpVtbl; };

#undef SPECTRA_INSPECTABLE
#undef SPECTRA_TIMESPAN_PROPERTY
#endif
