package main

import (
	"fmt"
	"image"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/player"
	"github.com/elianiva/meiro/winamp"
)

func (a *app) winampEQView() {
	root := ui.Box().Key("winamp-eq-root").
		Style(
			s.Width(func() float32 { a.t.settings.Get(); w, _ := a.winampEQDimensions(); return float32(w) }),
			s.Height(func() float32 { a.t.settings.Get(); _, h := a.winampEQDimensions(); return float32(h) }),
			s.Background(s.Transparent),
		)

	root.Children(func() {
		a.winampEQPane()
	})
}

func (a *app) winampEQPane() {
	c := ui.Current()
	a.ensureWinampSkinLoaded()
	a.normalizeEQBands()

	var releasedEQ *winampSheet
	pane := ui.Box().Key("winamp-eq").
		Style(
			s.Width(func() float32 { a.t.settings.Get(); w, _ := a.winampEQDimensions(); return float32(w) }),
			s.Height(func() float32 { a.t.settings.Get(); _, h := a.winampEQDimensions(); return float32(h) }),
			s.Background(s.Transparent),
		)

	ui.Effect(func() {
		a.t.settings.Get()
		a.t.winamp.Get()
		a.winamp.activeWindow.Get()
		a.winamp.pressedTarget.Get()
		pane.Repaint()
	})

	pane.Draw(func(p *ui.Painter, bounds ui.Rect) {
		skin := a.winamp.skin
		if skin == nil {
			return
		}
		eqSheet := skin.ensureEQSheet()
		if eqSheet == nil {
			return
		}
		origin := ui.Point{X: bounds.X, Y: bounds.Y}
		scale := float32(a.winampScale())
		active := a.isWinampPaneActive("eq")
		pressed := a.winamp.pressedTarget.Peek()
		shaded := a.settings.WinampEQShade

		if !shaded {
			drawSheetRect(p, origin, eqSheet, image.Rect(0, 0, winamp.EQWidth, winamp.EQHeight), image.Rect(0, 0, winamp.EQWidth, winamp.EQHeight), scale)
		}

		// Titlebar active (y=134) / inactive (y=149) or windowshade.
		tbSrcY := 134
		if !active {
			tbSrcY = 149
		}
		drawSheetRect(p, origin, eqSheet, image.Rect(0, tbSrcY, winamp.EQWidth, tbSrcY+14), winamp.EQTitlebarRect, scale)

		if !shaded {
			// ON toggle.
			onSrcX := 10
			if a.settings.EQOn {
				onSrcX = 69
			}
			if pressed == winamp.TargetEQOn {
				onSrcX += 118
			}
			drawSheetRect(p, origin, eqSheet, image.Rect(onSrcX, 119, onSrcX+25, 131), winamp.EQOnRect, scale)

			// AUTO button rendered disabled/off (Meiro has no automatic EQ curve switcher).
			drawSheetRect(p, origin, eqSheet, image.Rect(35, 119, 68, 131), image.Rect(39, 18, 72, 30), scale)

			// PRESETS button.
			prY := 164
			if pressed == winamp.TargetEQPresets {
				prY = 176
			}
			drawSheetRect(p, origin, eqSheet, image.Rect(224, prY, 268, prY+12), winamp.EQPresetsRect, scale)

			// EQ frequency response graph.
			drawSheetRect(p, origin, eqSheet, image.Rect(0, 294, 113, 313), winamp.EQGraphRect, scale)
			a.drawEQGraphSpline(p, origin, scale)

			// 10 real EQ band sliders synced to a.settings.EQBands[0..9].
			for i := range player.EQBandCount {
				gain := 0.0
				if i < len(a.settings.EQBands) {
					gain = a.settings.EQBands[i]
				}
				frame, thumbY := winamp.EQFrameAndThumb(gain)
				col := frame % 14
				row := frame / 14
				srcX := 13 + col*15
				srcY := 164 + row*65
				bandRect := winamp.EQBandRect(i)
				drawSheetRect(p, origin, eqSheet, image.Rect(srcX, srcY, srcX+14, srcY+63), bandRect, scale)

				thumbSrcY := 164
				if pressed == winamp.TargetEQBand0+winamp.TargetID(i) {
					thumbSrcY = 176
				}
				dstThumb := image.Rect(bandRect.Min.X+1, bandRect.Min.Y+thumbY, bandRect.Min.X+12, bandRect.Min.Y+thumbY+11)
				drawSheetRect(p, origin, eqSheet, image.Rect(0, thumbSrcY, 11, thumbSrcY+11), dstThumb, scale)
			}
		}

		if eqSheet != releasedEQ {
			releasedEQ = eqSheet
			c.After(16*time.Millisecond, func() {
				eqSheet.releasePixels(skin.path, winamp.AssetEQMain, skin.eqMaskScan)
			})
		}
	})

	pane.Children(func() {
		region(a, "winamp eq controls", func() struct {
			shaded bool
			scale  float64
			skinV  uint64
		} {
			a.t.settings.Get()
			return struct {
				shaded bool
				scale  float64
				skinV  uint64
			}{a.settings.WinampEQShade, a.winampScale(), a.t.winamp.Get()}
		}, func(k struct {
			shaded bool
			scale  float64
			skinV  uint64
		},
		) {
			sc := float32(k.scale)
			ui.Box().Key("eq-titlebar").
				Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(float32(winamp.EQWidth)*sc), s.Height(float32(winamp.EQShadeHeight)*sc)).
				DragWindow().
				OnWindowDoubleClick(func() { a.on(a.toggleWinampEQShade)() })

			a.winampHitBox(winamp.TargetShade, winamp.EQShadeRect, sc, "EQ Shade", func() { a.on(a.toggleWinampEQShade)() })
			a.winampHitBox(winamp.TargetClose, winamp.EQCloseRect, sc, "EQ Close", func() { a.on(a.toggleWinampEQ)() })

			if k.shaded {
				return
			}

			a.winampHitBox(winamp.TargetEQOn, winamp.EQOnRect, sc, "EQ On", func() { a.on(func() { a.triggerWinampTarget(winamp.TargetEQOn) })() })
			a.winampHitBox(winamp.TargetEQPresets, winamp.EQPresetsRect, sc, "EQ Presets", func() { a.winamp.eqPresetOpen.Set(!a.winamp.eqPresetOpen.Peek()) })

			for band := range player.EQBandCount {
				bandIdx := band
				rect := winamp.EQBandRect(bandIdx)
				target := winamp.TargetEQBand0 + winamp.TargetID(bandIdx)
				label := "EQ " + eqLabels[bandIdx]
				a.winampVerticalSliderBox(target, rect, 11, sc, label, func(progress float64) {
					// progress 0 = top (+12 dB), progress 1 = bottom (-12 dB).
					gain := eqBoostRangeDB * (1.0 - 2.0*progress)
					a.on(func() { a.setEQBandGain(bandIdx, gain) })()
				}, func(delta float64) {
					cur := 0.0
					if bandIdx < len(a.settings.EQBands) {
						cur = a.settings.EQBands[bandIdx]
					}
					step := 1.0
					if delta < 0 {
						step = -1.0
					}
					a.on(func() { a.setEQBandGain(bandIdx, cur+step) })()
				})
			}
		})

		ui.Show(a.winamp.eqPresetOpen, func() {
			a.winampEQPresetMenu()
		})
	})
}

