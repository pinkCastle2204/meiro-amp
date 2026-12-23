package winamp

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

type zipSpecEntry struct {
	name   string
	data   []byte
	method uint16
	isDir  bool
}

func buildZipBytes(t testing.TB, entries []zipSpecEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		if e.isDir {
			hdr := &zip.FileHeader{Name: e.name}
			hdr.SetMode(os.ModeDir | 0o755)
			if _, err := zw.CreateHeader(hdr); err != nil {
				t.Fatalf("create dir header %q: %v", e.name, err)
			}
			continue
		}
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: e.method,
		}
		if hdr.Method == 0 {
			hdr.Method = zip.Deflate
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create entry %q: %v", e.name, err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatalf("write entry %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	return buf.Bytes()
}

func TestOpenArchiveWrapperAndCaseInsensitivityProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		useWrapper := rapid.Bool().Draw(rt, "useWrapper")
		useBackslash := rapid.Bool().Draw(rt, "useBackslash")
		includeMacOSJunk := rapid.Bool().Draw(rt, "macOSJunk")

		wrapper := ""
		if useWrapper {
			wrapper = rapid.StringMatching(`[A-Za-z0-9_-]{3,12}`).Draw(rt, "wrapper")
		}

		names := []string{"main.bmp", "cbuttons.bmp", "pledit.txt"}
		payloads := make(map[string][]byte, len(names))
		var entries []zipSpecEntry

		if includeMacOSJunk {
			entries = append(entries,
				zipSpecEntry{name: "__MACOSX/", isDir: true},
				zipSpecEntry{name: "__MACOSX/._main.bmp", data: []byte("appledouble")},
			)
		}

		sep := "/"
		if useBackslash {
			sep = `\`
		}

		for _, name := range names {
			data := rapid.SliceOfN(rapid.Byte(), 4, 64).Draw(rt, "payload_"+name)
			payloads[name] = data

			cased := randomCase(rt, name)
			rawPath := cased
			if wrapper != "" {
				rawPath = randomCase(rt, wrapper) + sep + cased
			}
			entries = append(entries, zipSpecEntry{name: rawPath, data: data})
		}

		raw := buildZipBytes(t, entries)
		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			rt.Fatalf("OpenArchiveReader failed: %v", err)
		}
		defer func() { _ = a.Close() }()

		if (wrapper == "") != (a.WrapperPrefix() == "") {
			rt.Fatalf("wrapper mismatch: expected non-empty=%v, got %q", wrapper != "", a.WrapperPrefix())
		}
		if len(a.Entries()) != len(names) {
			rt.Fatalf("expected %d entries, got %d (%+v)", len(names), len(a.Entries()), a.Entries())
		}

		for _, name := range names {
			got, err := a.ReadEntry(strings.ToUpper(name))
			if err != nil {
				rt.Fatalf("ReadEntry(%q): %v", name, err)
			}
			if !bytes.Equal(got, payloads[name]) {
				rt.Fatalf("payload mismatch for %q", name)
			}
		}
	})
}

func randomCase(rt *rapid.T, s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' && rapid.Bool().Draw(rt, fmt.Sprintf("upper_%d", i)) {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}

func TestOpenArchiveRejectsUnsafePathsProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		base := rapid.StringMatching(`[a-z0-9_]{1,8}\.bmp`).Draw(rt, "base")
		pattern := rapid.SampledFrom([]string{
			"../" + base,
			`..\` + base,
			"sub/../../" + base,
			"./" + base,
			"sub/./" + base,
			"/" + base,
			`\` + base,
			`\\server\share\` + base,
			`C:\` + base,
			`C:` + base,
			"sub//" + base,
			"bad\x00" + base,
			"bad\n" + base,
			string([]byte{0xff, 0xfe}) + base,
		}).Draw(rt, "unsafePath")

		raw := buildZipBytes(t, []zipSpecEntry{
			{name: pattern, data: []byte("x")},
		})
		_, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if !errors.Is(err, ErrUnsafePath) {
			rt.Fatalf("unsafe path %q: got err=%v, want %v", pattern, err, ErrUnsafePath)
		}
	})
}

func TestOpenArchiveSecurityLimitsAndErrors(t *testing.T) {
	t.Run("not a zip", func(t *testing.T) {
		garbage := []byte("this is not a wsz zip archive")
		_, err := OpenArchiveReader(bytes.NewReader(garbage), int64(len(garbage)))
		if !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("got %v, want %v", err, ErrInvalidArchive)
		}
	})

	t.Run("archive byte cap", func(t *testing.T) {
		raw := buildZipBytes(t, []zipSpecEntry{{name: "main.bmp", data: bytes.Repeat([]byte("A"), 256)}})
		_, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)), WithLimits(Limits{MaxArchiveBytes: int64(len(raw) - 1)}))
		if !errors.Is(err, ErrArchiveTooLarge) {
			t.Fatalf("got %v, want %v", err, ErrArchiveTooLarge)
		}
	})

	t.Run("entry count cap", func(t *testing.T) {
		entries := []zipSpecEntry{
			{name: "a.txt", data: []byte("1")},
			{name: "b.txt", data: []byte("2")},
			{name: "c.txt", data: []byte("3")},
		}
		raw := buildZipBytes(t, entries)
		_, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)), WithLimits(Limits{MaxEntries: 2}))
		if !errors.Is(err, ErrTooManyEntries) {
			t.Fatalf("got %v, want %v", err, ErrTooManyEntries)
		}
	})

	t.Run("declared entry size cap", func(t *testing.T) {
		raw := buildZipBytes(t, []zipSpecEntry{{name: "main.bmp", data: bytes.Repeat([]byte("Z"), 2048)}})
		_, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)), WithLimits(Limits{MaxEntryBytes: 1024}))
		if !errors.Is(err, ErrEntryTooLarge) {
			t.Fatalf("got %v, want %v", err, ErrEntryTooLarge)
		}
	})

	t.Run("declared total uncompressed cap", func(t *testing.T) {
		raw := buildZipBytes(t, []zipSpecEntry{
			{name: "a.bmp", data: bytes.Repeat([]byte("A"), 600)},
			{name: "b.bmp", data: bytes.Repeat([]byte("B"), 600)},
		})
		_, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)), WithLimits(Limits{
			MaxEntryBytes:             1000,
			MaxTotalUncompressedBytes: 1000,
		}))
		if !errors.Is(err, ErrArchiveTooLarge) {
			t.Fatalf("got %v, want %v", err, ErrArchiveTooLarge)
		}
	})

	t.Run("lying zip header decompression bomb", func(t *testing.T) {
		// Create a valid raw deflate stream inflating to 4 MiB, but declare only
		// 16 bytes in both the local header and central directory. Go's zip reader
		// plus our LimitReader must reject it cleanly without returning 4 MiB.
		bomb := bytes.Repeat([]byte{0x41}, 4<<20)
		raw := buildForgedSizeZip(t, "main.bmp", bomb, 16)

		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)), WithLimits(Limits{
			MaxEntryBytes:             4096,
			MaxTotalUncompressedBytes: 1 << 20,
			MaxDecompressedReadBytes:  1 << 20,
		}))
		if err != nil {
			t.Fatalf("OpenArchiveReader unexpected error on forged metadata: %v", err)
		}
		defer func() { _ = a.Close() }()

		data, err := a.ReadEntry("main.bmp")
		if !errors.Is(err, ErrInvalidArchive) && !errors.Is(err, ErrEntryTooLarge) {
			t.Fatalf("expected forged bomb rejection (ErrInvalidArchive or ErrEntryTooLarge), got err=%v len=%d", err, len(data))
		}
	})

	t.Run("cumulative read budget enforced", func(t *testing.T) {
		raw := buildZipBytes(t, []zipSpecEntry{
			{name: "a.bmp", data: bytes.Repeat([]byte("A"), 600)},
			{name: "b.bmp", data: bytes.Repeat([]byte("B"), 600)},
		})
		a, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)), WithLimits(Limits{
			MaxEntryBytes:             1000,
			MaxTotalUncompressedBytes: 2000,
			MaxDecompressedReadBytes:  1000,
		}))
		if err != nil {
			t.Fatalf("OpenArchiveReader: %v", err)
		}
		defer func() { _ = a.Close() }()

		if _, err := a.ReadEntry("a.bmp"); err != nil {
			t.Fatalf("first read failed: %v", err)
		}
		if _, err := a.ReadEntry("b.bmp"); !errors.Is(err, ErrArchiveTooLarge) {
			t.Fatalf("second read exceeding budget: got %v, want %v", err, ErrArchiveTooLarge)
		}
	})

	t.Run("duplicate normalized entries rejected", func(t *testing.T) {
		raw := buildZipBytes(t, []zipSpecEntry{
			{name: "main.bmp", data: []byte("one")},
			{name: "MAIN.BMP", data: []byte("two")},
		})
		_, err := OpenArchiveReader(bytes.NewReader(raw), int64(len(raw)))
		if !errors.Is(err, ErrDuplicateEntry) {
			t.Fatalf("got %v, want %v", err, ErrDuplicateEntry)
		}
	})

	t.Run("symlink entry rejected", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		hdr := &zip.FileHeader{Name: "main.bmp"}
		hdr.SetMode(os.ModeSymlink | 0o777)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("/etc/passwd")); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}

		_, err = OpenArchiveReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("got %v, want %v", err, ErrUnsafePath)
		}
	})
}

func TestOpenArchiveNoDiskExtractionOrFDLeak(t *testing.T) {
	dir := t.TempDir()
	validPath := filepath.Join(dir, "valid.wsz")
	invalidPath := filepath.Join(dir, "invalid.wsz")

	validZip := buildZipBytes(t, []zipSpecEntry{
		{name: "main.bmp", data: makeStandard24BPPBMP(t, 16, 16, false)},
		{name: "pledit.txt", data: []byte("[Text]\r\nNormal=#00FF00\r\n")},
	})
	if err := os.WriteFile(validPath, validZip, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invalidPath, []byte("corrupt non-zip payload"), 0o600); err != nil {
		t.Fatal(err)
	}

	beforeFDs := countOpenFDs(t)
	for range 40 {
		a, err := OpenArchive(validPath)
		if err != nil {
			t.Fatalf("OpenArchive valid failed: %v", err)
		}
		if _, err := a.ReadEntry("main.bmp"); err != nil {
			t.Fatalf("ReadEntry failed: %v", err)
		}
		if err := a.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		if _, err := OpenArchive(invalidPath); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("expected invalid archive error, got %v", err)
		}
	}
	afterFDs := countOpenFDs(t)
	if beforeFDs >= 0 && afterFDs > beforeFDs {
		t.Fatalf("file descriptor leak suspected: before=%d after=%d", beforeFDs, afterFDs)
	}

	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, de := range dirEntries {
		names = append(names, de.Name())
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"invalid.wsz", "valid.wsz"}) {
		t.Fatalf("unexpected files written to directory: %v", names)
	}
}

func countOpenFDs(t *testing.T) int {
	t.Helper()
	if runtime.GOOS != "linux" {
		return -1
	}
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

func buildForgedSizeZip(t *testing.T, name string, payload []byte, forgedUncompSize uint32) []byte {
	t.Helper()
	var comp bytes.Buffer
	fw, err := flate.NewWriter(&comp, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		t.Fatal(err)
	}

	compBytes := comp.Bytes()
	crc := crc32.ChecksumIEEE(payload)

	var out bytes.Buffer
	// Local file header (PK\x03\x04)
	var lfh [30]byte
	binary.LittleEndian.PutUint32(lfh[0:4], 0x04034b50)
	binary.LittleEndian.PutUint16(lfh[4:6], 20)
	binary.LittleEndian.PutUint16(lfh[8:10], zip.Deflate)
	binary.LittleEndian.PutUint32(lfh[14:18], crc)
	binary.LittleEndian.PutUint32(lfh[18:22], uint32(comp.Len()))
	binary.LittleEndian.PutUint32(lfh[22:26], forgedUncompSize)
	binary.LittleEndian.PutUint16(lfh[26:28], uint16(len(name)))
	out.Write(lfh[:])
	out.WriteString(name)
	out.Write(compBytes)

	cdOffset := uint32(out.Len())
	// Central directory header (PK\x01\x02)
	var cdh [46]byte
	binary.LittleEndian.PutUint32(cdh[0:4], 0x02014b50)
	binary.LittleEndian.PutUint16(cdh[4:6], 20)
	binary.LittleEndian.PutUint16(cdh[6:8], 20)
	binary.LittleEndian.PutUint16(cdh[10:12], zip.Deflate)
	binary.LittleEndian.PutUint32(cdh[16:20], crc)
	binary.LittleEndian.PutUint32(cdh[20:24], uint32(comp.Len()))
	binary.LittleEndian.PutUint32(cdh[24:28], forgedUncompSize)
	binary.LittleEndian.PutUint16(cdh[28:30], uint16(len(name)))
	out.Write(cdh[:])
	out.WriteString(name)

	cdSize := uint32(out.Len()) - cdOffset
	// End of central directory record (PK\x05\x06)
	var eocd [22]byte
	binary.LittleEndian.PutUint32(eocd[0:4], 0x06054b50)
	binary.LittleEndian.PutUint16(eocd[8:10], 1)
	binary.LittleEndian.PutUint16(eocd[10:12], 1)
	binary.LittleEndian.PutUint32(eocd[12:16], cdSize)
	binary.LittleEndian.PutUint32(eocd[16:20], cdOffset)
	out.Write(eocd[:])
	return out.Bytes()
}
