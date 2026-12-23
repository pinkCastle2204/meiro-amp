package main

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/m3"
	"github.com/elianiva/meiro/winamp"
)

func (a *app) winampCard() {
	sc := m3.Live()

	winampMode := settingSignal(a, func() bool { return a.settings.WinampMode }, func(on bool) {
		a.setWinampMode(on)
	})
	unifiedMode := settingSignal(a, func() int {
		if a.settings.WinampUnifiedWindow {
			return 1
		}
		return 0
	}, func(v int) {
		a.setWinampUnifiedWindow(v == 1)
	})
	scaleVal := settingSignal(a, func() float64 {
		return a.winampScale()
	}, func(v float64) {
		a.setWinampScale(v)
	})
	visChoice := settingSignal(a, func() int {
		switch a.winampVisMode() {
		case winamp.VisSpectrum:
			return 0
		case winamp.VisWaveform:
			return 1
		case winamp.VisVU:
			return 2
		case winamp.VisOff:
			return 3
		default:
			return 0
		}
	}, func(v int) {
		modes := []winamp.VisMode{winamp.VisSpectrum, winamp.VisWaveform, winamp.VisVU, winamp.VisOff}
		if v >= 0 && v < len(modes) {
			a.setWinampVisMode(modes[v])
		}
	})
	showEQ := settingSignal(a, func() bool { return a.settings.WinampShowEQ }, func(on bool) {
		if a.settings.WinampShowEQ != on {
			a.toggleWinampEQ()
		}
	})
	showPL := settingSignal(a, func() bool { return a.settings.WinampShowPlaylist }, func(on bool) {
		if a.settings.WinampShowPlaylist != on {
			a.toggleWinampPlaylist()
		}
	})

	a.settingsCard("Winamp Classic", m3.IconMusicNote, func() {
		settingSwitchRow(
			"Winamp Classic mode",
			"Switch Meiro to classic Winamp 2.x player, playlist editor, and equalizer windows with .wsz skin support.",
			"Winamp Classic mode",
			winampMode,
		)

		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			settingLabel("Window layout", "Use traditional floating windows or combine player, equalizer, and playlist into one window.").Style(s.Grow(1))
			m3.ButtonGroup("winamp-layout", unifiedMode, []string{"Separate", "Unified"}, nil)
		})

		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			settingLabel("UI scale", "Adjust Winamp interface scale from 1.00x to 2.00x in 0.05x steps.").Style(s.Grow(1))
			m3.Button(m3.ButtonSpec{
				Label: "-", Kind: m3.Outlined, Size: m3.ExtraSmall32, Key: "winamp-scale-dec",
				Off:     func() bool { return scaleVal.Get() <= settings.MinWinampScale },
				OnClick: a.on(func() { a.stepWinampScale(-settings.WinampScaleStep) }),
			})
			m3.Slider(scaleVal, settings.MinWinampScale, settings.MaxWinampScale, m3.SliderSpec{
				Label: "Winamp UI scale", Thickness: 16, Key: "winamp-scale",
			}).Style(s.Width(140), s.Shrink(0))
			m3.Button(m3.ButtonSpec{
				Label: "+", Kind: m3.Outlined, Size: m3.ExtraSmall32, Key: "winamp-scale-inc",
				Off:     func() bool { return scaleVal.Get() >= settings.MaxWinampScale },
				OnClick: a.on(func() { a.stepWinampScale(settings.WinampScaleStep) }),
			})
			boundText(m3.TitleMedium, func() string {
				return fmt.Sprintf("%.2fx", settings.ClampWinampScale(scaleVal.Get()))
			}, sc.OnSurface).Style(s.Width(50), s.Shrink(0), s.TextAlign(s.End), s.FontWeight(s.Weight(m3.TitleMedium.Emphasis)))
		})

		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			settingLabel("Audio visualizer", "Real-time spectrum analyzer, oscilloscope waveform, or stereo VU meter.").Style(s.Grow(1))
			m3.ButtonGroup("winamp-vis-mode", visChoice, []string{"Spectrum", "Waveform", "VU Meter", "Off"}, nil)
		})

		settingSwitchRow("Playlist window", "Show the skinned classic playlist editor attached to Meiro's queue.", "Show Winamp playlist", showPL)
		settingSwitchRow("Equalizer window", "Show the classic 10-band equalizer synced with Meiro's PCM equalizer.", "Show Winamp equalizer", showEQ)

		region(a, "winamp skin status", func() struct {
			skinV uint64
			err   string
			path  string
		} {
			a.t.winamp.Get()
			a.t.settings.Get()
			return struct {
				skinV uint64
				err   string
				path  string
			}{a.t.winamp.Get(), a.winamp.skinError.Get(), a.settings.WinampSkin}
		}, func(k struct {
			skinV uint64
			err   string
			path  string
		},
		) {
			activeName := "Meiro Classic (Default)"
			compatLabel := "multi-window"
			if k.path != "" {
				activeName = skinDisplayName(k.path)
			}
			if a.winamp.skin != nil {
				activeName = a.winamp.skin.name
				compatLabel = a.winamp.skin.compat.String()
			}
			ui.Column().Style(s.Gap(8)).Children(func() {
				settingLabel("Active skin: "+activeName, "Compatibility: "+compatLabel)
				if k.err != "" {
					m3.Text(m3.BodyMedium, k.err).Style(s.TextColor(sc.Error))
				}
				if a.winamp.skin != nil && len(a.winamp.skin.warnings) > 0 {
					m3.Text(m3.BodySmall, "Fallback applied for missing optional sheets.").Style(s.TextColor(sc.OnSurfaceVariant))
				}
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					m3.Button(m3.ButtonSpec{
						Label: "Choose .wsz skin", Kind: m3.Tonal, Size: m3.Small40, Key: "winamp-choose-skin",
						OnClick: a.on(a.chooseWinampSkinFile),
					})
					m3.Button(m3.ButtonSpec{
						Label: "Skins folder", Kind: m3.Outlined, Size: m3.Small40, Key: "winamp-skins-folder",
						OnClick: a.on(a.chooseWinampSkinsDir),
					})
					m3.Button(m3.ButtonSpec{
						Label: "Refresh", Kind: m3.Outlined, Size: m3.Small40, Key: "winamp-refresh-skins",
						OnClick: a.on(a.refreshDiscoveredWinampSkins),
					})
					m3.Button(m3.ButtonSpec{
						Label: "Restore default skin", Kind: m3.TextOnly, Size: m3.Small40, Key: "winamp-default-skin",
						Off:     func() bool { a.t.settings.Get(); return a.settings.WinampSkin == "" },
						OnClick: a.on(a.restoreDefaultWinampSkin),
					})
				})
			})
		})

		previewSummary := ui.NewSignal("")
		region(a, "winamp skin browser", func() string {
			a.t.settings.Get()
			return fmt.Sprintf("%d|%s|%s", a.t.winamp.Get(), a.settings.WinampSkin, a.settings.WinampSkinDir)
		}, func(_ string) {
			skins := a.discoverWinampSkins()
			dirHint := a.defaultWinampSkinsDir()
			if a.settings.WinampSkinDir != "" {
				dirHint = a.settings.WinampSkinDir
			}
			settingLabel("Local skins", "Drop .wsz files into "+dirHint+" or select one below. Archives stay compressed on disk.").Style(s.PaddingTop(4))
			if len(skins) == 0 {
				m3.Text(m3.BodySmall, "No local .wsz files discovered yet.").Style(s.TextColor(sc.OnSurfaceVariant))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, entry := range skins {
					skinEntry := entry
					selected := filepath.Clean(a.settings.WinampSkin) == filepath.Clean(skinEntry.Path)
					ui.Row().Key("skin-row-"+skinEntry.Path).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 10), s.Radius(m3.Small), s.Background(sc.SurfaceContainer)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							m3.EmphasizedText(m3.BodyMedium, skinEntry.Name).Style(s.TextColor(sc.OnSurface), s.SingleLine(true))
							m3.Text(m3.BodySmall, fmt.Sprintf("%d KB", max(1, skinEntry.Size/1024))).Style(s.TextColor(sc.OnSurfaceVariant))
						})
						m3.Button(m3.ButtonSpec{
							Label: "Inspect", Kind: m3.TextOnly, Size: m3.ExtraSmall32, Key: "skin-inspect-" + skinEntry.Name,
							OnClick: a.on(func() {
								previewSummary.Set(inspectWinampSkinSummary(skinEntry.Path))
							}),
						})
						applyLabel := "Apply"
						kind := m3.Tonal
						if selected {
							applyLabel = "Active"
							kind = m3.Filled
						}
						m3.Button(m3.ButtonSpec{
							Label: applyLabel, Kind: kind, Size: m3.ExtraSmall32, Key: "skin-apply-" + skinEntry.Name,
							OnClick: a.on(func() {
								if err := a.applyWinampSkin(skinEntry.Path); err != nil {
									previewSummary.Set("Invalid skin: " + err.Error())
								} else {
									previewSummary.Set("Applied skin " + skinEntry.Name)
								}
							}),
						})
					})
				}
			})
		})

		ui.Show(func() bool { return previewSummary.Get() != "" }, func() {
			boundText(m3.BodySmall, previewSummary.Get, sc.OnSurfaceVariant)
		})
	})
}

