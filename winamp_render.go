package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/winamp"
)

func drawSheetRect(p *ui.Painter, origin ui.Point, sheet *winampSheet, src, dst image.Rectangle, scale float32) {
	if p == nil || sheet == nil || sheet.bmp == nil || sheet.w <= 0 || sheet.h <= 0 {
		return
	}
	clipped := src.Intersect(image.Rect(0, 0, sheet.w, sheet.h))
	if clipped.Empty() || dst.Empty() {
		return
	}
	srcRect := ui.Rect{
		X: float32(clipped.Min.X),
		Y: float32(clipped.Min.Y),
		W: float32(clipped.Dx()),
		H: float32(clipped.Dy()),
	}
	dstRect := ui.Rect{
		X: origin.X + float32(dst.Min.X)*scale,
		Y: origin.Y + float32(dst.Min.Y)*scale,
		W: float32(clipped.Dx()) * scale,
		H: float32(clipped.Dy()) * scale,
	}
	if clipped.Dx() == src.Dx() && clipped.Dy() == src.Dy() {
		dstRect.W = float32(dst.Dx()) * scale
		dstRect.H = float32(dst.Dy()) * scale
	}
	p.ImageRegion(sheet.bmp, srcRect, dstRect)
}

func visStyleColor(c color.RGBA) s.Color {
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255.0)
}

func (a *app) isWinampPaneActive(pane string) bool {
	cur := a.winamp.activeWindow.Peek()
	return cur == pane || cur == "unified"
}

func (a *app) winampMainView() {
	root := ui.Box().Key("winamp-main-root").
		Style(
			s.Width(func() float32 { a.t.settings.Get(); w, _ := a.winampMainDimensions(); return float32(w) }),
			s.Height(func() float32 { a.t.settings.Get(); _, h := a.winampMainDimensions(); return float32(h) }),
			s.Background(s.Transparent),
		).
		OnFileDrop(a.winampDropFiles).
		OnKey(a.winampMainKey)

	root.Children(func() {
		a.winampMainPane()
		ui.Show(a.winamp.menuOpen, func() {
			a.winampMenuOverlay()
		})
	})
}

func (a *app) winampUnifiedView() {
	a.ensureWinampSkinLoaded()
	a.winampPlaylistLogicalSize()

	root := ui.Box().Key("winamp-unified-root").
		Style(
			s.Width(func() float32 {
				a.t.settings.Get()
				a.winamp.plSize.Get()
				w, _ := a.winampUnifiedDimensions()
				return float32(w)
			}),
			s.Height(func() float32 {
				a.t.settings.Get()
				a.winamp.plSize.Get()
				_, h := a.winampUnifiedDimensions()
				return float32(h)
			}),
			s.Background(s.Transparent),
		).
		OnFileDrop(a.winampDropFiles).
		OnKey(a.winampUnifiedKey)

	root.Children(func() {
		ui.Column().Key("winamp-unified-stack").
			Style(s.Align(s.Start)).
			Children(func() {
				a.winampMainPane()
				ui.Show(func() bool { a.t.settings.Get(); return a.settings.WinampShowEQ }, func() {
					a.winampEQPane()
				})
				ui.Show(func() bool { a.t.settings.Get(); return a.settings.WinampShowPlaylist }, func() {
					a.winampPlaylistPane()
				})
			})

		ui.Show(a.winamp.menuOpen, func() {
			a.winampMenuOverlay()
		})
	})
}

func (a *app) winampMainPane() {
	c := ui.Current()
	a.ensureWinampSkinLoaded()
	a.setupWinampMarqueeWatcher(c)
	a.setupWinampVisWatcher(c)

	var releasedSkin *winampSkinAssets
	pane := ui.Box().Key("winamp-main").
		Style(
			s.Width(func() float32 { a.t.settings.Get(); w, _ := a.winampMainDimensions(); return float32(w) }),
			s.Height(func() float32 { a.t.settings.Get(); _, h := a.winampMainDimensions(); return float32(h) }),
			s.Background(s.Transparent),
		).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY == 0 {
				return false
			}
			step := 3.0
			if ev.DY < 0 {
				step = -3.0
			}
			a.on(func() {
				a.setVolume(a.volume + step)
				a.saveSettings()
			})()
			return true
		})

	ui.Effect(func() {
		a.t.settings.Get()
		a.t.winamp.Get()
		a.winamp.activeWindow.Get()
		a.winamp.pressedTarget.Get()
		a.engine.Get()
		a.shuffle.Get()
		a.repeat.Get()
		a.vol.Get()
		a.total.Get()
		a.pos.Get()
		a.winamp.scrubPreview.Get()
		a.winamp.remainingTime.Get()
		a.current.Get()
		a.winamp.marqueeOffset.Get()
		a.winamp.visFrame.Get()
		pane.Repaint()
	})

	pane.Draw(func(p *ui.Painter, bounds ui.Rect) {
		skin := a.winamp.skin
		if skin == nil {
			return
		}
		origin := ui.Point{X: bounds.X, Y: bounds.Y}
		scale := float32(a.winampScale())
		active := a.isWinampPaneActive("main")
		pressed := a.winamp.pressedTarget.Peek()
		shaded := a.settings.WinampShade

		a.drawWinampMainSprites(p, origin, skin, scale, active, shaded, pressed)
		if !shaded {
			a.drawWinampVisualizer(p, origin, skin, scale)
		}
		if skin != releasedSkin {
			releasedSkin = skin
			c.After(16*time.Millisecond, func() {
				if a.winamp.skin == skin {
					skin.releaseMainPixels()
				}
			})
		}
	})

	pane.Children(func() {
		region(a, "winamp main controls", func() struct {
			shaded bool
			scale  float64
			skinV  uint64
		} {
			a.t.settings.Get()
			return struct {
				shaded bool
				scale  float64
				skinV  uint64
			}{a.settings.WinampShade, a.winampScale(), a.t.winamp.Get()}
		}, func(k struct {
			shaded bool
			scale  float64
			skinV  uint64
		},
		) {
			sc := float32(k.scale)
			a.buildWinampMainControls(sc, k.shaded)
		})
	})
}

