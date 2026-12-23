package winamp

import (
	"image"
	"image/color"
)

// DefaultBaseImage synthesizes an original, license-clean Meiro Classic sprite sheet
// conforming to standard Winamp 2.x sprite sheet coordinates. Used both when no
// .wsz archive is active and as per-sheet fallback for partial third-party skins.
func DefaultBaseImage(kind AssetKind) (image.Image, bool) {
	switch kind {
	case AssetMain:
		return makeDefaultMainBMP(), true
	case AssetTitlebar:
		return makeDefaultTitlebarBMP(), true
	case AssetCButtons:
		return makeDefaultCButtonsBMP(), true
	case AssetPosBar:
		return makeDefaultPosBarBMP(), true
	case AssetVolume:
		return makeDefaultVolumeBMP(), true
	case AssetBalance:
		return makeDefaultVolumeBMP(), true
	case AssetShufRep:
		return makeDefaultShufRepBMP(), true
	case AssetMonoSter:
		return makeDefaultMonoSterBMP(), true
	case AssetPlayPaus:
		return makeDefaultPlayPausBMP(), true
	case AssetNumbers, AssetNumsEx:
		return makeDefaultNumbersBMP(), true
	case AssetText:
		return makeDefaultTextBMP(), true
	case AssetEQMain:
		return makeDefaultEQMainBMP(), true
	case AssetPledit:
		return makeDefaultPleditBMP(), true
	case AssetEQEx, AssetGen, AssetGenEx, AssetAVS, AssetMiniBrowser, AssetVideo,
		AssetPleditTxt, AssetVisColorTxt, AssetRegionTxt:
		return nil, false
	default:
		return nil, false
	}
}

var (
	baseBg     = color.RGBA{R: 0x20, G: 0x26, B: 0x36, A: 0xFF}
	basePanel  = color.RGBA{R: 0x0B, G: 0x0F, B: 0x16, A: 0xFF}
	baseBevelL = color.RGBA{R: 0x4A, G: 0x56, B: 0x72, A: 0xFF}
	baseBevelD = color.RGBA{R: 0x10, G: 0x14, B: 0x1E, A: 0xFF}
	baseTitleA = color.RGBA{R: 0x2F, G: 0x4B, B: 0x7C, A: 0xFF}
	baseTitleI = color.RGBA{R: 0x26, G: 0x2C, B: 0x3A, A: 0xFF}
	baseFace   = color.RGBA{R: 0x36, G: 0x40, B: 0x58, A: 0xFF}
	baseLED    = color.RGBA{R: 0x00, G: 0xF0, B: 0x78, A: 0xFF}
	baseLEDDim = color.RGBA{R: 0x1B, G: 0x4A, B: 0x35, A: 0xFF}
	baseAccent = color.RGBA{R: 0xF0, G: 0xB8, B: 0x3C, A: 0xFF}
	baseText   = color.RGBA{R: 0xE6, G: 0xEE, B: 0xF8, A: 0xFF}
)

func fillRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	clipped := r.Intersect(img.Bounds())
	for y := clipped.Min.Y; y < clipped.Max.Y; y++ {
		for x := clipped.Min.X; x < clipped.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func drawBevelBox(img *image.RGBA, r image.Rectangle, face, hi, lo color.RGBA) {
	fillRect(img, r, face)
	for x := r.Min.X; x < r.Max.X; x++ {
		img.SetRGBA(x, r.Min.Y, hi)
		img.SetRGBA(x, r.Max.Y-1, lo)
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		img.SetRGBA(r.Min.X, y, hi)
		img.SetRGBA(r.Max.X-1, y, lo)
	}
}

func makeDefaultMainBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, MainWidth, MainHeight))
	drawBevelBox(img, img.Bounds(), baseBg, baseBevelL, baseBevelD)
	// LCD readout area + title readout area.
	drawBevelBox(img, image.Rect(24, 22, 104, 83), basePanel, baseBevelD, baseBevelL)
	drawBevelBox(img, image.Rect(108, 22, 267, 52), basePanel, baseBevelD, baseBevelL)
	// Clutter bar slot.
	drawBevelBox(img, MainClutterRect, basePanel, baseBevelD, baseBevelL)
	return img
}

func makeDefaultTitlebarBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 344, 87))
	// Active & inactive main titlebars, plus WindowShade bars.
	drawBevelBox(img, image.Rect(27, 0, 302, 14), baseTitleA, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(27, 15, 302, 29), baseTitleI, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(27, 29, 302, 43), baseTitleA, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(27, 42, 302, 56), baseTitleI, baseBevelL, baseBevelD)

	// Accent racing stripes across the classic Winamp title bar.
	for _, yBase := range []int{0, 29} {
		for x := 38; x < 110; x++ {
			img.SetRGBA(x, yBase+4, baseAccent)
			img.SetRGBA(x, yBase+9, baseAccent)
		}
		for x := 172; x < 238; x++ {
			img.SetRGBA(x, yBase+4, baseAccent)
			img.SetRGBA(x, yBase+9, baseAccent)
		}
	}

	// Titlebar buttons at x=0 (menu), 9 (min), 18 (close); y=0 normal, y=9 pressed; shade at y=18/27.
	drawTitleButtons := func(bx, by int, pressed bool, kind int) {
		hi, lo := baseBevelL, baseBevelD
		if pressed {
			hi, lo = lo, hi
		}
		drawBevelBox(img, image.Rect(bx, by, bx+9, by+9), baseFace, hi, lo)
		switch kind {
		case 0: // menu bar
			fillRect(img, image.Rect(bx+2, by+4, bx+7, by+5), baseText)
		case 1: // minimize
			fillRect(img, image.Rect(bx+2, by+6, bx+7, by+7), baseText)
		case 2: // close
			for i := range 5 {
				img.SetRGBA(bx+2+i, by+2+i, baseText)
				img.SetRGBA(bx+6-i, by+2+i, baseText)
			}
		case 3: // shade
			fillRect(img, image.Rect(bx+2, by+2, bx+7, by+3), baseText)
			fillRect(img, image.Rect(bx+2, by+5, bx+7, by+7), baseAccent)
		}
	}
	for col := range 3 {
		drawTitleButtons(col*9, 0, false, col)
		drawTitleButtons(col*9, 9, true, col)
	}
	drawTitleButtons(0, 18, false, 3)
	drawTitleButtons(9, 18, true, 3)
	drawTitleButtons(0, 27, false, 3)
	drawTitleButtons(9, 27, true, 3)

	// Clutter bar normal at (304, 0).
	fillRect(img, image.Rect(304, 0, 312, 43), basePanel)
	letters := []byte{'O', 'A', 'I', 'D', 'V'}
	for i, ch := range letters {
		drawTinyChar(img, 306, 2+i*8, ch, baseText)
	}
	return img
}

func makeDefaultCButtonsBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 136, 36))
	specs := []struct {
		x, w int
		kind string
	}{
		{0, 23, "prev"},
		{23, 23, "play"},
		{46, 23, "pause"},
		{69, 23, "stop"},
		{92, 22, "next"},
		{114, 22, "eject"},
	}
	for row := range 2 {
		pressed := row == 1
		hi, lo := baseBevelL, baseBevelD
		if pressed {
			hi, lo = lo, hi
		}
		for _, sp := range specs {
			h := 18
			if sp.kind == "eject" {
				h = 16
			}
			r := image.Rect(sp.x, row*18, sp.x+sp.w, row*18+h)
			drawBevelBox(img, r, baseFace, hi, lo)
			cx, cy := sp.x+sp.w/2, row*18+h/2
			drawTransportGlyph(img, cx, cy, sp.kind, baseText)
		}
	}
	return img
}

