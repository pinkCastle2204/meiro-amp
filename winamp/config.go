package winamp

import (
	"image"
	"image/color"
	"strconv"
	"strings"
)

const (
	maxRegionPolygons = 64
	maxRegionPoints   = 4096
	visColorCount     = 24
)

// PleditConfig stores parsed colors and font metadata from pledit.txt.
type PleditConfig struct {
	Normal     color.RGBA
	Current    color.RGBA
	NormalBG   color.RGBA
	SelectedBG color.RGBA
	MbBG       color.RGBA
	MbFG       color.RGBA
	Font       string
}

// DefaultPleditConfig returns classic Winamp playlist editor defaults.
func DefaultPleditConfig() PleditConfig {
	return PleditConfig{
		Normal:     color.RGBA{R: 0x00, G: 0xFF, B: 0x00, A: 0xFF},
		Current:    color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		NormalBG:   color.RGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xFF},
		SelectedBG: color.RGBA{R: 0x00, G: 0x00, B: 0xC6, A: 0xFF},
		MbBG:       color.RGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xFF},
		MbFG:       color.RGBA{R: 0x00, G: 0xFF, B: 0x00, A: 0xFF},
		Font:       "Arial",
	}
}

// ParsePleditTXT parses Winamp pledit.txt, preserving defaults on absent or malformed keys.
func ParsePleditTXT(data []byte) PleditConfig {
	cfg := DefaultPleditConfig()
	inText := true
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sec := strings.TrimSpace(line[1 : len(line)-1])
			inText = strings.EqualFold(sec, "Text")
			continue
		}
		if !inText {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch key {
		case "normal":
			if c, valid := parseHexColor(val); valid {
				cfg.Normal = c
			}
		case "current":
			if c, valid := parseHexColor(val); valid {
				cfg.Current = c
			}
		case "normalbg":
			if c, valid := parseHexColor(val); valid {
				cfg.NormalBG = c
			}
		case "selectedbg":
			if c, valid := parseHexColor(val); valid {
				cfg.SelectedBG = c
			}
		case "mbbg":
			if c, valid := parseHexColor(val); valid {
				cfg.MbBG = c
			}
		case "mbfg":
			if c, valid := parseHexColor(val); valid {
				cfg.MbFG = c
			}
		case "font":
			if val != "" {
				cfg.Font = strings.Trim(val, `"'`)
			}
		}
	}
	return cfg
}

func parseHexColor(raw string) (color.RGBA, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return color.RGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{
		R: uint8(v >> 16),
		G: uint8(v >> 8),
		B: uint8(v),
		A: 0xFF,
	}, true
}

// DefaultVisColors returns the classic 24-entry Winamp visualizer palette.
func DefaultVisColors() [visColorCount]color.RGBA {
	var pal [visColorCount]color.RGBA
	pal[0] = color.RGBA{R: 0, G: 0, B: 0, A: 255}
	pal[1] = color.RGBA{R: 24, G: 33, B: 41, A: 255}
	for i := 2; i < 18; i++ {
		// Winamp viscolor.txt runs top-to-bottom: index 2 = peak (hot), index 17 = base (green).
		t := float64(17-i) / 15.0
		pal[i] = color.RGBA{R: uint8(255 * t), G: uint8(255 * (1 - t*0.55)), B: 0, A: 255}
	}
	for i := 18; i < 23; i++ {
		pal[i] = color.RGBA{R: 0x00, G: 0xB8, B: 0xFF, A: 255}
	}
	pal[23] = color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}
	return pal
}

// ParseVisColorTXT parses Winamp viscolor.txt RGB triples, keeping defaults on invalid lines.
func ParseVisColorTXT(data []byte) [visColorCount]color.RGBA {
	pal := DefaultVisColors()
	idx := 0
	for line := range strings.SplitSeq(string(data), "\n") {
		if idx >= visColorCount {
			break
		}
		if cut, _, ok := strings.Cut(line, "//"); ok {
			line = cut
		}
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t'
		})
		if len(fields) < 3 {
			idx++
			continue
		}
		r, errR := strconv.Atoi(fields[0])
		g, errG := strconv.Atoi(fields[1])
		b, errB := strconv.Atoi(fields[2])
		if errR == nil && errG == nil && errB == nil {
			pal[idx] = color.RGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: 0xFF,
			}
		}
		idx++
	}
	return pal
}