func (a *app) setupWinampMarqueeWatcher(c *ui.Context) {
	var cancel func()
	stopTimer := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	var schedule func()
	schedule = func() {
		stopTimer()
		eng := a.engine.Peek()
		title := a.winampMarqueeTitle()
		if !eng.playing || utf8.RuneCountInString(title) <= 29 || !a.settings.WinampMode {
			a.winamp.marqueeOffset.Set(0)
			return
		}
		cancel = c.After(winampMarqueeStep, func() {
			cancel = nil
			a.winamp.marqueeOffset.Set(a.winamp.marqueeOffset.Peek() + 1)
			schedule()
		})
	}
	ui.Watch(func() struct {
		playing bool
		id      string
		mode    bool
	} {
		eng := a.engine.Get()
		item := a.current.Get()
		a.t.settings.Get()
		return struct {
			playing bool
			id      string
			mode    bool
		}{eng.playing, item.VideoID + "|" + item.Title, a.settings.WinampMode}
	}, func(_, _ struct {
		playing bool
		id      string
		mode    bool
	},
	) {
		a.winamp.marqueeOffset.Set(0)
		schedule()
	})
	ui.OnCleanup(stopTimer)
}

func (a *app) setupWinampVisWatcher(c *ui.Context) {
	var cancel func()
	stopTimer := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	var schedule func()
	schedule = func() {
		stopTimer()
		if !a.settings.WinampMode || a.settings.WinampShade || a.winamp.hidden || a.winampVisMode() == winamp.VisOff {
			a.winamp.visAnalyzer.Reset()
			a.winamp.visLastTick = time.Time{}
			return
		}
		playing := a.engine.Peek().playing
		if !playing {
			// Run decay ticks briefly until levels settle at zero, then stay idle.
			if a.winamp.visLastTick.IsZero() {
				return
			}
		}
		cancel = c.After(winampVisTickInterval, func() {
			cancel = nil
			if !a.settings.WinampMode || a.settings.WinampShade || a.winamp.hidden || a.winampVisMode() == winamp.VisOff {
				return
			}
			now := time.Now()
			dt := winampVisTickInterval.Seconds()
			if !a.winamp.visLastTick.IsZero() {
				dt = now.Sub(a.winamp.visLastTick).Seconds()
			}
			a.winamp.visLastTick = now
			active := a.stepWinampVisualizer(dt)
			if a.player.Playing() || a.engine.Peek().playing || active {
				schedule()
			} else {
				a.winamp.visLastTick = time.Time{}
			}
		})
	}

	ui.Watch(func() struct {
		playing bool
		mode    bool
		shaded  bool
		hidden  bool
		vis     string
	} {
		eng := a.engine.Get()
		a.t.settings.Get()
		a.t.winamp.Get()
		return struct {
			playing bool
			mode    bool
			shaded  bool
			hidden  bool
			vis     string
		}{eng.playing, a.settings.WinampMode, a.settings.WinampShade, a.winamp.hidden, string(a.winampVisMode())}
	}, func(_, cur struct {
		playing bool
		mode    bool
		shaded  bool
		hidden  bool
		vis     string
	},
	) {
		if cur.playing {
			a.winamp.visLastTick = time.Now()
		}
		schedule()
	})
	ui.OnCleanup(stopTimer)
}