func (a *app) drawEQGraphSpline(p *ui.Painter, origin ui.Point, scale float32) {
	c := s.RGB(0x00, 0xF0, 0x78)
	if !a.settings.EQOn {
		c = s.RGB(0x45, 0x6A, 0x58)
	}
	baseX := origin.X + float32(winamp.EQGraphRect.Min.X)*scale
	baseY := origin.Y + float32(winamp.EQGraphRect.Min.Y)*scale
	w := float32(winamp.EQGraphRect.Dx()) * scale
	h := float32(winamp.EQGraphRect.Dy()) * scale

	var prevX, prevY float32
	for i := range player.EQBandCount {
		gain := 0.0
		if i < len(a.settings.EQBands) {
			gain = a.settings.EQBands[i]
		}
		norm := float32((eqBoostRangeDB - gain) / (2 * eqBoostRangeDB))
		x := baseX + 4*scale + (w-8*scale)*float32(i)/float32(player.EQBandCount-1)
		y := baseY + 2*scale + (h-4*scale)*norm
		if i > 0 {
			p.Line(prevX, prevY, x, y, max(1, scale*0.75), c)
		}
		prevX, prevY = x, y
	}
}

func (a *app) winampVerticalSliderBox(id winamp.TargetID, r image.Rectangle, knobH int, scale float32, label string, onChange func(progress float64), onWheel func(delta float64)) {
	ui.Box().Key("wv-"+label).
		Label(label).
		Style(
			s.Position(s.Absolute),
			s.Left(float32(r.Min.X)*scale),
			s.Top(float32(r.Min.Y)*scale),
			s.Width(float32(r.Dx())*scale),
			s.Height(float32(r.Dy())*scale),
			s.Cursor(s.CursorPointer),
		).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY == 0 {
				return false
			}
			onWheel(float64(ev.DY))
			return true
		}).
		OnPointer(func(ev ui.PointerEvent) {
			unscaledY := int(ev.Y/scale) + r.Min.Y
			progress := winamp.SliderProgressY(unscaledY, r, knobH)
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					a.winamp.dragTarget = id
					a.winamp.pressedTarget.Set(id)
					onChange(progress)
				}
			case ui.PointerMove:
				if a.winamp.dragTarget == id {
					onChange(progress)
				}
			case ui.PointerRelease, ui.PointerCancel:
				if a.winamp.dragTarget == id {
					a.winamp.dragTarget = winamp.TargetNone
					a.winamp.pressedTarget.Set(winamp.TargetNone)
				}
			}
		})
}

