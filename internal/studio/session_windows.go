//go:build windows

package studio

import (
	"fmt"
	"path/filepath"
	"syscall"
	"time"

	"lookingglass/internal/gifs"
)

type button struct {
	id      string
	label   string
	primary bool
	r       rect
}

type captureSession struct {
	region    rect
	border    uintptr
	bar       uintptr
	phase     string
	format    string
	rec       *recorder
	sink      frameSink
	vsink     *videoSink
	buttons   []button
	status    string
	hover     int
	pulse     bool
	minimized bool
	w, h      int32
	tracking  bool
}

var (
	active       *captureSession
	borderProcCB = syscall.NewCallback(borderWndProc)
	barProcCB    = syscall.NewCallback(barWndProc)
)

func registerSessionClasses() {
	registerClass("LookingGlassBorder", borderProcCB, loadCursor(idcArrow))
	registerClass("LookingGlassBar", barProcCB, loadCursor(idcArrow))
}

func sessionActive() bool { return active != nil }

func currentSession() *captureSession { return active }

func borderWidth() int32 { return max(2, int32(3*dpiScale())) }

func openSession(region rect, minimized bool) {
	s := &captureSession{region: region, phase: "ready", hover: -1, minimized: minimized}
	t := borderWidth()
	outer := rect{region.left - t, region.top - t, region.right + t, region.bottom + t}
	s.border = createWindow(wsExTopmost|wsExToolWindow|wsExLayered|wsExTransparent|wsExNoActivate, "LookingGlassBorder", outer.left, outer.top, outer.w(), outer.h())
	procSetLayeredWindowAttributes.Call(s.border, 0, 255, 2)
	o, _, _ := procCreateRectRgn.Call(0, 0, uintptr(outer.w()), uintptr(outer.h()))
	in, _, _ := procCreateRectRgn.Call(uintptr(t), uintptr(t), uintptr(t+region.w()), uintptr(t+region.h()))
	procCombineRgn.Call(o, o, in, rgnDiff)
	procDeleteObject.Call(in)
	procSetWindowRgn.Call(s.border, o, 1)
	excludeFromCapture(s.border)
	s.bar = createWindow(wsExTopmost|wsExToolWindow, "LookingGlassBar", 0, 0, 10, 10)
	excludeFromCapture(s.bar)
	active = s
	s.layout()
	procShowWindow.Call(s.border, swShowNA)
	procShowWindow.Call(s.bar, swShow)
	procSetForegroundWindow.Call(s.bar)
	procSetTimer.Call(s.bar, 1, 250, 0)
	Default.setCapture(CaptureState{Phase: "ready", Format: Default.Store.Get().Format, Width: int(region.w()), Height: int(region.h())})
}

func (s *captureSession) px(v float64) int32 { return int32(v * dpiScale()) }

