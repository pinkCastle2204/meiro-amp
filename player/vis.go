package player

import (
	"encoding/binary"
	"sync"
)

const (
	visRingFrames  = 2048
	visSampleScale = 1.0 / 32768.0
)

type pcmTap struct {
	mu    sync.Mutex
	left  [visRingFrames]float32
	right [visRingFrames]float32
	head  int
	count int
	rem   [bytesPerFrame]byte
	remN  int
}

func (t *pcmTap) clear() {
	t.mu.Lock()
	t.head = 0
	t.count = 0
	t.remN = 0
	t.left = [visRingFrames]float32{}
	t.right = [visRingFrames]float32{}
	t.mu.Unlock()
}

func (t *pcmTap) pushFrame(l, r int16) {
	t.left[t.head] = float32(l) * visSampleScale
	t.right[t.head] = float32(r) * visSampleScale
	t.head = (t.head + 1) & (visRingFrames - 1)
	if t.count < visRingFrames {
		t.count++
	}
}

func (t *pcmTap) writeBytes(data []byte) {
	if len(data) == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.remN > 0 {
		need := bytesPerFrame - t.remN
		take := min(need, len(data))
		copy(t.rem[t.remN:], data[:take])
		t.remN += take
		data = data[take:]
		if t.remN == bytesPerFrame {
			l := int16(binary.LittleEndian.Uint16(t.rem[0:2]))
			r := int16(binary.LittleEndian.Uint16(t.rem[2:4]))
			t.pushFrame(l, r)
			t.remN = 0
		}
		if len(data) == 0 {
			return
		}
	}

	// Only keep at most the most recent full ring of aligned frames.
	maxBytes := visRingFrames * bytesPerFrame
	if len(data) > maxBytes {
		drop := len(data) - maxBytes
		drop -= drop % bytesPerFrame
		data = data[drop:]
	}

	fullEnd := len(data) - (len(data) % bytesPerFrame)
	for i := 0; i < fullEnd; i += bytesPerFrame {
		l := int16(binary.LittleEndian.Uint16(data[i : i+2]))
		r := int16(binary.LittleEndian.Uint16(data[i+2 : i+4]))
		t.pushFrame(l, r)
	}

	if tail := len(data) - fullEnd; tail > 0 {
		copy(t.rem[:], data[fullEnd:])
		t.remN = tail
	}
}

func (t *pcmTap) readLatest(left, right []float32) int {
	var want int
	switch {
	case len(left) > 0 && len(right) > 0:
		want = min(len(left), len(right))
	case len(left) > 0:
		want = len(left)
	case len(right) > 0:
		want = len(right)
	default:
		return 0
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	n := min(t.count, want)
	if n == 0 {
		return 0
	}
	start := (t.head - n + visRingFrames) & (visRingFrames - 1)
	for i := range n {
		idx := (start + i) & (visRingFrames - 1)
		if i < len(left) {
			left[i] = t.left[idx]
		}
		if i < len(right) {
			right[i] = t.right[idx]
		}
	}
	return n
}

// SampleRate reports the player's mixed PCM output rate in Hz.
func (p *Player) SampleRate() int {
	return sampleRate
}

// SamplePCM copies the most recent decoded stereo PCM frames in [-1, 1] into
// left and right in chronological order, returning the number of copied frames.
// Returns 0 when playback is paused or stopped.
func (p *Player) SamplePCM(left, right []float32) int {
	if !p.Playing() {
		return 0
	}
	return p.vis.readLatest(left, right)
}