func drawTransportGlyph(img *image.RGBA, cx, cy int, kind string, c color.RGBA) {
	switch kind {
	case "play":
		for dy := -3; dy <= 3; dy++ {
			w := 4 - absInt(dy)
			fillRect(img, image.Rect(cx-2, cy+dy, cx-2+w+1, cy+dy+1), c)
		}
	case "pause":
		fillRect(img, image.Rect(cx-3, cy-3, cx-1, cy+4), c)
		fillRect(img, image.Rect(cx+1, cy-3, cx+3, cy+4), c)
	case "stop":
		fillRect(img, image.Rect(cx-3, cy-3, cx+4, cy+4), c)
	case "prev":
		fillRect(img, image.Rect(cx-4, cy-3, cx-3, cy+4), c)
		for dy := -3; dy <= 3; dy++ {
			w := 4 - absInt(dy)
			fillRect(img, image.Rect(cx+3-w, cy+dy, cx+4, cy+dy+1), c)
		}
	case "next":
		fillRect(img, image.Rect(cx+3, cy-3, cx+4, cy+4), c)
		for dy := -3; dy <= 3; dy++ {
			w := 4 - absInt(dy)
			fillRect(img, image.Rect(cx-4, cy+dy, cx-4+w, cy+dy+1), c)
		}
	case "eject":
		for dy := range 4 {
			fillRect(img, image.Rect(cx-dy, cy-3+dy, cx+dy+1, cy-2+dy), c)
		}
		fillRect(img, image.Rect(cx-3, cy+2, cx+4, cy+4), c)
	}
}

func makeDefaultPosBarBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 307, 10))
	drawBevelBox(img, image.Rect(0, 0, 248, 10), basePanel, baseBevelD, baseBevelL)
	fillRect(img, image.Rect(3, 4, 245, 6), baseBevelL)
	drawBevelBox(img, image.Rect(248, 0, 277, 10), baseAccent, baseText, baseBevelD)
	drawBevelBox(img, image.Rect(278, 0, 307, 10), baseLED, baseText, baseBevelD)
	return img
}

func makeDefaultVolumeBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 68, 433))
	for i := range 28 {
		y := i * 15
		drawBevelBox(img, image.Rect(0, y, 68, y+13), basePanel, baseBevelD, baseBevelL)
		fillW := 4 + (i * 60 / 27)
		c := baseLED
		if i > 20 {
			c = baseAccent
		}
		fillRect(img, image.Rect(2, y+4, 2+fillW, y+9), c)
	}
	drawBevelBox(img, image.Rect(0, 422, 14, 433), baseAccent, baseText, baseBevelD)
	drawBevelBox(img, image.Rect(15, 422, 29, 433), baseFace, baseBevelL, baseBevelD)
	return img
}

func makeDefaultShufRepBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 92, 85))
	drawBtn := func(x, y, w, h int, on, pressed bool, text string) {
		hi, lo := baseBevelL, baseBevelD
		if pressed {
			hi, lo = lo, hi
		}
		drawBevelBox(img, image.Rect(x, y, x+w, y+h), baseFace, hi, lo)
		c := baseLEDDim
		if on {
			c = baseLED
		}
		drawWordTiny(img, x+3, y+(h-5)/2, text, c)
	}
	for state := range 4 {
		y := state * 15
		on := state >= 2
		pressed := state%2 == 1
		drawBtn(0, y, 28, 15, on, pressed, "REP")
		drawBtn(28, y, 46, 15, on, pressed, "SHUFFLE")
	}
	drawBtn(0, 61, 23, 12, false, false, "EQ")
	drawBtn(0, 73, 23, 12, true, false, "EQ")
	drawBtn(46, 61, 23, 12, false, true, "EQ")
	drawBtn(46, 73, 23, 12, true, true, "EQ")

	drawBtn(23, 61, 23, 12, false, false, "PL")
	drawBtn(23, 73, 23, 12, true, false, "PL")
	drawBtn(69, 61, 23, 12, false, true, "PL")
	drawBtn(69, 73, 23, 12, true, true, "PL")
	return img
}

func makeDefaultMonoSterBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 56, 24))
	fillRect(img, img.Bounds(), basePanel)
	drawWordTiny(img, 2, 3, "STEREO", baseLED)
	drawWordTiny(img, 2, 15, "STEREO", baseLEDDim)
	drawWordTiny(img, 31, 3, "MONO", baseLED)
	drawWordTiny(img, 31, 15, "MONO", baseLEDDim)
	return img
}

func makeDefaultPlayPausBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 42, 9))
	fillRect(img, img.Bounds(), basePanel)
	drawTransportGlyph(img, 4, 4, "play", baseLED)
	drawTransportGlyph(img, 13, 4, "pause", baseAccent)
	drawTransportGlyph(img, 22, 4, "stop", baseText)
	return img
}

var sevenSegMasks = [12]uint8{
	0b1110111, // 0
	0b0100100, // 1
	0b1011101, // 2
	0b1101101, // 3
	0b0101110, // 4
	0b1101011, // 5
	0b1111011, // 6
	0b0100101, // 7
	0b1111111, // 8
	0b1101111, // 9
	0b0000000, // space
	0b0001000, // minus
}

func makeDefaultNumbersBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 108, 13))
	fillRect(img, img.Bounds(), basePanel)
	for i := range 12 {
		ox := i * 9
		mask := sevenSegMasks[i]
		seg := func(bit uint, r image.Rectangle) {
			c := baseLEDDim
			if mask&(1<<bit) != 0 {
				c = baseLED
			}
			fillRect(img, r.Add(image.Pt(ox, 0)), c)
		}
		seg(0, image.Rect(2, 1, 7, 2))   // top
		seg(1, image.Rect(1, 2, 2, 6))   // top-left
		seg(2, image.Rect(7, 2, 8, 6))   // top-right
		seg(3, image.Rect(2, 6, 7, 7))   // middle
		seg(4, image.Rect(1, 7, 2, 11))  // bottom-left
		seg(5, image.Rect(7, 7, 8, 11))  // bottom-right
		seg(6, image.Rect(2, 11, 7, 12)) // bottom
	}
	return img
}

func makeDefaultTextBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 155, 18))
	fillRect(img, img.Bounds(), basePanel)
	for ch := byte(32); ch <= 95; ch++ {
		rect := TextGlyphRect(ch)
		if ch != ' ' {
			drawTinyChar(img, rect.Min.X, rect.Min.Y, ch, baseLED)
		}
	}
	return img
}

func makeDefaultEQMainBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 275, 315))
	drawBevelBox(img, image.Rect(0, 0, 275, 116), baseBg, baseBevelL, baseBevelD)
	drawBevelBox(img, EQGraphRect, basePanel, baseBevelD, baseBevelL)
	drawBevelBox(img, image.Rect(0, 134, 275, 148), baseTitleA, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(0, 149, 275, 163), baseTitleI, baseBevelL, baseBevelD)

	// On / Auto / Presets buttons.
	drawBevelBox(img, image.Rect(10, 119, 35, 131), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 14, 122, "ON", baseLEDDim)
	drawBevelBox(img, image.Rect(69, 119, 94, 131), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 73, 122, "ON", baseLED)
	drawBevelBox(img, image.Rect(35, 119, 68, 131), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 38, 122, "AUTO", baseBevelL)
	drawBevelBox(img, image.Rect(224, 164, 268, 176), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 227, 167, "PRESET", baseText)
	drawBevelBox(img, image.Rect(224, 176, 268, 188), baseFace, baseBevelD, baseBevelL)
	drawWordTiny(img, 227, 179, "PRESET", baseLED)

	// Graph background at (0, 294).
	drawBevelBox(img, image.Rect(0, 294, 113, 313), basePanel, baseBevelD, baseBevelL)
	fillRect(img, image.Rect(0, 303, 113, 304), baseLEDDim)

	// Slider thumbs at (0, 164) & (0, 176).
	drawBevelBox(img, image.Rect(0, 164, 11, 175), baseFace, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(0, 176, 11, 187), baseAccent, baseText, baseBevelD)

	// 28 slider gradient tracks.
	for i := range 28 {
		col := i % 14
		row := i / 14
		bx := 13 + col*15
		by := 164 + row*65
		drawBevelBox(img, image.Rect(bx, by, bx+14, by+63), basePanel, baseBevelD, baseBevelL)
		t := float64(i) / 27.0
		c := color.RGBA{R: uint8(240 * t), G: uint8(240 - 90*t), B: 60, A: 0xFF}
		fillRect(img, image.Rect(bx+5, by+4, bx+9, by+59), c)
	}
	return img
}

