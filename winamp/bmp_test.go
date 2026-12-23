package winamp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"math"
	"testing"

	"pgregory.net/rapid"
)

func TestDecodeBMPVariantsAndPixelsProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		w := rapid.IntRange(1, 24).Draw(rt, "w")
		h := rapid.IntRange(1, 20).Draw(rt, "h")
		topDown := rapid.Bool().Draw(rt, "topDown")

		src := make([]color.RGBA, w*h)
		for y := range h {
			for x := range w {
				src[y*w+x] = color.RGBA{
					R: uint8(rapid.IntRange(0, 255).Draw(rt, "r")),
					G: uint8(rapid.IntRange(0, 255).Draw(rt, "g")),
					B: uint8(rapid.IntRange(0, 255).Draw(rt, "b")),
					A: 0xFF,
				}
			}
		}

		// Standard 24bpp with non-zero reserved bytes and extra header padding.
		std24 := encode24BPPBMP(w, h, src, topDown, 0x1234, 8)
		assertDecodedRGBAMatches(t, "24bpp-padded", std24, w, h, src)

		// OS/2 BITMAPCOREHEADER (12-byte) 24bpp bottom-up.
		if !topDown {
			os2 := encodeOS224BPPBMP(w, h, src)
			assertDecodedRGBAMatches(t, "os2-24bpp", os2, w, h, src)
		}

		// Indexed 8bpp (both uncompressed and RLE8 bottom-up) over a 16-color palette.
		idxPixels := make([]uint8, w*h)
		pal := make([]color.RGBA, 16)
		for i := range pal {
			pal[i] = color.RGBA{R: uint8(i * 17), G: uint8(255 - i*15), B: uint8((i * 53) & 0xff), A: 0xFF}
		}
		for i := range idxPixels {
			idxPixels[i] = uint8(rapid.IntRange(0, 15).Draw(rt, "palIdx"))
		}
		expectedPal := make([]color.RGBA, w*h)
		for i, idx := range idxPixels {
			expectedPal[i] = pal[idx]
		}

		uncomp8 := encode8BPPBMP(w, h, pal, idxPixels, topDown, false)
		assertDecodedRGBAMatches(t, "8bpp-uncompressed", uncomp8, w, h, expectedPal)

		if !topDown {
			rle8 := encode8BPPBMP(w, h, pal, idxPixels, false, true)
			assertDecodedRGBAMatches(t, "8bpp-rle8", rle8, w, h, expectedPal)
		}

		// 16bpp RGB565 BI_BITFIELDS (infoLen=40 + 3 masks).
		rgb565Data, expected565 := encode16BPP565BMP(w, h, src, topDown)
		assertDecodedRGBAMatches(t, "16bpp-rgb565", rgb565Data, w, h, expected565)
	})
}

func TestDecodeBMPRLE4AndLowBPP(t *testing.T) {
	pal := []color.RGBA{
		{R: 0, G: 0, B: 0, A: 0xFF},
		{R: 255, G: 0, B: 0, A: 0xFF},
		{R: 0, G: 255, B: 0, A: 0xFF},
		{R: 0, G: 0, B: 255, A: 0xFF},
	}
	for i := len(pal); i < 16; i++ {
		pal = append(pal, color.RGBA{R: uint8(i * 10), G: uint8(i * 10), B: uint8(i * 10), A: 0xFF})
	}

	w, h := 5, 3
	indices := []uint8{
		0, 1, 2, 3, 1,
		2, 2, 2, 0, 1,
		3, 1, 2, 0, 3,
	}
	expected := make([]color.RGBA, len(indices))
	for i, idx := range indices {
		expected[i] = pal[idx]
	}

	rle4 := encodeRLE4BMP(w, h, pal, indices)
	assertDecodedRGBAMatches(t, "rle4", rle4, w, h, expected)

	// 1bpp uncompressed monochrome BMP.
	bmp1 := encode1BPPBMP(4, 2, color.RGBA{R: 10, G: 20, B: 30, A: 0xFF}, color.RGBA{R: 200, G: 210, B: 220, A: 0xFF}, []uint8{
		1, 0, 1, 0,
		0, 1, 0, 1,
	})
	assertDecodedRGBAMatches(t, "1bpp", bmp1, 4, 2, []color.RGBA{
		{R: 200, G: 210, B: 220, A: 0xFF},
		{R: 10, G: 20, B: 30, A: 0xFF},
		{R: 200, G: 210, B: 220, A: 0xFF},
		{R: 10, G: 20, B: 30, A: 0xFF},
		{R: 10, G: 20, B: 30, A: 0xFF},
		{R: 200, G: 210, B: 220, A: 0xFF},
		{R: 10, G: 20, B: 30, A: 0xFF},
		{R: 200, G: 210, B: 220, A: 0xFF},
	})

	// 32bpp BITMAPV3INFOHEADER (56-byte) BI_BITFIELDS RGBA with padded bfOffBits.
	v3Pixels := []color.RGBA{
		{R: 0x11, G: 0x22, B: 0x33, A: 0x80},
		{R: 0xAA, G: 0xBB, B: 0xCC, A: 0xFF},
	}
	v3 := encode32BPPV3BitfieldsBMP(2, 1, v3Pixels)
	assertDecodedRGBAMatches(t, "32bpp-v3-bitfields", v3, 2, 1, v3Pixels)
}

