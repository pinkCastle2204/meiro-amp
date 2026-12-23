package winamp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/bmp"
)

// BMP compression method constants from the Windows DIB specification.
const (
	bmpCompressionRGB       uint32 = 0
	bmpCompressionRLE8      uint32 = 1
	bmpCompressionRLE4      uint32 = 2
	bmpCompressionBitfields uint32 = 3
)

const (
	bmpFileHeaderSize = 14
	dibCoreHeaderSize = 12
	dibInfoHeaderSize = 40
	dibV2HeaderSize   = 52
	dibV3HeaderSize   = 56
	dibV4HeaderSize   = 108
	dibV5HeaderSize   = 124
	maxPaletteColors  = 256
)

// BMPInfo describes validated structural metadata parsed from a BMP header
// prior to allocating decoded pixel buffers.
type BMPInfo struct {
	Width        int
	Height       int
	BitsPerPixel int
	Compression  uint32
	HeaderSize   uint32
	DataOffset   uint32
	TopDown      bool
	colorsUsed   uint32
	masks        [4]uint32 // R, G, B, A bitmasks when BI_BITFIELDS or V3/V4/V5
	hasAlphaMask bool
}

// InspectBMP validates raw BMP headers and resource limits without decoding pixels.
func InspectBMP(data []byte, limits Limits) (BMPInfo, error) {
	limits = limits.normalized()

	if err := sniffNotBMP(data); err != nil {
		return BMPInfo{}, err
	}
	if len(data) < bmpFileHeaderSize+dibCoreHeaderSize {
		return BMPInfo{}, fmt.Errorf("%w: truncated BMP header (%d bytes)", ErrInvalidBMP, len(data))
	}
	if data[0] != 'B' || data[1] != 'M' {
		return BMPInfo{}, fmt.Errorf("%w: missing BM signature", ErrInvalidBMP)
	}

	bfOffBits := binary.LittleEndian.Uint32(data[10:14])
	infoLen := binary.LittleEndian.Uint32(data[14:18])
	if !isSupportedDIBHeader(infoLen) {
		return BMPInfo{}, fmt.Errorf("%w: unsupported DIB header size %d", ErrUnsupportedBMP, infoLen)
	}
	headerEnd := uint64(bmpFileHeaderSize) + uint64(infoLen)
	if uint64(len(data)) < headerEnd {
		return BMPInfo{}, fmt.Errorf("%w: truncated DIB header (need %d bytes, have %d)", ErrInvalidBMP, headerEnd, len(data))
	}
	if uint64(bfOffBits) < headerEnd || int64(bfOffBits) > int64(len(data)) {
		return BMPInfo{}, fmt.Errorf("%w: invalid pixel data offset %d (header=%d, size=%d)", ErrInvalidBMP, bfOffBits, headerEnd, len(data))
	}

	info, err := parseDIBInfo(data, infoLen, bfOffBits)
	if err != nil {
		return BMPInfo{}, err
	}

	if info.Width > limits.MaxImageWidth || info.Height > limits.MaxImageHeight {
		return BMPInfo{}, fmt.Errorf("%w: %dx%d exceeds dimension cap %dx%d", ErrImageTooLarge, info.Width, info.Height, limits.MaxImageWidth, limits.MaxImageHeight)
	}
	if int64(info.Width)*int64(info.Height) > limits.MaxImagePixels {
		return BMPInfo{}, fmt.Errorf("%w: %dx%d exceeds %d pixel limit", ErrImageTooLarge, info.Width, info.Height, limits.MaxImagePixels)
	}

	return info, nil
}

// DecodeBMP validates headers and image bounds, then decodes a classic Winamp BMP.
func DecodeBMP(data []byte, limits Limits) (image.Image, BMPInfo, error) {
	info, err := InspectBMP(data, limits)
	if err != nil {
		return nil, BMPInfo{}, err
	}

	if canDecodeWithXImageBMP(info, data) {
		img, err := bmp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, BMPInfo{}, fmt.Errorf("%w: %w", ErrInvalidBMP, err)
		}
		return img, info, nil
	}

	img, err := decodeClassicFallbackBMP(data, info)
	if err != nil {
		return nil, BMPInfo{}, err
	}
	return img, info, nil
}