func (a *app) winampEQPresetMenu() {
	scale := float32(a.winampScale())
	bg := s.RGBA(18, 22, 32, 0.96)
	border := s.RGB(84, 96, 124)
	fg := s.RGB(232, 240, 250)
	hover := s.RGB(44, 66, 108)

	ui.Box().Key("eq-preset-backdrop").
		Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(float32(winamp.EQWidth)*scale), s.Height(float32(winamp.EQHeight)*scale)).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				a.winamp.eqPresetOpen.Set(false)
			}
		})

	ui.Column().Key("eq-preset-list").
		Style(
			s.Position(s.Absolute),
			s.Right(8*scale),
			s.Top(31*scale),
			s.Width(112*scale),
			s.MaxHeight(80*scale),
			s.Overflow(s.Scroll),
			s.Background(bg),
			s.BorderColor(border),
			s.BorderWidth(1),
			s.Padding(2*scale),
			s.Gap(1*scale),
		).Children(func() {
		for _, preset := range eqPresets {
			hovered := ui.NewSignal(false)
			ui.Row().Key("eqp-"+preset.name).Label("Preset "+preset.name).
				Style(
					s.Width(s.Fill),
					s.Padding(2*scale, 5*scale),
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
					a.winamp.eqPresetOpen.Set(false)
					a.on(func() {
						a.normalizeEQBands()
						copy(a.settings.EQBands, preset.bands)
						copy(a.eqApplied[:], preset.bands)
						a.settings.EQOn = true
						a.applyEQ()
					})()
				}).
				Children(func() {
					ui.Text(preset.name).Style(s.FontSize(8.5*scale), s.TextColor(fg), s.NoWrap(true))
				})
		}
	})
}

const winampPlaylistRowHeight = 13

func (a *app) winampPlaylistView() {
	a.winampPlaylistLogicalSize()
	root := ui.Box().Key("winamp-playlist-root").
		Style(
			s.Width(func() float32 { a.t.settings.Get(); w, _ := a.winampPlaylistDimensions(); return float32(w) }),
			s.Height(func() float32 { a.t.settings.Get(); _, h := a.winampPlaylistDimensions(); return float32(h) }),
			s.Background(s.Transparent),
		).
		OnKey(a.winampPlaylistKey)

	root.Children(func() {
		a.winampPlaylistPane()
	})
}