func TestInspectAndDecodeBMPSecurityLimits(t *testing.T) {
	t.Run("dimension bomb rejected before pixel decode", func(t *testing.T) {
		hdr := makeMinimalBMPHeader(65535, 65535, 24, bmpCompressionRGB)
		_, infoErr := InspectBMP(hdr, DefaultLimits())
		if !errors.Is(infoErr, ErrImageTooLarge) {
			t.Fatalf("InspectBMP got %v, want %v", infoErr, ErrImageTooLarge)
		}
		_, _, decErr := DecodeBMP(hdr, DefaultLimits())
		if !errors.Is(decErr, ErrImageTooLarge) {
			t.Fatalf("DecodeBMP got %v, want %v", decErr, ErrImageTooLarge)
		}
	})

	t.Run("pixel budget enforced even within width and height bounds", func(t *testing.T) {
		hdr := makeMinimalBMPHeader(2000, 2000, 24, bmpCompressionRGB)
		_, err := InspectBMP(hdr, Limits{
			MaxImageWidth:  2048,
			MaxImageHeight: 2048,
			MaxImagePixels: 1_000_000,
		})
		if !errors.Is(err, ErrImageTooLarge) {
			t.Fatalf("got %v, want %v", err, ErrImageTooLarge)
		}
	})

	t.Run("disguised PNG rejected clearly", func(t *testing.T) {
		pngSig := []byte("\x89PNG\r\n\x1a\nfake-png-bytes-padded-past-header")
		_, _, err := DecodeBMP(pngSig, DefaultLimits())
		if !errors.Is(err, ErrInvalidBMP) {
			t.Fatalf("got %v, want %v", err, ErrInvalidBMP)
		}
	})

	t.Run("min int32 height rejected safely", func(t *testing.T) {
		hdr := makeMinimalBMPHeader(10, 10, 24, bmpCompressionRGB)
		binary.LittleEndian.PutUint32(hdr[22:26], uint32(math.MinInt32&0xffffffff))
		_, err := InspectBMP(hdr, DefaultLimits())
		if !errors.Is(err, ErrInvalidBMP) {
			t.Fatalf("got %v, want %v", err, ErrInvalidBMP)
		}
	})

	t.Run("truncated pixel stream fails cleanly", func(t *testing.T) {
		full := makeStandard24BPPBMP(t, 16, 16, false)
		truncated := full[:len(full)-10]
		_, _, err := DecodeBMP(truncated, DefaultLimits())
		if !errors.Is(err, ErrInvalidBMP) {
			t.Fatalf("got %v, want %v", err, ErrInvalidBMP)
		}
	})
}

func TestDecodeBMPArbitraryBytesNeverPanicsProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		body := rapid.SliceOfN(rapid.Byte(), 0, 256).Draw(rt, "bytes")
		raw := append([]byte{'B', 'M'}, body...)
		_, _, _ = DecodeBMP(raw, Limits{
			MaxImageWidth:  32,
			MaxImageHeight: 32,
			MaxImagePixels: 1024,
		})
	})
}