func (a *app) drawWinampMainSprites(p *ui.Painter, origin ui.Point, skin *winampSkinAssets, scale float32, active, shaded bool, pressed winamp.TargetID) {
	// Titlebar (normal active/inactive or windowshade active/inactive)
	tbY := 0
	if shaded {
		tbY = 29
		if !active {
			tbY = 42
		}
	} else if !active {
		tbY = 15
	}
	drawSheetRect(p, origin, skin.titlebar, image.Rect(27, tbY, 302, tbY+14), winamp.MainTitlebarRect, scale)

	// Titlebar sysmenu / minimize / shade / close buttons.
	drawTBBtn := func(srcX int, target winamp.TargetID, dst image.Rectangle) {
		sy := 0
		if pressed == target {
			sy = 9
		}
		drawSheetRect(p, origin, skin.titlebar, image.Rect(srcX, sy, srcX+9, sy+9), dst, scale)
	}
	drawTBBtn(0, winamp.TargetMenu, winamp.MainMenuRect)
	drawTBBtn(9, winamp.TargetMinimize, winamp.MainMinimizeRect)
	drawTBBtn(18, winamp.TargetClose, winamp.MainCloseRect)

	shadeSrcY := 18
	if shaded {
		shadeSrcY = 27
	}
	shadeSrcX := 0
	if pressed == winamp.TargetShade {
		shadeSrcX = 9
	}
	drawSheetRect(p, origin, skin.titlebar, image.Rect(shadeSrcX, shadeSrcY, shadeSrcX+9, shadeSrcY+9), winamp.MainShadeRect, scale)

	if shaded {
		a.drawWinampClockDigits(p, origin, skin, scale, winamp.MainShadeClockRect.Min.X, winamp.MainShadeClockRect.Min.Y, true)
		return
	}

	// Main player chassis.
	drawSheetRect(p, origin, skin.main, image.Rect(0, 0, winamp.MainWidth, winamp.MainHeight), image.Rect(0, 0, winamp.MainWidth, winamp.MainHeight), scale)
	// Redraw titlebar cleanly atop main.bmp just like Winamp 2.x.
	drawSheetRect(p, origin, skin.titlebar, image.Rect(27, tbY, 302, tbY+14), winamp.MainTitlebarRect, scale)
	drawTBBtn(0, winamp.TargetMenu, winamp.MainMenuRect)
	drawTBBtn(9, winamp.TargetMinimize, winamp.MainMinimizeRect)
	drawTBBtn(18, winamp.TargetClose, winamp.MainCloseRect)
	drawSheetRect(p, origin, skin.titlebar, image.Rect(shadeSrcX, shadeSrcY, shadeSrcX+9, shadeSrcY+9), winamp.MainShadeRect, scale)

	// Clutter bar (highlight 'D' when 2x scale is active).
	drawSheetRect(p, origin, skin.titlebar, image.Rect(304, 0, 312, 43), winamp.MainClutterRect, scale)
	if a.winampScale() >= settings.MaxWinampScale {
		drawSheetRect(p, origin, skin.titlebar, image.Rect(336, 44, 344, 87), image.Rect(10, 47, 18, 55), scale)
	}

	// Transport buttons (cbuttons.bmp).
	drawCB := func(sx, w, h int, target winamp.TargetID, dst image.Rectangle) {
		sy := 0
		if pressed == target {
			sy = 18
		}
		drawSheetRect(p, origin, skin.cbuttons, image.Rect(sx, sy, sx+w, sy+h), dst, scale)
	}
	drawCB(0, 23, 18, winamp.TargetPrev, winamp.MainPrevRect)
	drawCB(23, 23, 18, winamp.TargetPlay, winamp.MainPlayRect)
	drawCB(46, 23, 18, winamp.TargetPause, winamp.MainPauseRect)
	drawCB(69, 23, 18, winamp.TargetStop, winamp.MainStopRect)
	drawCB(92, 22, 18, winamp.TargetNext, winamp.MainNextRect)
	drawCB(114, 22, 16, winamp.TargetEject, winamp.MainEjectRect)

	// Playback state indicator (playpaus.bmp).
	eng := a.engine.Peek()
	ppX := 18 // stop
	switch {
	case eng.playing:
		ppX = 0
	case a.player.Paused():
		ppX = 9
	}
	drawSheetRect(p, origin, skin.playpaus, image.Rect(ppX, 0, ppX+9, 9), image.Rect(24, 28, 33, 37), scale)

	// Mono / Stereo indicators (Meiro outputs 48kHz stereo PCM).
	drawSheetRect(p, origin, skin.monoster, image.Rect(0, 0, 29, 12), image.Rect(239, 41, 268, 53), scale)
	drawSheetRect(p, origin, skin.monoster, image.Rect(29, 12, 56, 24), image.Rect(212, 41, 239, 53), scale)

	// Shuffle / Repeat / EQ / PL toggles (shufrep.bmp).
	shufOn := a.shuffle.Peek()
	shufY := 0
	if shufOn {
		shufY = 30
	}
	if pressed == winamp.TargetShuffle {
		shufY += 15
	}
	drawSheetRect(p, origin, skin.shufrep, image.Rect(28, shufY, 74, shufY+15), winamp.MainShuffleRect, scale)

	repOn := a.repeat.Peek() != repeatOff
	repY := 0
	if repOn {
		repY = 30
	}
	if pressed == winamp.TargetRepeat {
		repY += 15
	}
	drawSheetRect(p, origin, skin.shufrep, image.Rect(0, repY, 28, repY+15), winamp.MainRepeatRect, scale)

	eqX := 0
	if pressed == winamp.TargetToggleEQ {
		eqX = 46
	}
	eqY := 61
	if a.settings.WinampShowEQ {
		eqY = 73
	}
	drawSheetRect(p, origin, skin.shufrep, image.Rect(eqX, eqY, eqX+23, eqY+12), winamp.MainEQToggle, scale)

	plX := 23
	if pressed == winamp.TargetTogglePlaylist {
		plX = 69
	}
	plY := 61
	if a.settings.WinampShowPlaylist {
		plY = 73
	}
	drawSheetRect(p, origin, skin.shufrep, image.Rect(plX, plY, plX+23, plY+12), winamp.MainPLToggle, scale)

	// Volume slider (volume.bmp).
	volVal := a.vol.Peek()
	volFrame := winamp.VolumeFrameIndex(volVal)
	drawSheetRect(p, origin, skin.volume, image.Rect(0, volFrame*15, 68, volFrame*15+13), winamp.MainVolumeRect, scale)
	volThumbSrcX := 15
	if pressed == winamp.TargetVolume {
		volThumbSrcX = 0
	}
	volThumbX := 107 + winamp.VolumeThumbOffsetX(volVal)
	drawSheetRect(p, origin, skin.volume, image.Rect(volThumbSrcX, 422, volThumbSrcX+14, 433), image.Rect(volThumbX, 58, volThumbX+14, 69), scale)

	// Balance slider (centered, static — Meiro has no balance pan DSP).
	drawSheetRect(p, origin, skin.balance, image.Rect(9, 0, 47, 13), image.Rect(177, 57, 215, 70), scale)
	drawSheetRect(p, origin, skin.balance, image.Rect(15, 422, 29, 433), image.Rect(177+12, 58, 177+26, 69), scale)

	// Seek / Position bar (posbar.bmp).
	drawSheetRect(p, origin, skin.posbar, image.Rect(0, 0, 248, 10), winamp.MainPosBarRect, scale)
	totalSec := a.total.Peek().Seconds()
	if totalSec > 0 {
		posSec := a.pos.Peek()
		if a.winamp.scrubbing {
			posSec = a.winamp.scrubPreview.Peek()
		}
		progress := min(max(posSec/totalSec, 0), 1)
		thumbOff := winamp.PosBarThumbX(progress)
		posSrcX := 248
		if pressed == winamp.TargetSeek {
			posSrcX = 278
		}
		tx := winamp.MainPosBarRect.Min.X + thumbOff
		drawSheetRect(p, origin, skin.posbar, image.Rect(posSrcX, 0, posSrcX+29, 10), image.Rect(tx, 72, tx+29, 82), scale)
	}

	// Time digits + Track marquee + kbps / 48 kHz readout.
	a.drawWinampClockDigits(p, origin, skin, scale, 36, 26, false)
	a.drawWinampTitleTicker(p, origin, skin, scale)
	a.drawWinampAudioSpecs(p, origin, skin, scale)
}