func clock(ms int) string {
	sec := ms / 1000
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func (s *captureSession) layout() {
	switch s.phase {
	case "ready":
		def := Default.Store.Get().Format
		s.buttons = []button{{id: "mp4", label: "●  Vídeo", primary: def != "gif"}, {id: "gif", label: "●  GIF", primary: def == "gif"}, {id: "png", label: "Print"}, {id: "redo", label: "Refazer"}, {id: "close", label: "✕"}}
		s.status = fmt.Sprintf("%d × %d", s.region.w(), s.region.h())
	case "recording", "paused":
		pause := "Pausar"
		if s.phase == "paused" {
			pause = "Continuar"
		}
		s.buttons = []button{{id: "rec", label: "■  Parar", primary: true}, {id: "pause", label: pause}, {id: "close", label: "✕"}}
		if s.rec != nil {
			s.status = clock(s.rec.elapsed()) + "  ·  " + fmt.Sprint(s.rec.frames()) + " quadros"
			if s.vsink != nil {
				s.status = clock(s.rec.elapsed()) + "  ·  vídeo"
				if s.vsink.audio {
					s.status += " com som"
				}
			}
			if s.phase == "paused" {
				s.status = "Pausado  ·  " + clock(s.rec.elapsed())
			}
		}
	default:
		s.buttons = nil
	}
	dc, _, _ := procGetDC.Call(s.bar)
	f := font(s.px(13), 600)
	pad, gap, bh := s.px(8), s.px(6), s.px(32)
	x := pad
	for i := range s.buttons {
		b := &s.buttons[i]
		w := textWidth(dc, b.label, f) + s.px(26)
		if b.id == "close" {
			x += s.statusWidth(dc) + gap*2
			w = bh
		}
		b.r = rect{x, pad, x + w, pad + bh}
		x += w + gap
	}
	if len(s.buttons) == 0 {
		x = pad + s.statusWidth(dc) + gap*2
	}
	procReleaseDC.Call(s.bar, dc)
	s.w, s.h = x-gap+pad, bh+pad*2
	if len(s.buttons) == 0 {
		s.w = x + pad
	}
	s.place()
	procInvalidateRect.Call(s.bar, 0, 0)
}

func (s *captureSession) statusWidth(dc uintptr) int32 {
	return max(textWidth(dc, s.status, font(s.px(13), 500)), s.px(90)) + s.px(16)
}

func (s *captureSession) place() {
	vs := virtualScreen()
	r := s.region
	gap := borderWidth() + s.px(10)
	x := min(max(r.right-s.w, vs.left), vs.right-s.w)
	y := r.bottom + gap
	if y+s.h > vs.bottom {
		y = r.top - gap - s.h
	}
	if y < vs.top {
		y = r.bottom - s.h - s.px(16)
		x = min(max(r.right-s.w-s.px(16), vs.left), vs.right-s.w)
	}
	procSetWindowPos.Call(s.bar, hwndTopmost, uintptr(x), uintptr(y), uintptr(s.w), uintptr(s.h), swpNoActivate)
	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(s.w+1), uintptr(s.h+1), uintptr(s.px(16)), uintptr(s.px(16)))
	procSetWindowRgn.Call(s.bar, rgn, 1)
}

func (s *captureSession) paint(hdc uintptr) {
	c := newCanvas(s.w, s.h)
	if c == nil {
		return
	}
	defer c.free()
	dc := c.dc
	fill(dc, rect{0, 0, s.w, s.h}, rgbColor(11, 11, 11))
	roundBox(dc, rect{0, 0, s.w, s.h}, s.px(16), rgbColor(11, 11, 11), rgbColor(48, 48, 48), true)
	f := font(s.px(13), 600)
	for i, b := range s.buttons {
		bg, fg := rgbColor(28, 28, 28), rgbColor(242, 242, 242)
		if b.primary {
			bg, fg = rgbColor(255, 255, 255), rgbColor(0, 0, 0)
			if i == s.hover {
				bg = rgbColor(225, 225, 225)
			}
		} else if i == s.hover {
			bg = rgbColor(48, 48, 48)
		}
		roundBox(dc, b.r, s.px(10), bg, 0, false)
		drawText(dc, b.label, b.r, f, fg, dtCenter)
	}
	sx := s.px(8)
	for _, b := range s.buttons {
		if b.id != "close" {
			sx = b.r.right + s.px(10)
		}
	}
	sr := rect{sx, 0, s.w - s.px(8), s.h}
	if len(s.buttons) > 0 && s.buttons[len(s.buttons)-1].id == "close" {
		sr.right = s.buttons[len(s.buttons)-1].r.left - s.px(6)
	}
	if s.phase == "recording" {
		cx, cy := sx+s.px(4), s.h/2
		col := rgbColor(255, 255, 255)
		if !s.pulse {
			col = rgbColor(90, 90, 90)
		}
		disc(dc, cx, cy, s.px(4), col)
		sr.left += s.px(14)
	}
	drawText(dc, s.status, sr, font(s.px(13), 500), rgbColor(170, 170, 170), dtLeft)
	blit(hdc, 0, 0, s.w, s.h, dc, 0, 0)
}

func (s *captureSession) setPhase(p string) {
	s.phase = p
	s.layout()
	procInvalidateRect.Call(s.border, 0, 0)
	st := s.state()
	st.Phase = p
	if s.rec != nil {
		st.Elapsed, st.Frames = s.rec.elapsed(), s.rec.frames()
	}
	Default.setCapture(st)
}

