//go:build windows && cgo

#define COBJMACROS
#define CONST_VTABLE
#define WIDL_using_Windows_Media
#define WIDL_using_Windows_Foundation
#include <windows.h>
#include <roapi.h>
#include <winstring.h>
#include <initguid.h>
#include <systemmediatransportcontrolsinterop.h>
#include <windows.media.h>

#include <stdlib.h>
#include "smtc_windows.h"
#include "timeline_windows_abi.h"

typedef ITypedEventHandler_SystemMediaTransportControls_SystemMediaTransportControlsButtonPressedEventArgs event_interface;
typedef ITypedEventHandler_SystemMediaTransportControls_SystemMediaTransportControlsButtonPressedEventArgsVtbl event_vtable;

enum { command_capacity = 32 };

typedef struct {
    event_interface iface;
    LONG references;
    SRWLOCK lock;
    enum spectra_command queue[command_capacity];
    unsigned head, size;
} button_handler;

struct spectra_smtc {
    ISystemMediaTransportControls *smtc;
    ISystemMediaTransportControlsDisplayUpdater *updater;
    button_handler *handler;
    spectra_smtc2 *timeline_controls;
    spectra_timeline_props *timeline;
    EventRegistrationToken token;
    BOOL subscribed;
};

static ULONG STDMETHODCALLTYPE handler_add_ref(event_interface *iface) {
    return InterlockedIncrement(&((button_handler *)iface)->references);
}

static ULONG STDMETHODCALLTYPE handler_release(event_interface *iface) {
    button_handler *handler = (button_handler *)iface;
    LONG references = InterlockedDecrement(&handler->references);
    if (!references) free(handler);
    return references;
}

static HRESULT STDMETHODCALLTYPE handler_query(event_interface *iface, REFIID iid, void **out) {
    if (!out) return E_POINTER;
    *out = NULL;
    if (!IsEqualIID(iid, &IID_IUnknown) &&
        !IsEqualIID(iid, &IID_IAgileObject) &&
        !IsEqualIID(iid, &IID_ITypedEventHandler_SystemMediaTransportControls_SystemMediaTransportControlsButtonPressedEventArgs)) {
        return E_NOINTERFACE;
    }
    *out = iface;
    handler_add_ref(iface);
    return S_OK;
}

static HRESULT STDMETHODCALLTYPE handler_invoke(event_interface *iface, ISystemMediaTransportControls *sender,
                                                ISystemMediaTransportControlsButtonPressedEventArgs *args) {
    (void)sender;
    if (!args) return E_POINTER;
    enum __x_ABI_CWindows_CMedia_CSystemMediaTransportControlsButton button;
    HRESULT hr = ISystemMediaTransportControlsButtonPressedEventArgs_get_Button(args, &button);
    if (FAILED(hr)) return hr;
    enum spectra_command command;
    switch (button) {
        case SystemMediaTransportControlsButton_Play: command = SPECTRA_PLAY; break;
        case SystemMediaTransportControlsButton_Pause: command = SPECTRA_PAUSE; break;
        case SystemMediaTransportControlsButton_Next: command = SPECTRA_NEXT; break;
        case SystemMediaTransportControlsButton_Previous: command = SPECTRA_PREVIOUS; break;
        default: return S_OK;
    }

    button_handler *handler = (button_handler *)iface;
    AcquireSRWLockExclusive(&handler->lock);
    if (handler->size < command_capacity) {
        unsigned tail = (handler->head + handler->size) % command_capacity;
        handler->queue[tail] = command;
        ++handler->size;
    }
    ReleaseSRWLockExclusive(&handler->lock);
    return S_OK;
}

static event_vtable handler_vtable = {
    .QueryInterface = handler_query,
    .AddRef = handler_add_ref,
    .Release = handler_release,
    .Invoke = handler_invoke,
};

enum spectra_command spectra_smtc_take(spectra_smtc *control) {
    button_handler *handler = control->handler;
    enum spectra_command command = 0;
    AcquireSRWLockExclusive(&handler->lock);
    if (handler->size) {
        command = handler->queue[handler->head];
        handler->head = (handler->head + 1) % command_capacity;
        --handler->size;
    }
    ReleaseSRWLockExclusive(&handler->lock);
    return command;
}

