package main

import (
	"image"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/winamp"
)

type winampLayoutGeometry struct {
	mainH  int
	eqY    int
	eqH    int
	plY    int
	plW    int
	plH    int
	totalW int
	totalH int
}

func (a *app) winampUnifiedLayout() winampLayoutGeometry {
	mainH := winamp.MainHeight
	if a.settings.WinampShade {
		mainH = winamp.MainShadeHeight
	}
	geom := winampLayoutGeometry{
		mainH:  mainH,
		totalW: winamp.MainWidth,
		totalH: mainH,
	}
	if a.settings.WinampShowEQ {
		eqH := winamp.EQHeight
		if a.settings.WinampEQShade {
			eqH = winamp.EQShadeHeight
		}
		geom.eqY = geom.totalH
		geom.eqH = eqH
		geom.totalH += eqH
	}
	if a.settings.WinampShowPlaylist {
		plSz := a.winampPlaylistLogicalSize()
		plH := plSz.Y
		if a.settings.WinampPLShade {
			plH = winamp.EQShadeHeight
		}
		geom.plY = geom.totalH
		geom.plW = plSz.X
		geom.plH = plH
		geom.totalW = max(geom.totalW, plSz.X)
		geom.totalH += plH
	}
	return geom
}

func (a *app) winampMainDimensions() (int, int) {
	scale := a.winampScale()
	h := winamp.MainHeight
	if a.settings.WinampShade {
		h = winamp.MainShadeHeight
	}
	return winamp.ScaledDim(winamp.MainWidth, scale), winamp.ScaledDim(h, scale)
}

func (a *app) winampEQDimensions() (int, int) {
	scale := a.winampScale()
	h := winamp.EQHeight
	if a.settings.WinampEQShade {
		h = winamp.EQShadeHeight
	}
	return winamp.ScaledDim(winamp.EQWidth, scale), winamp.ScaledDim(h, scale)
}

func (a *app) winampPlaylistLogicalSize() image.Point {
	w, h := winamp.PlaylistMinWidth, winamp.PlaylistMinHeight*2
	if r := a.settings.WinampPlaylistRect; r != nil && r.Width > 0 && r.Height > 0 {
		w, h = r.Width, r.Height
	}
	sw, sh := winamp.SnapPlaylistSize(w, h)
	a.winamp.plSize.Set(image.Pt(sw, sh))
	return image.Pt(sw, sh)
}

func (a *app) winampPlaylistDimensions() (int, int) {
	scale := a.winampScale()
	sz := a.winampPlaylistLogicalSize()
	h := sz.Y
	if a.settings.WinampPLShade {
		h = winamp.EQShadeHeight
	}
	return winamp.ScaledDim(sz.X, scale), winamp.ScaledDim(h, scale)
}

func (a *app) winampUnifiedDimensions() (int, int) {
	scale := a.winampScale()
	geom := a.winampUnifiedLayout()
	return winamp.ScaledDim(geom.totalW, scale), winamp.ScaledDim(geom.totalH, scale)
}

func (a *app) winampActiveWindowDimensions() (int, int) {
	if a.settings.WinampUnifiedWindow {
		return a.winampUnifiedDimensions()
	}
	return a.winampMainDimensions()
}

