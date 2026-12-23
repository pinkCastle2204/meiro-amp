package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/winamp"
)

const (
	winampMarqueeStep     = 220 * time.Millisecond
	winampVisTickInterval = 33 * time.Millisecond
)

type winampState struct {
	skin *winampSkinAssets

	mainWin *mygo.Window
	eqWin   *mygo.Window
	plWin   *mygo.Window

	activeWindow  *ui.Signal[string]
	pressedTarget *ui.Signal[winamp.TargetID]
	dragTarget    winamp.TargetID

	scrubPreview  *ui.Signal[float64]
	scrubbing     bool
	remainingTime *ui.Signal[bool]

	menuOpen      *ui.Signal[bool]
	eqPresetOpen  *ui.Signal[bool]
	plScroll      *ui.Signal[int]
	plSelected    *ui.Signal[int]
	plSize        *ui.Signal[image.Point]
	marqueeOffset *ui.Signal[int]

	visAnalyzer winamp.VisAnalyzer
	visLeft     []float32
	visRight    []float32
	visFrame    *ui.Signal[uint64]
	visLastTick time.Time
	hidden      bool

	skinError *ui.Signal[string]
	skinsDir  string

	closingWindows bool
}

func newWinampState() winampState {
	return winampState{
		activeWindow:  ui.NewSignal("main"),
		pressedTarget: ui.NewSignal(winamp.TargetNone),
		scrubPreview:  ui.NewSignal(0.0),
		remainingTime: ui.NewSignal(false),
		menuOpen:      ui.NewSignal(false),
		eqPresetOpen:  ui.NewSignal(false),
		plScroll:      ui.NewSignal(0),
		plSelected:    ui.NewSignal(0),
		plSize:        ui.NewSignal(image.Pt(winamp.PlaylistMinWidth, winamp.PlaylistMinHeight*2)),
		marqueeOffset: ui.NewSignal(0),
		visLeft:       make([]float32, winamp.VisBufferSize),
		visRight:      make([]float32, winamp.VisBufferSize),
		visFrame:      ui.NewSignal[uint64](0),
		skinError:     ui.NewSignal(""),
	}
}

func (a *app) winampScale() float64 {
	return settings.ClampWinampScale(a.settings.WinampScale)
}

func (a *app) setWinampScale(scale float64) {
	clamped := settings.ClampWinampScale(scale)
	if a.settings.WinampScale == clamped {
		return
	}
	a.settings.WinampScale = clamped
	a.saveSettings()
	a.resizeWinampWindows()
	a.syncWinampRegions()
	a.touch(a.t.settings)
	a.touch(a.t.winamp)
}

func (a *app) stepWinampScale(delta float64) {
	a.setWinampScale(a.winampScale() + delta)
}

func (a *app) winampVisMode() winamp.VisMode {
	return winamp.ParseVisMode(a.settings.WinampVisMode)
}

func (a *app) setWinampVisMode(mode winamp.VisMode) {
	next := winamp.ParseVisMode(string(mode))
	if a.winampVisMode() == next && a.settings.WinampVisMode == string(next) {
		return
	}
	a.settings.WinampVisMode = string(next)
	a.winamp.visAnalyzer.Reset()
	a.winamp.visLastTick = time.Time{}
	a.winamp.visFrame.Set(a.winamp.visFrame.Peek() + 1)
	a.saveSettings()
	a.touch(a.t.settings)
	a.touch(a.t.winamp)
}

func (a *app) cycleWinampVisMode() {
	a.setWinampVisMode(winamp.NextVisMode(a.winampVisMode()))
}

func (a *app) stepWinampVisualizer(dt float64) bool {
	mode := a.winampVisMode()
	if mode == winamp.VisOff {
		a.winamp.visAnalyzer.Reset()
		return false
	}
	n := a.player.SamplePCM(a.winamp.visLeft, a.winamp.visRight)
	active := a.winamp.visAnalyzer.Update(mode, a.winamp.visLeft[:n], a.winamp.visRight[:n], a.player.SampleRate(), dt)
	a.winamp.visFrame.Set(a.winamp.visFrame.Peek() + 1)
	return active
}

