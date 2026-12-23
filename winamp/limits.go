// Package winamp provides safe reading, validation, and inspection for classic
// Winamp 2.x .wsz skin archives.
package winamp

import (
	"errors"
	"strings"
)

// Security and resource limits for untrusted .wsz archives and BMP bitmaps.
const (
	defaultMaxArchiveBytes           int64 = 32 << 20 // 32 MiB .wsz file size cap
	defaultMaxEntries                      = 256      // prevents central-directory flood
	defaultMaxEntryBytes             int64 = 4 << 20  // 4 MiB uncompressed single entry cap
	defaultMaxTotalUncompressedBytes int64 = 32 << 20 // 32 MiB declared central-directory sum
	defaultMaxDecompressedReadBytes  int64 = 64 << 20 // 64 MiB cumulative stream read budget
	defaultMaxImageWidth                   = 2048
	defaultMaxImageHeight                  = 2048
	defaultMaxImagePixels            int64 = 4 << 20 // ~16 MiB peak decoded RGBA buffer
)

// Sentinel errors returned when opening, inspecting, or decoding a .wsz skin.
var (
	ErrInvalidArchive    = errors.New("winamp: invalid skin archive")
	ErrUnsafePath        = errors.New("winamp: unsafe archive entry path")
	ErrTooManyEntries    = errors.New("winamp: archive contains too many entries")
	ErrEntryTooLarge     = errors.New("winamp: archive entry exceeds size limit")
	ErrArchiveTooLarge   = errors.New("winamp: archive exceeds total size limit")
	ErrDuplicateEntry    = errors.New("winamp: duplicate normalized entry path")
	ErrInvalidBMP        = errors.New("winamp: invalid BMP image")
	ErrUnsupportedBMP    = errors.New("winamp: unsupported BMP variant")
	ErrImageTooLarge     = errors.New("winamp: image dimensions exceed limit")
	ErrAssetNotFound     = errors.New("winamp: asset not found in archive")
	ErrMissingCoreAssets = errors.New("winamp: archive missing core main-window assets")
)

// Limits bounds archive parsing, decompression, and image allocation.
// Zero values fall back to conservative defaults.
type Limits struct {
	MaxArchiveBytes           int64
	MaxEntries                int
	MaxEntryBytes             int64
	MaxTotalUncompressedBytes int64
	MaxDecompressedReadBytes  int64
	MaxImageWidth             int
	MaxImageHeight            int
	MaxImagePixels            int64
}

// DefaultLimits returns conservative resource bounds for untrusted .wsz skins.
func DefaultLimits() Limits {
	return Limits{
		MaxArchiveBytes:           defaultMaxArchiveBytes,
		MaxEntries:                defaultMaxEntries,
		MaxEntryBytes:             defaultMaxEntryBytes,
		MaxTotalUncompressedBytes: defaultMaxTotalUncompressedBytes,
		MaxDecompressedReadBytes:  defaultMaxDecompressedReadBytes,
		MaxImageWidth:             defaultMaxImageWidth,
		MaxImageHeight:            defaultMaxImageHeight,
		MaxImagePixels:            defaultMaxImagePixels,
	}
}

func (l Limits) normalized() Limits {
	def := DefaultLimits()
	if l.MaxArchiveBytes <= 0 {
		l.MaxArchiveBytes = def.MaxArchiveBytes
	}
	if l.MaxEntries <= 0 {
		l.MaxEntries = def.MaxEntries
	}
	if l.MaxEntryBytes <= 0 {
		l.MaxEntryBytes = def.MaxEntryBytes
	}
	if l.MaxTotalUncompressedBytes <= 0 {
		l.MaxTotalUncompressedBytes = def.MaxTotalUncompressedBytes
	}
	if l.MaxDecompressedReadBytes <= 0 {
		l.MaxDecompressedReadBytes = def.MaxDecompressedReadBytes
	}
	if l.MaxImageWidth <= 0 {
		l.MaxImageWidth = def.MaxImageWidth
	}
	if l.MaxImageHeight <= 0 {
		l.MaxImageHeight = def.MaxImageHeight
	}
	if l.MaxImagePixels <= 0 {
		l.MaxImagePixels = def.MaxImagePixels
	}
	return l
}

// AssetKind identifies a canonical file inside a classic Winamp 2.x skin.
type AssetKind string

