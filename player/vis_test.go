package player

import (
	"encoding/binary"
	"math"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestPCMTapHandlesChunkSizesAndWrapAround(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		totalFrames := rapid.IntRange(1, visRingFrames*3).Draw(t, "frames")
		raw := make([]byte, totalFrames*bytesPerFrame)
		wantL := make([]float32, totalFrames)
		wantR := make([]float32, totalFrames)
		for i := range totalFrames {
			l := int16(rapid.IntRange(-32768, 32767).Draw(t, "l"))
			r := int16(rapid.IntRange(-32768, 32767).Draw(t, "r"))
			binary.LittleEndian.PutUint16(raw[i*4:i*4+2], uint16(l))
			binary.LittleEndian.PutUint16(raw[i*4+2:i*4+4], uint16(r))
			wantL[i] = float32(l) * visSampleScale
			wantR[i] = float32(r) * visSampleScale
		}

		var tap pcmTap
		for off := 0; off < len(raw); {
			step := min(len(raw)-off, rapid.IntRange(1, 517).Draw(t, "chunk"))
			tap.writeBytes(raw[off : off+step])
			off += step
		}

		gotCap := rapid.IntRange(1, visRingFrames+200).Draw(t, "readCap")
		gotL := make([]float32, gotCap)
		gotR := make([]float32, gotCap)
		n := tap.readLatest(gotL, gotR)

		wantN := min(totalFrames, min(visRingFrames, gotCap))
		if n != wantN {
			t.Fatalf("readLatest = %d, want %d (total=%d cap=%d)", n, wantN, totalFrames, gotCap)
		}
		tailStart := totalFrames - wantN
		for i := range n {
			if gotL[i] != wantL[tailStart+i] || gotR[i] != wantR[tailStart+i] {
				t.Fatalf("sample %d mismatch: got (%v,%v), want (%v,%v)", i, gotL[i], gotR[i], wantL[tailStart+i], wantR[tailStart+i])
			}
		}

		tap.clear()
		if nAfter := tap.readLatest(gotL, gotR); nAfter != 0 {
			t.Fatalf("readLatest after clear = %d, want 0", nAfter)
		}
	})
}

func TestPlayerSamplePCMLiveAndSilencesOnPauseStop(t *testing.T) {
	p, wav := newTestPlayerWithDuration(t, 5)
	if err := p.Play(wav); err != nil {
		t.Fatalf("Play: %v", err)
	}
	waitFor(t, "sound", func() bool { return p.Position() > 0 })

	left := make([]float32, 1024)
	right := make([]float32, 1024)
	n := 0
	var energy float64
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		n = p.SamplePCM(left, right)
		if n > 0 {
			sum := 0.0
			for i := range n {
				sum += float64(left[i]*left[i] + right[i]*right[i])
			}
			energy = math.Sqrt(sum / float64(2*n))
			if energy > 0.05 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n == 0 || energy <= 0.05 {
		t.Fatalf("expected non-zero live PCM energy while playing (n=%d energy=%v)", n, energy)
	}

	p.Pause()
	if got := p.SamplePCM(left, right); got != 0 {
		t.Fatalf("expected SamplePCM == 0 while paused, got %d", got)
	}

	p.Resume()
	p.Stop()
	if got := p.SamplePCM(left, right); got != 0 {
		t.Fatalf("expected SamplePCM == 0 after stop, got %d", got)
	}
}
