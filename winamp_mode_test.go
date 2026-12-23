package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"pgregory.net/rapid"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/player"
	"github.com/elianiva/meiro/winamp"
	"github.com/elianiva/meiro/youtube"
)

func encodeTestBMP24(w, h int, c color.RGBA) []byte {
	rowStride := ((w*24 + 31) / 32) * 4
	offBits := 14 + 40
	total := offBits + rowStride*h
	out := make([]byte, total)
	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(out[14:18], 40)
	binary.LittleEndian.PutUint32(out[18:22], uint32(w))
	binary.LittleEndian.PutUint32(out[22:26], uint32(h))
	binary.LittleEndian.PutUint16(out[26:28], 1)
	binary.LittleEndian.PutUint16(out[28:30], 24)
	for row := range h {
		off := offBits + row*rowStride
		for x := range w {
			out[off+x*3] = c.B
			out[off+x*3+1] = c.G
			out[off+x*3+2] = c.R
		}
	}
	return out
}

func writeTestWSZSkin(t *testing.T, path string, tint color.RGBA) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string][]byte{
		"main.bmp":     encodeTestBMP24(275, 116, tint),
		"titlebar.bmp": encodeTestBMP24(344, 87, tint),
		"cbuttons.bmp": encodeTestBMP24(136, 36, tint),
		"posbar.bmp":   encodeTestBMP24(307, 10, tint),
		"volume.bmp":   encodeTestBMP24(68, 433, tint),
		"shufrep.bmp":  encodeTestBMP24(92, 85, tint),
		"eqmain.bmp":   encodeTestBMP24(275, 315, tint),
		"pledit.bmp":   encodeTestBMP24(280, 186, tint),
		"pledit.txt":   []byte("[Text]\r\nNormal=#00FF00\r\nCurrent=#FFFFFF\r\nNormalBG=#000000\r\nSelectedBG=#0000C6\r\n"),
	}
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWinampModeDisabledLeavesMeiroUntouched(t *testing.T) {
	resetFakes()
	dir := t.TempDir()
	skinsDir := filepath.Join(dir, "skins")
	if err := os.MkdirAll(skinsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skinPath := filepath.Join(skinsDir, "DemoRetro.wsz")
	writeTestWSZSkin(t, skinPath, color.RGBA{R: 20, G: 110, B: 60, A: 255})

	a := newTestApp(t)
	a.saver.Path = filepath.Join(dir, "settings.json")
	a.settings.WinampSkinDir = skinsDir
	tt := ui.NewTester(a.view, 1000, 900)

	if a.settings.WinampMode {
		t.Fatal("WinampMode should default to false")
	}
	if a.winamp.skin != nil {
		t.Fatal("normal Meiro mode must not decode or hold Winamp skins")
	}

	mustClick(t, tt, "Settings")
	mustClick(t, tt, "Search settings")
	tt.Type("winamp")
	tt.Frame()
	if !tt.HasText("Winamp Classic") {
		t.Fatal("expected Winamp Classic card in Settings")
	}
	if !tt.HasText("DemoRetro") {
		t.Fatal("expected local skin DemoRetro discovered in Winamp browser")
	}
	scrollAndClick(t, tt, "Inspect")
	if !tt.HasText("multi-window") {
		t.Fatal("expected Inspect output showing skin compatibility")
	}
	scrollAndClick(t, tt, "Apply")
	if filepath.Clean(a.settings.WinampSkin) != filepath.Clean(skinPath) {
		t.Fatalf("expected skin applied via UI browser, got %q", a.settings.WinampSkin)
	}
	scrollAndClick(t, tt, "Restore default skin")
	if a.settings.WinampSkin != "" {
		t.Fatalf("expected Restore default skin to clear WinampSkin, got %q", a.settings.WinampSkin)
	}
}

func scrollAndClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for range 10 {
		if err := tt.Click(label); err == nil {
			return
		}
		// Positive DY scrolls the page down (content moves up); negative scrolls up.
		if r, ok := tt.Find(label); ok && r.Y < 180 {
			tt.Scroll(ui.Point{X: 500, Y: 400}, 0, -200)
		} else {
			tt.Scroll(ui.Point{X: 500, Y: 400}, 0, 200)
		}
		tt.Frame()
	}
	mustClick(t, tt, label)
}

func mustClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("Click(%q): %v", label, err)
	}
}

func TestWinampMainControlsDriveRealPlayback(t *testing.T) {
	resetFakes()
	a, _ := playbackApp(t)
	tracks := []youtube.MusicItem{
		{VideoID: "vid-1", Title: "First Track With Long Marquee Title", Artist: "Tester Band", Duration: "3:00"},
		{VideoID: "vid-2", Title: "Second Track", Artist: "Tester Band", Duration: "3:20"},
	}
	a.playFrom(tracks[0], tracks, 0, youtube.UpNextOptions{}, "")

	a.settings.WinampMode = true
	a.settings.WinampScale = 1
	a.ensureWinampSkinLoaded()

	tt := ui.NewTester(a.winampMainView, winamp.MainWidth, winamp.MainHeight)
	tt.Frame()

	// Wait briefly for playback to start on real ffmpeg/null output.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && !a.player.Playing() {
		time.Sleep(25 * time.Millisecond)
		tt.Frame()
	}

	// Shuffle & Repeat toggles act directly on main app signals.
	beforeShuffle := a.shuffle.Peek()
	mustClick(t, tt, "Shuffle")
	if a.shuffle.Peek() == beforeShuffle {
		t.Fatal("clicking Winamp Shuffle did not toggle app shuffle")
	}
	beforeRepeat := a.repeat.Peek()
	mustClick(t, tt, "Repeat")
	if a.repeat.Peek() == beforeRepeat {
		t.Fatal("clicking Winamp Repeat did not cycle app repeat")
	}

	// Volume drag synchronizes a.volume & settings.
	volBox, ok := tt.Find("Volume")
	if !ok {
		t.Fatal("Volume control not found")
	}
	tt.Drag(
		ui.Point{X: volBox.X + volBox.W/2, Y: volBox.Y + volBox.H/2},
		ui.Point{X: volBox.X + 4, Y: volBox.Y + volBox.H/2},
	)
	if a.volume > 20 {
		t.Fatalf("expected Winamp volume drag left to lower volume <= 20, got %v", a.volume)
	}

	// Next / Previous move Meiro's single queue.
	mustClick(t, tt, "Next")
	if got := a.queue.index(); got != 1 {
		t.Fatalf("expected queue index 1 after Next, got %d", got)
	}
	mustClick(t, tt, "Previous")
	if got := a.queue.index(); got != 0 {
		t.Fatalf("expected queue index 0 after Previous, got %d", got)
	}

	// Pause / Play act on real player.
	mustClick(t, tt, "Pause")
	tt.Frame()
	mustClick(t, tt, "Play")
	tt.Frame()

	// Double size toggles scale between 1.0 and 2.0.
	mustClick(t, tt, "Double Size")
	if a.winampScale() != 2.0 {
		t.Fatalf("expected scale 2.0 after clicking Double Size, got %v", a.winampScale())
	}
	mustClick(t, tt, "Double Size")
	if a.winampScale() != 1.0 {
		t.Fatalf("expected scale 1.0 after second toggle, got %v", a.winampScale())
	}

	// Winamp Close returns smoothly to normal Meiro mode and clears Winamp assets.
	mustClick(t, tt, "Winamp Close")
	if a.settings.WinampMode {
		t.Fatal("expected Winamp Close to switch back to Meiro mode")
	}
	if a.winamp.skin != nil {
		t.Fatal("expected Winamp assets released on exit from Winamp mode")
	}
}