func sniffNotBMP(data []byte) error {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return fmt.Errorf("%w: expected BMP data, got PNG image", ErrInvalidBMP)
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return fmt.Errorf("%w: expected BMP data, got JPEG image", ErrInvalidBMP)
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return fmt.Errorf("%w: expected BMP data, got GIF image", ErrInvalidBMP)
	default:
		return nil
	}
}

func isSupportedDIBHeader(infoLen uint32) bool {
	switch infoLen {
	case dibCoreHeaderSize, dibInfoHeaderSize, dibV2HeaderSize, dibV3HeaderSize, dibV4HeaderSize, dibV5HeaderSize:
		return true
	default:
		return false
	}
}

func parseDIBInfo(data []byte, infoLen, bfOffBits uint32) (BMPInfo, error) {
	info := BMPInfo{
		HeaderSize: infoLen,
		DataOffset: bfOffBits,
	}

	var planes uint16
	var bpp uint16

	if infoLen == dibCoreHeaderSize {
		info.Width = int(binary.LittleEndian.Uint16(data[18:20]))
		info.Height = int(binary.LittleEndian.Uint16(data[20:22]))
		planes = binary.LittleEndian.Uint16(data[22:24])
		bpp = binary.LittleEndian.Uint16(data[24:26])
	} else {
		rawW := int32(binary.LittleEndian.Uint32(data[18:22]))
		rawH := int32(binary.LittleEndian.Uint32(data[22:26]))
		if rawW <= 0 || rawH == 0 || rawH == math.MinInt32 {
			return BMPInfo{}, fmt.Errorf("%w: invalid BMP dimensions %dx%d", ErrInvalidBMP, rawW, rawH)
		}
		info.Width = int(rawW)
		if rawH < 0 {
			info.TopDown = true
			info.Height = int(-rawH)
		} else {
			info.Height = int(rawH)
		}
		planes = binary.LittleEndian.Uint16(data[26:28])
		bpp = binary.LittleEndian.Uint16(data[28:30])
		info.Compression = binary.LittleEndian.Uint32(data[30:34])
		info.colorsUsed = binary.LittleEndian.Uint32(data[46:50])
	}

	if info.Width <= 0 || info.Height <= 0 {
		return BMPInfo{}, fmt.Errorf("%w: invalid BMP dimensions %dx%d", ErrInvalidBMP, info.Width, info.Height)
	}
	if planes != 1 {
		return BMPInfo{}, fmt.Errorf("%w: invalid planes count %d", ErrInvalidBMP, planes)
	}
	info.BitsPerPixel = int(bpp)

	if err := validateBPPAndCompression(&info, data); err != nil {
		return BMPInfo{}, err
	}

	return info, nil
}

func validateBPPAndCompression(info *BMPInfo, data []byte) error {
	switch info.BitsPerPixel {
	case 1, 2, 4, 8, 16, 24, 32:
	default:
		return fmt.Errorf("%w: unsupported bits per pixel %d", ErrUnsupportedBMP, info.BitsPerPixel)
	}
	if info.HeaderSize == dibCoreHeaderSize && (info.BitsPerPixel == 2 || info.BitsPerPixel == 16 || info.BitsPerPixel == 32) {
		return fmt.Errorf("%w: unsupported OS/2 BMP bpp %d", ErrUnsupportedBMP, info.BitsPerPixel)
	}

	switch info.Compression {
	case bmpCompressionRGB:
	case bmpCompressionRLE8:
		if info.BitsPerPixel != 8 || info.TopDown || info.HeaderSize == dibCoreHeaderSize {
			return fmt.Errorf("%w: RLE8 requires bottom-up 8bpp BITMAPINFOHEADER+", ErrUnsupportedBMP)
		}
	case bmpCompressionRLE4:
		if info.BitsPerPixel != 4 || info.TopDown || info.HeaderSize == dibCoreHeaderSize {
			return fmt.Errorf("%w: RLE4 requires bottom-up 4bpp BITMAPINFOHEADER+", ErrUnsupportedBMP)
		}
	case bmpCompressionBitfields:
		if info.BitsPerPixel != 16 && info.BitsPerPixel != 32 {
			return fmt.Errorf("%w: BI_BITFIELDS requires 16bpp or 32bpp", ErrUnsupportedBMP)
		}
	default:
		return fmt.Errorf("%w: unsupported compression method %d", ErrUnsupportedBMP, info.Compression)
	}

	maskStart := bmpFileHeaderSize + dibInfoHeaderSize
	headerEnd := uint64(bmpFileHeaderSize) + uint64(info.HeaderSize)
	if info.Compression == bmpCompressionBitfields {
		needMaskEnd := uint64(maskStart) + 12
		if uint64(info.DataOffset) < needMaskEnd || uint64(len(data)) < needMaskEnd {
			return fmt.Errorf("%w: truncated BI_BITFIELDS channel masks", ErrInvalidBMP)
		}
		info.masks[0] = binary.LittleEndian.Uint32(data[maskStart : maskStart+4])
		info.masks[1] = binary.LittleEndian.Uint32(data[maskStart+4 : maskStart+8])
		info.masks[2] = binary.LittleEndian.Uint32(data[maskStart+8 : maskStart+12])
		if info.HeaderSize >= dibV3HeaderSize && uint64(len(data)) >= uint64(maskStart)+16 {
			info.masks[3] = binary.LittleEndian.Uint32(data[maskStart+12 : maskStart+16])
			info.hasAlphaMask = info.masks[3] != 0
		}
	}

	if info.BitsPerPixel <= 8 {
		entrySize := uint64(4)
		if info.HeaderSize == dibCoreHeaderSize {
			entrySize = 3
		}
		count := uint64(1) << uint(info.BitsPerPixel)
		if info.colorsUsed != 0 {
			if info.colorsUsed > maxPaletteColors {
				return fmt.Errorf("%w: palette count %d exceeds %d", ErrInvalidBMP, info.colorsUsed, maxPaletteColors)
			}
			count = uint64(info.colorsUsed)
		}
		if headerEnd+count*entrySize > uint64(info.DataOffset) {
			return fmt.Errorf("%w: palette extends past pixel offset %d", ErrInvalidBMP, info.DataOffset)
		}
	}

	return nil
}

