package winamp

import (
	"image"
	"math"
	"strings"
)

// Canonical Winamp 2.x window dimensions in skin pixels.
const (
	MainWidth       = 275
	MainHeight      = 116
	MainShadeHeight = 14

	EQWidth       = 275
	EQHeight      = 116
	EQShadeHeight = 14

	PlaylistMinWidth  = 275
	PlaylistMinHeight = 116
	PlaylistTileW     = 25
	PlaylistTileH     = 29
	PlaylistTopH      = 20
	PlaylistBottomH   = 38
	PlaylistLeftW     = 12
	PlaylistRightW    = 20
)

// TargetID identifies an interactive control or region across Winamp windows.
type TargetID int

const (
	TargetNone TargetID = iota
	TargetDragWindow
	TargetMenu
	TargetMinimize
	TargetShade
	TargetClose
	TargetPrev
	TargetPlay
	TargetPause
	TargetStop
	TargetNext
	TargetEject
	TargetSeek
	TargetVolume
	TargetShuffle
	TargetRepeat
	TargetToggleEQ
	TargetTogglePlaylist
	TargetTimeMode
	TargetVisualizer
	TargetClutterDouble
	TargetClutterBrowser
	TargetOpenMeiro
	// EQ window targets
	TargetEQOn
	TargetEQPresets
	TargetEQBand0
	TargetEQBand1
	TargetEQBand2
	TargetEQBand3
	TargetEQBand4
	TargetEQBand5
	TargetEQBand6
	TargetEQBand7
	TargetEQBand8
	TargetEQBand9
	// Playlist window targets
	TargetPlaylistClose
	TargetPlaylistShade
	TargetPlaylistList
	TargetPlaylistScroll
	TargetPlaylistResize
	TargetPlaylistAdd
	TargetPlaylistRemove
	TargetPlaylistMoveUp
	TargetPlaylistMoveDown
	TargetPlaylistClear
)

// TargetHit returns the hit target plus normalized [0..1] progress for sliders.
type TargetHit struct {
	ID       TargetID
	Bounds   image.Rectangle
	Progress float64
}

// SnapPlaylistSize clamps w and h to valid Winamp 2.x tiled playlist dimensions.
func SnapPlaylistSize(w, h int) (int, int) {
	if w < PlaylistMinWidth {
		w = PlaylistMinWidth
	}
	if h < PlaylistMinHeight {
		h = PlaylistMinHeight
	}
	wCols := (w - PlaylistMinWidth + PlaylistTileW/2) / PlaylistTileW
	hRows := (h - PlaylistMinHeight + PlaylistTileH/2) / PlaylistTileH
	return PlaylistMinWidth + wCols*PlaylistTileW, PlaylistMinHeight + hRows*PlaylistTileH
}

// ScaledDim rounds logical Winamp skin pixels by a fractional UI scale factor.
func ScaledDim(logical int, scale float64) int {
	if logical <= 0 {
		return 0
	}
	if scale <= 0 {
		scale = 1
	}
	return max(1, int(math.Round(float64(logical)*scale)))
}

// Static control destination rectangles on the 275x116 main player window.
var (
	MainTitlebarRect = image.Rect(0, 0, MainWidth, MainShadeHeight)
	MainMenuRect     = image.Rect(6, 3, 15, 12)
	MainMinimizeRect = image.Rect(244, 3, 253, 12)
	MainShadeRect    = image.Rect(254, 3, 263, 12)
	MainCloseRect    = image.Rect(264, 3, 273, 12)

	MainClutterRect        = image.Rect(10, 22, 18, 65)
	MainClutterOptionsRect = image.Rect(10, 22, 18, 30)
	MainClutterDoubleRect  = image.Rect(10, 47, 18, 55)

	MainTimeRect   = image.Rect(36, 26, 102, 39)
	MainVisRect    = image.Rect(24, 43, 100, 59)
	MainTitleRect  = image.Rect(111, 27, 265, 33)
	MainKBPSRect   = image.Rect(111, 43, 126, 49)
	MainKHZRect    = image.Rect(156, 43, 171, 49)
	MainPosBarRect = image.Rect(16, 72, 264, 82)
	MainVolumeRect = image.Rect(107, 57, 175, 70)

	MainPrevRect    = image.Rect(16, 88, 39, 106)
	MainPlayRect    = image.Rect(39, 88, 62, 106)
	MainPauseRect   = image.Rect(62, 88, 85, 106)
	MainStopRect    = image.Rect(85, 88, 108, 106)
	MainNextRect    = image.Rect(108, 88, 130, 106)
	MainEjectRect   = image.Rect(136, 89, 158, 105)
	MainShuffleRect = image.Rect(164, 89, 210, 104)
	MainRepeatRect  = image.Rect(210, 89, 238, 104)
	MainEQToggle    = image.Rect(219, 58, 242, 70)
	MainPLToggle    = image.Rect(242, 58, 265, 70)

	// WindowShade mini controls when shaded to 275x14.
	MainShadeClockRect = image.Rect(126, 4, 162, 11)
	MainShadePrevRect  = image.Rect(168, 2, 178, 12)
	MainShadePlayRect  = image.Rect(178, 2, 188, 12)
	MainShadePauseRect = image.Rect(188, 2, 198, 12)
	MainShadeStopRect  = image.Rect(198, 2, 208, 12)
	MainShadeNextRect  = image.Rect(208, 2, 218, 12)
	MainShadeEjectRect = image.Rect(218, 2, 228, 12)
)