func (a *app) openWinampWindows() {
	if a.settings.WinampUnifiedWindow {
		a.closeWinampEQWindow()
		a.closeWinampPlaylistWindow()
		if a.winamp.skin != nil {
			if a.settings.WinampShowEQ {
				_ = a.winamp.skin.ensureEQSheet()
			}
			if a.settings.WinampShowPlaylist {
				_ = a.winamp.skin.ensurePlaylistSheet()
			}
		}
		if a.winamp.mainWin == nil {
			w, h := a.winampUnifiedDimensions()
			opts := mygo.WindowOptions{
				Title:          "Meiro Winamp",
				Width:          w,
				Height:         h,
				UseContentSize: true,
				Frameless:      true,
				DisableResize:  true,
				Transparent:    a.winamp.skin != nil && len(a.winamp.skin.mainRegionRects) > 0,
				Content:        ui.View(a.winampUnifiedView),
			}
			if pos := a.settings.WinampMainPos; pos != nil {
				opts.Position = &mygo.Point{X: pos.X, Y: pos.Y}
			}
			win := mygo.NewWindow(opts)
			a.winamp.mainWin = win
			a.attachMainWinampHandlers(win, "unified")
		} else {
			a.winamp.hidden = false
			a.winamp.mainWin.Show()
			a.winamp.mainWin.Focus()
			a.touch(a.t.winamp)
		}
		a.syncWinampRegions()
		return
	}

	if a.winamp.mainWin == nil {
		w, h := a.winampMainDimensions()
		opts := mygo.WindowOptions{
			Title:          "Meiro Winamp",
			Width:          w,
			Height:         h,
			UseContentSize: true,
			Frameless:      true,
			DisableResize:  true,
			Transparent:    a.winamp.skin != nil && len(a.winamp.skin.mainRegionRects) > 0,
			Content:        ui.View(a.winampMainView),
		}
		if pos := a.settings.WinampMainPos; pos != nil {
			opts.Position = &mygo.Point{X: pos.X, Y: pos.Y}
		}
		win := mygo.NewWindow(opts)
		a.winamp.mainWin = win
		a.attachMainWinampHandlers(win, "main")
	} else {
		a.winamp.hidden = false
		a.winamp.mainWin.Show()
		a.winamp.mainWin.Focus()
		a.touch(a.t.winamp)
	}

	if a.settings.WinampShowEQ {
		a.openWinampEQWindow()
	}
	if a.settings.WinampShowPlaylist {
		a.openWinampPlaylistWindow()
	}
	a.syncWinampRegions()
}

func (a *app) attachMainWinampHandlers(win *mygo.Window, focusKey string) {
	win.OnFocus(func() {
		a.update(func() {
			a.winamp.hidden = false
			a.winamp.activeWindow.Set(focusKey)
			a.touch(a.t.winamp)
		})
	})
	win.OnBlur(func() {
		a.update(func() {
			if a.winamp.activeWindow.Peek() == focusKey {
				a.winamp.activeWindow.Set("")
			}
		})
	})
	win.OnMove(func() {
		x, y := win.Position()
		a.update(func() {
			a.settings.WinampMainPos = &settings.WinampWindowRect{X: x, Y: y}
			a.saveSettings()
		})
	})
	releaseVisiblePixels := func() {
		a.update(func() {
			a.winamp.hidden = true
			if a.winamp.skin != nil {
				a.winamp.skin.releaseMainPixels()
			}
			a.touch(a.t.winamp)
		})
	}
	win.OnHide(releaseVisiblePixels)
	win.OnMinimize(releaseVisiblePixels)
	win.OnClose(func(e *mygo.CloseEvent) {
		if a.winamp.closingWindows || (a.desktop != nil && a.desktop.quitting) {
			return
		}
		e.PreventDefault()
		a.on(a.exitWinampMode)()
	})
	win.OnClosed(func() {
		if a.winamp.mainWin == win {
			a.winamp.mainWin = nil
		}
	})
}

func (a *app) openWinampEQWindow() {
	if a.settings.WinampUnifiedWindow {
		return
	}
	if a.winamp.eqWin != nil {
		a.winamp.eqWin.Show()
		a.winamp.eqWin.Focus()
		return
	}
	if a.winamp.skin != nil {
		_ = a.winamp.skin.ensureEQSheet()
	}
	w, h := a.winampEQDimensions()
	opts := mygo.WindowOptions{
		Title:          "Meiro Equalizer",
		Width:          w,
		Height:         h,
		UseContentSize: true,
		Frameless:      true,
		DisableResize:  true,
		SkipTaskbar:    true,
		Transparent:    a.winamp.skin != nil && len(a.winamp.skin.eqRegionRects) > 0,
		Content:        ui.View(a.winampEQView),
	}
	if pos := a.settings.WinampEQPos; pos != nil {
		opts.Position = &mygo.Point{X: pos.X, Y: pos.Y}
	} else if a.winamp.mainWin != nil {
		mx, my := a.winamp.mainWin.Position()
		_, mh := a.winampMainDimensions()
		opts.Position = &mygo.Point{X: mx, Y: my + mh}
	}

	win := mygo.NewWindow(opts)
	a.winamp.eqWin = win
	win.OnFocus(func() { a.update(func() { a.winamp.activeWindow.Set("eq") }) })
	win.OnBlur(func() {
		a.update(func() {
			if a.winamp.activeWindow.Peek() == "eq" {
				a.winamp.activeWindow.Set("")
			}
		})
	})
	win.OnMove(func() {
		x, y := win.Position()
		a.update(func() {
			a.settings.WinampEQPos = &settings.WinampWindowRect{X: x, Y: y}
			a.saveSettings()
		})
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if a.winamp.closingWindows || (a.desktop != nil && a.desktop.quitting) {
			return
		}
		e.PreventDefault()
		a.on(a.toggleWinampEQ)()
	})
	win.OnClosed(func() {
		if a.winamp.eqWin == win {
			a.winamp.eqWin = nil
		}
	})
	a.syncWinampRegions()
}

