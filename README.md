# Looking Glass

Screen capture and digital editing for Windows in one app: video and GIF recording, a Print Screen replacement, batch optimizing for GIFs and images, a video cutter and an audio editor with a seamless censor.

## Modules

| Module | What it does |
| --- | --- |
| Record | Frozen-screen region picker with window and monitor snapping; MP4 (H.264 + AAC, system sound and microphone mixed) or GIF; border and toolbar excluded from capture, pause, real system cursor, global hotkey |
| Print | Takes over the Print Screen key: region, window or screen from a frozen frame, straight to the clipboard (DIB and PNG) and to the library |
| Optimize | Queue of GIFs, PNGs and JPEGs fitted under a size limit (MB) and a maximum side (px); output files get a random id |
| Video | Trim, cut out spans, crop and scale; exports MP4 or GIF |
| Audio | Waveform editor with undo: censor (fill, remove, mute, bleep), delete, keep, fades, gain, normalize; exports MP3, M4A or WAV |
| Library | Every capture and export, with preview, copy to clipboard, reveal, open in an editor and delete |

## Censor modes

| Mode | Behaviour |
| --- | --- |
| Fill | Searches the whole track for the passage whose 1.5 s on each side best match the selection (40 log bands, 20 ms hop), aligns it to the sample by cross-correlation, matches its level and blends both edges with correlation-aware crossfades; the length is kept. `Outra opção` cycles through up to 8 donors |
| Remove | Cuts the span and joins the sides at the phase that correlates best, with a 20 ms crossfade |
| Mute | Fades the span to silence and back |
| Bleep | Replaces the span with a 1 kHz tone |

## Encoders

| Output | Detail |
| --- | --- |
| MP4 | Media Foundation sink writer: H.264 High (hardware when offered), BT.709 limited range from an in-house BGRA to NV12 conversion, AAC 192 kbps |
| GIF | One palette for the whole animation from the pixels that change; changed pixels only; serpentine Floyd–Steinberg per preset (`Nítido` 0, `Equilibrado` 0.55, `Degradês` 0.85); Lanczos-3 resize; size search over colors, frame step and width |
| PNG | Lossless (paletted when it has up to 256 colors), then 256, 128 and 64 color palettes with dither, then smaller dimensions; binary transparency kept |
| JPEG | Highest quality between 35 and 92 that fits, then smaller dimensions; transparency flattened on white |
| MP3, M4A, WAV | Windows MP3 encoder (320 kbps), AAC (192 kbps), PCM 16-bit |

## Robustness

| Risk | Handling |
| --- | --- |
| Memory | GIF frames are diffed and stored compressed in `%LOCALAPPDATA%\Looking Glass\temp`; video is encoded live; the audio editor holds one track of up to 20 minutes |
| Overlay left on screen | Picker, border and toolbar are native windows of the process; a watchdog ends the process if the UI thread stops responding during a capture |
| Audio drift | System and microphone packets are placed on the video timeline by their QPC timestamps and mixed; gaps become silence |
| Panics | Recovered in every window procedure and job; the capture session closes cleanly |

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

Output: `dist/LookingGlass.exe`. Windows resources (icon, version info, manifest with per-monitor DPI awareness) live in `cmd/lookingglass/rsrc_windows_amd64.syso`. Regenerate the icon set, then the resources:

```
go run tools/icon/main.go
go run tools/winres/main.go
```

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
| `%LOCALAPPDATA%\Looking Glass\settings.json` | Settings |
| `%LOCALAPPDATA%\Looking Glass\library.json` | Library index |
| `%LOCALAPPDATA%\Looking Glass\temp\` | Frames of the current capture and uploads |
| `Pictures\Looking Glass` | Default output folder |

`%LOCALAPPDATA%\Persephone` or `%LOCALAPPDATA%\Cyclicus` is adopted on first start. `LOOKING_GLASS_DATA` overrides the data folder.

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/lookingglass/` | Entry point: flags, wiring, window lifetime; Windows resources (`rsrc_windows_amd64.syso`) |
| `internal/app/` | Name and version |
| `internal/api/` | HTTP routes: state, files and uploads, jobs, audio tracks |
| `internal/events/` | Event stream hub |
| `internal/com/` | COM calls, GUIDs and errors |
| `internal/media/` | Media Foundation source reader and sink writer (H.264, AAC, MP3); WAV reading elsewhere |
| `internal/wasapi/` | System sound (loopback) and microphone capture, converted to 48 kHz stereo |
| `internal/pixels/` | Palette building, color mapping and Lanczos resize shared by the encoders |
| `internal/gifs/` | GIF encoder, frame sources and the size search |
| `internal/images/` | PNG and JPEG optimizer |
| `internal/video/` | NV12 conversion, cut and crop timeline, MP4 export and frame decoding for GIF |
| `internal/sound/` | Clips, WAV, resampling, the timeline mixer and the editing project with the censor fill |
| `internal/studio/` | Settings, library, job queue and audio tracks; on Windows the picker, capture session, recorders, Print Screen hook, clipboard, tray, hotkey and shell integration (`*_windows.go`), with stubs for other systems (`platform_other.go`) |
| `internal/server/` | Local listener, request decoding and JSON responses |
| `web/` | Embedded interface: `app.js` with one file per editor |
| `assets/` | Icon sources |
| `tools/icon/` | Icon generator: `assets/icon.svg`, `assets/lookingglass.ico`, `web/img` |
| `tools/winres/` | Windows resource generator |

## License

Fonts: Geist, SIL Open Font License (`web/fonts/LICENSE.txt`).
