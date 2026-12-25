# Comet

Screen capture and digital editing for Windows in one app: video and GIF recording, a Print Screen replacement, a video and audio downloader, batch optimizing for GIFs and images, a video cutter and an audio editor with a seamless censor.

## Modules

| Module | What it does |
| --- | --- |
| Video, GIF | Frozen-screen region picker with window and monitor snapping; MP4 (H.264 + AAC, system sound and microphone mixed) or GIF; border and toolbar excluded from capture, pause, real system cursor, global hotkey |
| Print | Takes over the Print Screen key: region, window or screen from a frozen frame, straight to the clipboard (DIB and PNG) and to the library |
| Download | Video (MP4) or audio only (MP3) from a link, one item or any selection of a playlist; runs yt-dlp with FFmpeg and Deno, fetched on first use |
| Optimize | Queue of GIFs, PNGs and JPEGs fitted under a size limit (MB) and a maximum side (px); output files get a random id |
| Cut | Trim, cut out spans, crop and scale; exports MP4 or GIF |
| Sound | Waveform editor with undo: censor (fill, remove, mute, bleep), delete, keep, fades, gain, normalize; exports MP3, M4A or WAV |
| Files | Every capture and export, with preview, copy to clipboard, reveal, open in an editor and delete |

## Interface

| Place | Holds |
| --- | --- |
| Capture | Video, GIF and Print side by side, each with its own start button and options |
| Edit | Cut a video, Edit sound, Optimize. A file dropped or chosen opens the tool in the whole window; output options live in its Export panel |
| Download | Link, choice of items, quality and the downloads in progress |
| Files | Every capture and export, filtered by type; a click opens the preview and its actions |
| Settings | Output folder and shortcuts |

## Censor modes

| Mode | Behaviour |
| --- | --- |
| Fill | Searches the whole track for the passage whose 1.5 s on each side best match the selection (40 log bands, 20 ms hop), aligns it to the sample by cross-correlation, matches its level and blends both edges with correlation-aware crossfades; the length is kept. *Another match* cycles through up to 8 donors |
| Remove | Cuts the span and joins the sides at the phase that correlates best, with a 20 ms crossfade |
| Mute | Fades the span to silence and back |
| Bleep | Replaces the span with a 1 kHz tone |

## Encoders

| Output | Detail |
| --- | --- |
| MP4 | Media Foundation sink writer: H.264 High (hardware when offered), BT.709 limited range from an in-house BGRA to NV12 conversion, AAC 192 kbps |
| GIF | One palette for the whole animation from the pixels that change; changed pixels only; serpentine Floyd–Steinberg per preset (*Sharp* 0, *Balanced* 0.55, *Gradients* 0.85); Lanczos-3 resize; size search over colors, frame step and width |
| PNG | Lossless (paletted when it has up to 256 colors), then 256, 128 and 64 color palettes with dither, then smaller dimensions; binary transparency kept |
| JPEG | Highest quality between 35 and 92 that fits, then smaller dimensions; transparency flattened on white |
| MP3, M4A, WAV | Windows MP3 encoder (320 kbps), AAC (192 kbps), PCM 16-bit |

## Robustness

| Risk | Handling |
| --- | --- |
| Memory | GIF frames are diffed and stored compressed in `%LOCALAPPDATA%\Comet\temp`; video is encoded live; the audio editor holds one track of up to 20 minutes |
| Overlay left on screen | Picker, border and toolbar are native windows of the process; a watchdog ends the process if the UI thread stops responding during a capture |
| Audio drift | System and microphone packets are placed on the video timeline by their QPC timestamps and mixed; gaps become silence |
| Panics | Recovered in every window procedure and job; the capture session closes cleanly |

## Downloader

| Component | Source | Use |
| --- | --- | --- |
| `yt-dlp.exe` | `yt-dlp/yt-dlp` latest release | Extraction and download; self-updates every 3 days |
| `ffmpeg.exe`, `ffprobe.exe` | `yt-dlp/FFmpeg-Builds` latest win64 GPL build | Merging video and audio, MP3 conversion, metadata |
| `deno.exe` | `denoland/deno` latest release | JavaScript runtime yt-dlp needs for YouTube |

| Choice | yt-dlp arguments |
| --- | --- |
| Video | `-f bv*+ba/b -S res[:H],vcodec:h264,acodec:m4a --merge-output-format mp4` |
| Audio | `-f bestaudio/best -x --audio-format mp3 --audio-quality <kbps>K`, resampled to 44.1 kHz |
| Playlist item | `--playlist-items N` when the entry has no own URL, else the entry URL with `--no-playlist` |

## Requirements