func (a *app) setWinampUnifiedWindow(unified bool) {
	if a.settings.WinampUnifiedWindow == unified {
		return
	}
	a.settings.WinampUnifiedWindow = unified
	a.winamp.menuOpen.Set(false)
	a.winamp.eqPresetOpen.Set(false)
	a.saveSettings()
	if a.settings.WinampMode && a.winamp.mainWin != nil {
		a.closeWinampWindows()
		a.openWinampWindows()
	}
	a.touch(a.t.settings)
	a.touch(a.t.winamp)
}

func (a *app) initWinampSkinsDir() {
	if a.winamp.skinsDir != "" {
		return
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		a.winamp.skinsDir = filepath.Join(dir, "winamp-skins")
	}
}

func (a *app) defaultWinampSkinsDir() string {
	a.initWinampSkinsDir()
	return a.winamp.skinsDir
}

func (a *app) discoverWinampSkins() []winamp.SkinListing {
	dirs := []string{a.defaultWinampSkinsDir()}
	if a.settings.WinampSkinDir != "" {
		dirs = append(dirs, a.settings.WinampSkinDir)
	}
	return winamp.DiscoverSkins(dirs...)
}

func (a *app) refreshDiscoveredWinampSkins() {
	a.touch(a.t.winamp)
}

func (a *app) ensureWinampSkinLoaded() {
	if a.winamp.skin != nil {
		return
	}
	loaded, err := loadWinampSkin(a.settings.WinampSkin)
	if err != nil {
		a.winamp.skinError.Set("Saved skin could not be loaded (" + err.Error() + "); using default skin.")
		loaded = buildDefaultSkinAssets()
	} else {
		a.winamp.skinError.Set("")
	}
	a.winamp.skin = loaded
	a.touch(a.t.winamp)
}

// applyWinampSkin validates and atomically switches to path (empty = built-in default).
// On error, the currently active skin remains untouched and an error is surfaced.
func (a *app) applyWinampSkin(path string) error {
	next, err := loadWinampSkin(path)
	if err != nil {
		a.winamp.skinError.Set(err.Error())
		return err
	}
	old := a.winamp.skin
	a.winamp.skin = next
	a.winamp.skinError.Set("")
	a.settings.WinampSkin = next.path
	a.saveSettings()
	if old != nil {
		old.releaseAll()
	}
	a.syncWinampRegions()
	a.touch(a.t.winamp)
	return nil
}

// restoreDefaultWinampSkin switches back to the built-in Meiro Classic skin.
func (a *app) restoreDefaultWinampSkin() {
	_ = a.applyWinampSkin("")
}

// enterWinampMode switches presentation to Winamp Classic windows.
// Zero playback or queue state is duplicated or restarted.
func (a *app) enterWinampMode() {
	a.ensureWinampSkinLoaded()
	a.settings.WinampMode = true
	a.winamp.hidden = false
	a.saveSettings()
	if a.desktop != nil && a.desktop.win != nil {
		a.desktop.win.Hide()
		a.releaseArtwork()
	}
	a.openWinampWindows()
}

// exitWinampMode returns presentation cleanly to the normal Meiro UI and frees
// Winamp textures and secondary windows without stopping playback.
func (a *app) exitWinampMode() {
	a.settings.WinampMode = false
	a.winamp.hidden = false
	a.winamp.visAnalyzer.Reset()
	a.saveSettings()
	a.winamp.marqueeOffset.Set(0)
	a.closeWinampWindows()
	if a.winamp.skin != nil {
		a.winamp.skin.releaseAll()
		a.winamp.skin = nil
	}
	a.touch(a.t.winamp)
	if a.desktop != nil && a.desktop.win != nil {
		a.desktop.bringToFront()
	}
}

// openMeiroFromWinamp brings the full Meiro library/search window forward while
// keeping Winamp Classic mode available.
func (a *app) openMeiroFromWinamp() {
	if a.desktop != nil && a.desktop.win != nil {
		a.desktop.bringToFront()
	}
}

func (a *app) setWinampMode(enabled bool) {
	if enabled {
		a.enterWinampMode()
	} else {
		a.exitWinampMode()
	}
}

func (a *app) toggleWinampScale() {
	if a.winampScale() == settings.MaxWinampScale {
		a.setWinampScale(settings.DefaultWinampScale)
		return
	}
	a.setWinampScale(settings.MaxWinampScale)
}

func (a *app) toggleWinampShade() {
	a.settings.WinampShade = !a.settings.WinampShade
	a.saveSettings()
	a.resizeWinampWindows()
	a.syncWinampRegions()
}

