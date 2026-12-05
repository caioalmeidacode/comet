# Persephone

Screen-to-GIF recorder and GIF optimizer for Windows in one app. Pick a region, a window or a whole screen, record, and get a clean GIF; shrink any GIF to a size and dimension limit.

## Modules

| Module | What it does |
| --- | --- |
| Record | Frozen-screen region picker with window and monitor snapping, border and toolbar excluded from capture, pause, PNG snapshot, real system cursor, global hotkey |
| Optimize | Fits a GIF under a size limit (MB) and a maximum side (px), optional trim; output files get a random id |
| Library | Captures, PNGs and optimized GIFs with preview, copy to clipboard, reveal and delete |

## Encoder

| Step | Detail |
| --- | --- |
| Palette | One palette for the whole animation, built from the pixels that change across all frames; frequent colors are kept exact, the rest comes from weighted median cut refined by k-means |
| Lossless path | Content with up to 255 colors is encoded without loss |
| Frames | Only changed pixels are written; unchanged pixels are transparent, identical frames are merged into the previous delay |
| Dither | Serpentine Floyd–Steinberg limited to changed pixels, strength per preset (`Nítido` 0, `Equilibrado` 0.55, `Degradês` 0.85) |
| Resize | Separable Lanczos-3 |
| Timing | Real capture timestamps, centisecond delays with error carry |
| Size search | Colors, frame step and width tried in order of visual cost, estimated on a sample before the final encode |

## Robustness

| Risk | Handling |
| --- | --- |
| Memory | Frames are diffed and stored compressed in `%LOCALAPPDATA%\Persephone\temp` while recording |
| Overlay left on screen | Picker, border and toolbar are native windows of the process; a watchdog ends the process if the UI thread stops responding during a capture |
| Panics | Recovered in every window procedure; the capture session closes cleanly |

## Requirements

| | |
| --- | --- |
| Build | Go 1.24+ (standard library only) |
| Run | Windows 10 2004+ or 11, Microsoft Edge (Chrome or Brave as fallback) for the interface |

## Build

```
build.bat
```

```
sh build.sh
```

Output: `dist/Persephone.exe`. Windows resources (icon, version info, manifest with per-monitor DPI awareness) live in `cmd/persephone/rsrc_windows_amd64.syso`; regenerate with:

```
go run tools/winres/main.go
```

## Hotkeys

| Keys | Action |
| --- | --- |
| `Ctrl+Shift+G` | New capture; while recording, stop and save |
| `Esc` | Cancel the picker or close the toolbar |
| `Enter` | Start or stop recording with the toolbar focused |

## Data

| Path | Content |
| --- | --- |
| `%LOCALAPPDATA%\Persephone\settings.json` | Settings |
| `%LOCALAPPDATA%\Persephone\library.json` | Library index |
| `%LOCALAPPDATA%\Persephone\temp\` | Frames of the current capture and uploads |
| `Pictures\Persephone` | Default output folder |

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/persephone/` | Entry point: flags, wiring, window lifetime; Windows resources (`rsrc_windows_amd64.syso`) |
| `internal/app/` | Name and version |
| `internal/api/` | HTTP routes |
| `internal/events/` | Event stream hub |
| `internal/gifs/` | GIF encoder (palette, writer, resize), frame sources and the size search |
| `internal/studio/` | Settings, library and jobs; on Windows the picker, capture session, recorder, tray, hotkey and shell integration (`*_windows.go`), with stubs for other systems (`platform_other.go`) |
| `internal/server/` | Local listener, request decoding and JSON responses |
| `web/` | Embedded interface |
| `assets/` | Icon sources |
| `tools/winres/` | Windows resource generator |

## License

Fonts: Geist, SIL Open Font License (`web/fonts/LICENSE.txt`).