func (a *app) chooseWinampSkinsDir() {
	startDir := a.settings.WinampSkinDir
	if startDir == "" {
		startDir = a.defaultWinampSkinsDir()
	}
	parent := a.desktop.window()
	type chosenDir struct {
		dir string
		err error
	}
	spawn(a, func() chosenDir {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            parent,
			Title:             "Choose Winamp skins folder",
			DefaultPath:       startDir,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return chosenDir{err: err}
		}
		return chosenDir{dir: paths[0]}
	}, func(res chosenDir) {
		if res.err != nil {
			a.say("Could not open skins folder picker: " + res.err.Error())
			return
		}
		if res.dir == "" {
			return
		}
		a.settings.WinampSkinDir = filepath.Clean(res.dir)
		a.saveSettings()
		a.refreshDiscoveredWinampSkins()
	})
}

func inspectWinampSkinSummary(path string) string {
	arch, err := winamp.OpenArchive(path)
	if err != nil {
		return "Invalid archive: " + err.Error()
	}
	defer func() { _ = arch.Close() }()

	report, err := arch.Inspect(winamp.WithHeaderOnly())
	if err != nil {
		return "Inspection failed: " + err.Error()
	}
	validCount := 0
	for _, asset := range report.Assets {
		if asset.Present && asset.DecodedOK {
			validCount++
		}
	}
	return fmt.Sprintf("%s — compatibility: %s (%d valid classic assets, %d KB)", skinDisplayName(path), report.Compatibility, validCount, max(1, report.ArchiveSize/1024))
}