func (s *captureSession) state() CaptureState {
	st := CaptureState{Phase: s.phase, Format: s.format, Width: int(s.region.w()), Height: int(s.region.h())}
	if st.Format == "" {
		st.Format = Default.Store.Get().Format
	}
	if s.rec != nil {
		st.Elapsed, st.Frames = s.rec.elapsed(), s.rec.frames()
	}
	st.Audio = s.vsink != nil && s.vsink.audio
	return st
}

func (s *captureSession) toggleRecord(format string) {
	switch s.phase {
	case "ready":
		cfg := Default.Store.Get()
		if format == "" {
			format = cfg.Format
		}
		if err := s.begin(format, cfg); err != nil {
			notify("Não foi possível gravar", err.Error())
			closeSession()
			return
		}
		s.setPhase("recording")
	case "recording", "paused":
		s.finish()
	}
}

func (s *captureSession) begin(format string, cfg Settings) error {
	w, h := s.region.w(), s.region.h()
	s.format = format
	if format == "gif" {
		store, err := gifs.NewFrames(filepath.Join(Default.TempDir(), "rec-"+RandomID()+".bin"), int(w), int(h))
		if err != nil {
			return err
		}
		s.sink = gifSink{store}
		rec, err := startRecorder(s.region, w, h, s.sink, min(cfg.FPS, 50), cfg.MaxSeconds*1000, cfg.Cursor)
		if err != nil {
			return err
		}
		s.rec = rec
		return nil
	}
	dir, err := Default.outputDir()
	if err != nil {
		return err
	}
	ow, oh := videoSize(w, h)
	path := uniquePath(dir, timestampName("Looking Glass", "mp4"))
	vs, err := newVideoSink(path, ow, oh, cfg.FPS, cfg.VideoQuality, cfg.SystemAudio, cfg.Microphone)
	if err != nil {
		return err
	}
	if vs.warning != "" {
		notify("Looking Glass", vs.warning)
	}
	s.sink, s.vsink = vs, vs
	rec, err := startRecorder(s.region, ow, oh, vs, cfg.FPS, cfg.VideoMinutes*60_000, cfg.Cursor)
	if err != nil {
		return err
	}
	s.rec = rec
	return nil
}

func (s *captureSession) finish() {
	rec := s.rec
	s.setPhase("encoding")
	s.status = "Finalizando…"
	s.layout()
	go func() {
		err := rec.stop()
		if err == nil && rec.frames() < 2 {
			err = fmt.Errorf("gravação curta demais")
		}
		if err != nil {
			s.sink.Remove()
			onUI(func() {
				notify("Gravação descartada", err.Error())
				closeSession()
			})
			return
		}
		var it Item
		if s.vsink != nil {
			ms := rec.elapsed()
			it = Default.addItem(Item{Kind: "video", Path: s.vsink.path, Width: s.vsink.w, Height: s.vsink.h, Frames: rec.frames(), Duration: ms})
		} else {
			store := s.sink.(gifSink).Frames
			it, err = Default.saveRecording(store, func(v float64) {
				onUI(func() {
					if active == s {
						s.status = fmt.Sprintf("Gerando GIF  %d%%", int(v*100))
						s.layout()
						st := Default.Capture()
						st.Progress = v
						Default.setCapture(st)
					}
				})
			})
			store.Remove()
		}
		onUI(func() {
			if err != nil {
				notify("Falha ao salvar", err.Error())
				closeSession()
				return
			}
			title := "GIF salvo"
			if s.vsink != nil {
				title = "Vídeo salvo"
			}
			notify(title, fmt.Sprintf("%s · %s", it.Name, humanBytes(it.Bytes)))
			if active == s {
				s.status = "Salvo  ·  " + humanBytes(it.Bytes)
				s.layout()
			}
			time.AfterFunc(900*time.Millisecond, func() {
				onUI(func() {
					if active == s {
						closeSession()
					}
				})
			})
		})
	}()
}

func (s *captureSession) togglePause() {
	if s.rec == nil {
		return
	}
	if s.phase == "recording" {
		s.rec.setPaused(true)
		if s.vsink != nil {
			s.vsink.setPaused(true)
		}
		s.setPhase("paused")
	} else if s.phase == "paused" {
		s.rec.setPaused(false)
		if s.vsink != nil {
			s.vsink.setPaused(false)
		}
		s.setPhase("recording")
	}
}