func (a *app) drawWinampVisualizer(p *ui.Painter, origin ui.Point, skin *winampSkinAssets, scale float32) {
	mode := a.winampVisMode()
	if mode == winamp.VisOff || skin == nil {
		return
	}
	vx := origin.X + float32(winamp.MainVisRect.Min.X)*scale
	vy := origin.Y + float32(winamp.MainVisRect.Min.Y)*scale
	vw := float32(winamp.MainVisRect.Dx()) * scale
	vh := float32(winamp.MainVisRect.Dy()) * scale

	p.Fill(ui.Rect{X: vx, Y: vy, W: vw, H: vh}, visStyleColor(skin.visColor[0]), 0)

	switch mode {
	case winamp.VisSpectrum:
		const visRows = 16
		bw := max(float32(1), 3*scale)
		rowH := max(float32(1), scale)
		for i := range winamp.VisBarCount {
			bx := vx + float32(i*4)*scale
			rows := min(visRows, max(0, int(math.Round(a.winamp.visAnalyzer.Bars[i]*visRows))))
			for row := range rows {
				ry := vy + vh - float32(row+1)*scale
				col := skin.visColor[17-row]
				p.Fill(ui.Rect{X: bx, Y: ry, W: bw, H: rowH}, visStyleColor(col), 0)
			}
			peakVal := a.winamp.visAnalyzer.Peaks[i]
			if peakVal > 0.01 {
				peakRow := min(visRows-1, max(0, int(math.Round(peakVal*float64(visRows-1)))))
				py := vy + vh - float32(peakRow+1)*scale
				p.Fill(ui.Rect{X: bx, Y: py, W: bw, H: rowH}, visStyleColor(skin.visColor[23]), 0)
			}
		}

	case winamp.VisWaveform:
		cy := vy + vh*0.5
		p.Line(vx, cy, vx+vw, cy, max(1, scale*0.5), visStyleColor(skin.visColor[1]))
		for i := range winamp.VisWaveSamples - 1 {
			s0 := a.winamp.visAnalyzer.Wave[i]
			s1 := a.winamp.visAnalyzer.Wave[i+1]
			x0 := vx + (float32(i)+0.5)*scale
			x1 := vx + (float32(i+1)+0.5)*scale
			y0 := cy - s0*(vh*0.44)
			y1 := cy - s1*(vh*0.44)
			ampIdx := min(4, max(0, int(math.Abs(float64(s0))*5)))
			col := skin.visColor[18+ampIdx]
			p.Line(x0, y0, x1, y1, max(1, scale*0.9), visStyleColor(col))
		}

	case winamp.VisVU:
		const vuSegs = 19
		drawBar := func(topY, level, peak float64) {
			barH := 5.5 * scale
			segW := max(float32(1), 3*scale)
			activeSegs := min(vuSegs, max(0, int(math.Round(level*vuSegs))))
			for k := range vuSegs {
				sx := vx + float32(k*4)*scale
				col := visStyleColor(skin.visColor[1])
				if k < activeSegs {
					palIdx := 17 - min(15, k*15/(vuSegs-1))
					col = visStyleColor(skin.visColor[palIdx])
				}
				p.Fill(ui.Rect{X: sx, Y: float32(topY), W: segW, H: barH}, col, 0)
			}
			if peak > 0.01 {
				peakSeg := min(vuSegs-1, max(0, int(math.Round(peak*float64(vuSegs-1)))))
				px := vx + float32(peakSeg*4)*scale
				p.Fill(ui.Rect{X: px, Y: float32(topY), W: segW, H: barH}, visStyleColor(skin.visColor[23]), 0)
			}
		}
		drawBar(float64(vy+2*scale), a.winamp.visAnalyzer.VULeft, a.winamp.visAnalyzer.VUPeakL)
		drawBar(float64(vy+9*scale), a.winamp.visAnalyzer.VURight, a.winamp.visAnalyzer.VUPeakR)

	case winamp.VisOff:
	}
}