// Static control destination rectangles on the 275x116 equalizer window.
var (
	EQTitlebarRect = image.Rect(0, 0, EQWidth, EQShadeHeight)
	EQShadeRect    = image.Rect(254, 3, 263, 12)
	EQCloseRect    = image.Rect(264, 3, 273, 12)
	EQOnRect       = image.Rect(14, 18, 39, 30)
	EQPresetsRect  = image.Rect(217, 18, 261, 30)
	EQGraphRect    = image.Rect(86, 17, 199, 36)
)

// EQBandRect returns the destination rect for EQ band [0..9] (matching 31Hz..16kHz).
func EQBandRect(band int) image.Rectangle {
	if band < 0 || band >= 10 {
		return image.Rectangle{}
	}
	x := 78 + band*18
	return image.Rect(x, 38, x+14, 101)
}

// HitTestMain resolves skin-pixel coordinates (x, y) inside the Winamp main window.
func HitTestMain(x, y int, shaded bool) TargetHit {
	pt := image.Pt(x, y)
	if pt.In(MainMenuRect) {
		return TargetHit{ID: TargetMenu, Bounds: MainMenuRect}
	}
	if pt.In(MainMinimizeRect) {
		return TargetHit{ID: TargetMinimize, Bounds: MainMinimizeRect}
	}
	if pt.In(MainShadeRect) {
		return TargetHit{ID: TargetShade, Bounds: MainShadeRect}
	}
	if pt.In(MainCloseRect) {
		return TargetHit{ID: TargetClose, Bounds: MainCloseRect}
	}

	if shaded {
		for _, item := range []struct {
			id TargetID
			r  image.Rectangle
		}{
			{TargetPrev, MainShadePrevRect},
			{TargetPlay, MainShadePlayRect},
			{TargetPause, MainShadePauseRect},
			{TargetStop, MainShadeStopRect},
			{TargetNext, MainShadeNextRect},
			{TargetEject, MainShadeEjectRect},
			{TargetTimeMode, MainShadeClockRect},
		} {
			if pt.In(item.r) {
				return TargetHit{ID: item.id, Bounds: item.r}
			}
		}
		if pt.In(MainTitlebarRect) {
			return TargetHit{ID: TargetDragWindow, Bounds: MainTitlebarRect}
		}
		return TargetHit{}
	}

	if pt.In(MainTitlebarRect) {
		return TargetHit{ID: TargetDragWindow, Bounds: MainTitlebarRect}
	}
	if pt.In(MainPosBarRect) {
		return TargetHit{ID: TargetSeek, Bounds: MainPosBarRect, Progress: SliderProgressX(x, MainPosBarRect, 29)}
	}
	if pt.In(MainVolumeRect) {
		return TargetHit{ID: TargetVolume, Bounds: MainVolumeRect, Progress: SliderProgressX(x, MainVolumeRect, 14)}
	}

	buttons := []struct {
		id TargetID
		r  image.Rectangle
	}{
		{TargetClutterBrowser, MainClutterOptionsRect},
		{TargetClutterDouble, MainClutterDoubleRect},
		{TargetTimeMode, MainTimeRect},
		{TargetVisualizer, MainVisRect},
		{TargetPrev, MainPrevRect},
		{TargetPlay, MainPlayRect},
		{TargetPause, MainPauseRect},
		{TargetStop, MainStopRect},
		{TargetNext, MainNextRect},
		{TargetEject, MainEjectRect},
		{TargetShuffle, MainShuffleRect},
		{TargetRepeat, MainRepeatRect},
		{TargetToggleEQ, MainEQToggle},
		{TargetTogglePlaylist, MainPLToggle},
	}
	for _, b := range buttons {
		if pt.In(b.r) {
			return TargetHit{ID: b.id, Bounds: b.r}
		}
	}
	return TargetHit{}
}