func canDecodeWithXImageBMP(info BMPInfo, data []byte) bool {
	if info.BitsPerPixel == 16 {
		return false
	}
	if info.HeaderSize != dibInfoHeaderSize && info.HeaderSize != dibV4HeaderSize && info.HeaderSize != dibV5HeaderSize {
		return false
	}

	expectedPaletteEntries := uint64(0)
	if info.BitsPerPixel <= 8 {
		if info.colorsUsed == 0 {
			expectedPaletteEntries = uint64(1) << uint(info.BitsPerPixel)
		} else {
			expectedPaletteEntries = uint64(info.colorsUsed)
		}
	} else if info.colorsUsed != 0 {
		expectedPaletteEntries = uint64(info.colorsUsed)
	}
	expectedOffset := uint64(bmpFileHeaderSize) + uint64(info.HeaderSize) + expectedPaletteEntries*4
	if uint64(info.DataOffset) != expectedOffset {
		return false
	}

	switch info.Compression {
	case bmpCompressionRGB:
		return true
	case bmpCompressionBitfields:
		if info.HeaderSize != dibV4HeaderSize && info.HeaderSize != dibV5HeaderSize {
			return false
		}
		// golang.org/x/image/bmp only accepts default V4/V5 BGRA bitfields (0x00FF0000, 0x0000FF00, 0x000000FF, 0xFF000000).
		return info.masks == [4]uint32{0x00FF0000, 0x0000FF00, 0x000000FF, 0xFF000000} &&
			uint64(len(data)) >= uint64(info.DataOffset)
	default:
		return false
	}
}

func decodeClassicFallbackBMP(data []byte, info BMPInfo) (image.Image, error) {
	palette, err := parsePalette(data, info)
	if err != nil {
		return nil, err
	}
	pixels := data[info.DataOffset:]

	switch info.Compression {
	case bmpCompressionRLE8:
		return decodeRLE(pixels, info, palette, false)
	case bmpCompressionRLE4:
		return decodeRLE(pixels, info, palette, true)
	case bmpCompressionRGB, bmpCompressionBitfields:
		return decodeUncompressedBMP(pixels, info, palette)
	default:
		return nil, fmt.Errorf("%w: unsupported compression %d", ErrUnsupportedBMP, info.Compression)
	}
}