func (a *app) openWinampPlaylistWindow() {
	if a.settings.WinampUnifiedWindow {
		return
	}
	if a.winamp.plWin != nil {
		a.winamp.plWin.Show()
		a.winamp.plWin.Focus()
		return
	}
	if a.winamp.skin != nil {
		_ = a.winamp.skin.ensurePlaylistSheet()
	}
	w, h := a.winampPlaylistDimensions()
	opts := mygo.WindowOptions{
		Title:          "Meiro Playlist",
		Width:          w,
		Height:         h,
		UseContentSize: true,
		Frameless:      true,
		DisableResize:  true,
		SkipTaskbar:    true,
		Content:        ui.View(a.winampPlaylistView),
	}
	if rect := a.settings.WinampPlaylistRect; rect != nil && (rect.X != 0 || rect.Y != 0) {
		opts.Position = &mygo.Point{X: rect.X, Y: rect.Y}
	} else if a.winamp.mainWin != nil {
		mx, my := a.winamp.mainWin.Position()
		_, mh := a.winampMainDimensions()
		offsetY := my + mh
		if a.winamp.eqWin != nil {
			_, eh := a.winampEQDimensions()
			offsetY += eh
		}
		opts.Position = &mygo.Point{X: mx, Y: offsetY}
	}

	win := mygo.NewWindow(opts)
	a.winamp.plWin = win
	win.OnFocus(func() { a.update(func() { a.winamp.activeWindow.Set("playlist") }) })
	win.OnBlur(func() {
		a.update(func() {
			if a.winamp.activeWindow.Peek() == "playlist" {
				a.winamp.activeWindow.Set("")
			}
		})
	})
	win.OnMove(func() {
		x, y := win.Position()
		sz := a.winamp.plSize.Peek()
		a.update(func() {
			a.settings.WinampPlaylistRect = &settings.WinampWindowRect{X: x, Y: y, Width: sz.X, Height: sz.Y}
			a.saveSettings()
		})
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if a.winamp.closingWindows || (a.desktop != nil && a.desktop.quitting) {
			return
		}
		e.PreventDefault()
		a.on(a.toggleWinampPlaylist)()
	})
	win.OnClosed(func() {
		if a.winamp.plWin == win {
			a.winamp.plWin = nil
		}
	})
}

func (a *app) closeWinampEQWindow() {
	if a.winamp.eqWin == nil {
		return
	}
	w := a.winamp.eqWin
	a.winamp.eqWin = nil
	prev := a.winamp.closingWindows
	a.winamp.closingWindows = true
	w.Close()
	a.winamp.closingWindows = prev
}

func (a *app) closeWinampPlaylistWindow() {
	if a.winamp.plWin == nil {
		return
	}
	w := a.winamp.plWin
	a.winamp.plWin = nil
	prev := a.winamp.closingWindows
	a.winamp.closingWindows = true
	w.Close()
	a.winamp.closingWindows = prev
}

func (a *app) closeWinampWindows() {
	a.winamp.closingWindows = true
	defer func() { a.winamp.closingWindows = false }()
	if a.winamp.plWin != nil {
		w := a.winamp.plWin
		a.winamp.plWin = nil
		w.Close()
	}
	if a.winamp.eqWin != nil {
		w := a.winamp.eqWin
		a.winamp.eqWin = nil
		w.Close()
	}
	if a.winamp.mainWin != nil {
		w := a.winamp.mainWin
		a.winamp.mainWin = nil
		w.Close()
	}
}