func TestWinampPlaylistAndEQShareSingleSourceOfTruth(t *testing.T) {
	resetFakes()
	a, _ := playbackApp(t)
	tracks := []youtube.MusicItem{
		{VideoID: "vid-1", Title: "Alpha Song", Artist: "Artist A", Duration: "2:00"},
		{VideoID: "vid-2", Title: "Beta Song", Artist: "Artist B", Duration: "2:30"},
		{VideoID: "vid-3", Title: "Gamma Song", Artist: "Artist C", Duration: "3:00"},
	}
	a.playFrom(tracks[0], tracks, 0, youtube.UpNextOptions{}, "")
	a.settings.WinampMode = true
	a.ensureWinampSkinLoaded()

	// Playlist interactions mutate Meiro's queue directly.
	plTT := ui.NewTester(a.winampPlaylistView, winamp.PlaylistMinWidth, winamp.PlaylistMinHeight*2)
	plTT.Frame()
	a.winamp.plSelected.Set(2)
	mustClick(t, plTT, "Playlist UP")
	if a.queue.at(1).VideoID != "vid-3" {
		t.Fatalf("expected vid-3 moved to index 1, got %q", a.queue.at(1).VideoID)
	}
	mustClick(t, plTT, "Playlist REM")
	if a.queue.len() != 2 {
		t.Fatalf("expected queue length 2 after REM, got %d", a.queue.len())
	}

	// Closing playlist window must not stop playback.
	mustClick(t, plTT, "Playlist Close")
	if a.settings.WinampShowPlaylist {
		t.Fatal("expected WinampShowPlaylist=false after closing playlist window")
	}

	// Equalizer edits real Meiro EQ settings and bands.
	eqTT := ui.NewTester(a.winampEQView, winamp.EQWidth, winamp.EQHeight)
	eqTT.Frame()
	mustClick(t, eqTT, "EQ On")
	if !a.settings.EQOn {
		t.Fatal("expected EQ On to enable a.settings.EQOn")
	}
	mustClick(t, eqTT, "EQ Presets")
	mustClick(t, eqTT, "Preset Bass Boost")
	if a.settings.EQBands[0] != 7.5 {
		t.Fatalf("expected Bass Boost preset band 0 == 7.5, got %v", a.settings.EQBands[0])
	}
	if len(a.eqApplied) != player.EQBandCount || a.eqApplied[0] != 7.5 {
		t.Fatalf("expected EQ engine updated to 7.5 dB, got %v", a.eqApplied)
	}

	// Closing EQ does not affect WinampMode.
	mustClick(t, eqTT, "EQ Close")
	if a.settings.WinampShowEQ || !a.settings.WinampMode {
		t.Fatalf("expected EQ closed while staying in WinampMode (showEQ=%v mode=%v)", a.settings.WinampShowEQ, a.settings.WinampMode)
	}
}