func (a *app) winampPlaylistKey(ev ui.KeyEvent) bool {
	if ev.Repeat {
		return false
	}
	if ev.Key == ui.KeyUp {
		idx := max(0, a.winamp.plSelected.Peek()-1)
		a.winamp.plSelected.Set(idx)
		return true
	}
	if ev.Key == ui.KeyDown {
		idx := min(max(0, a.queue.len()-1), a.winamp.plSelected.Peek()+1)
		a.winamp.plSelected.Set(idx)
		return true
	}
	if ev.Key == ui.KeyEnter {
		a.on(func() { a.activateQueueTrack(a.winamp.plSelected.Peek()) })()
		return true
	}
	if ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace {
		a.on(func() { a.triggerWinampTarget(winamp.TargetPlaylistRemove) })()
		return true
	}
	return false
}

func (a *app) winampPlaylistPane() {
	c := ui.Current()
	a.ensureWinampSkinLoaded()
	a.winampPlaylistLogicalSize()

	var releasedPL *winampSheet
	pane := ui.Box().Key("winamp-playlist").
		Style(
			s.Width(func() float32 {
				a.t.settings.Get()
				a.winamp.plSize.Get()
				w, _ := a.winampPlaylistDimensions()
				return float32(w)
			}),
			s.Height(func() float32 {
				a.t.settings.Get()
				a.winamp.plSize.Get()
				_, h := a.winampPlaylistDimensions()
				return float32(h)
			}),
			s.Background(s.Transparent),
		).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY == 0 {
				return false
			}
			step := -1
			if ev.DY < 0 {
				step = 1
			}
			a.scrollPlaylist(step)
			return true
		})

	queueMark := a.queue.st.Select(func(d *queueData) queueMark { return d.mark() })
	ui.Effect(func() {
		a.t.settings.Get()
		a.t.winamp.Get()
		a.winamp.plSize.Get()
		a.winamp.activeWindow.Get()
		a.winamp.plSelected.Get()
		a.winamp.plScroll.Get()
		queueMark.Get()
		pane.Repaint()
	})

	pane.Draw(func(p *ui.Painter, bounds ui.Rect) {
		skin := a.winamp.skin
		if skin == nil {
			return
		}
		peSheet := skin.ensurePlaylistSheet()
		if peSheet == nil {
			return
		}
		origin := ui.Point{X: bounds.X, Y: bounds.Y}
		scale := float32(a.winampScale())
		sz := a.winamp.plSize.Peek()
		w, h := sz.X, sz.Y
		shaded := a.settings.WinampPLShade
		active := a.isWinampPaneActive("playlist")

		drawPlaylistChrome(p, origin, peSheet, w, h, scale, active, shaded)
		if !shaded {
			a.drawPlaylistContents(p, origin, skin, peSheet, w, h, scale)
		}
		if peSheet != releasedPL {
			releasedPL = peSheet
			c.After(16*time.Millisecond, func() {
				peSheet.releasePixels(skin.path, winamp.AssetPledit, nil)
			})
		}
	})

	pane.Children(func() {
		region(a, "winamp playlist controls", func() struct {
			shaded bool
			scale  float64
			w, h   int
		} {
			a.t.settings.Get()
			sz := a.winamp.plSize.Get()
			return struct {
				shaded bool
				scale  float64
				w, h   int
			}{a.settings.WinampPLShade, a.winampScale(), sz.X, sz.Y}
		}, func(k struct {
			shaded bool
			scale  float64
			w, h   int
		},
		) {
			sc := float32(k.scale)
			a.buildPlaylistControls(k.w, k.h, sc, k.shaded)
		})
	})
}

func (a *app) scrollPlaylist(delta int) {
	sz := a.winamp.plSize.Peek()
	listRect := winamp.PlaylistListRect(sz.X, sz.Y)
	visible := max(1, listRect.Dy()/winampPlaylistRowHeight)
	maxScroll := max(0, a.queue.len()-visible)
	next := min(max(0, a.winamp.plScroll.Peek()+delta), maxScroll)
	a.winamp.plScroll.Set(next)
}

