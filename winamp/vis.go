package winamp

import (
	"math"
	"math/cmplx"
	"strings"
)

// VisMode identifies how the Winamp classic audio visualizer renders PCM audio.
type VisMode string

const (
	VisSpectrum VisMode = "spectrum"
	VisWaveform VisMode = "waveform"
	VisVU       VisMode = "vu"
	VisOff      VisMode = "off"
)

const (
	VisBarCount    = 19
	VisWaveSamples = 76
	VisBufferSize  = 1024

	visFFTSize    = 1024
	visMinFreqHz  = 45.0
	visMaxFreqHz  = 16000.0
	visFloorDB    = -54.0
	visVUFloorDB  = -48.0
	visIdleThresh = 0.002
	visPeakHoldS  = 0.25
)

var hannWindow = func() [visFFTSize]float64 {
	var w [visFFTSize]float64
	for i := range visFFTSize {
		w[i] = 0.5 * (1.0 - math.Cos(2.0*math.Pi*float64(i)/float64(visFFTSize-1)))
	}
	return w
}()

var bandEdgesHz = func() [VisBarCount + 1]float64 {
	var edges [VisBarCount + 1]float64
	ratio := math.Pow(visMaxFreqHz/visMinFreqHz, 1.0/float64(VisBarCount))
	freq := visMinFreqHz
	for i := range VisBarCount + 1 {
		edges[i] = freq
		freq *= ratio
	}
	return edges
}()

// ParseVisMode normalizes a persisted visualizer mode, defaulting to Spectrum.
func ParseVisMode(raw string) VisMode {
	switch VisMode(strings.ToLower(strings.TrimSpace(raw))) {
	case VisSpectrum:
		return VisSpectrum
	case VisWaveform:
		return VisWaveform
	case VisVU:
		return VisVU
	case VisOff:
		return VisOff
	default:
		return VisSpectrum
	}
}

// NextVisMode cycles through spectrum, waveform, VU meter, and off.
func NextVisMode(mode VisMode) VisMode {
	switch ParseVisMode(string(mode)) {
	case VisSpectrum:
		return VisWaveform
	case VisWaveform:
		return VisVU
	case VisVU:
		return VisOff
	case VisOff:
		return VisSpectrum
	}
	return VisSpectrum
}

// Label returns a human-readable label for Settings and overlays.
func (m VisMode) Label() string {
	switch m {
	case VisSpectrum:
		return "Spectrum"
	case VisWaveform:
		return "Waveform"
	case VisVU:
		return "VU Meter"
	case VisOff:
		return "Off"
	default:
		return "Spectrum"
	}
}

// VisAnalyzer computes audio-reactive spectrum bars, waveform trace, and stereo
// VU meter values from decoded PCM without per-frame heap allocations.
type VisAnalyzer struct {
	Bars     [VisBarCount]float64
	Peaks    [VisBarCount]float64
	peakHold [VisBarCount]float64
	Wave     [VisWaveSamples]float32
	VULeft   float64
	VURight  float64
	VUPeakL  float64
	VUPeakR  float64
	vuHoldL  float64
	vuHoldR  float64

	fft [visFFTSize]complex128
}

// Reset clears all visualizer levels immediately.
func (v *VisAnalyzer) Reset() {
	*v = VisAnalyzer{}
}

// Update advances visualizer state using recent stereo PCM samples (or decays
// smoothly toward zero when len(left) == 0 && len(right) == 0).
// Returns true while any meter retains visible non-zero energy.
func (v *VisAnalyzer) Update(mode VisMode, left, right []float32, sampleRate int, dt float64) bool {
	if mode == VisOff {
		v.Reset()
		return false
	}
	dt = min(max(dt, 1.0/120.0), 0.1)
	if len(left) == 0 && len(right) == 0 {
		return v.decay(dt)
	}
	if sampleRate <= 0 {
		sampleRate = 48000
	}

	switch mode {
	case VisSpectrum:
		v.updateSpectrum(left, right, sampleRate, dt)
	case VisWaveform:
		v.updateWaveform(left, right, dt)
	case VisVU:
		v.updateVU(left, right, dt)
	case VisOff:
		v.Reset()
		return false
	}
	return true
}