func assertDecodedRGBAMatches(t *testing.T, label string, data []byte, w, h int, want []color.RGBA) {
	t.Helper()
	img, info, err := DecodeBMP(data, DefaultLimits())
	if err != nil {
		t.Fatalf("%s DecodeBMP failed: %v", label, err)
	}
	if info.Width != w || info.Height != h {
		t.Fatalf("%s info dimensions = %dx%d, want %dx%d", label, info.Width, info.Height, w, h)
	}
	if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Fatalf("%s bounds = %v, want %dx%d", label, img.Bounds(), w, h)
	}
	for y := range h {
		for x := range w {
			got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			wpx := want[y*w+x]
			if got.R != wpx.R || got.G != wpx.G || got.B != wpx.B || got.A != wpx.A {
				t.Fatalf("%s pixel (%d,%d) = %+v, want %+v", label, x, y, got, wpx)
			}
		}
	}
}

func makeStandard24BPPBMP(t testing.TB, w, h int, topDown bool) []byte {
	t.Helper()
	px := make([]color.RGBA, w*h)
	for y := range h {
		for x := range w {
			px[y*w+x] = color.RGBA{
				R: uint8((x * 13) & 0xff),
				G: uint8((y * 19) & 0xff),
				B: uint8(((x + y) * 7) & 0xff),
				A: 0xFF,
			}
		}
	}
	return encode24BPPBMP(w, h, px, topDown, 0, 0)
}

