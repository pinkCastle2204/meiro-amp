package winamp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func buildClassicSkinEntries(t testing.TB, includeMultiWindow bool, prefix string) []zipSpecEntry {
	t.Helper()
	join := func(name string) string {
		if prefix == "" {
			return name
		}
		return prefix + "/" + name
	}
	entries := []zipSpecEntry{
		{name: join("main.bmp"), data: makeStandard24BPPBMP(t, 275, 116, false)},
		{name: join("TITLEBAR.BMP"), data: makeStandard24BPPBMP(t, 344, 87, false)},
		{name: join("cbuttons.bmp"), data: makeStandard24BPPBMP(t, 136, 36, false)},
		{name: join("posbar.bmp"), data: makeStandard24BPPBMP(t, 307, 10, false)},
		{name: join("volume.bmp"), data: makeStandard24BPPBMP(t, 68, 433, false)},
		{name: join("shufrep.bmp"), data: makeStandard24BPPBMP(t, 92, 85, false)},
		{name: join("pledit.txt"), data: []byte("[Text]\r\nNormal=#00FF00\r\n")},
		{name: join("readme.txt"), data: []byte("Classic test skin")},
	}
	if includeMultiWindow {
		entries = append(entries,
			zipSpecEntry{name: join("eqmain.bmp"), data: makeStandard24BPPBMP(t, 275, 315, false)},
			zipSpecEntry{name: join("pledit.bmp"), data: makeStandard24BPPBMP(t, 280, 186, false)},
		)
	}
	return entries
}

func TestInspectClassicSkinLevels(t *testing.T) {
	t.Run("basic main skin wrapped in subfolder", func(t *testing.T) {
		wszPath := filepath.Join(t.TempDir(), "basic.wsz")
		raw := buildZipBytes(t, buildClassicSkinEntries(t, false, "MyClassicSkin"))
		if err := os.WriteFile(wszPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}

		a, err := OpenArchive(wszPath)
		if err != nil {
			t.Fatalf("OpenArchive: %v", err)
		}
		defer func() { _ = a.Close() }()

		report, err := a.Inspect()
		if err != nil {
			t.Fatalf("Inspect: %v", err)
		}
		if report.Compatibility != CompatibilityBasicMain {
			t.Fatalf("Compatibility = %s, want basic-main", report.Compatibility)
		}
		if report.WrapperPrefix != "MyClassicSkin" {
			t.Fatalf("WrapperPrefix = %q, want MyClassicSkin", report.WrapperPrefix)
		}
		if err := report.ValidateMainWindow(); err != nil {
			t.Fatalf("ValidateMainWindow unexpected error: %v", err)
		}

		mainAsset, ok := report.Asset(AssetMain)
		if !ok || !mainAsset.Present || !mainAsset.DecodedOK || mainAsset.BMP == nil {
			t.Fatalf("expected valid main.bmp, got %+v (ok=%v)", mainAsset, ok)
		}
		if mainAsset.BMP.Width != 275 || mainAsset.BMP.Height != 116 {
			t.Fatalf("main.bmp dimensions = %dx%d, want 275x116", mainAsset.BMP.Width, mainAsset.BMP.Height)
		}

		if len(report.UnknownEntries) != 1 || report.UnknownEntries[0].Path != "readme.txt" {
			t.Fatalf("unexpected UnknownEntries: %+v", report.UnknownEntries)
		}

		img, info, err := a.DecodeAsset(AssetMain)
		if err != nil {
			t.Fatalf("DecodeAsset(main.bmp): %v", err)
		}
		if img.Bounds().Dx() != 275 || info.Height != 116 {
			t.Fatalf("lazy decode mismatch: bounds=%v info=%+v", img.Bounds(), info)
		}
	})

	t.Run("multi-window skin detected", func(t *testing.T) {
		raw := buildZipBytes(t, buildClassicSkinEntries(t, true, ""))
		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = a.Close() }()

		report, err := a.Inspect(WithHeaderOnly())
		if err != nil {
			t.Fatal(err)
		}
		if report.Compatibility != CompatibilityMultiWindow {
			t.Fatalf("Compatibility = %s, want multi-window", report.Compatibility)
		}
	})

	t.Run("missing core asset marks skin incompatible", func(t *testing.T) {
		entries := buildClassicSkinEntries(t, false, "")
		// Remove cbuttons.bmp (index 2).
		entries = append(entries[:2], entries[3:]...)
		raw := buildZipBytes(t, entries)
		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = a.Close() }()

		report, err := a.Inspect()
		if err != nil {
			t.Fatal(err)
		}
		if report.Compatibility != CompatibilityIncompatible {
			t.Fatalf("Compatibility = %s, want incompatible", report.Compatibility)
		}
		if err := report.ValidateMainWindow(); !errors.Is(err, ErrMissingCoreAssets) {
			t.Fatalf("ValidateMainWindow = %v, want %v", err, ErrMissingCoreAssets)
		}
	})

	t.Run("corrupt core bitmap caught cleanly", func(t *testing.T) {
		entries := buildClassicSkinEntries(t, false, "")
		entries[0].data = []byte("\x89PNG\r\n\x1a\nnot-actually-bmp")
		raw := buildZipBytes(t, entries)
		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = a.Close() }()

		report, err := a.Inspect()
		if err != nil {
			t.Fatal(err)
		}
		if report.Compatibility != CompatibilityIncompatible || report.BitmapDecodeErrors != 1 {
			t.Fatalf("unexpected report: compat=%s errs=%d", report.Compatibility, report.BitmapDecodeErrors)
		}
		if err := report.ValidateMainWindow(); !errors.Is(err, ErrMissingCoreAssets) || !errors.Is(err, ErrInvalidBMP) {
			t.Fatalf("expected wrapped ErrMissingCoreAssets + ErrInvalidBMP, got %v", err)
		}
	})
}