func makeDefaultPleditBMP() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 280, 186))
	// Top corners, title, tile, and bottom bar sprites matching Winamp pledit grid.
	drawBevelBox(img, image.Rect(0, 0, 25, 20), baseTitleA, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(26, 0, 126, 20), baseTitleA, baseBevelL, baseBevelD)
	drawWordTiny(img, 42, 7, "MEIRO PLAYLIST", baseAccent)
	drawBevelBox(img, image.Rect(127, 0, 152, 20), baseTitleA, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(153, 0, 178, 20), baseTitleA, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(0, 21, 25, 41), baseTitleI, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(26, 21, 126, 41), baseTitleI, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(127, 21, 152, 41), baseTitleI, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(153, 21, 178, 41), baseTitleI, baseBevelL, baseBevelD)

	// Side frames + scrollbar track/thumb.
	drawBevelBox(img, image.Rect(0, 42, 12, 71), baseBg, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(31, 42, 51, 71), baseBg, baseBevelL, baseBevelD)
	fillRect(img, image.Rect(36, 42, 45, 71), basePanel)
	drawBevelBox(img, image.Rect(52, 53, 60, 71), baseFace, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(61, 53, 69, 71), baseAccent, baseText, baseBevelD)

	// Bottom bar left, center tile, right.
	drawBevelBox(img, image.Rect(0, 72, 125, 110), baseBg, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(179, 0, 204, 38), baseBg, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(126, 72, 276, 110), baseBg, baseBevelL, baseBevelD)
	drawBevelBox(img, image.Rect(11, 81, 36, 99), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 15, 87, "+ADD", baseText)
	drawBevelBox(img, image.Rect(39, 81, 64, 99), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 43, 87, "-REM", baseText)
	drawBevelBox(img, image.Rect(67, 81, 92, 99), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 73, 87, "UP", baseText)
	drawBevelBox(img, image.Rect(95, 81, 120, 99), baseFace, baseBevelL, baseBevelD)
	drawWordTiny(img, 100, 87, "DN", baseText)
	return img
}