func TestWinampSkinSwitchPreservesOldOnErrorAndBoundsHeap(t *testing.T) {
	resetFakes()
	a := newTestApp(t)
	dir := t.TempDir()
	skinA := filepath.Join(dir, "skin_a.wsz")
	skinB := filepath.Join(dir, "skin_b.wsz")
	badSkin := filepath.Join(dir, "corrupt.wsz")
	writeTestWSZSkin(t, skinA, color.RGBA{R: 120, G: 30, B: 30, A: 255})
	writeTestWSZSkin(t, skinB, color.RGBA{R: 30, G: 30, B: 140, A: 255})
	if err := os.WriteFile(badSkin, []byte("not-a-valid-wsz"), 0o600); err != nil {
		t.Fatal(err)
	}

	a.saver.Path = filepath.Join(dir, "settings.json")
	a.settings.WinampMode = true
	if err := a.applyWinampSkin(skinA); err != nil {
		t.Fatalf("applyWinampSkin(skinA): %v", err)
	}
	prev := a.winamp.skin

	tt := ui.NewTester(a.winampMainView, winamp.MainWidth, winamp.MainHeight)
	tt.Frame()
	pxA := tt.Image().RGBAAt(5, 60)
	if pxA.R <= pxA.B {
		t.Fatalf("expected red-tinted skinA pixel at (5,60), got %+v", pxA)
	}

	// Failed load must keep previous working skin intact.
	if err := a.applyWinampSkin(badSkin); err == nil {
		t.Fatal("expected bad skin to return validation error")
	}
	if a.winamp.skin != prev || a.settings.WinampSkin != skinA {
		t.Fatalf("failed skin switch did not preserve previous skin (skin=%v path=%q)", a.winamp.skin == prev, a.settings.WinampSkin)
	}
	if a.winamp.skinError.Peek() == "" {
		t.Fatal("expected skinError message populated on invalid skin")
	}

	if err := a.applyWinampSkin(skinB); err != nil {
		t.Fatalf("applyWinampSkin(skinB): %v", err)
	}
	tt.Frame()
	pxB := tt.Image().RGBAAt(5, 60)
	if pxB.B <= pxB.R {
		t.Fatalf("expected blue-tinted skinB pixel at (5,60) after live switch, got %+v", pxB)
	}

	// Repeated skin switches must release old assets cleanly without unbounded growth.
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := range 24 {
		target := skinB
		if i%2 == 0 {
			target = skinA
		}
		if err := a.applyWinampSkin(target); err != nil {
			t.Fatalf("switch %d failed: %v", i, err)
		}
	}
	a.restoreDefaultWinampSkin()
	runtime.GC()
	runtime.ReadMemStats(&after)

	var growth int64
	if after.HeapAlloc > before.HeapAlloc {
		growth = int64(after.HeapAlloc - before.HeapAlloc)
	}
	// Each full skin holds >500 KB of bitmap data; 24 switches must not retain ~12+ MB.
	if growth > 2<<20 {
		t.Fatalf("unbounded heap growth after 24 skin switches: %d bytes", growth)
	}
}

func TestWinampPlaylistSnappedSizesAndSkinProperty(t *testing.T) {
	rootUICheck(t, func(rt *rapid.T, tb *rootUIRapidTB) {
		resetFakes()
		a := newTestApp(tb)
		w := rapid.IntRange(100, 600).Draw(rt, "w")
		h := rapid.IntRange(80, 450).Draw(rt, "h")
		a.settings.WinampPlaylistRect = &settings.WinampWindowRect{Width: w, Height: h}
		sz := a.winampPlaylistLogicalSize()
		wantW, wantH := winamp.SnapPlaylistSize(w, h)
		tb.must(sz == image.Pt(wantW, wantH), "got playlist logical size %v, want %dx%d", sz, wantW, wantH)

		rawScale := rapid.Float64Range(-3.0, 5.0).Draw(rt, "scale")
		a.settings.WinampScale = rawScale
		sc := a.winampScale()
		steps := math.Round((sc - settings.MinWinampScale) / settings.WinampScaleStep)
		snapped := math.Round((settings.MinWinampScale+steps*settings.WinampScaleStep)*100) / 100
		tb.must(sc >= settings.MinWinampScale && sc <= settings.MaxWinampScale && sc == snapped,
			"clamped scale %v must snap to 0.05 step in [1.0, 2.0]", sc)
	})
}