func (s *captureSession) savePNG() {
	c := grabScreen(s.region)
	if c == nil {
		notify("Looking Glass", "Não foi possível capturar a região.")
		return
	}
	img := canvasImage(c, rect{0, 0, s.region.w(), s.region.h()})
	c.free()
	closeSession()
	deliverShot(img)
}

func (s *captureSession) click(id string) {
	switch id {
	case "mp4", "gif", "rec":
		if id == "rec" {
			id = ""
		}
		s.toggleRecord(id)
	case "pause":
		s.togglePause()
	case "png":
		s.savePNG()
	case "redo":
		minimized := s.minimized
		s.minimized = false
		closeSession()
		Default.setCapture(CaptureState{Phase: "picking"})
		time.AfterFunc(150*time.Millisecond, func() { onUI(func() { openPicker(minimized, false) }) })
	case "close":
		closeSession()
	}
}

func closeSession() {
	s := active
	if s == nil {
		return
	}
	active = nil
	if s.rec != nil && s.phase != "encoding" {
		go func() {
			s.rec.stop()
			s.sink.Remove()
		}()
	}
	procKillTimer.Call(s.bar, 1)
	procDestroyWindow.Call(s.bar)
	procDestroyWindow.Call(s.border)
	if s.minimized {
		restoreAppWindows()
	}
	Default.setCapture(CaptureState{Phase: "idle"})
}

func (s *captureSession) tick() {
	if s.rec == nil || (s.phase != "recording" && s.phase != "paused") {
		return
	}
	if s.rec.finished() {
		s.finish()
		return
	}
	s.pulse = !s.pulse
	s.layout()
	procInvalidateRect.Call(s.border, 0, 0)
	Default.setCapture(s.state())
}

func borderWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	defer guard("a borda")
	if msg == wmPaint {
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, ptrOf(&ps))
		col := rgbColor(255, 255, 255)
		if s := active; s != nil && s.border == hwnd {
			switch {
			case s.phase == "recording" && !s.pulse:
				col = rgbColor(150, 150, 150)
			case s.phase == "paused", s.phase == "encoding":
				col = rgbColor(90, 90, 90)
			}
		}
		fill(hdc, rect{0, 0, 30000, 30000}, col)
		procEndPaint.Call(hwnd, ptrOf(&ps))
		return 0
	}
	if msg == wmNCHitTest {
		return ^uintptr(0)
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (s *captureSession) buttonAt(x, y int32) int {
	for i, b := range s.buttons {
		if contains(b.r, point{x, y}) {
			return i
		}
	}
	return -1
}

func barWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	defer guard("a barra de gravação")
	s := active
	if s == nil || s.bar != hwnd {
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return r
	}
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, ptrOf(&ps))
		s.paint(hdc)
		procEndPaint.Call(hwnd, ptrOf(&ps))
		return 0
	case wmNCHitTest:
		var wr rect
		user32.NewProc("GetWindowRect").Call(hwnd, ptrOf(&wr))
		x, y := loword(lParam)-wr.left, hiword(lParam)-wr.top
		if s.buttonAt(x, y) >= 0 {
			return htClient
		}
		return htCaption
	case wmMouseMove:
		if !s.tracking {
			tme := trackMouseEvent{flags: tmeLeave, hwnd: hwnd}
			tme.cbSize = uint32(24)
			procTrackMouseEvent.Call(ptrOf(&tme))
			s.tracking = true
		}
		if h := s.buttonAt(loword(lParam), hiword(lParam)); h != s.hover {
			s.hover = h
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseLeave, 0x02A2:
		s.tracking = false
		if s.hover != -1 {
			s.hover = -1
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonUp:
		if i := s.buttonAt(loword(lParam), hiword(lParam)); i >= 0 {
			s.click(s.buttons[i].id)
		}
		return 0
	case wmKeyDown:
		switch wParam {
		case vkEscape:
			closeSession()
		case vkReturn, vkSpace:
			s.toggleRecord("")
		}
		return 0
	case wmTimer:
		s.tick()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func humanBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%d KB", b>>10)
	}
	return fmt.Sprintf("%d B", b)
}