func TestInspectDoesNotRetainDecodedPixels(t *testing.T) {
	// Include a ~3 MiB bitmap (within default 4 MiB entry limit and 4 MP limit)
	// and verify repeated Inspect calls do not accumulate live decoded heaps.
	largeBMP := makeStandard24BPPBMP(t, 1024, 1024, false)
	raw := buildZipBytes(t, []zipSpecEntry{
		{name: "main.bmp", data: largeBMP},
		{name: "titlebar.bmp", data: makeStandard24BPPBMP(t, 344, 87, false)},
		{name: "cbuttons.bmp", data: makeStandard24BPPBMP(t, 136, 36, false)},
		{name: "posbar.bmp", data: makeStandard24BPPBMP(t, 307, 10, false)},
		{name: "volume.bmp", data: makeStandard24BPPBMP(t, 68, 433, false)},
	})

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	reports := make([]*SkinInspection, 0, 10)
	for range 10 {
		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		rep, err := a.Inspect()
		_ = a.Close()
		if err != nil {
			t.Fatal(err)
		}
		reports = append(reports, rep)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(reports)

	var growth int64
	if after.HeapAlloc > before.HeapAlloc {
		growth = int64(after.HeapAlloc - before.HeapAlloc)
	}
	// Each retained 1024x1024 RGBA decode is 4 MiB (40 MiB across 10 runs).
	// Retaining only lightweight SkinInspection structs should keep live heap growth well under 1 MiB.
	if growth > 1<<20 {
		t.Fatalf("SkinInspection retained excessive heap after 10 inspects: growth=%d bytes", growth)
	}
}

func BenchmarkOpenAndInspectWSZ(b *testing.B) {
	raw := buildZipBytes(b, buildClassicSkinEntries(b, true, "BenchmarkSkin"))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := a.Inspect(); err != nil {
			b.Fatal(err)
		}
		_ = a.Close()
	}
}

func BenchmarkDecodeBMP24(b *testing.B) {
	bmpBytes := makeStandard24BPPBMP(b, 275, 116, false)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, _, err := DecodeBMP(bmpBytes, DefaultLimits()); err != nil {
			b.Fatal(err)
		}
	}
}
