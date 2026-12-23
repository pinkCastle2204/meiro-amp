package winamp

import (
	"fmt"
	"image"
	"slices"
	"strings"
)

// InspectOption configures SkinInspection behavior.
type InspectOption func(*inspectConfig)

type inspectConfig struct {
	headerOnly bool
}

// WithHeaderOnly validates BMP dimensions and headers without decoding full pixel buffers.
func WithHeaderOnly() InspectOption {
	return func(c *inspectConfig) {
		c.headerOnly = true
	}
}

// AssetInspection reports discovery and validation results for a classic Winamp asset.
type AssetInspection struct {
	Spec      AssetSpec
	Entry     EntryInfo
	Present   bool
	DecodedOK bool
	BMP       *BMPInfo
	TextBytes int
	Error     error
}

// SkinInspection summarizes all discovered assets, unknown entries, and compatibility
// metadata for a .wsz archive without retaining decoded pixel buffers.
type SkinInspection struct {
	ArchiveSize        int64
	RawEntryCount      int
	TotalUncompressed  int64
	WrapperPrefix      string
	Compatibility      CompatibilityLevel
	Assets             []AssetInspection
	MissingCore        []AssetKind
	MissingOptional    []AssetKind
	UnknownEntries     []EntryInfo
	BitmapDecodeErrors int

	byKind map[AssetKind]AssetInspection
}

// Asset returns the inspection result for a given classic Winamp asset kind.
func (s *SkinInspection) Asset(kind AssetKind) (AssetInspection, bool) {
	if s == nil {
		return AssetInspection{}, false
	}
	res, ok := s.byKind[kind]
	return res, ok
}

// ValidateMainWindow returns an error if required main-window artwork is missing or invalid.
func (s *SkinInspection) ValidateMainWindow() error {
	if s == nil {
		return fmt.Errorf("%w: empty inspection report", ErrMissingCoreAssets)
	}
	if len(s.MissingCore) > 0 {
		names := make([]string, len(s.MissingCore))
		for i, k := range s.MissingCore {
			names[i] = string(k)
		}
		return fmt.Errorf("%w: missing %s", ErrMissingCoreAssets, strings.Join(names, ", "))
	}
	for _, a := range s.Assets {
		if a.Spec.Core && a.Present && a.Error != nil {
			return fmt.Errorf("%w: invalid core asset %s: %w", ErrMissingCoreAssets, a.Spec.Kind, a.Error)
		}
	}
	return nil
}

// DecodeAsset reads and decodes a single named Winamp asset on demand.
func (a *Archive) DecodeAsset(kind AssetKind) (image.Image, BMPInfo, error) {
	if a == nil {
		return nil, BMPInfo{}, fmt.Errorf("%w: nil archive", ErrInvalidArchive)
	}
	raw, err := a.ReadEntry(string(kind))
	if err != nil {
		return nil, BMPInfo{}, err
	}
	return DecodeBMP(raw, a.limits)
}

// Inspect inspects known classic Winamp assets inside the archive one by one.
// Each bitmap is validated against Limits and dropped immediately so decoded pixel
// buffers are not retained in memory.
func (a *Archive) Inspect(opts ...InspectOption) (*SkinInspection, error) {
	if a == nil {
		return nil, fmt.Errorf("%w: nil archive", ErrInvalidArchive)
	}
	var cfg inspectConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	report := &SkinInspection{
		ArchiveSize:       a.archiveSize,
		RawEntryCount:     a.rawEntryCount,
		TotalUncompressed: a.totalUncomp,
		WrapperPrefix:     a.wrapperPrefix,
		Assets:            make([]AssetInspection, 0, len(catalogSpecs)),
		byKind:            make(map[AssetKind]AssetInspection, len(catalogSpecs)),
	}

	knownPaths := make(map[string]struct{}, len(catalogSpecs))
	for _, spec := range catalogSpecs {
		rel := strings.ToLower(string(spec.Kind))
		knownPaths[rel] = struct{}{}

		res := AssetInspection{Spec: spec}
		entry, ok := a.Lookup(rel)
		if !ok {
			if spec.Core {
				report.MissingCore = append(report.MissingCore, spec.Kind)
			} else {
				report.MissingOptional = append(report.MissingOptional, spec.Kind)
			}
			report.Assets = append(report.Assets, res)
			report.byKind[spec.Kind] = res
			continue
		}

		res.Present = true
		res.Entry = entry

		raw, err := a.ReadEntry(rel)
		if err != nil {
			res.Error = err
			if spec.Category == CategoryBitmap {
				report.BitmapDecodeErrors++
			}
			report.Assets = append(report.Assets, res)
			report.byKind[spec.Kind] = res
			continue
		}

		switch spec.Category {
		case CategoryBitmap:
			var info BMPInfo
			if cfg.headerOnly {
				info, err = InspectBMP(raw, a.limits)
			} else {
				var img image.Image
				img, info, err = DecodeBMP(raw, a.limits)
				_ = img // drop immediately; inspect must not retain pixel buffers
			}
			if err != nil {
				res.Error = err
				report.BitmapDecodeErrors++
			} else {
				res.BMP = &info
				res.DecodedOK = true
			}
		case CategoryConfig:
			res.TextBytes = len(raw)
			res.DecodedOK = true
		}

		report.Assets = append(report.Assets, res)
		report.byKind[spec.Kind] = res
	}

	for _, e := range a.ordered {
		if _, known := knownPaths[strings.ToLower(e.Path)]; !known {
			report.UnknownEntries = append(report.UnknownEntries, e)
		}
	}
	slices.SortFunc(report.UnknownEntries, func(x, y EntryInfo) int {
		return strings.Compare(strings.ToLower(x.Path), strings.ToLower(y.Path))
	})

	report.Compatibility = computeCompatibility(report)
	return report, nil
}

func computeCompatibility(r *SkinInspection) CompatibilityLevel {
	if len(r.MissingCore) > 0 {
		return CompatibilityIncompatible
	}
	for _, a := range r.Assets {
		if a.Spec.Core && (!a.Present || !a.DecodedOK) {
			return CompatibilityIncompatible
		}
	}

	eq, eqOK := r.byKind[AssetEQMain]
	pl, plOK := r.byKind[AssetPledit]
	if eqOK && eq.Present && eq.DecodedOK && plOK && pl.Present && pl.DecodedOK {
		return CompatibilityMultiWindow
	}
	return CompatibilityBasicMain
}