| | |
| --- | --- |
| Build | Go 1.24+ (standard library only) |
| Run | Windows 10 2004+ or 11 with Media Foundation (N editions need the Media Feature Pack), Microsoft Edge (Chrome or Brave as fallback) for the interface |

## Build

```
build.bat
```

```
sh build.sh
```

Output: `dist/Comet.exe`. Windows resources (icon, version info, manifest with per-monitor DPI awareness) live in `cmd/comet/rsrc_windows_amd64.syso`. Regenerate the icon set, then the resources:

```
go run tools/icon/main.go
go run tools/winres/main.go
```

## Signing

`build.bat` signs the executable as `carnaleffigy` with a certificate of its own, created by the first build on the machine and shared by every app. `build.sh` signs only where the key exists.

| Path | Content |
| --- | --- |
| `%APPDATA%\carnaleffigy\signing.key` | Private key, encrypted for the Windows user (DPAPI); never leaves the machine |
| `%APPDATA%\carnaleffigy\carnaleffigy.cer` | Public certificate |

`tools\sign\trust.bat` installs the certificate as trusted (administrator, once per PC). On another PC, copy the `.cer` there and drop it on `trust.bat`. Without that step Windows shows the publisher as unknown.

The version is fixed at `33.25.12.7` in `tools/winres/main.go`.

## Flags

| Flag | Effect |
| --- | --- |
| `-background` | Start in the tray without opening the window |

## Hotkeys

| Keys | Action |
| --- | --- |
| `Ctrl+Shift+G` | New capture; while recording, stop and save |
| `PrtSc` | Print of a region, window or screen |
| `Alt+PrtSc` | Print of the active window |
| `Ctrl+PrtSc` | Print of all screens |
| `Esc` | Cancel the picker or close the toolbar |
| `Enter` | Start or stop recording with the toolbar focused |
| `Space`, `Ctrl+Z`, `Ctrl+Y`, `Delete`, `Enter` | Audio editor: play, undo, redo, delete selection, censor selection |

## Data

| Path | Content |
| --- | --- |
| `%LOCALAPPDATA%\Comet\settings.json` | Settings |
| `%LOCALAPPDATA%\Comet\library.json` | Library index |
| `%LOCALAPPDATA%\Comet\temp\` | Frames of the current capture, uploads and downloads in progress |
| `%LOCALAPPDATA%\Comet\tools\` | yt-dlp, FFmpeg and Deno |
| `Pictures\Comet` | Default output folder |

Data from `%LOCALAPPDATA%\Mercury`, `Looking Glass`, `Persephone` or `Cyclicus` is adopted on first start. `COMET_DATA` overrides the data folder.

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/comet/` | Entry point: flags, wiring, window lifetime; Windows resources (`rsrc_windows_amd64.syso`) |
| `internal/api/` | HTTP routes: state, files and uploads, jobs, audio tracks, downloads |
| `internal/events/` | Event stream hub |
| `internal/com/` | COM calls, GUIDs and errors |
| `internal/fetch/` | Downloader tools (fetch, unpack, update) and the yt-dlp runs: link probing, format choice, progress |
| `internal/media/` | Media Foundation source reader and sink writer (H.264, AAC, MP3); WAV reading elsewhere |
| `internal/wasapi/` | System sound (loopback) and microphone capture, converted to 48 kHz stereo |
| `internal/pixels/` | Palette building, color mapping and Lanczos resize shared by the encoders |
| `internal/gifs/` | GIF encoder, frame sources and the size search |
| `internal/images/` | PNG and JPEG optimizer |
| `internal/video/` | NV12 conversion, cut and crop timeline, MP4 export and frame decoding for GIF |
| `internal/sound/` | Clips, WAV, resampling, the timeline mixer and the editing project with the censor fill |
| `internal/studio/` | Settings, library, job queues (encoding and downloads) and audio tracks; on Windows the picker, capture session, recorders, Print Screen hook, clipboard, tray, hotkey and shell integration (`*_windows.go`), with stubs for other systems (`platform_other.go`) |
| `internal/server/` | Local listener, request decoding and JSON responses |
| `web/` | Embedded interface: `app.js` with one file per editor; `house.css` is the style shared by every app (type, buttons, panels, bars), `app.css` the layout of this one |
| `assets/` | Icon sources |
| `tools/icon/` | Icon generator: `assets/icon.svg`, `assets/comet.ico`, `web/img` |
| `tools/winres/` | Windows resource generator |
| `tools/sign/` | Authenticode signer and the certificate installer (`trust.bat`) |

## License

Fonts: Geist, Geist Mono and Geist Pixel, SIL Open Font License (`web/fonts/LICENSE.txt`).
