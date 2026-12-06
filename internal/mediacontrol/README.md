# Windows system media controls

This bridge uses Microsoft's [System Media Transport Controls](https://learn.microsoft.com/en-us/windows/apps/develop/media-playback/system-media-transport-controls),
connected to Fyne's top-level HWND through [GetForWindow](https://learn.microsoft.com/en-us/windows/win32/api/systemmediatransportcontrolsinterop/nf-systemmediatransportcontrolsinterop-isystemmediatransportcontrolsinterop-getforwindow).
It publishes the current music metadata and playing/paused/stopped state
and queues Play, Pause, Next and Previous from the Windows controls.
It does not register global hotkeys or query other apps' media sessions.

Call `Open` on the Fyne UI thread after showing the window. Failed
initialization is non-fatal; nil controllers and non-Windows builds
are no-ops. Take commands on the UI thread, not in the native callback;
Play and Pause are separate commands and should behave idempotently.
Close the controller during normal window teardown, on the same thread.
The callback FIFO is limited to 32 entries and drops new commands when full.

## Validation

The Windows amd64 package compiles and links with the app's normal MinGW
toolchain and the Linux stub is tested. Emulation/build verification is
not proof that Windows registered a session or that the media keys work.

On an interactive Windows 10/11 machine with the build toolchain, run
`go test ./internal/mediacontrol` with `SPECTRA_TEST_SMTC=1` for the
built-in HWND / activation / metadata smoke test. Then run the Player
itself, queue two different tracks, and play one. Confirm in the system
media flyout that the correct title appears and changes with Next.
Use the physical media keys or the flyout while another app has focus
to confirm Play, Pause, Next, and Previous. Stop or close the Player and
check that its old session does not remain active.

### Zeitachse und Whispering Tiger

Der Player übergibt Position und Dauer über UpdateTimelineProperties beim
Titelwechsel, Play/Pause, Spulen und in regelmäßigen Abständen. Das
Windows-Opt-in prüft auch den Aufruf für zwei Positionen. Externes Spulen
über SMTC ist nicht angebunden.

Für einen echten Interop-Test ist eine laufende Windows-Sitzung erforderlich.
Im Currently Playing Chatbox Plugin zunächst Debug aktivieren und die dort
ausgegebene tatsächliche SourceAppUserModelId notieren. Einen passenden
Teil davon in der Players-Liste ergänzen. Mit ausgeschalteter Online-Lyrics-Suche
Play, Pause, Spulen und Titelwechsel prüfen. Kein Source-ID-Format und kein
funktionierender VRChat-Interop ohne Hardwaretest vorausgesetzt.
