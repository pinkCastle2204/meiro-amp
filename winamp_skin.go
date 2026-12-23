package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/winamp"
)

type winampSheet struct {
	bmp      *ui.Bitmap
	w, h     int
	fromSkin bool
	released bool
}

func (s *winampSheet) releasePixels(skinPath string, kind winamp.AssetKind, region []image.Rectangle) {
	if s == nil || s.bmp == nil || s.released {
		return
	}
	s.released = true
	s.bmp.ReleasePixelsWith(func() (image.Image, error) {
		return loadSingleSheetImage(skinPath, kind, region)
	})
}

type winampSkinAssets struct {
	path     string // empty when built-in Meiro Classic default skin is active
	name     string
	compat   winamp.CompatibilityLevel
	warnings []string

	pledit   winamp.PleditConfig
	visColor [24]color.RGBA
	region   winamp.RegionConfig

	mainRegionRects  []mygo.Rectangle
	shadeRegionRects []mygo.Rectangle
	eqRegionRects    []mygo.Rectangle
	mainMaskScan     []image.Rectangle
	shadeMaskScan    []image.Rectangle
	eqMaskScan       []image.Rectangle

	main     *winampSheet
	titlebar *winampSheet
	cbuttons *winampSheet
	posbar   *winampSheet
	volume   *winampSheet
	balance  *winampSheet
	shufrep  *winampSheet
	monoster *winampSheet
	playpaus *winampSheet
	numbers  *winampSheet
	text     *winampSheet

	// Deferred sheets: decoded only when the EQ or Playlist window is open.
	eqMain *winampSheet
	pe     *winampSheet
}

func loadWinampSkin(path string) (*winampSkinAssets, error) {
	if path == "" {
		return buildDefaultSkinAssets(), nil
	}

	absPath, err := filepath.Abs(path)
	if err == nil {
		path = absPath
	}

	a, err := winamp.OpenArchive(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = a.Close() }()

	report, err := a.Inspect()
	if err != nil {
		return nil, err
	}

	if err := validateSkinArchive(report); err != nil {
		return nil, err
	}

	assets := &winampSkinAssets{
		path:     path,
		name:     skinDisplayName(path),
		compat:   report.Compatibility,
		pledit:   winamp.DefaultPleditConfig(),
		visColor: winamp.DefaultVisColors(),
	}

	if plTxt, err := a.ReadEntry(string(winamp.AssetPleditTxt)); err == nil {
		assets.pledit = winamp.ParsePleditTXT(plTxt)
	}
	if visTxt, err := a.ReadEntry(string(winamp.AssetVisColorTxt)); err == nil {
		assets.visColor = winamp.ParseVisColorTXT(visTxt)
	}
	if regTxt, err := a.ReadEntry(string(winamp.AssetRegionTxt)); err == nil {
		assets.region = winamp.ParseRegionTXT(regTxt)
		assets.mainMaskScan = winamp.RasterizeRegion(assets.region.Normal, winamp.MainWidth, winamp.MainHeight)
		assets.shadeMaskScan = winamp.RasterizeRegion(assets.region.WindowShade, winamp.MainWidth, winamp.MainShadeHeight)
		assets.eqMaskScan = winamp.RasterizeRegion(assets.region.Equalizer, winamp.EQWidth, winamp.EQHeight)
		assets.mainRegionRects = toMyGoRects(assets.mainMaskScan)
		assets.shadeRegionRects = toMyGoRects(assets.shadeMaskScan)
		assets.eqRegionRects = toMyGoRects(assets.eqMaskScan)
	}

	for _, missing := range report.MissingCore {
		assets.warnings = append(assets.warnings, "fallback sheet for missing "+string(missing))
	}

	loadMain := func(kind winamp.AssetKind, mask []image.Rectangle) *winampSheet {
		return loadSheetFromArchive(a, kind, mask)
	}

	assets.main = loadMain(winamp.AssetMain, assets.mainMaskScan)
	assets.titlebar = loadMain(winamp.AssetTitlebar, nil)
	assets.cbuttons = loadMain(winamp.AssetCButtons, nil)
	assets.posbar = loadMain(winamp.AssetPosBar, nil)
	assets.volume = loadMain(winamp.AssetVolume, nil)
	assets.balance = loadMain(winamp.AssetBalance, nil)
	assets.shufrep = loadMain(winamp.AssetShufRep, nil)
	assets.monoster = loadMain(winamp.AssetMonoSter, nil)
	assets.playpaus = loadMain(winamp.AssetPlayPaus, nil)

	// Prefer nums_ex.bmp if present (includes explicit '-' glyph), else numbers.bmp.
	if res, ok := report.Asset(winamp.AssetNumsEx); ok && res.Present && res.DecodedOK {
		assets.numbers = loadMain(winamp.AssetNumsEx, nil)
	} else {
		assets.numbers = loadMain(winamp.AssetNumbers, nil)
	}
	assets.text = loadMain(winamp.AssetText, nil)

	return assets, nil
}