// HitTestEQ resolves skin-pixel coordinates (x, y) inside the Winamp equalizer window.
func HitTestEQ(x, y int) TargetHit {
	pt := image.Pt(x, y)
	if pt.In(EQShadeRect) {
		return TargetHit{ID: TargetShade, Bounds: EQShadeRect}
	}
	if pt.In(EQCloseRect) {
		return TargetHit{ID: TargetClose, Bounds: EQCloseRect}
	}
	if pt.In(EQTitlebarRect) {
		return TargetHit{ID: TargetDragWindow, Bounds: EQTitlebarRect}
	}
	if pt.In(EQOnRect) {
		return TargetHit{ID: TargetEQOn, Bounds: EQOnRect}
	}
	if pt.In(EQPresetsRect) {
		return TargetHit{ID: TargetEQPresets, Bounds: EQPresetsRect}
	}
	for i := range 10 {
		r := EQBandRect(i)
		if pt.In(r) {
			return TargetHit{
				ID:       TargetEQBand0 + TargetID(i),
				Bounds:   r,
				Progress: SliderProgressY(y, r, 11),
			}
		}
	}
	return TargetHit{}
}

// PlaylistListRect returns the inner scrollable track list bounds for a w x h playlist window.
func PlaylistListRect(w, h int) image.Rectangle {
	return image.Rect(PlaylistLeftW, PlaylistTopH, max(PlaylistLeftW+1, w-PlaylistRightW), max(PlaylistTopH+1, h-PlaylistBottomH))
}

// PlaylistScrollbarRect returns the vertical scrollbar hit bounds for a w x h playlist window.
func PlaylistScrollbarRect(w, h int) image.Rectangle {
	return image.Rect(max(0, w-15), PlaylistTopH, max(1, w-5), max(PlaylistTopH+1, h-PlaylistBottomH))
}

// PlaylistResizeGripRect returns the bottom-right resize handle bounds.
func PlaylistResizeGripRect(w, h int) image.Rectangle {
	return image.Rect(max(0, w-20), max(0, h-20), w, h)
}

// HitTestPlaylist resolves skin-pixel coordinates inside a snapped w x h playlist window.
func HitTestPlaylist(x, y, w, h int) TargetHit {
	pt := image.Pt(x, y)
	closeRect := image.Rect(w-11, 3, w-2, 12)
	shadeRect := image.Rect(w-21, 3, w-12, 12)
	titleRect := image.Rect(0, 0, w, PlaylistTopH)
	if pt.In(closeRect) {
		return TargetHit{ID: TargetPlaylistClose, Bounds: closeRect}
	}
	if pt.In(shadeRect) {
		return TargetHit{ID: TargetPlaylistShade, Bounds: shadeRect}
	}
	if pt.In(titleRect) {
		return TargetHit{ID: TargetDragWindow, Bounds: titleRect}
	}
	grip := PlaylistResizeGripRect(w, h)
	if pt.In(grip) {
		return TargetHit{ID: TargetPlaylistResize, Bounds: grip}
	}

	scrollRect := PlaylistScrollbarRect(w, h)
	if pt.In(scrollRect) {
		return TargetHit{ID: TargetPlaylistScroll, Bounds: scrollRect, Progress: SliderProgressY(y, scrollRect, 18)}
	}

	listRect := PlaylistListRect(w, h)
	if pt.In(listRect) {
		return TargetHit{ID: TargetPlaylistList, Bounds: listRect}
	}

	// Bottom action toolbar buttons on the 38px footer bar.
	by := h - 29
	actions := []struct {
		id TargetID
		r  image.Rectangle
	}{
		{TargetPlaylistAdd, image.Rect(11, by, 36, by+18)},
		{TargetPlaylistRemove, image.Rect(39, by, 64, by+18)},
		{TargetPlaylistMoveUp, image.Rect(67, by, 92, by+18)},
		{TargetPlaylistMoveDown, image.Rect(95, by, 120, by+18)},
		{TargetPlaylistClear, image.Rect(w-46, by, w-22, by+18)},
	}
	for _, a := range actions {
		if pt.In(a.r) {
			return TargetHit{ID: a.id, Bounds: a.r}
		}
	}

	// Compact bottom mini transport icons in the playlist bottom-right bar.
	mx := 130
	my := h - 16
	for i, tid := range []TargetID{TargetPrev, TargetPlay, TargetPause, TargetStop, TargetNext} {
		r := image.Rect(mx+i*10, my, mx+(i+1)*10, my+10)
		if pt.In(r) {
			return TargetHit{ID: tid, Bounds: r}
		}
	}
	return TargetHit{}
}