int32_t spectra_smtc_open(uintptr_t hwnd, spectra_smtc **out) {
    if (!out || !hwnd) return E_INVALIDARG;
    *out = NULL;
    HRESULT hr = RoInitialize(RO_INIT_SINGLETHREADED);
    if (hr == RPC_E_CHANGED_MODE) hr = RoInitialize(RO_INIT_MULTITHREADED);
    if (FAILED(hr)) return hr;

    spectra_smtc *control = calloc(1, sizeof(*control));
    if (!control) {
        RoUninitialize();
        return E_OUTOFMEMORY;
    }

    HSTRING name = NULL;
    ISystemMediaTransportControlsInterop *interop = NULL;
    const wchar_t class_name[] = L"Windows.Media.SystemMediaTransportControls";
    hr = WindowsCreateString(class_name, (UINT32)(sizeof(class_name) / sizeof(*class_name) - 1), &name);
    if (SUCCEEDED(hr)) {
        hr = RoGetActivationFactory(name, &IID_ISystemMediaTransportControlsInterop, (void **)&interop);
        WindowsDeleteString(name);
    }
    if (SUCCEEDED(hr)) {
        hr = ISystemMediaTransportControlsInterop_GetForWindow(interop, (HWND)hwnd,
                         &IID_ISystemMediaTransportControls, (void **)&control->smtc);
        ISystemMediaTransportControlsInterop_Release(interop);
    }
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControls_get_DisplayUpdater(control->smtc, &control->updater);
    if (SUCCEEDED(hr)) {
        control->handler = calloc(1, sizeof(*control->handler));
        if (!control->handler) hr = E_OUTOFMEMORY;
    }
    if (SUCCEEDED(hr)) {
        control->handler->iface.lpVtbl = &handler_vtable;
        control->handler->references = 1;
        InitializeSRWLock(&control->handler->lock);
        hr = ISystemMediaTransportControls_add_ButtonPressed(control->smtc,
                   &control->handler->iface, &control->token);
        control->subscribed = SUCCEEDED(hr);
    }
    if (FAILED(hr)) {
        spectra_smtc_close(control);
        return hr;
    }
    *out = control;
    return S_OK;
}

int32_t spectra_smtc_metadata(spectra_smtc *control, const wchar_t *title,
                             const wchar_t *artist, const wchar_t *album) {
    ISystemMediaTransportControlsDisplayUpdater *updater = control->updater;
    HRESULT hr = ISystemMediaTransportControlsDisplayUpdater_ClearAll(updater);
    if (FAILED(hr)) return hr;
    if (!*title) return ISystemMediaTransportControlsDisplayUpdater_Update(updater);

    hr = ISystemMediaTransportControlsDisplayUpdater_put_Type(updater, MediaPlaybackType_Music);
    IMusicDisplayProperties *music = NULL;
    IMusicDisplayProperties2 *music2 = NULL;
    HSTRING title_string = NULL, artist_string = NULL, album_string = NULL;
    if (SUCCEEDED(hr)) hr = WindowsCreateString(title, (UINT32)wcslen(title), &title_string);
    if (SUCCEEDED(hr)) hr = WindowsCreateString(artist, (UINT32)wcslen(artist), &artist_string);
    if (SUCCEEDED(hr)) hr = WindowsCreateString(album, (UINT32)wcslen(album), &album_string);
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControlsDisplayUpdater_get_MusicProperties(updater, &music);
    if (SUCCEEDED(hr)) hr = IMusicDisplayProperties_put_Title(music, title_string);
    if (SUCCEEDED(hr)) hr = IMusicDisplayProperties_put_Artist(music, artist_string);
    if (SUCCEEDED(hr) && *album &&
        SUCCEEDED(IMusicDisplayProperties_QueryInterface(music, &IID_IMusicDisplayProperties2, (void **)&music2))) {
        hr = IMusicDisplayProperties2_put_AlbumTitle(music2, album_string);
    }
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControlsDisplayUpdater_Update(updater);

    if (music2) IMusicDisplayProperties2_Release(music2);
    if (music) IMusicDisplayProperties_Release(music);
    WindowsDeleteString(album_string);
    WindowsDeleteString(artist_string);
    WindowsDeleteString(title_string);
    return hr;
}