func validateSkinArchive(report *winamp.SkinInspection) error {
	if report == nil {
		return winamp.ErrInvalidArchive
	}
	mainRes, ok := report.Asset(winamp.AssetMain)
	if ok && mainRes.Present && mainRes.Error != nil {
		return fmt.Errorf("invalid main.bmp: %w", mainRes.Error)
	}

	validBitmaps := 0
	var firstBitmapErr error
	for _, asset := range report.Assets {
		if asset.Spec.Category != winamp.CategoryBitmap {
			continue
		}
		if asset.Present && asset.DecodedOK {
			validBitmaps++
		} else if asset.Error != nil && firstBitmapErr == nil {
			firstBitmapErr = asset.Error
		}
	}
	if validBitmaps == 0 {
		if firstBitmapErr != nil {
			return fmt.Errorf("%w: no usable Winamp skin bitmaps (%w)", winamp.ErrMissingCoreAssets, firstBitmapErr)
		}
		return fmt.Errorf("%w: archive contains no recognized Winamp bitmaps", winamp.ErrMissingCoreAssets)
	}
	return nil
}

func buildDefaultSkinAssets() *winampSkinAssets {
	assets := &winampSkinAssets{
		name:     "Meiro Classic (Default)",
		compat:   winamp.CompatibilityMultiWindow,
		pledit:   winamp.DefaultPleditConfig(),
		visColor: winamp.DefaultVisColors(),
	}
	makeBase := func(kind winamp.AssetKind) *winampSheet {
		img, ok := winamp.DefaultBaseImage(kind)
		if !ok {
			return nil
		}
		return sheetFromImage(img, false)
	}
	assets.main = makeBase(winamp.AssetMain)
	assets.titlebar = makeBase(winamp.AssetTitlebar)
	assets.cbuttons = makeBase(winamp.AssetCButtons)
	assets.posbar = makeBase(winamp.AssetPosBar)
	assets.volume = makeBase(winamp.AssetVolume)
	assets.balance = makeBase(winamp.AssetBalance)
	assets.shufrep = makeBase(winamp.AssetShufRep)
	assets.monoster = makeBase(winamp.AssetMonoSter)
	assets.playpaus = makeBase(winamp.AssetPlayPaus)
	assets.numbers = makeBase(winamp.AssetNumsEx)
	assets.text = makeBase(winamp.AssetText)
	return assets
}

func loadSheetFromArchive(a *winamp.Archive, kind winamp.AssetKind, mask []image.Rectangle) *winampSheet {
	if a != nil {
		if img, _, err := a.DecodeAsset(kind); err == nil {
			if len(mask) > 0 {
				img = winamp.MaskImage(img, mask)
			}
			return sheetFromImage(img, true)
		}
	}
	base, ok := winamp.DefaultBaseImage(kind)
	if !ok {
		return nil
	}
	if len(mask) > 0 {
		base = winamp.MaskImage(base, mask)
	}
	return sheetFromImage(base, false)
}

func loadSingleSheetImage(skinPath string, kind winamp.AssetKind, mask []image.Rectangle) (image.Image, error) {
	if skinPath != "" {
		a, err := winamp.OpenArchive(skinPath)
		if err == nil {
			img, _, decErr := a.DecodeAsset(kind)
			_ = a.Close()
			if decErr == nil {
				if len(mask) > 0 {
					img = winamp.MaskImage(img, mask)
				}
				return img, nil
			}
		}
	}
	base, ok := winamp.DefaultBaseImage(kind)
	if !ok {
		return nil, fmt.Errorf("missing default asset %s", kind)
	}
	if len(mask) > 0 {
		base = winamp.MaskImage(base, mask)
	}
	return base, nil
}

func sheetFromImage(img image.Image, fromSkin bool) *winampSheet {
	if img == nil {
		return nil
	}
	bmp := ui.NewBitmap(img).Pixelated()
	w, h := bmp.Size()
	return &winampSheet{
		bmp:      bmp,
		w:        w,
		h:        h,
		fromSkin: fromSkin,
	}
}

