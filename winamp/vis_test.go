package winamp

import (
	"math"
	"testing"

	"pgregory.net/rapid"
)

func synthSine(buf []float32, freqHz float64, sampleRate int, amp float32) {
	for i := range buf {
		buf[i] = amp * float32(math.Sin(2*math.Pi*freqHz*float64(i)/float64(sampleRate)))
	}
}

func TestVisModeParsingAndCycling(t *testing.T) {
	modes := []VisMode{VisSpectrum, VisWaveform, VisVU, VisOff}
	cur := ParseVisMode("unknown")
	if cur != VisSpectrum {
		t.Fatalf("default mode = %q, want spectrum", cur)
	}
	for i, want := range modes {
		if cur != want || cur.Label() == "" {
			t.Fatalf("cycle step %d = %q (label=%q), want %q", i, cur, cur.Label(), want)
		}
		cur = NextVisMode(cur)
	}
	if cur != VisSpectrum {
		t.Fatalf("wrapped mode = %q, want spectrum", cur)
	}
}

func TestVisAnalyzerFrequencyDiscriminationAndDecay(t *testing.T) {
	const sr = 48000
	left := make([]float32, VisBufferSize)
	right := make([]float32, VisBufferSize)

	var bass VisAnalyzer
	synthSine(left, 110, sr, 0.8)
	synthSine(right, 110, sr, 0.8)
	for range 8 {
		bass.Update(VisSpectrum, left, right, sr, 0.033)
	}

	lowPeakBass := 0.0
	for i := range 5 {
		lowPeakBass = max(lowPeakBass, bass.Bars[i])
	}
	highPeakBass := 0.0
	for i := 12; i < VisBarCount; i++ {
		highPeakBass = max(highPeakBass, bass.Bars[i])
	}
	if lowPeakBass <= 0.4 || lowPeakBass <= highPeakBass*2 {
		t.Fatalf("110Hz sine did not concentrate in low bars (low=%v high=%v bars=%v)", lowPeakBass, highPeakBass, bass.Bars)
	}

	var treble VisAnalyzer
	synthSine(left, 5000, sr, 0.8)
	synthSine(right, 5000, sr, 0.8)
	for range 8 {
		treble.Update(VisSpectrum, left, right, sr, 0.033)
	}
	lowPeakTreble := 0.0
	for i := range 5 {
		lowPeakTreble = max(lowPeakTreble, treble.Bars[i])
	}
	highPeakTreble := 0.0
	for i := 12; i < VisBarCount; i++ {
		highPeakTreble = max(highPeakTreble, treble.Bars[i])
	}
	if highPeakTreble <= 0.4 || highPeakTreble <= lowPeakTreble*2 {
		t.Fatalf("5000Hz sine did not concentrate in upper bars (low=%v high=%v bars=%v)", lowPeakTreble, highPeakTreble, treble.Bars)
	}

	// Silence must decay all bars & peaks back to zero and settle idle.
	settled := false
	for range 60 {
		if !treble.Update(VisSpectrum, nil, nil, sr, 0.033) {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatalf("expected spectrum bars to decay to zero on silence (bars=%v peaks=%v)", treble.Bars, treble.Peaks)
	}
}

func TestVisAnalyzerWaveformAndVUBoundsProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		amp := float32(rapid.Float64Range(0.15, 0.95).Draw(t, "amp"))
		freq := rapid.Float64Range(60, 8000).Draw(t, "freq")
		left := make([]float32, VisBufferSize)
		right := make([]float32, VisBufferSize)
		synthSine(left, freq, 48000, amp)

		var waveVis VisAnalyzer
		waveVis.Update(VisWaveform, left, right, 48000, 0.033)
		for i, w := range waveVis.Wave {
			if w < -1 || w > 1 || math.IsNaN(float64(w)) {
				t.Fatalf("wave[%d] out of range: %v", i, w)
			}
		}

		// Feed Left channel only into VU mode -> VULeft must strictly exceed VURight.
		var vuVis VisAnalyzer
		for range 5 {
			vuVis.Update(VisVU, left, right, 48000, 0.033)
		}
		if vuVis.VULeft < 0 || vuVis.VULeft > 1 || vuVis.VURight != 0 || vuVis.VULeft <= vuVis.VURight {
			t.Fatalf("unexpected stereo VU values: L=%v R=%v", vuVis.VULeft, vuVis.VURight)
		}
	})
}