func parsePalette(data []byte, info BMPInfo) (color.Palette, error) {
	if info.BitsPerPixel > 8 {
		return nil, nil
	}
	entrySize := 4
	paletteOffset := int(bmpFileHeaderSize) + int(info.HeaderSize)
	if info.HeaderSize == dibCoreHeaderSize {
		entrySize = 3
	} else if info.Compression == bmpCompressionBitfields && info.HeaderSize == dibInfoHeaderSize {
		paletteOffset += 12
	}

	numColors := 1 << info.BitsPerPixel
	if info.colorsUsed != 0 {
		numColors = int(info.colorsUsed)
	}

	need := paletteOffset + numColors*entrySize
	if need > int(info.DataOffset) || need > len(data) {
		return nil, fmt.Errorf("%w: truncated BMP palette", ErrInvalidBMP)
	}

	pal := make(color.Palette, numColors)
	for i := range numColors {
		off := paletteOffset + i*entrySize
		pal[i] = color.RGBA{
			B: data[off],
			G: data[off+1],
			R: data[off+2],
			A: 0xFF,
		}
	}
	return pal, nil
}

func decodeUncompressedBMP(pixels []byte, info BMPInfo, palette color.Palette) (image.Image, error) {
	rowStride := ((int64(info.Width)*int64(info.BitsPerPixel) + 31) / 32) * 4
	needBytes := rowStride * int64(info.Height)
	if int64(len(pixels)) < needBytes {
		return nil, fmt.Errorf("%w: truncated pixel data (need %d bytes, have %d)", ErrInvalidBMP, needBytes, len(pixels))
	}

	if info.BitsPerPixel <= 8 {
		img := image.NewPaletted(image.Rect(0, 0, info.Width, info.Height), palette)
		for row := range info.Height {
			srcRow := pixels[int64(row)*rowStride : int64(row+1)*rowStride]
			dstY := dstRowIndex(row, info.Height, info.TopDown)
			decodeIndexedRow(srcRow, img.Pix[dstY*img.Stride:dstY*img.Stride+info.Width], info.Width, info.BitsPerPixel, len(palette))
		}
		return img, nil
	}

	rMask, gMask, bMask, aMask := resolvePixelMasks(info)
	if info.hasAlphaMask || (info.Compression == bmpCompressionBitfields && aMask != 0) {
		img := image.NewNRGBA(image.Rect(0, 0, info.Width, info.Height))
		for row := range info.Height {
			srcRow := pixels[int64(row)*rowStride : int64(row+1)*rowStride]
			dstY := dstRowIndex(row, info.Height, info.TopDown)
			decodeTrueColorRow(srcRow, img.Pix[dstY*img.Stride:dstY*img.Stride+info.Width*4], info.Width, info.BitsPerPixel, rMask, gMask, bMask, aMask)
		}
		return img, nil
	}

	img := image.NewRGBA(image.Rect(0, 0, info.Width, info.Height))
	for row := range info.Height {
		srcRow := pixels[int64(row)*rowStride : int64(row+1)*rowStride]
		dstY := dstRowIndex(row, info.Height, info.TopDown)
		decodeTrueColorRow(srcRow, img.Pix[dstY*img.Stride:dstY*img.Stride+info.Width*4], info.Width, info.BitsPerPixel, rMask, gMask, bMask, 0)
	}
	return img, nil
}

func dstRowIndex(row, height int, topDown bool) int {
	if topDown {
		return row
	}
	return height - 1 - row
}

func decodeIndexedRow(src, dst []byte, width, bpp, palLen int) {
	switch bpp {
	case 8:
		for x := range width {
			idx := int(src[x])
			if idx < palLen {
				dst[x] = byte(idx)
			}
		}
	case 4:
		for x := range width {
			b := src[x/2]
			var idx int
			if x%2 == 0 {
				idx = int(b >> 4)
			} else {
				idx = int(b & 0x0F)
			}
			if idx < palLen {
				dst[x] = byte(idx)
			}
		}
	case 2:
		for x := range width {
			b := src[x/4]
			shift := uint(6 - (x%4)*2)
			idx := int((b >> shift) & 0x03)
			if idx < palLen {
				dst[x] = byte(idx)
			}
		}
	case 1:
		for x := range width {
			b := src[x/8]
			idx := int((b >> uint(7-(x%8))) & 0x01)
			if idx < palLen {
				dst[x] = byte(idx)
			}
		}
	}
}