func (a *app) drawWinampClockDigits(p *ui.Painter, origin ui.Point, skin *winampSkinAssets, scale float32, startX, y int, mini bool) {
	total := a.total.Peek()
	pos := a.pos.Peek()
	if a.winamp.scrubbing {
		pos = a.winamp.scrubPreview.Peek()
	}
	secs := int(pos)
	neg := false
	if a.winamp.remainingTime.Peek() && total > 0 {
		rem := int(total.Seconds()) - secs
		if rem < 0 {
			rem = 0
		}
		secs = rem
		neg = true
	}
	if secs < 0 {
		secs = 0
	}
	mins := secs / 60
	remSecs := secs % 60
	if mins > 99 {
		mins = 99
	}

	if mini {
		str := fmt.Sprintf("%02d:%02d", mins, remSecs)
		if neg {
			str = "-" + str
		}
		drawBitmapString(p, origin, skin, str, winamp.MainShadeClockRect, scale)
		return
	}

	if skin.numbers == nil {
		return
	}
	sign := byte(' ')
	if neg {
		sign = '-'
	}
	digits := [5]struct {
		ch byte
		x  int
	}{
		{sign, startX},
		{byte('0' + (mins/10)%10), startX + 12},
		{byte('0' + mins%10), startX + 24},
		{byte('0' + (remSecs/10)%10), startX + 42},
		{byte('0' + remSecs%10), startX + 54},
	}
	for _, d := range digits {
		src := winamp.DigitGlyphRect(d.ch, skin.numbers.w)
		drawSheetRect(p, origin, skin.numbers, src, image.Rect(d.x, y, d.x+9, y+13), scale)
	}
}

func (a *app) drawWinampTitleTicker(p *ui.Painter, origin ui.Point, skin *winampSkinAssets, scale float32) {
	item := a.current.Peek()
	raw := winamp.FormatMarqueeText(item.Title, shownSubtitle(item))
	if item.VideoID != "" && a.total.Peek() > 0 {
		raw = fmt.Sprintf("%s (%s)", raw, clock(a.total.Peek()))
	}

	maxChars := 30
	runes := []rune(raw)
	display := raw
	if len(runes) > maxChars {
		padded := slices.Concat(runes, []rune(" *** "))
		off := a.winamp.marqueeOffset.Peek() % len(padded)
		rotated := slices.Concat(padded[off:], padded[:off])
		display = string(rotated[:min(len(rotated), maxChars)])
	}

	drawBitmapString(p, origin, skin, display, winamp.MainTitleRect, scale)
}