func drawPlaylistChrome(p *ui.Painter, origin ui.Point, pe *winampSheet, w, h int, scale float32, active, shaded bool) {
	tbY := 0
	if !active {
		tbY = 21
	}

	// Top bar: left corner (0,25), repeating tiles, centered 100px title, right corner (w-25).
	drawSheetRect(p, origin, pe, image.Rect(0, tbY, 25, tbY+20), image.Rect(0, 0, 25, 20), scale)
	for x := 25; x < w-25; x += 25 {
		tileW := min(25, w-25-x)
		drawSheetRect(p, origin, pe, image.Rect(127, tbY, 127+tileW, tbY+20), image.Rect(x, 0, x+tileW, 20), scale)
	}
	titleX := (w - 100) / 2
	drawSheetRect(p, origin, pe, image.Rect(26, tbY, 126, tbY+20), image.Rect(titleX, 0, titleX+100, 20), scale)
	drawSheetRect(p, origin, pe, image.Rect(153, tbY, 178, tbY+20), image.Rect(w-25, 0, w, 20), scale)

	if shaded {
		return
	}

	// Left and right frame strips tiled every 29px.
	for y := winamp.PlaylistTopH; y < h-winamp.PlaylistBottomH; y += winamp.PlaylistTileH {
		tileH := min(winamp.PlaylistTileH, h-winamp.PlaylistBottomH-y)
		drawSheetRect(p, origin, pe, image.Rect(0, 42, 12, 42+tileH), image.Rect(0, y, 12, y+tileH), scale)
		drawSheetRect(p, origin, pe, image.Rect(31, 42, 51, 42+tileH), image.Rect(w-20, y, w, y+tileH), scale)
	}

	// Bottom bar: left 125px, center tile filler, right 150px.
	by := h - winamp.PlaylistBottomH
	drawSheetRect(p, origin, pe, image.Rect(0, 72, 125, 110), image.Rect(0, by, 125, by+38), scale)
	for x := 125; x < w-150; x += 25 {
		tileW := min(25, w-150-x)
		drawSheetRect(p, origin, pe, image.Rect(179, 0, 179+tileW, 38), image.Rect(x, by, x+tileW, by+38), scale)
	}
	drawSheetRect(p, origin, pe, image.Rect(126, 72, 276, 110), image.Rect(w-150, by, w, by+38), scale)
}