func (a *app) toggleWinampEQShade() {
	a.settings.WinampEQShade = !a.settings.WinampEQShade
	a.saveSettings()
	a.resizeWinampWindows()
	a.syncWinampRegions()
}

func (a *app) toggleWinampPlaylistShade() {
	a.settings.WinampPLShade = !a.settings.WinampPLShade
	a.saveSettings()
	a.resizeWinampWindows()
	a.syncWinampRegions()
}

func (a *app) toggleWinampEQ() {
	a.settings.WinampShowEQ = !a.settings.WinampShowEQ
	a.saveSettings()
	if a.settings.WinampUnifiedWindow {
		if a.settings.WinampShowEQ && a.winamp.skin != nil {
			_ = a.winamp.skin.ensureEQSheet()
		} else if !a.settings.WinampShowEQ && a.winamp.skin != nil {
			a.winamp.skin.releaseEQSheet()
		}
		a.resizeWinampWindows()
		a.syncWinampRegions()
		a.touch(a.t.settings)
		a.touch(a.t.winamp)
		return
	}
	if a.settings.WinampShowEQ {
		if a.settings.WinampMode && a.winamp.mainWin != nil {
			a.openWinampEQWindow()
		}
	} else {
		a.closeWinampEQWindow()
		if a.winamp.skin != nil {
			a.winamp.skin.releaseEQSheet()
		}
	}
	a.touch(a.t.settings)
	a.touch(a.t.winamp)
}

func (a *app) toggleWinampPlaylist() {
	a.settings.WinampShowPlaylist = !a.settings.WinampShowPlaylist
	a.saveSettings()
	if a.settings.WinampUnifiedWindow {
		if a.settings.WinampShowPlaylist && a.winamp.skin != nil {
			_ = a.winamp.skin.ensurePlaylistSheet()
		} else if !a.settings.WinampShowPlaylist && a.winamp.skin != nil {
			a.winamp.skin.releasePlaylistSheet()
		}
		a.resizeWinampWindows()
		a.syncWinampRegions()
		a.touch(a.t.settings)
		a.touch(a.t.winamp)
		return
	}
	if a.settings.WinampShowPlaylist {
		if a.settings.WinampMode && a.winamp.mainWin != nil {
			a.openWinampPlaylistWindow()
		}
	} else {
		a.closeWinampPlaylistWindow()
		if a.winamp.skin != nil {
			a.winamp.skin.releasePlaylistSheet()
		}
	}
	a.touch(a.t.settings)
	a.touch(a.t.winamp)
}