func (a *app) drawWinampAudioSpecs(p *ui.Painter, origin ui.Point, skin *winampSkinAssets, scale float32) {
	kbps := "128"
	if a.current.Peek().VideoID == "" {
		kbps = "---"
	}
	drawBitmapString(p, origin, skin, kbps, winamp.MainKBPSRect, scale)
	drawBitmapString(p, origin, skin, "48", winamp.MainKHZRect, scale)
}

func drawBitmapString(p *ui.Painter, origin ui.Point, skin *winampSkinAssets, str string, dst image.Rectangle, scale float32) {
	if p == nil || skin == nil {
		return
	}
	if !winamp.IsASCIIPrintable(str) || skin.text == nil {
		clipRect := ui.Rect{
			X: origin.X + float32(dst.Min.X)*scale,
			Y: origin.Y + float32(dst.Min.Y)*scale,
			W: float32(dst.Dx()) * scale,
			H: float32(dst.Dy()) * scale,
		}
		p.Clip(clipRect, 0, func() {
			layout := p.ShapeText(str, s.Of(s.FontSize(6.5*scale), s.NoWrap(true)), clipRect.W*4)
			p.Text(layout, clipRect.X, clipRect.Y-1*scale, s.RGB(skin.pledit.Normal.R, skin.pledit.Normal.G, skin.pledit.Normal.B))
		})
		return
	}

	x := dst.Min.X
	for i := range len(str) {
		if x+5 > dst.Max.X {
			break
		}
		glyph := winamp.TextGlyphRect(str[i])
		drawSheetRect(p, origin, skin.text, glyph, image.Rect(x, dst.Min.Y, x+5, dst.Min.Y+6), scale)
		x += 5
	}
}

func (a *app) buildWinampMainControls(scale float32, shaded bool) {
	placeBtn := func(id winamp.TargetID, r image.Rectangle, label string) {
		a.winampHitBox(id, r, scale, label, func() { a.on(func() { a.triggerWinampTarget(id) })() })
	}

	// Draggable titlebar sits behind titlebar buttons.
	ui.Box().Key("winamp-titlebar").
		Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(float32(winamp.MainWidth)*scale), s.Height(float32(winamp.MainShadeHeight)*scale)).
		DragWindow().
		OnWindowDoubleClick(func() { a.on(a.toggleWinampShade)() }).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 1 {
				a.winamp.menuOpen.Set(!a.winamp.menuOpen.Peek())
			}
		})

	placeBtn(winamp.TargetMenu, winamp.MainMenuRect, "Winamp Menu")
	placeBtn(winamp.TargetMinimize, winamp.MainMinimizeRect, "Winamp Minimize")
	placeBtn(winamp.TargetShade, winamp.MainShadeRect, "Winamp Shade")
	placeBtn(winamp.TargetClose, winamp.MainCloseRect, "Winamp Close")

	if shaded {
		placeBtn(winamp.TargetTimeMode, winamp.MainShadeClockRect, "Winamp Time Mode")
		placeBtn(winamp.TargetPrev, winamp.MainShadePrevRect, "Previous")
		placeBtn(winamp.TargetPlay, winamp.MainShadePlayRect, "Play")
		placeBtn(winamp.TargetPause, winamp.MainShadePauseRect, "Pause")
		placeBtn(winamp.TargetStop, winamp.MainShadeStopRect, "Stop")
		placeBtn(winamp.TargetNext, winamp.MainShadeNextRect, "Next")
		placeBtn(winamp.TargetEject, winamp.MainShadeEjectRect, "Eject")
		return
	}

	// Background right-click area sits above the visualizer and behind the clock.
	ui.Box().Key("winamp-bg-menu").
		Style(s.Position(s.Absolute), s.Left(24*scale), s.Top(24*scale), s.Width(80*scale), s.Height(19*scale)).
		PassThrough(false).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 1 {
				a.winamp.menuOpen.Set(!a.winamp.menuOpen.Peek())
			}
		})

	placeBtn(winamp.TargetClutterBrowser, winamp.MainClutterOptionsRect, "Skin Options")
	placeBtn(winamp.TargetClutterDouble, winamp.MainClutterDoubleRect, "Double Size")
	placeBtn(winamp.TargetTimeMode, winamp.MainTimeRect, "Winamp Time Mode")
	placeBtn(winamp.TargetVisualizer, winamp.MainVisRect, "Visualizer")

	placeBtn(winamp.TargetPrev, winamp.MainPrevRect, "Previous")
	placeBtn(winamp.TargetPlay, winamp.MainPlayRect, "Play")
	placeBtn(winamp.TargetPause, winamp.MainPauseRect, "Pause")
	placeBtn(winamp.TargetStop, winamp.MainStopRect, "Stop")
	placeBtn(winamp.TargetNext, winamp.MainNextRect, "Next")
	placeBtn(winamp.TargetEject, winamp.MainEjectRect, "Eject")

	placeBtn(winamp.TargetShuffle, winamp.MainShuffleRect, "Shuffle")
	placeBtn(winamp.TargetRepeat, winamp.MainRepeatRect, "Repeat")
	placeBtn(winamp.TargetToggleEQ, winamp.MainEQToggle, "Equalizer")
	placeBtn(winamp.TargetTogglePlaylist, winamp.MainPLToggle, "Playlist")

	// Seek slider (Position).
	a.winampSliderBox(winamp.TargetSeek, winamp.MainPosBarRect, 29, scale, "Position", func(progress float64, commit bool) {
		totalSec := a.total.Peek().Seconds()
		if totalSec <= 0 {
			return
		}
		targetSec := progress * totalSec
		a.winamp.scrubPreview.Set(targetSec)
		if commit {
			a.winamp.scrubbing = false
			pos := time.Duration(targetSec * float64(time.Second))
			a.on(func() { a.seek(pos) })()
		} else {
			a.winamp.scrubbing = true
		}
	})

	// Volume slider.
	a.winampSliderBox(winamp.TargetVolume, winamp.MainVolumeRect, 14, scale, "Volume", func(progress float64, commit bool) {
		vol := progress * 100
		a.on(func() {
			a.setVolume(vol)
			if commit {
				a.saveSettings()
			}
		})()
	})
}