func (v *VisAnalyzer) decay(dt float64) bool {
	alphaDown := 1.0 - math.Exp(-dt/0.11)
	peakDrop := 1.1 * dt
	waveDecay := float32(math.Exp(-dt / 0.08))
	active := false

	for i := range VisBarCount {
		v.Bars[i] *= 1.0 - alphaDown
		if v.Bars[i] < visIdleThresh {
			v.Bars[i] = 0
		} else {
			active = true
		}
		if v.Peaks[i] > v.Bars[i] {
			v.Peaks[i] = max(v.Bars[i], v.Peaks[i]-peakDrop)
		} else {
			v.Peaks[i] = v.Bars[i]
		}
		if v.Peaks[i] >= visIdleThresh {
			active = true
		} else {
			v.Peaks[i] = 0
		}
	}

	for i := range VisWaveSamples {
		v.Wave[i] *= waveDecay
		if math.Abs(float64(v.Wave[i])) < visIdleThresh {
			v.Wave[i] = 0
		} else {
			active = true
		}
	}

	decayVU := func(cur, peak *float64, hold *float64) {
		*cur *= 1.0 - alphaDown
		if *cur < visIdleThresh {
			*cur = 0
		} else {
			active = true
		}
		*hold = max(0, *hold-dt)
		if *hold == 0 && *peak > *cur {
			*peak = max(*cur, *peak-peakDrop)
		}
		if *peak < visIdleThresh {
			*peak = 0
		} else {
			active = true
		}
	}
	decayVU(&v.VULeft, &v.VUPeakL, &v.vuHoldL)
	decayVU(&v.VURight, &v.VUPeakR, &v.vuHoldR)

	return active
}

func (v *VisAnalyzer) updateSpectrum(left, right []float32, sampleRate int, dt float64) {
	n := len(left)
	if len(right) > 0 && (n == 0 || len(right) < n) {
		n = len(right)
	}
	if n == 0 {
		v.decay(dt)
		return
	}

	// Copy the most recent up to visFFTSize stereo-summed frames into Hann-windowed FFT input.
	winLen := min(n, visFFTSize)
	srcStart := n - winLen
	padOffset := visFFTSize - winLen
	for i := range padOffset {
		v.fft[i] = 0
	}
	for i := range winLen {
		var sample float64
		idx := srcStart + i
		switch {
		case idx < len(left) && idx < len(right):
			sample = 0.5 * (float64(left[idx]) + float64(right[idx]))
		case idx < len(left):
			sample = float64(left[idx])
		case idx < len(right):
			sample = float64(right[idx])
		}
		fftIdx := padOffset + i
		v.fft[fftIdx] = complex(sample*hannWindow[fftIdx], 0)
	}

	fftInPlace(v.fft[:])

	nyquistBins := visFFTSize/2 - 1
	binHz := float64(sampleRate) / float64(visFFTSize)
	scaleNorm := 2.0 / float64(max(winLen, 1))
	// Sum of Hann window weights averages 0.5 -> multiply magnitude by 2.
	scaleNorm *= 2.0

	alphaUp := 1.0 - math.Exp(-dt/0.024)
	alphaDown := 1.0 - math.Exp(-dt/0.14)
	peakDrop := 0.95 * dt

	for b := range VisBarCount {
		fLo := bandEdgesHz[b]
		fHi := bandEdgesHz[b+1]
		loBin := fLo / binHz
		hiBin := fHi / binHz
		start := max(1, int(math.Floor(loBin)))
		end := min(nyquistBins, int(math.Ceil(hiBin)))
		if end < start {
			end = start
		}

		// Peak weighted RMS inside the frequency bin span so crisp pure tones light one strong bar.
		var sumSq, maxMag float64
		count := 0
		for k := start; k <= end; k++ {
			mag := cmplx.Abs(v.fft[k]) * scaleNorm
			sumSq += mag * mag
			if mag > maxMag {
				maxMag = mag
			}
			count++
		}
		rms := 0.0
		if count > 0 {
			rms = math.Sqrt(sumSq / float64(count))
		}
		energy := 0.55*maxMag + 0.45*rms
		db := 20.0 * math.Log10(energy+1e-6)
		target := (db - visFloorDB) / -visFloorDB
		// Slight perceptual upper-mid lift for balanced full-range music visualization.
		target += 0.10 * float64(b) / float64(VisBarCount-1) * target
		target = min(max(target, 0), 1)
		if energy < 1e-4 {
			target = 0
		}

		cur := v.Bars[b]
		if target > cur {
			cur += (target - cur) * alphaUp
		} else {
			cur += (target - cur) * alphaDown
		}
		v.Bars[b] = min(max(cur, 0), 1)

		if v.Bars[b] >= v.Peaks[b] {
			v.Peaks[b] = v.Bars[b]
			v.peakHold[b] = visPeakHoldS
		} else {
			v.peakHold[b] = max(0, v.peakHold[b]-dt)
			if v.peakHold[b] == 0 {
				v.Peaks[b] = max(v.Bars[b], v.Peaks[b]-peakDrop)
			}
		}
	}
}