func makeMinimalBMPHeader(w, h int32, bpp uint16, compression uint32) []byte {
	buf := make([]byte, bmpFileHeaderSize+dibInfoHeaderSize)
	buf[0], buf[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(buf[2:6], uint32(len(buf)))
	binary.LittleEndian.PutUint32(buf[10:14], uint32(len(buf)))
	binary.LittleEndian.PutUint32(buf[14:18], dibInfoHeaderSize)
	binary.LittleEndian.PutUint32(buf[18:22], uint32(w))
	binary.LittleEndian.PutUint32(buf[22:26], uint32(h))
	binary.LittleEndian.PutUint16(buf[26:28], 1)
	binary.LittleEndian.PutUint16(buf[28:30], bpp)
	binary.LittleEndian.PutUint32(buf[30:34], compression)
	return buf
}

func encode24BPPBMP(w, h int, pixels []color.RGBA, topDown bool, reserved uint32, extraPad int) []byte {
	rowStride := ((w*24 + 31) / 32) * 4
	offBits := bmpFileHeaderSize + dibInfoHeaderSize + extraPad
	total := offBits + rowStride*h
	out := make([]byte, total)

	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[6:10], reserved)
	binary.LittleEndian.PutUint32(out[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(out[14:18], dibInfoHeaderSize)
	binary.LittleEndian.PutUint32(out[18:22], uint32(w))
	rawH := int32(h)
	if topDown {
		rawH = -rawH
	}
	binary.LittleEndian.PutUint32(out[22:26], uint32(rawH))
	binary.LittleEndian.PutUint16(out[26:28], 1)
	binary.LittleEndian.PutUint16(out[28:30], 24)

	for row := range h {
		srcY := h - 1 - row
		if topDown {
			srcY = row
		}
		dstOff := offBits + row*rowStride
		for x := range w {
			c := pixels[srcY*w+x]
			out[dstOff+x*3] = c.B
			out[dstOff+x*3+1] = c.G
			out[dstOff+x*3+2] = c.R
		}
	}
	return out
}

func encodeOS224BPPBMP(w, h int, pixels []color.RGBA) []byte {
	rowStride := ((w*24 + 31) / 32) * 4
	offBits := bmpFileHeaderSize + dibCoreHeaderSize
	total := offBits + rowStride*h
	out := make([]byte, total)

	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(out[14:18], dibCoreHeaderSize)
	binary.LittleEndian.PutUint16(out[18:20], uint16(w))
	binary.LittleEndian.PutUint16(out[20:22], uint16(h))
	binary.LittleEndian.PutUint16(out[22:24], 1)
	binary.LittleEndian.PutUint16(out[24:26], 24)

	for row := range h {
		srcY := h - 1 - row
		dstOff := offBits + row*rowStride
		for x := range w {
			c := pixels[srcY*w+x]
			out[dstOff+x*3] = c.B
			out[dstOff+x*3+1] = c.G
			out[dstOff+x*3+2] = c.R
		}
	}
	return out
}

func encode8BPPBMP(w, h int, pal []color.RGBA, idx []uint8, topDown, rle8 bool) []byte {
	var hdr bytes.Buffer
	palBytes := len(pal) * 4
	offBits := bmpFileHeaderSize + dibInfoHeaderSize + palBytes

	var pix bytes.Buffer
	if !rle8 {
		rowStride := ((w*8 + 31) / 32) * 4
		rowBuf := make([]byte, rowStride)
		for row := range h {
			srcY := h - 1 - row
			if topDown {
				srcY = row
			}
			clear(rowBuf)
			copy(rowBuf[:w], idx[srcY*w:srcY*w+w])
			pix.Write(rowBuf)
		}
	} else {
		for row := range h {
			srcY := h - 1 - row
			line := idx[srcY*w : srcY*w+w]
			// Encode mix of runs and absolute runs to exercise both RLE8 paths.
			x := 0
			for x < w {
				run := 1
				for x+run < w && run < 255 && line[x+run] == line[x] {
					run++
				}
				if run >= 2 || x+3 > w {
					pix.WriteByte(byte(run))
					pix.WriteByte(line[x])
					x += run
					continue
				}
				lit := 3
				for x+lit < w && lit < 255 && line[x+lit] != line[x+lit-1] {
					lit++
				}
				pix.WriteByte(0)
				pix.WriteByte(byte(lit))
				pix.Write(line[x : x+lit])
				if lit%2 == 1 {
					pix.WriteByte(0)
				}
				x += lit
			}
			pix.Write([]byte{0, 0})
		}
		pix.Write([]byte{0, 1})
	}

	total := offBits + pix.Len()
	head := make([]byte, offBits)
	head[0], head[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(head[2:6], uint32(total))
	binary.LittleEndian.PutUint32(head[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(head[14:18], dibInfoHeaderSize)
	binary.LittleEndian.PutUint32(head[18:22], uint32(w))
	rawH := int32(h)
	if topDown {
		rawH = -rawH
	}
	binary.LittleEndian.PutUint32(head[22:26], uint32(rawH))
	binary.LittleEndian.PutUint16(head[26:28], 1)
	binary.LittleEndian.PutUint16(head[28:30], 8)
	if rle8 {
		binary.LittleEndian.PutUint32(head[30:34], bmpCompressionRLE8)
	}
	binary.LittleEndian.PutUint32(head[46:50], uint32(len(pal)))
	for i, c := range pal {
		off := bmpFileHeaderSize + dibInfoHeaderSize + i*4
		head[off] = c.B
		head[off+1] = c.G
		head[off+2] = c.R
	}
	hdr.Write(head)
	hdr.Write(pix.Bytes())
	return hdr.Bytes()
}

func encode16BPP565BMP(w, h int, pixels []color.RGBA, topDown bool) ([]byte, []color.RGBA) {
	rowStride := ((w*16 + 31) / 32) * 4
	offBits := bmpFileHeaderSize + dibInfoHeaderSize + 12
	total := offBits + rowStride*h
	out := make([]byte, total)

	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(out[14:18], dibInfoHeaderSize)
	binary.LittleEndian.PutUint32(out[18:22], uint32(w))
	rawH := int32(h)
	if topDown {
		rawH = -rawH
	}
	binary.LittleEndian.PutUint32(out[22:26], uint32(rawH))
	binary.LittleEndian.PutUint16(out[26:28], 1)
	binary.LittleEndian.PutUint16(out[28:30], 16)
	binary.LittleEndian.PutUint32(out[30:34], bmpCompressionBitfields)
	binary.LittleEndian.PutUint32(out[54:58], 0xF800)
	binary.LittleEndian.PutUint32(out[58:62], 0x07E0)
	binary.LittleEndian.PutUint32(out[62:66], 0x001F)

	quantized := make([]color.RGBA, w*h)
	for row := range h {
		srcY := h - 1 - row
		if topDown {
			srcY = row
		}
		dstOff := offBits + row*rowStride
		for x := range w {
			c := pixels[srcY*w+x]
			r5 := uint16(c.R >> 3)
			g6 := uint16(c.G >> 2)
			b5 := uint16(c.B >> 3)
			v := (r5 << 11) | (g6 << 5) | b5
			binary.LittleEndian.PutUint16(out[dstOff+x*2:dstOff+x*2+2], v)
			quantized[srcY*w+x] = color.RGBA{
				R: extractMaskedChannel(uint32(v), 0xF800),
				G: extractMaskedChannel(uint32(v), 0x07E0),
				B: extractMaskedChannel(uint32(v), 0x001F),
				A: 0xFF,
			}
		}
	}
	return out, quantized
}

func encodeRLE4BMP(w, h int, pal []color.RGBA, idx []uint8) []byte {
	palBytes := len(pal) * 4
	offBits := bmpFileHeaderSize + dibInfoHeaderSize + palBytes
	var pix bytes.Buffer

	for row := range h {
		srcY := h - 1 - row
		line := idx[srcY*w : srcY*w+w]
		if w >= 3 {
			// Emit literal run of 3 pixels, then encoded pair/single for the rest.
			pix.WriteByte(0)
			pix.WriteByte(3)
			pix.WriteByte((line[0] << 4) | line[1])
			pix.WriteByte(line[2] << 4)
			for x := 3; x < w; x++ {
				pix.WriteByte(1)
				pix.WriteByte(line[x] << 4)
			}
		} else {
			for x := range w {
				pix.WriteByte(1)
				pix.WriteByte(line[x] << 4)
			}
		}
		pix.Write([]byte{0, 0})
	}
	pix.Write([]byte{0, 1})

	total := offBits + pix.Len()
	out := make([]byte, offBits+pix.Len())
	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(out[14:18], dibInfoHeaderSize)
	binary.LittleEndian.PutUint32(out[18:22], uint32(w))
	binary.LittleEndian.PutUint32(out[22:26], uint32(h))
	binary.LittleEndian.PutUint16(out[26:28], 1)
	binary.LittleEndian.PutUint16(out[28:30], 4)
	binary.LittleEndian.PutUint32(out[30:34], bmpCompressionRLE4)
	binary.LittleEndian.PutUint32(out[46:50], uint32(len(pal)))
	for i, c := range pal {
		off := bmpFileHeaderSize + dibInfoHeaderSize + i*4
		out[off] = c.B
		out[off+1] = c.G
		out[off+2] = c.R
	}
	copy(out[offBits:], pix.Bytes())
	return out
}

func encode1BPPBMP(w, h int, c0, c1 color.RGBA, bits []uint8) []byte {
	rowStride := ((w + 31) / 32) * 4
	offBits := bmpFileHeaderSize + dibInfoHeaderSize + 2*4
	total := offBits + rowStride*h
	out := make([]byte, total)
	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(out[14:18], dibInfoHeaderSize)
	binary.LittleEndian.PutUint32(out[18:22], uint32(w))
	binary.LittleEndian.PutUint32(out[22:26], uint32(h))
	binary.LittleEndian.PutUint16(out[26:28], 1)
	binary.LittleEndian.PutUint16(out[28:30], 1)
	binary.LittleEndian.PutUint32(out[46:50], 2)
	palOff := bmpFileHeaderSize + dibInfoHeaderSize
	out[palOff], out[palOff+1], out[palOff+2] = c0.B, c0.G, c0.R
	out[palOff+4], out[palOff+5], out[palOff+6] = c1.B, c1.G, c1.R

	for row := range h {
		srcY := h - 1 - row
		dstOff := offBits + row*rowStride
		for x := range w {
			if bits[srcY*w+x] != 0 {
				out[dstOff+x/8] |= 1 << uint(7-(x%8))
			}
		}
	}
	return out
}

func encode32BPPV3BitfieldsBMP(w, h int, pixels []color.RGBA) []byte {
	offBits := bmpFileHeaderSize + dibV3HeaderSize + 4 // extra 4 bytes padding
	total := offBits + w*4*h
	out := make([]byte, total)
	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[10:14], uint32(offBits))
	binary.LittleEndian.PutUint32(out[14:18], dibV3HeaderSize)
	binary.LittleEndian.PutUint32(out[18:22], uint32(w))
	binary.LittleEndian.PutUint32(out[22:26], uint32(h))
	binary.LittleEndian.PutUint16(out[26:28], 1)
	binary.LittleEndian.PutUint16(out[28:30], 32)
	binary.LittleEndian.PutUint32(out[30:34], bmpCompressionBitfields)
	binary.LittleEndian.PutUint32(out[54:58], 0x000000FF) // R (RGBA order)
	binary.LittleEndian.PutUint32(out[58:62], 0x0000FF00) // G
	binary.LittleEndian.PutUint32(out[62:66], 0x00FF0000) // B
	binary.LittleEndian.PutUint32(out[66:70], 0xFF000000) // A

	for row := range h {
		srcY := h - 1 - row
		for x := range w {
			c := pixels[srcY*w+x]
			off := offBits + (row*w+x)*4
			out[off] = c.R
			out[off+1] = c.G
			out[off+2] = c.B
			out[off+3] = c.A
		}
	}
	return out
}