func (a *app) winampHitBox(id winamp.TargetID, r image.Rectangle, scale float32, label string, action func()) {
	ui.Box().Key("wb-"+label).
		Label(label).
		Style(
			s.Position(s.Absolute),
			s.Left(float32(r.Min.X)*scale),
			s.Top(float32(r.Min.Y)*scale),
			s.Width(float32(r.Dx())*scale),
			s.Height(float32(r.Dy())*scale),
			s.Cursor(s.CursorPointer),
		).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				switch ev.Button {
				case 0:
					a.winamp.dragTarget = id
					a.winamp.pressedTarget.Set(id)
				case 1:
					a.winamp.menuOpen.Set(!a.winamp.menuOpen.Peek())
				}
			case ui.PointerMove:
				if a.winamp.dragTarget == id {
					inside := ev.X >= 0 && ev.Y >= 0 && ev.X <= float32(r.Dx())*scale && ev.Y <= float32(r.Dy())*scale
					if inside {
						a.winamp.pressedTarget.Set(id)
					} else {
						a.winamp.pressedTarget.Set(winamp.TargetNone)
					}
				}
			case ui.PointerRelease:
				wasPressed := a.winamp.dragTarget == id
				a.winamp.dragTarget = winamp.TargetNone
				a.winamp.pressedTarget.Set(winamp.TargetNone)
				if wasPressed && ev.Button == 0 {
					inside := ev.X >= 0 && ev.Y >= 0 && ev.X <= float32(r.Dx())*scale && ev.Y <= float32(r.Dy())*scale
					if inside {
						action()
					}
				}
			case ui.PointerCancel:
				if a.winamp.dragTarget == id {
					a.winamp.dragTarget = winamp.TargetNone
					a.winamp.pressedTarget.Set(winamp.TargetNone)
				}
			}
		})
}

func (a *app) winampSliderBox(id winamp.TargetID, r image.Rectangle, knobW int, scale float32, label string, onChange func(progress float64, commit bool)) {
	ui.Box().Key("ws-"+label).
		Label(label).
		Style(
			s.Position(s.Absolute),
			s.Left(float32(r.Min.X)*scale),
			s.Top(float32(r.Min.Y)*scale),
			s.Width(float32(r.Dx())*scale),
			s.Height(float32(r.Dy())*scale),
			s.Cursor(s.CursorPointer),
		).
		OnPointer(func(ev ui.PointerEvent) {
			unscaledX := int(ev.X/scale) + r.Min.X
			progress := winamp.SliderProgressX(unscaledX, r, knobW)
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					a.winamp.dragTarget = id
					a.winamp.pressedTarget.Set(id)
					onChange(progress, false)
				}
			case ui.PointerMove:
				if a.winamp.dragTarget == id {
					onChange(progress, false)
				}
			case ui.PointerRelease:
				if a.winamp.dragTarget == id {
					a.winamp.dragTarget = winamp.TargetNone
					a.winamp.pressedTarget.Set(winamp.TargetNone)
					onChange(progress, true)
				}
			case ui.PointerCancel:
				if a.winamp.dragTarget == id {
					a.winamp.dragTarget = winamp.TargetNone
					a.winamp.pressedTarget.Set(winamp.TargetNone)
					a.winamp.scrubbing = false
				}
			}
		})
}