func (v *VisAnalyzer) updateWaveform(left, right []float32, dt float64) {
	n := len(left)
	if len(right) > 0 && (n == 0 || len(right) < n) {
		n = len(right)
	}
	if n == 0 {
		v.decay(dt)
		return
	}

	window := min(n, VisWaveSamples*4)
	offset := n - window
	mono := func(idx int) float32 {
		switch {
		case idx < len(left) && idx < len(right):
			return 0.5 * (left[idx] + right[idx])
		case idx < len(left):
			return left[idx]
		case idx < len(right):
			return right[idx]
		default:
			return 0
		}
	}

	// Trigger on a rising zero-crossing when available for steady tone stability.
	trigOffset := offset
	searchLimit := min(offset+window/2, n-VisWaveSamples)
	prev := mono(offset)
	for i := offset + 1; i < searchLimit; i++ {
		cur := mono(i)
		if prev <= 0 && cur > 0 {
			trigOffset = i
			break
		}
		prev = cur
	}

	span := n - trigOffset
	if span < VisWaveSamples {
		trigOffset = max(0, n-VisWaveSamples)
		span = n - trigOffset
	}
	for i := range VisWaveSamples {
		pos := trigOffset + i*span/VisWaveSamples
		s := mono(min(pos, n-1))
		v.Wave[i] = min(max(s, -1), 1)
	}
}

func (v *VisAnalyzer) updateVU(left, right []float32, dt float64) {
	computeMeter := func(buf []float32, cur, peak, hold *float64) {
		if len(buf) == 0 {
			return
		}
		var sumSq, peakAmp float64
		for _, s := range buf {
			f := float64(s)
			sumSq += f * f
			if abs := math.Abs(f); abs > peakAmp {
				peakAmp = abs
			}
		}
		rms := math.Sqrt(sumSq / float64(len(buf)))
		combined := 0.72*rms + 0.28*peakAmp
		target := 0.0
		if combined >= 1e-4 {
			db := 20.0 * math.Log10(combined+1e-6)
			target = min(max((db-visVUFloorDB)/-visVUFloorDB, 0), 1)
		}
		alphaUp := 1.0 - math.Exp(-dt/0.03)
		alphaDown := 1.0 - math.Exp(-dt/0.16)
		if target > *cur {
			*cur += (target - *cur) * alphaUp
		} else {
			*cur += (target - *cur) * alphaDown
		}
		*cur = min(max(*cur, 0), 1)

		if *cur >= *peak {
			*peak = *cur
			*hold = visPeakHoldS
		} else {
			*hold = max(0, *hold-dt)
			if *hold == 0 {
				*peak = max(*cur, *peak-0.85*dt)
			}
		}
	}

	computeMeter(left, &v.VULeft, &v.VUPeakL, &v.vuHoldL)
	computeMeter(right, &v.VURight, &v.VUPeakR, &v.vuHoldR)
}

func fftInPlace(buf []complex128) {
	n := len(buf)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			buf[i], buf[j] = buf[j], buf[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		half := size >> 1
		angleStep := -2.0 * math.Pi / float64(size)
		wStep := complex(math.Cos(angleStep), math.Sin(angleStep))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := range half {
				u := buf[start+k]
				t := w * buf[start+k+half]
				buf[start+k] = u + t
				buf[start+k+half] = u - t
				w *= wStep
			}
		}
	}
}