func (s *winampSkinAssets) ensureEQSheet() *winampSheet {
	if s == nil {
		return nil
	}
	if s.eqMain != nil {
		return s.eqMain
	}
	img, err := loadSingleSheetImage(s.path, winamp.AssetEQMain, s.eqMaskScan)
	if err != nil {
		return nil
	}
	s.eqMain = sheetFromImage(img, s.path != "")
	return s.eqMain
}

func (s *winampSkinAssets) releaseEQSheet() {
	if s == nil {
		return
	}
	s.eqMain = nil
}

func (s *winampSkinAssets) ensurePlaylistSheet() *winampSheet {
	if s == nil {
		return nil
	}
	if s.pe != nil {
		return s.pe
	}
	img, err := loadSingleSheetImage(s.path, winamp.AssetPledit, nil)
	if err != nil {
		return nil
	}
	s.pe = sheetFromImage(img, s.path != "")
	return s.pe
}

func (s *winampSkinAssets) releasePlaylistSheet() {
	if s == nil {
		return
	}
	s.pe = nil
}

func (s *winampSkinAssets) releaseMainPixels() {
	if s == nil {
		return
	}
	for _, entry := range []struct {
		sheet *winampSheet
		kind  winamp.AssetKind
		mask  []image.Rectangle
	}{
		{s.main, winamp.AssetMain, s.mainMaskScan},
		{s.titlebar, winamp.AssetTitlebar, nil},
		{s.cbuttons, winamp.AssetCButtons, nil},
		{s.posbar, winamp.AssetPosBar, nil},
		{s.volume, winamp.AssetVolume, nil},
		{s.balance, winamp.AssetBalance, nil},
		{s.shufrep, winamp.AssetShufRep, nil},
		{s.monoster, winamp.AssetMonoSter, nil},
		{s.playpaus, winamp.AssetPlayPaus, nil},
		{s.numbers, winamp.AssetNumbers, nil},
		{s.text, winamp.AssetText, nil},
	} {
		entry.sheet.releasePixels(s.path, entry.kind, entry.mask)
	}
}

func (s *winampSkinAssets) releaseAll() {
	if s == nil {
		return
	}
	s.main = nil
	s.titlebar = nil
	s.cbuttons = nil
	s.posbar = nil
	s.volume = nil
	s.balance = nil
	s.shufrep = nil
	s.monoster = nil
	s.playpaus = nil
	s.numbers = nil
	s.text = nil
	s.eqMain = nil
	s.pe = nil
	s.mainRegionRects = nil
	s.shadeRegionRects = nil
	s.eqRegionRects = nil
	s.mainMaskScan = nil
	s.shadeMaskScan = nil
	s.eqMaskScan = nil
}

func toMyGoRects(in []image.Rectangle) []mygo.Rectangle {
	if len(in) == 0 {
		return nil
	}
	out := make([]mygo.Rectangle, len(in))
	for i, r := range in {
		out[i] = mygo.Rectangle{X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()}
	}
	return out
}

func scaleMyGoRects(in []mygo.Rectangle, scale float64) []mygo.Rectangle {
	if len(in) == 0 || scale <= 1 {
		return slices.Clone(in)
	}
	out := make([]mygo.Rectangle, len(in))
	for i, r := range in {
		x0 := int(math.Floor(float64(r.X) * scale))
		y0 := int(math.Floor(float64(r.Y) * scale))
		x1 := int(math.Ceil(float64(r.X+r.Width) * scale))
		y1 := int(math.Ceil(float64(r.Y+r.Height) * scale))
		out[i] = mygo.Rectangle{
			X:      x0,
			Y:      y0,
			Width:  max(1, x1-x0),
			Height: max(1, y1-y0),
		}
	}
	return out
}

func offsetMyGoRects(in []mygo.Rectangle, dx, dy int) []mygo.Rectangle {
	if len(in) == 0 || (dx == 0 && dy == 0) {
		return slices.Clone(in)
	}
	out := make([]mygo.Rectangle, len(in))
	for i, r := range in {
		out[i] = mygo.Rectangle{
			X:      r.X + dx,
			Y:      r.Y + dy,
			Width:  r.Width,
			Height: r.Height,
		}
	}
	return out
}

func skinDisplayName(path string) string {
	if path == "" {
		return "Meiro Classic (Default)"
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	return base[:len(base)-len(ext)]
}