int32_t spectra_smtc_update(spectra_smtc *control, enum spectra_status state,
                           int play, int pause, int next, int previous) {
    enum __x_ABI_CWindows_CMedia_CMediaPlaybackStatus native;
    switch (state) {
        case SPECTRA_STOPPED: native = MediaPlaybackStatus_Stopped; break;
        case SPECTRA_PLAYING: native = MediaPlaybackStatus_Playing; break;
        case SPECTRA_PAUSED: native = MediaPlaybackStatus_Paused; break;
        case SPECTRA_CLOSED: native = MediaPlaybackStatus_Closed; break;
        default: return E_INVALIDARG;
    }
    ISystemMediaTransportControls *smtc = control->smtc;
    HRESULT hr = ISystemMediaTransportControls_put_IsPlayEnabled(smtc, play != 0);
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControls_put_IsPauseEnabled(smtc, pause != 0);
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControls_put_IsNextEnabled(smtc, next != 0);
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControls_put_IsPreviousEnabled(smtc, previous != 0);
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControls_put_PlaybackStatus(smtc, native);
    if (SUCCEEDED(hr)) hr = ISystemMediaTransportControls_put_IsEnabled(smtc, state != SPECTRA_CLOSED);
    return hr;
}

int32_t spectra_smtc_timeline(spectra_smtc *control, int64_t position, int64_t duration) {
    static const IID controls_iid = {0xea98d2f6,0x7f3c,0x4af2,{0xa5,0x86,0x72,0x88,0x98,0x08,0xef,0xb1}};
    static const IID timeline_iid = {0x5125316a,0xc3a2,0x475b,{0x85,0x07,0x93,0x53,0x4d,0xc8,0x8f,0x15}};
    HRESULT hr = S_OK;
    if (!control->timeline_controls)
        hr = ISystemMediaTransportControls_QueryInterface(control->smtc, &controls_iid, (void **)&control->timeline_controls);
    if (SUCCEEDED(hr) && !control->timeline) {
        const wchar_t type[] = L"Windows.Media.SystemMediaTransportControlsTimelineProperties";
        HSTRING name = NULL;
        IInspectable *object = NULL;
        hr = WindowsCreateString(type, (UINT32)(sizeof(type)/sizeof(*type)-1), &name);
        if (SUCCEEDED(hr)) hr = RoActivateInstance(name, &object);
        if (SUCCEEDED(hr)) hr = IInspectable_QueryInterface(object, &timeline_iid, (void **)&control->timeline);
        if (object) IInspectable_Release(object);
        WindowsDeleteString(name);
    }
    if (SUCCEEDED(hr)) {
        spectra_timeline_props *value = control->timeline;
        const spectra_timespan start = {0}, end = {duration}, current = {position};
        hr = value->lpVtbl->put_StartTime(value, start);
        if (SUCCEEDED(hr)) hr = value->lpVtbl->put_EndTime(value, end);
        if (SUCCEEDED(hr)) hr = value->lpVtbl->put_Position(value, current);
        if (SUCCEEDED(hr)) hr = control->timeline_controls->lpVtbl->UpdateTimelineProperties(control->timeline_controls, value);
    }
    return hr;
}

void spectra_smtc_close(spectra_smtc *control) {
    if (control->smtc) {
        if (control->subscribed)
            ISystemMediaTransportControls_remove_ButtonPressed(control->smtc, control->token);
        ISystemMediaTransportControls_put_IsEnabled(control->smtc, 0);
    }
    if (control->timeline) control->timeline->lpVtbl->Release(control->timeline);
    if (control->timeline_controls) control->timeline_controls->lpVtbl->Release(control->timeline_controls);
    if (control->updater) ISystemMediaTransportControlsDisplayUpdater_Release(control->updater);
    if (control->smtc) ISystemMediaTransportControls_Release(control->smtc);
    if (control->handler) handler_release(&control->handler->iface);
    free(control);
    RoUninitialize();
}