func TestWinampFractionalScalingSettingsAndUIPixels(t *testing.T) {
	resetFakes()
	a := newTestApp(t)
	a.settings.WinampMode = true
	a.ensureWinampSkinLoaded()

	// Step through fractional 0.05 increments via UI controls and verify dimensions.
	a.setWinampScale(1.25)
	if got := a.winampScale(); got != 1.25 {
		t.Fatalf("expected scale 1.25, got %v", got)
	}
	w, h := a.winampMainDimensions()
	wantW, wantH := winamp.ScaledDim(winamp.MainWidth, 1.25), winamp.ScaledDim(winamp.MainHeight, 1.25)
	if w != wantW || h != wantH {
		t.Fatalf("scaled main dimensions = %dx%d, want %dx%d", w, h, wantW, wantH)
	}

	tt := ui.NewTester(a.winampMainView, float32(w), float32(h))
	tt.Frame()
	if gotImg := tt.Image().Bounds().Size(); gotImg.X != wantW || gotImg.Y != wantH {
		t.Fatalf("rendered canvas = %v, want %dx%d", gotImg, wantW, wantH)
	}

	// Open settings card, search Winamp, and adjust scale via +0.05 / -0.05 buttons.
	a.settings.WinampMode = false
	st := ui.NewTester(a.view, 1000, 900)
	st.Frame()
	mustClick(t, st, "Settings")
	mustClick(t, st, "Search settings")
	st.Type("winamp")
	st.Frame()
	mustClick(t, st, "+")
	if got := a.winampScale(); got != 1.30 {
		t.Fatalf("expected + button to step scale to 1.30, got %v", got)
	}
	mustClick(t, st, "-")
	if got := a.winampScale(); got != 1.25 {
		t.Fatalf("expected - button to step scale back to 1.25, got %v", got)
	}
	mustClick(t, st, "Unified")
	if !a.settings.WinampUnifiedWindow {
		t.Fatal("expected Unified button in Settings to set WinampUnifiedWindow=true")
	}
	mustClick(t, st, "Waveform")
	if a.winampVisMode() != winamp.VisWaveform {
		t.Fatalf("expected Waveform button in Settings to set VisWaveform, got %q", a.winampVisMode())
	}
}

func TestWinampUnifiedWindowComposesPlayerEQAndPlaylist(t *testing.T) {
	resetFakes()
	a, _ := playbackApp(t)
	tracks := []youtube.MusicItem{
		{VideoID: "vid-1", Title: "Unified Alpha", Artist: "Artist A", Duration: "2:00"},
		{VideoID: "vid-2", Title: "Unified Beta", Artist: "Artist B", Duration: "2:30"},
	}
	a.playFrom(tracks[0], tracks, 0, youtube.UpNextOptions{}, "")
	a.settings.WinampMode = true
	a.settings.WinampUnifiedWindow = true
	a.setWinampScale(1.15)
	a.ensureWinampSkinLoaded()

	uw, uh := a.winampUnifiedDimensions()
	wantMainW := winamp.ScaledDim(winamp.MainWidth, 1.15)
	wantUnifiedH := winamp.ScaledDim(winamp.MainHeight+winamp.EQHeight+winamp.PlaylistMinHeight*2, 1.15)
	if uw != wantMainW || uh != wantUnifiedH {
		t.Fatalf("unified dimensions = %dx%d, want %dx%d", uw, uh, wantMainW, wantUnifiedH)
	}

	tt := ui.NewTester(a.winampUnifiedView, float32(uw), float32(uh))
	tt.Frame()

	// All three panes' controls must coexist simultaneously inside the single unified view.
	for _, label := range []string{"Shuffle", "Visualizer", "EQ On", "EQ Presets", "Playlist UP", "Playlist Close"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("expected control %q in unified Winamp view", label)
		}
	}

	// Closing EQ pane hides EQ inside unified mode and shrinks dimensions without opening/closing separate OS windows.
	mustClick(t, tt, "EQ Close")
	if a.settings.WinampShowEQ || !a.settings.WinampMode || !a.settings.WinampUnifiedWindow {
		t.Fatalf("expected EQ toggled off inside unified mode (showEQ=%v mode=%v unified=%v)", a.settings.WinampShowEQ, a.settings.WinampMode, a.settings.WinampUnifiedWindow)
	}
	if a.winamp.eqWin != nil || a.winamp.plWin != nil {
		t.Fatalf("unified mode must never spawn secondary EQ/PL windows")
	}
	_, shrunkH := a.winampUnifiedDimensions()
	if shrunkH >= uh {
		t.Fatalf("closing EQ must shrink unified window height (%d -> %d)", uh, shrunkH)
	}
	if _, ok := tt.Find("EQ On"); ok {
		t.Fatal("EQ controls should disappear when WinampShowEQ is toggled off")
	}
	if _, ok := tt.Find("Playlist UP"); !ok {
		t.Fatal("Playlist pane must remain visible when only EQ is closed")
	}
}