// SliderProgressX maps pointer X cleanly onto [0, 1] accounting for knob width.
func SliderProgressX(x int, track image.Rectangle, knobW int) float64 {
	travel := track.Dx() - knobW
	if travel <= 0 {
		return 0
	}
	p := float64(x-track.Min.X-knobW/2) / float64(travel)
	return clamp01(p)
}

// SliderProgressY maps pointer Y cleanly onto [0, 1] where 0 is top and 1 is bottom.
func SliderProgressY(y int, track image.Rectangle, knobH int) float64 {
	travel := track.Dy() - knobH
	if travel <= 0 {
		return 0
	}
	p := float64(y-track.Min.Y-knobH/2) / float64(travel)
	return clamp01(p)
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

// PosBarThumbX returns pixel offset within [0, 219] for progress in [0, 1].
func PosBarThumbX(progress float64) int {
	return int(math.Round(clamp01(progress) * float64(248-29)))
}

// VolumeFrameIndex maps volume [0..100] to volume.bmp frame index [0..27].
func VolumeFrameIndex(vol float64) int {
	v := min(max(vol, 0), 100) / 100.0
	return min(27, max(0, int(math.Round(v*27))))
}

// VolumeThumbOffsetX maps volume [0..100] to horizontal thumb offset within [0..51].
func VolumeThumbOffsetX(vol float64) int {
	v := min(max(vol, 0), 100) / 100.0
	return int(math.Round(v * float64(68-14-3)))
}

// EQFrameAndThumb converts gainDB in [-12, +12] into eqmain.bmp frame index [0..27]
// and thumb Y offset within [0..52] (top = +12 dB).
func EQFrameAndThumb(gainDB float64) (frame int, thumbY int) {
	norm := clamp01((gainDB + 12.0) / 24.0) // 1 = +12 dB (top), 0 = -12 dB (bottom)
	frame = min(27, max(0, int(math.Round(norm*27))))
	thumbY = int(math.Round((1.0 - norm) * float64(63-11)))
	return frame, thumbY
}

// TextGlyphRect returns the 5x6 sprite source rectangle in text.bmp for ASCII byte ch.
func TextGlyphRect(ch byte) image.Rectangle {
	if ch >= 'a' && ch <= 'z' {
		ch -= 'a' - 'A'
	}
	var row, col int
	switch {
	case ch >= 'A' && ch <= 'Z':
		row, col = 0, int(ch-'A')
	case ch == '"':
		row, col = 0, 26
	case ch == '@':
		row, col = 0, 27
	case ch >= '0' && ch <= '9':
		row, col = 1, int(ch-'0')
	default:
		row, col = textSymbolCoord(ch)
	}
	return image.Rect(col*5, row*6, col*5+5, row*6+6)
}

func textSymbolCoord(ch byte) (int, int) {
	switch ch {
	case ':':
		return 1, 12
	case '(':
		return 1, 13
	case ')':
		return 1, 14
	case '-':
		return 1, 15
	case '\'':
		return 1, 16
	case '!':
		return 1, 17
	case '_':
		return 1, 18
	case '+':
		return 1, 19
	case '\\':
		return 1, 20
	case '/':
		return 1, 21
	case '[':
		return 1, 22
	case ']':
		return 1, 23
	case '^':
		return 1, 24
	case '&':
		return 1, 25
	case '%':
		return 1, 26
	case '.':
		return 1, 27
	case '=':
		return 1, 28
	case '$':
		return 1, 29
	case '#':
		return 1, 30
	case '?':
		return 2, 3
	case '*':
		return 2, 4
	default:
		return 0, 29
	}
}

// DigitGlyphRect returns the 9x13 sprite rectangle in numbers.bmp/nums_ex.bmp for ch ('0'-'9', '-', ' ').
func DigitGlyphRect(ch byte, sheetWidth int) image.Rectangle {
	idx := 10 // space
	switch {
	case ch >= '0' && ch <= '9':
		idx = int(ch - '0')
	case ch == '-':
		if sheetWidth >= 108 {
			idx = 11
		}
	}
	x := idx * 9
	if x+9 > sheetWidth {
		return image.Rect(0, 0, min(9, sheetWidth), 13)
	}
	return image.Rect(x, 0, x+9, 13)
}

// IsASCIIPrintable reports whether s can be authentically rendered with text.bmp glyphs.
func IsASCIIPrintable(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b < 0x20 || b >= 0x7f {
			return false
		}
	}
	return true
}

// TextBitmapTint returns a high-contrast fallback foreground color sampled safely or classic green.
func FormatMarqueeText(title, artist string) string {
	t := strings.TrimSpace(title)
	a := strings.TrimSpace(artist)
	switch {
	case t == "" && a == "":
		return "Meiro Classic"
	case a == "":
		return t
	default:
		return a + " - " + t
	}
}