func (a *app) winampMenuOverlay() {
	scale := float32(a.winampScale())
	w, h := a.winampActiveWindowDimensions()
	bg := s.RGBA(18, 22, 32, 0.96)
	border := s.RGB(84, 96, 124)
	fg := s.RGB(232, 240, 250)
	hover := s.RGB(44, 66, 108)

	ui.Box().Key("winamp-menu-backdrop").
		Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(float32(w)), s.Height(float32(h))).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				a.winamp.menuOpen.Set(false)
			}
		})

	unifiedLabel := "Unified Single Window"
	if a.settings.WinampUnifiedWindow {
		unifiedLabel = "Separate Windows"
	}
	visLabel := "Visualizer: " + a.winampVisMode().Label()

	items := []struct {
		key   string
		label string
		fn    func()
	}{
		{"meiro", "Switch to Meiro UI", a.exitWinampMode},
		{"lib", "Open Meiro Library", a.openMeiroFromWinamp},
		{"skin", "Choose .wsz Skin...", a.chooseWinampSkinFile},
		{"def", "Default Skin", a.restoreDefaultWinampSkin},
		{"unified", unifiedLabel, func() { a.setWinampUnifiedWindow(!a.settings.WinampUnifiedWindow) }},
		{"vis", visLabel, a.cycleWinampVisMode},
		{"scale-up", "Scale +0.05x", func() { a.stepWinampScale(settings.WinampScaleStep) }},
		{"scale-dn", "Scale -0.05x", func() { a.stepWinampScale(-settings.WinampScaleStep) }},
		{"double", "Toggle 2x Scale", a.toggleWinampScale},
	}

	ui.Column().Key("winamp-menu").
		Style(
			s.Position(s.Absolute),
			s.Left(8*scale),
			s.Top(12*scale),
			s.Width(154*scale),
			s.Background(bg),
			s.BorderColor(border),
			s.BorderWidth(1),
			s.Padding(3*scale),
			s.Gap(1*scale),
		).Children(func() {
		for _, item := range items {
			hovered := ui.NewSignal(false)
			ui.Row().Key("wm-"+item.key).Label(item.label).
				Style(
					s.Width(s.Fill),
					s.Padding(2.5*scale, 6*scale),
					s.Cursor(s.CursorPointer),
					s.Background(func() s.Color {
						if hovered.Get() {
							return hover
						}
						return s.Transparent
					}),
				).
				OnHover(func(in bool) { hovered.Set(in) }).
				OnClick(func() {
					a.winamp.menuOpen.Set(false)
					a.on(item.fn)()
				}).
				Children(func() {
					ui.Text(item.label).Style(s.FontSize(9*scale), s.TextColor(fg), s.NoWrap(true))
				})
		}
	})
}

func (a *app) winampMainKey(ev ui.KeyEvent) bool {
	if ev.Repeat {
		return false
	}
	if ev.Key == ui.KeyEscape && a.winamp.menuOpen.Peek() {
		a.winamp.menuOpen.Set(false)
		return true
	}
	if ev.Key == ui.KeySpace && ev.Mods == 0 {
		a.on(a.togglePlay)()
		return true
	}
	if ev.Key == ui.KeyD && (ev.Mods&ui.Cmd != 0 || ev.Mods&ui.Ctrl != 0) {
		a.on(a.toggleWinampScale)()
		return true
	}
	if ev.Key == ui.KeyU && (ev.Mods&ui.Cmd != 0 || ev.Mods&ui.Ctrl != 0) {
		a.on(func() { a.setWinampUnifiedWindow(!a.settings.WinampUnifiedWindow) })()
		return true
	}
	if ev.Key == ui.KeyE && ev.Mods&ui.Alt != 0 {
		a.on(a.toggleWinampEQ)()
		return true
	}
	if ev.Key == ui.KeyG && ev.Mods&ui.Alt != 0 {
		a.on(a.toggleWinampPlaylist)()
		return true
	}
	if ev.Key == ui.KeyW && (ev.Mods&ui.Cmd != 0 || ev.Mods&ui.Ctrl != 0) && ev.Mods&ui.Shift != 0 {
		a.on(a.exitWinampMode)()
		return true
	}
	if ev.Key == ui.KeyLeft {
		a.on(func() {
			pos := max(time.Duration(0), a.player.Position()-5*time.Second)
			a.seek(pos)
		})()
		return true
	}
	if ev.Key == ui.KeyRight {
		a.on(func() {
			pos := a.player.Position() + 5*time.Second
			if total := a.total.Peek(); total > 0 && pos > total {
				pos = total
			}
			a.seek(pos)
		})()
		return true
	}
	if ev.Key == ui.KeyUp {
		a.on(func() { a.setVolume(a.volume + 5); a.saveSettings() })()
		return true
	}
	if ev.Key == ui.KeyDown {
		a.on(func() { a.setVolume(a.volume - 5); a.saveSettings() })()
		return true
	}
	return false
}

func (a *app) winampUnifiedKey(ev ui.KeyEvent) bool {
	if a.winampMainKey(ev) {
		return true
	}
	if a.settings.WinampShowPlaylist {
		return a.winampPlaylistKey(ev)
	}
	return false
}
