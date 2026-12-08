`playback.mp4` consists only of FFmpeg's generated moving test pattern and a
440 Hz sine tone. It has no third-party media content. Used to verify the
app-local decoder pair on all release platforms. Regeneration (full system
FFmpeg, not this decoder-only FFmpeg build):

```sh
ffmpeg -f lavfi -i testsrc2=size=128x72:rate=24:duration=2.4 -f lavfi \
  -i sine=frequency=440:sample_rate=48000:duration=2.4 -c:v libx264 \
  -preset fast -crf 28 -movflags +faststart -threads 1 -c:a aac -b:a 32k playback.mp4
```

`silent.webm` uses the same generated test pattern, without audio:

```sh
ffmpeg -f lavfi -i testsrc2=size=128x72:rate=24:duration=2.4 \
  -c:v libvpx-vp9 -b:v 0 -crf 38 -threads 1 silent.webm
```

`audio-tracks.mkv` tests actual soundtrack switching; both tones are generated
as well. The first stream (330 Hz) is explicitly not default, while the
second (880 Hz) is marked default. Regenerate with a full system FFmpeg:

```sh
ffmpeg -f lavfi -i testsrc2=size=128x72:rate=24:duration=2.4 -f lavfi \
  -i sine=frequency=330:sample_rate=48000:duration=2.4 -f lavfi \
  -i sine=frequency=880:sample_rate=48000:duration=2.4 -map 0:v -map 1:a -map 2:a \
  -c:v libx264 -preset fast -crf 28 -threads:v 1 -c:a aac -b:a 32k \
  -metadata:s:a:0 language=eng -metadata:s:a:0 title=English -disposition:a:0 0 \
  -metadata:s:a:1 language=jpn -metadata:s:a:1 title=Japanese -disposition:a:1 default audio-tracks.mkv
```

`subtitles.mkv` is a synthetic blue 64×48 video with two embedded SubRip
tracks (English and German), no audio, and two cues with a gap in both
tracks. Generated locally with FFmpeg using a `color` source and manually
written subtitle cues. It contains no third-party media.