func resolvePixelMasks(info BMPInfo) (rMask, gMask, bMask, aMask uint32) {
	if info.Compression == bmpCompressionBitfields {
		return info.masks[0], info.masks[1], info.masks[2], info.masks[3]
	}
	switch info.BitsPerPixel {
	case 16:
		return 0x7C00, 0x03E0, 0x001F, 0
	default: // 24bpp & uncompressed 32bpp ignore alpha byte per BI_RGB
		return 0x00FF0000, 0x0000FF00, 0x000000FF, 0
	}
}

func decodeTrueColorRow(src, dst []byte, width, bpp int, rMask, gMask, bMask, aMask uint32) {
	switch bpp {
	case 24:
		for x := range width {
			s := x * 3
			d := x * 4
			dst[d] = src[s+2]
			dst[d+1] = src[s+1]
			dst[d+2] = src[s]
			dst[d+3] = 0xFF
		}
	case 16:
		for x := range width {
			v := uint32(binary.LittleEndian.Uint16(src[x*2 : x*2+2]))
			d := x * 4
			dst[d] = extractMaskedChannel(v, rMask)
			dst[d+1] = extractMaskedChannel(v, gMask)
			dst[d+2] = extractMaskedChannel(v, bMask)
			if aMask != 0 {
				dst[d+3] = extractMaskedChannel(v, aMask)
			} else {
				dst[d+3] = 0xFF
			}
		}
	case 32:
		for x := range width {
			v := binary.LittleEndian.Uint32(src[x*4 : x*4+4])
			d := x * 4
			dst[d] = extractMaskedChannel(v, rMask)
			dst[d+1] = extractMaskedChannel(v, gMask)
			dst[d+2] = extractMaskedChannel(v, bMask)
			if aMask != 0 {
				dst[d+3] = extractMaskedChannel(v, aMask)
			} else {
				dst[d+3] = 0xFF
			}
		}
	}
}

func extractMaskedChannel(val, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	v := val & mask
	for (mask & 1) == 0 {
		mask >>= 1
		v >>= 1
	}
	bits := 0
	for (mask >> uint(bits)) != 0 {
		bits++
	}
	if bits == 8 {
		return uint8(v)
	}
	if bits > 8 {
		return uint8(v >> uint(bits-8))
	}
	// Scale k-bit channel (<8 bits) proportionally across [0..255].
	maxVal := (1 << uint(bits)) - 1
	return uint8((int(v)*255 + maxVal/2) / maxVal)
}

func decodeRLE(pixels []byte, info BMPInfo, palette color.Palette, isRLE4 bool) (image.Image, error) {
	img := image.NewPaletted(image.Rect(0, 0, info.Width, info.Height), palette)
	palLen := len(palette)
	setPixel := func(x, y int, idx byte) {
		if x < 0 || x >= info.Width || y < 0 || y >= info.Height || int(idx) >= palLen {
			return
		}
		dstY := info.Height - 1 - y
		img.Pix[dstY*img.Stride+x] = idx
	}

	x, y := 0, 0
	pos := 0
	for pos+1 < len(pixels) {
		count := int(pixels[pos])
		second := pixels[pos+1]
		pos += 2

		if count == 0 {
			switch second {
			case 0: // End of line
				x = 0
				y++
			case 1: // End of bitmap
				return img, nil
			case 2: // Delta offset
				if pos+1 >= len(pixels) {
					return nil, fmt.Errorf("%w: truncated RLE delta", ErrInvalidBMP)
				}
				x += int(pixels[pos])
				y += int(pixels[pos+1])
				pos += 2
			default: // Absolute literal run
				litCount := int(second)
				byteCount := litCount
				if isRLE4 {
					byteCount = (litCount + 1) / 2
				}
				if pos+byteCount > len(pixels) {
					return nil, fmt.Errorf("%w: truncated RLE absolute run", ErrInvalidBMP)
				}
				for i := range litCount {
					var idx byte
					if isRLE4 {
						b := pixels[pos+i/2]
						if i%2 == 0 {
							idx = b >> 4
						} else {
							idx = b & 0x0F
						}
					} else {
						idx = pixels[pos+i]
					}
					setPixel(x, y, idx)
					x++
				}
				pos += byteCount
				if byteCount%2 == 1 {
					if pos < len(pixels) {
						pos++
					}
				}
			}
			continue
		}

		for i := range count {
			idx := second
			if isRLE4 {
				if i%2 == 0 {
					idx = second >> 4
				} else {
					idx = second & 0x0F
				}
			}
			setPixel(x, y, idx)
			x++
		}
	}

	return img, nil
}