func (a *app) drawPlaylistContents(p *ui.Painter, origin ui.Point, skin *winampSkinAssets, pe *winampSheet, w, h int, scale float32) {
	listRect := winamp.PlaylistListRect(w, h)
	bg := skin.pledit.NormalBG
	selBG := skin.pledit.SelectedBG
	normalCol := s.RGB(skin.pledit.Normal.R, skin.pledit.Normal.G, skin.pledit.Normal.B)
	currentCol := s.RGB(skin.pledit.Current.R, skin.pledit.Current.G, skin.pledit.Current.B)

	bgRect := ui.Rect{
		X: origin.X + float32(listRect.Min.X)*scale,
		Y: origin.Y + float32(listRect.Min.Y)*scale,
		W: float32(listRect.Dx()) * scale,
		H: float32(listRect.Dy()) * scale,
	}
	p.Fill(bgRect, s.RGB(bg.R, bg.G, bg.B), 0)

	qd := a.queue.data()
	items := qd.items
	activeIdx := qd.index
	selIdx := a.winamp.plSelected.Peek()
	visible := max(1, listRect.Dy()/winampPlaylistRowHeight)
	scroll := min(max(a.winamp.plScroll.Peek(), 0), max(0, len(items)-visible))

	p.Clip(bgRect, 0, func() {
		if len(items) == 0 {
			layout := p.ShapeText("Queue is empty — click ADD or Open Meiro Library", s.Of(s.FontSize(9*scale), s.NoWrap(true)), bgRect.W-8*scale)
			p.Text(layout, bgRect.X+4*scale, bgRect.Y+4*scale, normalCol)
			return
		}
		for row := range visible {
			idx := scroll + row
			if idx >= len(items) {
				break
			}
			item := items[idx]
			rowY := origin.Y + float32(listRect.Min.Y+row*winampPlaylistRowHeight)*scale
			rowH := float32(winampPlaylistRowHeight) * scale
			if idx == selIdx {
				p.Fill(ui.Rect{X: bgRect.X, Y: rowY, W: bgRect.W, H: rowH}, s.RGB(selBG.R, selBG.G, selBG.B), 0)
			}
			fg := normalCol
			if idx == activeIdx {
				fg = currentCol
			}
			label := fmt.Sprintf("%d. %s", idx+1, winamp.FormatMarqueeText(item.Title, item.Artist))
			dur := item.Duration
			durW := float32(34) * scale
			textLayout := p.ShapeText(label, s.Of(s.FontSize(9*scale), s.NoWrap(true)), max(40*scale, bgRect.W-durW-8*scale))
			p.Text(textLayout, bgRect.X+3*scale, rowY+1.5*scale, fg)
			if dur != "" {
				durLayout := p.ShapeText(dur, s.Of(s.FontSize(9*scale), s.NoWrap(true)), durW)
				p.Text(durLayout, bgRect.X+bgRect.W-durW, rowY+1.5*scale, fg)
			}
		}
	})

	// Scrollbar thumb.
	sbRect := winamp.PlaylistScrollbarRect(w, h)
	maxScroll := max(1, len(items)-visible)
	sbProgress := float64(scroll) / float64(maxScroll)
	if len(items) <= visible {
		sbProgress = 0
	}
	thumbY := sbRect.Min.Y + int(sbProgress*float64(max(0, sbRect.Dy()-18)))
	drawSheetRect(p, origin, pe, image.Rect(52, 53, 60, 71), image.Rect(w-15, thumbY, w-7, thumbY+18), scale)
}