func (a *app) resizeWinampWindows() {
	if a.winamp.mainWin != nil {
		w, h := a.winampActiveWindowDimensions()
		a.winamp.mainWin.SetContentSize(w, h)
	}
	if a.winamp.eqWin != nil {
		w, h := a.winampEQDimensions()
		a.winamp.eqWin.SetContentSize(w, h)
	}
	if a.winamp.plWin != nil {
		w, h := a.winampPlaylistDimensions()
		a.winamp.plWin.SetContentSize(w, h)
	}
}

func (a *app) syncWinampRegions() {
	skin := a.winamp.skin
	scale := a.winampScale()
	if a.winamp.mainWin != nil {
		switch {
		case a.settings.WinampUnifiedWindow:
			a.syncUnifiedWinampRegion(skin, scale)
		case skin != nil:
			rects := skin.mainRegionRects
			if a.settings.WinampShade {
				rects = skin.shadeRegionRects
			}
			a.winamp.mainWin.SetInputRegion(scaleMyGoRects(rects, scale))
		default:
			a.winamp.mainWin.SetInputRegion(nil)
		}
	}
	if a.winamp.eqWin != nil {
		if skin != nil && !a.settings.WinampEQShade {
			a.winamp.eqWin.SetInputRegion(scaleMyGoRects(skin.eqRegionRects, scale))
		} else {
			a.winamp.eqWin.SetInputRegion(nil)
		}
	}
}

func (a *app) syncUnifiedWinampRegion(skin *winampSkinAssets, scale float64) {
	geom := a.winampUnifiedLayout()
	hasMainMask := skin != nil && ((a.settings.WinampShade && len(skin.shadeRegionRects) > 0) || (!a.settings.WinampShade && len(skin.mainRegionRects) > 0))
	hasEQMask := skin != nil && geom.eqH > 0 && !a.settings.WinampEQShade && len(skin.eqRegionRects) > 0
	needCornerMask := geom.plH > 0 && geom.plW > winamp.MainWidth
	if !hasMainMask && !hasEQMask && !needCornerMask {
		a.winamp.mainWin.SetInputRegion(nil)
		return
	}

	var combined []mygo.Rectangle
	mainW := winamp.ScaledDim(winamp.MainWidth, scale)
	mainH := winamp.ScaledDim(geom.mainH, scale)
	if hasMainMask {
		src := skin.mainRegionRects
		if a.settings.WinampShade {
			src = skin.shadeRegionRects
		}
		combined = append(combined, scaleMyGoRects(src, scale)...)
	} else {
		combined = append(combined, mygo.Rectangle{X: 0, Y: 0, Width: mainW, Height: mainH})
	}

	if geom.eqH > 0 {
		eqY := winamp.ScaledDim(geom.eqY, scale)
		eqH := winamp.ScaledDim(geom.eqH, scale)
		if hasEQMask {
			combined = append(combined, offsetMyGoRects(scaleMyGoRects(skin.eqRegionRects, scale), 0, eqY)...)
		} else {
			combined = append(combined, mygo.Rectangle{X: 0, Y: eqY, Width: mainW, Height: eqH})
		}
	}

	if geom.plH > 0 {
		plY := winamp.ScaledDim(geom.plY, scale)
		plW := winamp.ScaledDim(geom.plW, scale)
		plH := winamp.ScaledDim(geom.plH, scale)
		combined = append(combined, mygo.Rectangle{X: 0, Y: plY, Width: plW, Height: plH})
	}
	a.winamp.mainWin.SetInputRegion(slices.Clip(combined))
}

func (a *app) bringWinampToFront() {
	if !a.settings.WinampMode {
		return
	}
	a.winamp.hidden = false
	a.openWinampWindows()
	if !a.settings.WinampUnifiedWindow {
		if a.winamp.plWin != nil {
			a.winamp.plWin.Show()
		}
		if a.winamp.eqWin != nil {
			a.winamp.eqWin.Show()
		}
	}
	if a.winamp.mainWin != nil {
		a.winamp.mainWin.Show()
		a.winamp.mainWin.Restore()
		a.winamp.mainWin.Focus()
	}
}