var tinyFont4x5 = map[byte][5]uint8{
	'A':  {0b0110, 0b1001, 0b1111, 0b1001, 0b1001},
	'B':  {0b1110, 0b1001, 0b1110, 0b1001, 0b1110},
	'C':  {0b0111, 0b1000, 0b1000, 0b1000, 0b0111},
	'D':  {0b1110, 0b1001, 0b1001, 0b1001, 0b1110},
	'E':  {0b1111, 0b1000, 0b1110, 0b1000, 0b1111},
	'F':  {0b1111, 0b1000, 0b1110, 0b1000, 0b1000},
	'G':  {0b0111, 0b1000, 0b1011, 0b1001, 0b0111},
	'H':  {0b1001, 0b1001, 0b1111, 0b1001, 0b1001},
	'I':  {0b1110, 0b0100, 0b0100, 0b0100, 0b1110},
	'J':  {0b0011, 0b0001, 0b0001, 0b1001, 0b0110},
	'K':  {0b1001, 0b1010, 0b1100, 0b1010, 0b1001},
	'L':  {0b1000, 0b1000, 0b1000, 0b1000, 0b1111},
	'M':  {0b1001, 0b1111, 0b1111, 0b1001, 0b1001},
	'N':  {0b1001, 0b1101, 0b1011, 0b1001, 0b1001},
	'O':  {0b0110, 0b1001, 0b1001, 0b1001, 0b0110},
	'P':  {0b1110, 0b1001, 0b1110, 0b1000, 0b1000},
	'Q':  {0b0110, 0b1001, 0b1011, 0b1010, 0b0101},
	'R':  {0b1110, 0b1001, 0b1110, 0b1010, 0b1001},
	'S':  {0b0111, 0b1000, 0b0110, 0b0001, 0b1110},
	'T':  {0b1111, 0b0100, 0b0100, 0b0100, 0b0100},
	'U':  {0b1001, 0b1001, 0b1001, 0b1001, 0b0110},
	'V':  {0b1001, 0b1001, 0b1001, 0b0110, 0b0110},
	'W':  {0b1001, 0b1001, 0b1111, 0b1111, 0b1001},
	'X':  {0b1001, 0b0110, 0b0110, 0b1001, 0b1001},
	'Y':  {0b1001, 0b0110, 0b0100, 0b0100, 0b0100},
	'Z':  {0b1111, 0b0010, 0b0100, 0b1000, 0b1111},
	'0':  {0b0110, 0b1001, 0b1001, 0b1001, 0b0110},
	'1':  {0b0100, 0b1100, 0b0100, 0b0100, 0b1110},
	'2':  {0b1110, 0b0001, 0b0110, 0b1000, 0b1111},
	'3':  {0b1110, 0b0001, 0b0110, 0b0001, 0b1110},
	'4':  {0b1001, 0b1001, 0b1111, 0b0001, 0b0001},
	'5':  {0b1111, 0b1000, 0b1110, 0b0001, 0b1110},
	'6':  {0b0111, 0b1000, 0b1110, 0b1001, 0b0110},
	'7':  {0b1111, 0b0001, 0b0010, 0b0100, 0b0100},
	'8':  {0b0110, 0b1001, 0b0110, 0b1001, 0b0110},
	'9':  {0b0110, 0b1001, 0b0111, 0b0001, 0b1110},
	'-':  {0b0000, 0b0000, 0b1110, 0b0000, 0b0000},
	'+':  {0b0000, 0b0100, 0b1110, 0b0100, 0b0000},
	':':  {0b0000, 0b0100, 0b0000, 0b0100, 0b0000},
	'.':  {0b0000, 0b0000, 0b0000, 0b0000, 0b0100},
	'/':  {0b0001, 0b0010, 0b0100, 0b1000, 0b0000},
	'\\': {0b1000, 0b0100, 0b0010, 0b0001, 0b0000},
	'(':  {0b0010, 0b0100, 0b0100, 0b0100, 0b0010},
	')':  {0b0100, 0b0010, 0b0010, 0b0010, 0b0100},
	'!':  {0b0100, 0b0100, 0b0100, 0b0000, 0b0100},
	'?':  {0b1110, 0b0001, 0b0110, 0b0000, 0b0100},
	'[':  {0b0110, 0b0100, 0b0100, 0b0100, 0b0110},
	']':  {0b0110, 0b0010, 0b0010, 0b0010, 0b0110},
	'_':  {0b0000, 0b0000, 0b0000, 0b0000, 0b1111},
	'=':  {0b0000, 0b1110, 0b0000, 0b1110, 0b0000},
	'$':  {0b0111, 0b1100, 0b0110, 0b0011, 0b1110},
	'#':  {0b1010, 0b1111, 0b1010, 0b1111, 0b1010},
	'*':  {0b1010, 0b0100, 0b1010, 0b0000, 0b0000},
	'&':  {0b0100, 0b1010, 0b0100, 0b1010, 0b0101},
	'%':  {0b1001, 0b0010, 0b0100, 0b1000, 0b0000},
	'^':  {0b0100, 0b1010, 0b0000, 0b0000, 0b0000},
	'\'': {0b0100, 0b0100, 0b0000, 0b0000, 0b0000},
	'"':  {0b1010, 0b1010, 0b0000, 0b0000, 0b0000},
	'@':  {0b0110, 0b1011, 0b1011, 0b1000, 0b0111},
}

func drawTinyChar(img *image.RGBA, x, y int, ch byte, c color.RGBA) {
	if ch >= 'a' && ch <= 'z' {
		ch -= 'a' - 'A'
	}
	rows, ok := tinyFont4x5[ch]
	if !ok {
		rows = tinyFont4x5['-']
	}
	for dy := range 5 {
		for dx := range 4 {
			if rows[dy]&(1<<uint(3-dx)) != 0 {
				px, py := x+dx, y+dy
				if image.Pt(px, py).In(img.Bounds()) {
					img.SetRGBA(px, py, c)
				}
			}
		}
	}
}

func drawWordTiny(img *image.RGBA, x, y int, s string, c color.RGBA) {
	for i := range len(s) {
		drawTinyChar(img, x+i*5, y, s[i], c)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