func (a *app) buildPlaylistControls(w, h int, scale float32, shaded bool) {
	ui.Box().Key("pl-titlebar").
		Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(float32(w)*scale), s.Height(float32(winamp.PlaylistTopH)*scale)).
		DragWindow().
		OnWindowDoubleClick(func() { a.on(a.toggleWinampPlaylistShade)() })

	a.winampHitBox(winamp.TargetPlaylistShade, image.Rect(w-21, 3, w-12, 12), scale, "Playlist Shade", func() { a.on(a.toggleWinampPlaylistShade)() })
	a.winampHitBox(winamp.TargetPlaylistClose, image.Rect(w-11, 3, w-2, 12), scale, "Playlist Close", func() { a.on(a.toggleWinampPlaylist)() })

	if shaded {
		return
	}

	// Scrollable track list click/double-click area.
	listRect := winamp.PlaylistListRect(w, h)
	ui.Box().Key("pl-list-hit").Label("Playlist Items").
		Style(
			s.Position(s.Absolute),
			s.Left(float32(listRect.Min.X)*scale),
			s.Top(float32(listRect.Min.Y)*scale),
			s.Width(float32(listRect.Dx())*scale),
			s.Height(float32(listRect.Dy())*scale),
			s.Cursor(s.CursorPointer),
		).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 {
				return
			}
			row := int(ev.Y/scale) / winampPlaylistRowHeight
			idx := a.winamp.plScroll.Peek() + row
			if idx < 0 || idx >= a.queue.len() {
				return
			}
			a.winamp.plSelected.Set(idx)
			if ev.Clicks >= 2 {
				a.on(func() { a.activateQueueTrack(idx) })()
			}
		})

	// Scrollbar track/thumb drag.
	sbRect := winamp.PlaylistScrollbarRect(w, h)
	a.winampVerticalSliderBox(winamp.TargetPlaylistScroll, sbRect, 18, scale, "Playlist Scrollbar", func(progress float64) {
		visible := max(1, listRect.Dy()/winampPlaylistRowHeight)
		maxScroll := max(0, a.queue.len()-visible)
		a.winamp.plScroll.Set(int(progress * float64(maxScroll)))
	}, func(delta float64) {
		if delta > 0 {
			a.scrollPlaylist(-1)
		} else {
			a.scrollPlaylist(1)
		}
	})

	// Bottom action toolbar buttons.
	by := h - 29
	a.winampHitBox(winamp.TargetPlaylistAdd, image.Rect(11, by, 36, by+18), scale, "Playlist ADD", func() { a.on(a.openMeiroFromWinamp)() })
	a.winampHitBox(winamp.TargetPlaylistRemove, image.Rect(39, by, 64, by+18), scale, "Playlist REM", func() { a.on(func() { a.triggerWinampTarget(winamp.TargetPlaylistRemove) })() })
	a.winampHitBox(winamp.TargetPlaylistMoveUp, image.Rect(67, by, 92, by+18), scale, "Playlist UP", func() { a.on(func() { a.triggerWinampTarget(winamp.TargetPlaylistMoveUp) })() })
	a.winampHitBox(winamp.TargetPlaylistMoveDown, image.Rect(95, by, 120, by+18), scale, "Playlist DN", func() { a.on(func() { a.triggerWinampTarget(winamp.TargetPlaylistMoveDown) })() })
	a.winampHitBox(winamp.TargetPlaylistClear, image.Rect(w-46, by, w-22, by+18), scale, "Playlist CLR", func() { a.on(func() { a.triggerWinampTarget(winamp.TargetPlaylistClear) })() })

	// Mini bottom transport.
	mx := 130
	my := h - 16
	for i, spec := range []struct {
		id    winamp.TargetID
		label string
	}{
		{winamp.TargetPrev, "Playlist Previous"},
		{winamp.TargetPlay, "Playlist Play"},
		{winamp.TargetPause, "Playlist Pause"},
		{winamp.TargetStop, "Playlist Stop"},
		{winamp.TargetNext, "Playlist Next"},
	} {
		tid := spec.id
		a.winampHitBox(tid, image.Rect(mx+i*10, my, mx+(i+1)*10, my+10), scale, spec.label, func() { a.on(func() { a.triggerWinampTarget(tid) })() })
	}

	// Bottom-right resize grip snapped to 25x29 Winamp tiles.
	grip := winamp.PlaylistResizeGripRect(w, h)
	var dragStartW, dragStartH int
	var dragStartPt ui.Point
	ui.Box().Key("pl-resize").Label("Playlist Resize").
		Style(
			s.Position(s.Absolute),
			s.Left(float32(grip.Min.X)*scale),
			s.Top(float32(grip.Min.Y)*scale),
			s.Width(float32(grip.Dx())*scale),
			s.Height(float32(grip.Dy())*scale),
		).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					a.winamp.dragTarget = winamp.TargetPlaylistResize
					sz := a.winamp.plSize.Peek()
					dragStartW, dragStartH = sz.X, sz.Y
					dragStartPt = ev.Window
				}
			case ui.PointerMove:
				if a.winamp.dragTarget == winamp.TargetPlaylistResize {
					dx := int((ev.Window.X - dragStartPt.X) / scale)
					dy := int((ev.Window.Y - dragStartPt.Y) / scale)
					sw, sh := winamp.SnapPlaylistSize(dragStartW+dx, dragStartH+dy)
					cur := a.winamp.plSize.Peek()
					if sw != cur.X || sh != cur.Y {
						a.winamp.plSize.Set(image.Pt(sw, sh))
						a.resizeWinampWindows()
						a.syncWinampRegions()
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				if a.winamp.dragTarget == winamp.TargetPlaylistResize {
					a.winamp.dragTarget = winamp.TargetNone
					sz := a.winamp.plSize.Peek()
					x, y := 0, 0
					if a.winamp.plWin != nil {
						x, y = a.winamp.plWin.Position()
					} else if a.settings.WinampPlaylistRect != nil {
						x, y = a.settings.WinampPlaylistRect.X, a.settings.WinampPlaylistRect.Y
					}
					a.on(func() {
						a.settings.WinampPlaylistRect = &settings.WinampWindowRect{X: x, Y: y, Width: sz.X, Height: sz.Y}
						a.saveSettings()
					})()
				}
			}
		})
}
