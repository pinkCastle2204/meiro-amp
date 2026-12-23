package winamp

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestParsePleditAndVisColorDefaultsAndMalformed(t *testing.T) {
	def := DefaultPleditConfig()
	gotEmpty := ParsePleditTXT(nil)
	if gotEmpty != def {
		t.Fatalf("empty pledit = %+v, want %+v", gotEmpty, def)
	}

	raw := []byte("; comment\r\n[text]\r\nNormal=#112233\r\nCurrent=AABBCC\r\nNormalBG=notacolor\r\nFont=\"Tahoma\"\r\n[Other]\r\nNormal=#FF0000\r\n")
	got := ParsePleditTXT(raw)
	wantNormal := color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}
	wantCurrent := color.RGBA{R: 0xAA, G: 0xBB, B: 0xCC, A: 0xFF}
	if got.Normal != wantNormal || got.Current != wantCurrent || got.NormalBG != def.NormalBG || got.Font != "Tahoma" {
		t.Fatalf("unexpected parsed pledit: %+v", got)
	}

	vis := ParseVisColorTXT([]byte("10,20,30 // bg\nbad line\n999,-5,42\n"))
	if vis[0] != (color.RGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("vis[0] = %+v", vis[0])
	}
	if vis[2] != (color.RGBA{R: 255, G: 0, B: 42, A: 255}) {
		t.Fatalf("vis[2] clamping failed: %+v", vis[2])
	}
}

func TestParseAndRasterizeRegionTXT(t *testing.T) {
	raw := []byte(`
[Normal]
NumPoints=4
PointList=10,10,50,10,50,40,10,40
[Equalizer]
NumPoints=4
PointList=0,0,10,0,10,10,0,10
`)
	cfg := ParseRegionTXT(raw)
	if len(cfg.Normal) != 1 || len(cfg.Normal[0]) != 4 {
		t.Fatalf("unexpected Normal polygons: %+v", cfg.Normal)
	}
	rects := RasterizeRegion(cfg.Normal, MainWidth, MainHeight)
	if len(rects) != 1 || rects[0].Min.X != 10 || rects[0].Max.X != 50 || rects[0].Min.Y != 10 || rects[0].Max.Y != 40 {
		t.Fatalf("expected coalesced rect (10,10)-(50,40), got %+v", rects)
	}

	base, ok := DefaultBaseImage(AssetMain)
	if !ok {
		t.Fatal("missing default main image")
	}
	masked := MaskImage(base, rects)
	if _, _, _, a := masked.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("expected masked corner alpha 0, got %d", a)
	}
	if _, _, _, a := masked.At(25, 25).RGBA(); a == 0 {
		t.Fatal("expected inside rect pixel to stay opaque")
	}
}

func TestLayoutHitTestingAndSlidersProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		wIn := rapid.IntRange(0, 700).Draw(rt, "w")
		hIn := rapid.IntRange(0, 500).Draw(rt, "h")
		sw, sh := SnapPlaylistSize(wIn, hIn)
		if sw < PlaylistMinWidth || sh < PlaylistMinHeight {
			rt.Fatalf("snapped size too small: %dx%d", sw, sh)
		}
		if (sw-PlaylistMinWidth)%PlaylistTileW != 0 || (sh-PlaylistMinHeight)%PlaylistTileH != 0 {
			rt.Fatalf("unsnapped tile increment: %dx%d", sw, sh)
		}

		seekX := rapid.IntRange(MainPosBarRect.Min.X, MainPosBarRect.Max.X-1).Draw(rt, "seekX")
		hit := HitTestMain(seekX, MainPosBarRect.Min.Y+2, false)
		if hit.ID != TargetSeek || hit.Progress < 0 || hit.Progress > 1 {
			rt.Fatalf("unexpected seek hit: %+v", hit)
		}

		vol := rapid.Float64Range(0, 100).Draw(rt, "vol")
		frame := VolumeFrameIndex(vol)
		offset := VolumeThumbOffsetX(vol)
		if frame < 0 || frame > 27 || offset < 0 || offset > 51 {
			rt.Fatalf("out of range volume mapping: frame=%d offset=%d", frame, offset)
		}

		gain := rapid.Float64Range(-12, 12).Draw(rt, "gain")
		eqF, eqY := EQFrameAndThumb(gain)
		if eqF < 0 || eqF > 27 || eqY < 0 || eqY > 52 {
			rt.Fatalf("out of range EQ mapping: frame=%d y=%d", eqF, eqY)
		}
	})

	if HitTestMain(MainPlayRect.Min.X+2, MainPlayRect.Min.Y+2, false).ID != TargetPlay {
		t.Fatal("expected play button hit")
	}
	if HitTestMain(MainShadePlayRect.Min.X+2, MainShadePlayRect.Min.Y+2, true).ID != TargetPlay {
		t.Fatal("expected windowshade play hit")
	}
	if HitTestEQ(EQOnRect.Min.X+2, EQOnRect.Min.Y+2).ID != TargetEQOn {
		t.Fatal("expected EQ On button hit")
	}
	plHit := HitTestPlaylist(275-5, 232-5, 275, 232)
	if plHit.ID != TargetPlaylistResize {
		t.Fatalf("expected playlist resize grip hit, got %+v", plHit)
	}
}

func TestDefaultBaseSkinMatchesAllSpriteSpecs(t *testing.T) {
	required := []AssetKind{
		AssetMain, AssetTitlebar, AssetCButtons, AssetPosBar, AssetVolume,
		AssetShufRep, AssetMonoSter, AssetPlayPaus, AssetNumbers, AssetText,
		AssetEQMain, AssetPledit,
	}
	for _, kind := range required {
		img, ok := DefaultBaseImage(kind)
		if !ok || img == nil {
			t.Fatalf("missing default base image for %s", kind)
		}
		if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
			t.Fatalf("invalid bounds for %s: %v", kind, img.Bounds())
		}
	}
	for ch := byte('A'); ch <= 'Z'; ch++ {
		r := TextGlyphRect(ch)
		if r.Dx() != 5 || r.Dy() != 6 || r.Max.X > 155 || r.Max.Y > 18 {
			t.Fatalf("invalid glyph rect for %q: %v", ch, r)
		}
	}
}

func TestDiscoverSkinsSortedAndIgnoresNonWSZ(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"zeta.wsz", "Alpha.WSZ", "readme.txt", "nested"} {
		p := filepath.Join(dir, name)
		if name == "nested" {
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(p, []byte("zip-placeholder"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := DiscoverSkins(dir, filepath.Join(dir, "missing-dir"))
	if len(got) != 2 {
		t.Fatalf("expected 2 discovered .wsz files, got %+v", got)
	}
	if !strings.EqualFold(got[0].Name, "Alpha") || !strings.EqualFold(got[1].Name, "zeta") {
		t.Fatalf("unexpected sort order: %+v", got)
	}
}