func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// Polygon defines one closed vertex list in window pixel coordinates.
type Polygon []image.Point

// RegionConfig stores optional non-rectangular window masks from region.txt.
type RegionConfig struct {
	Normal      []Polygon
	WindowShade []Polygon
	Equalizer   []Polygon
	EqualizerWS []Polygon
}

// ParseRegionTXT parses Winamp region.txt polygon lists cleanly under strict bounds.
func ParseRegionTXT(data []byte) RegionConfig {
	var cfg RegionConfig
	var curSection string
	var curCounts []int
	var curCoords []int

	flush := func() {
		polys := buildPolygons(curCounts, curCoords)
		switch curSection {
		case "normal":
			cfg.Normal = polys
		case "windowshade":
			cfg.WindowShade = polys
		case "equalizer":
			cfg.Equalizer = polys
		case "equalizerws":
			cfg.EqualizerWS = polys
		}
		curCounts = nil
		curCoords = nil
	}

	for line := range strings.SplitSeq(string(data), "\n") {
		if cut, _, ok := strings.Cut(line, ";"); ok {
			line = cut
		}
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			curSection = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "numpoints":
			curCounts = parseIntList(v, maxRegionPolygons)
		case "pointlist":
			curCoords = parseIntList(v, maxRegionPoints*2)
		}
	}
	flush()
	return cfg
}

func parseIntList(raw string, maxItems int) []int {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	out := make([]int, 0, min(len(parts), maxItems))
	for _, p := range parts {
		if len(out) >= maxItems {
			break
		}
		v, err := strconv.Atoi(p)
		if err != nil {
			continue
		}
		out = append(out, v)
	}
	return out
}

func buildPolygons(counts, coords []int) []Polygon {
	if len(counts) == 0 || len(coords) < 6 {
		return nil
	}
	var out []Polygon
	pos := 0
	for _, n := range counts {
		if n < 3 || pos+n*2 > len(coords) {
			break
		}
		poly := make(Polygon, n)
		for i := range n {
			poly[i] = image.Pt(coords[pos+i*2], coords[pos+i*2+1])
		}
		out = append(out, poly)
		pos += n * 2
	}
	return out
}

// RasterizeRegion converts region polygons into scanline rectangles bounded by w x h.
// Coalesces identical vertical spans when horizontal intervals match to keep rect slices compact.
func RasterizeRegion(polys []Polygon, w, h int) []image.Rectangle {
	if len(polys) == 0 || w <= 0 || h <= 0 {
		return nil
	}
	rects := make([]image.Rectangle, 0, h)
	var xs []int
	for y := range h {
		xs = xs[:0]
		for _, poly := range polys {
			n := len(poly)
			for i := range n {
				a := poly[i]
				b := poly[(i+1)%n]
				if (a.Y <= y && b.Y > y) || (b.Y <= y && a.Y > y) {
					x := a.X + (y-a.Y)*(b.X-a.X)/(b.Y-a.Y)
					xs = append(xs, x)
				}
			}
		}
		if len(xs) < 2 {
			continue
		}
		sortInts(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			x0 := max(0, xs[i])
			x1 := min(w, xs[i+1])
			if x1 <= x0 {
				continue
			}
			r := image.Rect(x0, y, x1, y+1)
			if len(rects) > 0 {
				prev := &rects[len(rects)-1]
				if prev.Min.X == r.Min.X && prev.Max.X == r.Max.X && prev.Max.Y == r.Min.Y {
					prev.Max.Y = r.Max.Y
					continue
				}
			}
			rects = append(rects, r)
		}
	}
	return rects
}

func sortInts(xs []int) {
	for i := 1; i < len(xs); i++ {
		v := xs[i]
		j := i - 1
		for j >= 0 && xs[j] > v {
			xs[j+1] = xs[j]
			j--
		}
		xs[j+1] = v
	}
}

// MaskImage zeroes alpha outside the given scanline rectangles once at skin load.
func MaskImage(src image.Image, rects []image.Rectangle) image.Image {
	if src == nil || len(rects) == 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for _, r := range rects {
		clipped := r.Intersect(out.Bounds())
		for y := clipped.Min.Y; y < clipped.Max.Y; y++ {
			for x := clipped.Min.X; x < clipped.Max.X; x++ {
				out.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	}
	return out
}