func TestWinampVisualizerAudioReactiveAndModeSwitching(t *testing.T) {
	resetFakes()
	tone := playbackTone(t, 5)
	a, res := playbackApp(t)
	res.file = tone
	tracks := []youtube.MusicItem{
		{VideoID: "vid-1", Title: "Tone Test", Artist: "Synth", Duration: "0:05"},
	}
	a.playFrom(tracks[0], tracks, 0, youtube.UpNextOptions{}, "")
	a.settings.WinampMode = true
	a.setWinampScale(1.0)
	a.ensureWinampSkinLoaded()

	tt := ui.NewTester(a.winampMainView, winamp.MainWidth, winamp.MainHeight)
	tt.Frame()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && (!a.player.Playing() || a.player.SamplePCM(a.winamp.visLeft, a.winamp.visRight) == 0) {
		time.Sleep(25 * time.Millisecond)
		tt.Frame()
	}
	if !a.player.Playing() {
		t.Fatal("expected player to start playing test track")
	}

	// Spectrum mode reacts to real decoded PCM audio.
	if !a.stepWinampVisualizer(0.033) {
		t.Fatal("expected spectrum analyzer active while audio plays")
	}
	peakBar := 0.0
	for _, b := range a.winamp.visAnalyzer.Bars {
		peakBar = max(peakBar, b)
	}
	if peakBar <= 0.05 {
		t.Fatalf("expected non-zero audio-reactive spectrum bars while playing, got peak %v", peakBar)
	}

	// Clicking visualizer cycles Spectrum -> Waveform -> VU Meter -> Off -> Spectrum.
	mustClick(t, tt, "Visualizer")
	if a.winampVisMode() != winamp.VisWaveform {
		t.Fatalf("expected Waveform after 1st click, got %q", a.winampVisMode())
	}
	a.stepWinampVisualizer(0.033)
	maxWave := float32(0)
	for _, w := range a.winamp.visAnalyzer.Wave {
		if abs := float32(math.Abs(float64(w))); abs > maxWave {
			maxWave = abs
		}
	}
	if maxWave <= 0.02 {
		t.Fatalf("expected non-zero waveform trace while playing, got max %v", maxWave)
	}

	mustClick(t, tt, "Visualizer")
	if a.winampVisMode() != winamp.VisVU {
		t.Fatalf("expected VU Meter after 2nd click, got %q", a.winampVisMode())
	}
	a.stepWinampVisualizer(0.033)
	if a.winamp.visAnalyzer.VULeft <= 0.05 || a.winamp.visAnalyzer.VURight <= 0.05 {
		t.Fatalf("expected active stereo VU meter levels while playing, got L=%v R=%v", a.winamp.visAnalyzer.VULeft, a.winamp.visAnalyzer.VURight)
	}

	mustClick(t, tt, "Visualizer")
	if a.winampVisMode() != winamp.VisOff {
		t.Fatalf("expected Off after 3rd click, got %q", a.winampVisMode())
	}
	mustClick(t, tt, "Visualizer")
	if a.winampVisMode() != winamp.VisSpectrum {
		t.Fatalf("expected wrap back to Spectrum after 4th click, got %q", a.winampVisMode())
	}

	// Pausing must silence PCM samples and allow visualizer to decay cleanly to zero.
	a.pause()
	settled := false
	for range 40 {
		if !a.stepWinampVisualizer(0.05) {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatal("expected visualizer bars to decay to zero after pause")
	}
}
