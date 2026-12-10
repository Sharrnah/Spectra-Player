# Spectra Player

A desktop music player for Windows and Linux with audio-reactive shader visuals. Play your own music, then watch the visuals respond to it in real time.

![Spectra Player showing an audio-reactive visual alongside the play queue](docs/spectra-player.jpg)

[▶ Watch the demo on YouTube](https://youtu.be/XImZlmiOf4g)

## Get started

1. Download the ZIP for your system from **Releases**: Windows (x64), Linux (x64), or Linux (ARM64).
2. Extract it, start Spectra Player, and open a track or music folder.
3. For more visuals, load a compatible effect pack from the **Visuals** menu. ZIP files and extracted pack folders are both supported.

## What you can do

- Play local music, including MP3 and FLAC, and organize it with a library, playlists, and a play queue.
- Drop audio or video files onto the player to play the first supported file immediately without replacing your queue.
- Turn up quiet music to 150%. Videos remember a separate volume up to 400%, with soft peak limiting when boosted.
- Follow synced lyrics in the sidebar or over the visuals, when available.
- Open a separate visuals window, switch effects automatically, and adjust shader resolution for your GPU. Use **Visuals > Open visuals fullscreen** or the separate window's **...** menu. **F11** toggles fullscreen there. On Windows and supported Linux X11 window managers, this is borderless windowed fullscreen without changing the display mode.

## Effect packs

Spectra Player works with compatible **Spectra VJ by Esska** effect packs. The packs are separate downloads and are not included with the player. Get them from the [official Esska Spectra VJ page on BOOTH](https://esska.booth.pm/items/9274051).

Extract the Esska Spectra VJ download first. From its `Packs` directory, load an individual pack ZIP or an extracted pack folder. The full Esska download is not itself a loadable pack.

### Play local videos

The regular Spectra Player ZIP already includes the video decoder. Download
and extract just that one ZIP, then start the player. There is nothing else
to download or install, and no PATH setup. Open or drop a local MP4, M4V,
MOV, MKV or WebM as you would a song. Codec support depends on the bundled
decoder; see the [video build notes](docs/video-tools.md) for source and licensing.

Video appears by default. Choose **Switch to shaders** in **Visuals** to
show music-reactive effects instead without interrupting playback. The
player and the separate window choose their pictures independently, so one
can show the video while the other shows shaders. They share the same audio
track and playback position. Use **Visuals** or the **...** menu in the window
you want to change.

Spectra tries hardware video decoding by default: D3D11VA on Windows or VA-API
on Linux. If it is unavailable or fails, playback falls back to CPU decoding.
While playing a video, either window’s **Visuals** menu shows which decoder
is in use. Turn off **Hardware acceleration for videos** there to always
use the CPU. Spectra remembers that choice.

Choose an audio track or text subtitles from **Visuals** when the file
offers them. A same-name `.srt` beside the video also appears in the subtitle
menu. Image-based subtitle tracks are not supported. Shader settings return
when you switch back to shaders. Video renders up to 720p at 24 fps.