func (a *app) triggerWinampTarget(id winamp.TargetID) {
	switch id {
	case winamp.TargetPrev:
		a.previous()
	case winamp.TargetPlay:
		a.resume()
	case winamp.TargetPause:
		if a.player.Playing() {
			a.pause()
		} else {
			a.resume()
		}
	case winamp.TargetStop:
		a.stopAtQueueEnd()
	case winamp.TargetNext:
		a.advance()
	case winamp.TargetEject:
		a.openMeiroFromWinamp()
	case winamp.TargetShuffle:
		a.setShuffle(!a.shuffle.Peek())
	case winamp.TargetRepeat:
		a.cycleRepeat()
	case winamp.TargetToggleEQ:
		a.toggleWinampEQ()
	case winamp.TargetTogglePlaylist:
		a.toggleWinampPlaylist()
	case winamp.TargetMinimize:
		if a.winamp.mainWin != nil {
			a.winamp.mainWin.Minimize()
		}
	case winamp.TargetShade:
		a.toggleWinampShade()
	case winamp.TargetClose:
		a.exitWinampMode()
	case winamp.TargetTimeMode:
		a.winamp.remainingTime.Set(!a.winamp.remainingTime.Peek())
	case winamp.TargetVisualizer:
		a.cycleWinampVisMode()
	case winamp.TargetClutterDouble:
		a.toggleWinampScale()
	case winamp.TargetMenu, winamp.TargetClutterBrowser:
		a.winamp.menuOpen.Set(!a.winamp.menuOpen.Peek())
	case winamp.TargetOpenMeiro:
		a.exitWinampMode()
	case winamp.TargetEQOn:
		a.settings.EQOn = !a.settings.EQOn
		a.applyEQ()
	case winamp.TargetEQPresets:
		a.winamp.eqPresetOpen.Set(!a.winamp.eqPresetOpen.Peek())
	case winamp.TargetPlaylistClose:
		a.toggleWinampPlaylist()
	case winamp.TargetPlaylistShade:
		a.toggleWinampPlaylistShade()
	case winamp.TargetPlaylistAdd:
		a.openMeiroFromWinamp()
	case winamp.TargetPlaylistRemove:
		idx := a.winamp.plSelected.Peek()
		if idx >= 0 && idx < a.queue.len() {
			a.removeFromQueue(idx)
			a.queueChanged()
			if idx >= a.queue.len() && a.queue.len() > 0 {
				a.winamp.plSelected.Set(a.queue.len() - 1)
			}
		}
	case winamp.TargetPlaylistMoveUp:
		idx := a.winamp.plSelected.Peek()
		if idx > 0 && idx < a.queue.len() {
			a.shiftInQueue(idx, -1)
			a.winamp.plSelected.Set(idx - 1)
		}
	case winamp.TargetPlaylistMoveDown:
		idx := a.winamp.plSelected.Peek()
		if idx >= 0 && idx+1 < a.queue.len() {
			a.shiftInQueue(idx, 1)
			a.winamp.plSelected.Set(idx + 1)
		}
	case winamp.TargetPlaylistClear:
		a.clearUpcoming()
	case winamp.TargetNone, winamp.TargetDragWindow, winamp.TargetSeek, winamp.TargetVolume,
		winamp.TargetEQBand0, winamp.TargetEQBand1, winamp.TargetEQBand2, winamp.TargetEQBand3,
		winamp.TargetEQBand4, winamp.TargetEQBand5, winamp.TargetEQBand6, winamp.TargetEQBand7,
		winamp.TargetEQBand8, winamp.TargetEQBand9,
		winamp.TargetPlaylistList, winamp.TargetPlaylistScroll, winamp.TargetPlaylistResize:
	}
}

func (a *app) activateQueueTrack(index int) {
	if index < 0 || index >= a.queue.len() {
		return
	}
	a.winamp.plSelected.Set(index)
	a.start(a.queue.moveTo(index))
}

func (a *app) setEQBandGain(band int, gainDB float64) {
	if band < 0 || band >= len(eqLabels) {
		return
	}
	a.normalizeEQBands()
	clamped := min(max(gainDB, -eqBoostRangeDB), eqBoostRangeDB)
	a.settings.EQBands[band] = clamped
	if a.eqApplied[band] != clamped {
		copy(a.eqApplied[:], a.settings.EQBands)
		a.player.SetEQ(a.eqBands())
		a.scheduleEQ()
	}
	a.touch(a.t.settings)
}

func (a *app) chooseWinampSkinFile() {
	parent := a.winamp.mainWin
	if parent == nil && a.desktop != nil {
		parent = a.desktop.window()
	}
	startDir := a.defaultWinampSkinsDir()
	_ = os.MkdirAll(startDir, 0o755)
	type chosenSkin struct {
		path string
		err  error
	}
	spawn(a, func() chosenSkin {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      parent,
			Title:       "Choose Winamp skin (.wsz)",
			DefaultPath: startDir,
			Filters:     []mygo.FileFilter{{Name: "Winamp Classic Skins (*.wsz)", Extensions: []string{"wsz"}}},
		})
		if err != nil || len(paths) == 0 {
			return chosenSkin{err: err}
		}
		return chosenSkin{path: paths[0]}
	}, func(res chosenSkin) {
		if res.err != nil {
			a.say("Could not open skin picker: " + res.err.Error())
			return
		}
		if res.path == "" {
			return
		}
		if err := a.applyWinampSkin(res.path); err != nil {
			a.say("Could not load skin: " + err.Error())
		}
	})
}

func (a *app) winampDropFiles(paths []string) {
	for _, p := range paths {
		if strings.EqualFold(filepath.Ext(p), ".wsz") {
			if err := a.applyWinampSkin(p); err != nil {
				a.say("Invalid .wsz skin: " + err.Error())
			}
			return
		}
	}
}

func (a *app) winampMarqueeTitle() string {
	item := a.current.Peek()
	return winamp.FormatMarqueeText(item.Title, shownSubtitle(item))
}