// Canonical classic Winamp 2.x skin assets in lowercase normalized form.
const (
	AssetMain        AssetKind = "main.bmp"
	AssetTitlebar    AssetKind = "titlebar.bmp"
	AssetCButtons    AssetKind = "cbuttons.bmp"
	AssetPosBar      AssetKind = "posbar.bmp"
	AssetVolume      AssetKind = "volume.bmp"
	AssetBalance     AssetKind = "balance.bmp"
	AssetShufRep     AssetKind = "shufrep.bmp"
	AssetMonoSter    AssetKind = "monoster.bmp"
	AssetPlayPaus    AssetKind = "playpaus.bmp"
	AssetNumbers     AssetKind = "numbers.bmp"
	AssetNumsEx      AssetKind = "nums_ex.bmp"
	AssetText        AssetKind = "text.bmp"
	AssetEQMain      AssetKind = "eqmain.bmp"
	AssetEQEx        AssetKind = "eq_ex.bmp"
	AssetPledit      AssetKind = "pledit.bmp"
	AssetGen         AssetKind = "gen.bmp"
	AssetGenEx       AssetKind = "genex.bmp"
	AssetAVS         AssetKind = "avs.bmp"
	AssetMiniBrowser AssetKind = "mb.bmp"
	AssetVideo       AssetKind = "video.bmp"
	AssetPleditTxt   AssetKind = "pledit.txt"
	AssetVisColorTxt AssetKind = "viscolor.txt"
	AssetRegionTxt   AssetKind = "region.txt"
)

// AssetCategory distinguishes bitmap sheets from text configuration files.
type AssetCategory int

const (
	CategoryBitmap AssetCategory = iota
	CategoryConfig
)

// String returns a readable label for the asset category.
func (c AssetCategory) String() string {
	switch c {
	case CategoryBitmap:
		return "bitmap"
	case CategoryConfig:
		return "config"
	default:
		return "unknown"
	}
}

// CompatibilityLevel summarizes which classic Winamp tiers a skin satisfies.
type CompatibilityLevel int

const (
	// CompatibilityIncompatible indicates required main-window artwork is absent or corrupt.
	CompatibilityIncompatible CompatibilityLevel = iota
	// CompatibilityBasicMain indicates main-window artwork is valid enough to render Level 1 controls.
	CompatibilityBasicMain
	// CompatibilityMultiWindow indicates playlist and equalizer artwork are also present and valid.
	CompatibilityMultiWindow
)

// String returns a human-readable description of the compatibility tier.
func (c CompatibilityLevel) String() string {
	switch c {
	case CompatibilityIncompatible:
		return "incompatible"
	case CompatibilityBasicMain:
		return "basic-main"
	case CompatibilityMultiWindow:
		return "multi-window"
	default:
		return "unknown"
	}
}

// AssetSpec describes an expected classic skin entry in the asset catalog.
type AssetSpec struct {
	Kind     AssetKind
	Category AssetCategory
	Core     bool // required or primary artwork for Level 1 main window rendering
}

var catalogSpecs = []AssetSpec{
	{Kind: AssetMain, Category: CategoryBitmap, Core: true},
	{Kind: AssetTitlebar, Category: CategoryBitmap, Core: true},
	{Kind: AssetCButtons, Category: CategoryBitmap, Core: true},
	{Kind: AssetPosBar, Category: CategoryBitmap, Core: true},
	{Kind: AssetVolume, Category: CategoryBitmap, Core: true},
	{Kind: AssetShufRep, Category: CategoryBitmap, Core: false},
	{Kind: AssetBalance, Category: CategoryBitmap, Core: false},
	{Kind: AssetMonoSter, Category: CategoryBitmap, Core: false},
	{Kind: AssetPlayPaus, Category: CategoryBitmap, Core: false},
	{Kind: AssetNumbers, Category: CategoryBitmap, Core: false},
	{Kind: AssetNumsEx, Category: CategoryBitmap, Core: false},
	{Kind: AssetText, Category: CategoryBitmap, Core: false},
	{Kind: AssetEQMain, Category: CategoryBitmap, Core: false},
	{Kind: AssetEQEx, Category: CategoryBitmap, Core: false},
	{Kind: AssetPledit, Category: CategoryBitmap, Core: false},
	{Kind: AssetGen, Category: CategoryBitmap, Core: false},
	{Kind: AssetGenEx, Category: CategoryBitmap, Core: false},
	{Kind: AssetAVS, Category: CategoryBitmap, Core: false},
	{Kind: AssetMiniBrowser, Category: CategoryBitmap, Core: false},
	{Kind: AssetVideo, Category: CategoryBitmap, Core: false},
	{Kind: AssetPleditTxt, Category: CategoryConfig, Core: false},
	{Kind: AssetVisColorTxt, Category: CategoryConfig, Core: false},
	{Kind: AssetRegionTxt, Category: CategoryConfig, Core: false},
}

var catalogByName = func() map[string]AssetSpec {
	m := make(map[string]AssetSpec, len(catalogSpecs))
	for _, spec := range catalogSpecs {
		m[strings.ToLower(string(spec.Kind))] = spec
	}
	return m
}()

// Catalog returns a copy of the classic Winamp 2.x asset specifications.
func Catalog() []AssetSpec {
	out := make([]AssetSpec, len(catalogSpecs))
	copy(out, catalogSpecs)
	return out
}

// LookupSpec returns the catalog specification for a filename if known.
func LookupSpec(name string) (AssetSpec, bool) {
	spec, ok := catalogByName[strings.ToLower(name)]
	return spec, ok
}
