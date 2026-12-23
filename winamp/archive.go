package winamp

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Option configures Archive opening behavior.
type Option func(*openConfig)

type openConfig struct {
	limits Limits
}

// WithLimits overrides default security and resource limits when opening an archive.
func WithLimits(limits Limits) Option {
	return func(c *openConfig) {
		c.limits = limits
	}
}

// EntryInfo describes a validated entry inside a .wsz archive.
type EntryInfo struct {
	Path             string // normalized forward-slash relative path after optional wrapper unwrapping
	RawName          string // original archive entry name
	CompressedSize   int64
	UncompressedSize int64
}

type archiveEntry struct {
	info EntryInfo
	file *zip.File
}

// Archive provides bounded, lazy read access to entries inside a .wsz ZIP archive.
// Nothing is extracted to disk. Call Close when finished if opened from a path.
type Archive struct {
	closer        io.Closer
	limits        Limits
	wrapperPrefix string
	archiveSize   int64
	totalComp     int64
	totalUncomp   int64
	rawEntryCount int
	ordered       []EntryInfo
	byLowerPath   map[string]*archiveEntry

	mu               sync.Mutex
	decompressedRead int64
	closed           bool
}

// OpenArchive opens a .wsz archive from disk, validates its ZIP structure, paths,
// and resource bounds, and returns a lazy reader without extracting files.
// On failure, any opened file handle is closed before returning.
func OpenArchive(filePath string, opts ...Option) (*Archive, error) {
	cfg := openConfig{limits: DefaultLimits()}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	limits := cfg.limits.normalized()

	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidArchive, err)
	}

	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %w", ErrInvalidArchive, err)
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: archive path is not a regular file", ErrInvalidArchive)
	}
	if info.Size() > limits.MaxArchiveBytes {
		_ = f.Close()
		return nil, fmt.Errorf("%w: file size %d exceeds limit %d", ErrArchiveTooLarge, info.Size(), limits.MaxArchiveBytes)
	}

	a, err := openArchiveReader(f, info.Size(), f, limits)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return a, nil
}

// OpenArchiveReader validates and indexes a .wsz archive backed by r.
func OpenArchiveReader(r io.ReaderAt, size int64, opts ...Option) (*Archive, error) {
	cfg := openConfig{limits: DefaultLimits()}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	limits := cfg.limits.normalized()
	return openArchiveReader(r, size, nil, limits)
}

func openArchiveReader(r io.ReaderAt, size int64, closer io.Closer, limits Limits) (*Archive, error) {
	if r == nil || size <= 0 {
		return nil, fmt.Errorf("%w: empty archive", ErrInvalidArchive)
	}
	if size > limits.MaxArchiveBytes {
		return nil, fmt.Errorf("%w: archive size %d exceeds limit %d", ErrArchiveTooLarge, size, limits.MaxArchiveBytes)
	}

	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidArchive, err)
	}
	if len(zr.File) > limits.MaxEntries {
		return nil, fmt.Errorf("%w: %d entries exceeds limit %d", ErrTooManyEntries, len(zr.File), limits.MaxEntries)
	}

	type rawCandidate struct {
		file *zip.File
		path string
		comp int64
		size int64
	}

	candidates := make([]rawCandidate, 0, len(zr.File))
	var totalComp, totalUncomp uint64

	for _, f := range zr.File {
		isDir := f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") || strings.HasSuffix(f.Name, `\`)
		clean, err := sanitizeEntryPath(f.Name, isDir)
		if err != nil {
			return nil, err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: symlink entry %q is disallowed", ErrUnsafePath, f.Name)
		}
		if isDir {
			if f.UncompressedSize64 != 0 {
				return nil, fmt.Errorf("%w: directory entry %q has non-zero payload (%d)", ErrInvalidArchive, f.Name, f.UncompressedSize64)
			}
			continue
		}
		if f.UncompressedSize64 > uint64(limits.MaxEntryBytes) {
			return nil, fmt.Errorf("%w: %q declared size %d exceeds limit %d", ErrEntryTooLarge, f.Name, f.UncompressedSize64, limits.MaxEntryBytes)
		}
		if f.UncompressedSize64 > uint64(limits.MaxTotalUncompressedBytes)-totalUncomp {
			return nil, fmt.Errorf("%w: declared uncompressed total exceeds limit %d", ErrArchiveTooLarge, limits.MaxTotalUncompressedBytes)
		}
		totalUncomp += f.UncompressedSize64
		totalComp += f.CompressedSize64

		// Skip macOS AppleDouble resource fork entries after enforcing limits.
		if isIgnoredArchiveMetadata(clean) {
			continue
		}
		candidates = append(candidates, rawCandidate{
			file: f,
			path: clean,
			comp: clampUint64ToInt64(f.CompressedSize64),
			size: int64(f.UncompressedSize64),
		})
	}

	wrapper := detectSingleWrapperDir(candidates, func(c rawCandidate) string { return c.path })

	a := &Archive{
		closer:        closer,
		limits:        limits,
		wrapperPrefix: wrapper,
		archiveSize:   size,
		totalComp:     clampUint64ToInt64(totalComp),
		totalUncomp:   clampUint64ToInt64(totalUncomp),
		rawEntryCount: len(zr.File),
		ordered:       make([]EntryInfo, 0, len(candidates)),
		byLowerPath:   make(map[string]*archiveEntry, len(candidates)),
	}

	for _, c := range candidates {
		rel := c.path
		if wrapper != "" {
			if slash := strings.IndexByte(rel, '/'); slash >= 0 {
				rel = rel[slash+1:]
			}
		}
		key := strings.ToLower(rel)
		if prev, exists := a.byLowerPath[key]; exists {
			return nil, fmt.Errorf("%w: %q conflicts with %q", ErrDuplicateEntry, c.file.Name, prev.info.RawName)
		}
		info := EntryInfo{
			Path:             rel,
			RawName:          c.file.Name,
			CompressedSize:   c.comp,
			UncompressedSize: c.size,
		}
		a.ordered = append(a.ordered, info)
		a.byLowerPath[key] = &archiveEntry{info: info, file: c.file}
	}

	slices.SortFunc(a.ordered, func(x, y EntryInfo) int {
		return strings.Compare(strings.ToLower(x.Path), strings.ToLower(y.Path))
	})

	return a, nil
}

// Close releases any underlying file handle opened by OpenArchive.
func (a *Archive) Close() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	closer := a.closer
	a.closer = nil
	a.mu.Unlock()

	if closer != nil {
		return closer.Close()
	}
	return nil
}

// Limits returns the effective resource bounds enforced by this Archive.
func (a *Archive) Limits() Limits {
	if a == nil {
		return DefaultLimits()
	}
	return a.limits
}

// WrapperPrefix returns the shared top-level folder stripped during normalization, if any.
func (a *Archive) WrapperPrefix() string {
	if a == nil {
		return ""
	}
	return a.wrapperPrefix
}

// ArchiveSize returns the byte size of the backing .wsz ZIP archive.
func (a *Archive) ArchiveSize() int64 {
	if a == nil {
		return 0
	}
	return a.archiveSize
}

// TotalUncompressedSize returns the declared sum of uncompressed entry sizes in bytes.
func (a *Archive) TotalUncompressedSize() int64 {
	if a == nil {
		return 0
	}
	return a.totalUncomp
}

// RawEntryCount returns the total number of ZIP entries seen in the central directory.
func (a *Archive) RawEntryCount() int {
	if a == nil {
		return 0
	}
	return a.rawEntryCount
}

// Entries returns metadata for all usable entries, sorted case-insensitively by path.
func (a *Archive) Entries() []EntryInfo {
	if a == nil {
		return nil
	}
	out := make([]EntryInfo, len(a.ordered))
	copy(out, a.ordered)
	return out
}

// Lookup finds metadata for relPath case-insensitively after path normalization.
func (a *Archive) Lookup(relPath string) (EntryInfo, bool) {
	if a == nil {
		return EntryInfo{}, false
	}
	key, err := sanitizeLookupPath(relPath)
	if err != nil {
		return EntryInfo{}, false
	}
	entry, ok := a.byLowerPath[strings.ToLower(key)]
	if !ok {
		return EntryInfo{}, false
	}
	return entry.info, true
}

// ReadEntry decompresses and returns the bytes of relPath (case-insensitive lookup)
// while enforcing per-entry and cumulative archive read bounds.
func (a *Archive) ReadEntry(relPath string) ([]byte, error) {
	if a == nil {
		return nil, fmt.Errorf("%w: nil archive", ErrInvalidArchive)
	}
	key, err := sanitizeLookupPath(relPath)
	if err != nil {
		return nil, err
	}

	a.mu.Lock()
	closed := a.closed
	remainingBudget := a.limits.MaxDecompressedReadBytes - a.decompressedRead
	a.mu.Unlock()
	if closed {
		return nil, fmt.Errorf("%w: archive closed", ErrInvalidArchive)
	}
	if remainingBudget <= 0 {
		return nil, fmt.Errorf("%w: cumulative decompression budget (%d bytes) exhausted", ErrArchiveTooLarge, a.limits.MaxDecompressedReadBytes)
	}

	entry, ok := a.byLowerPath[strings.ToLower(key)]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrAssetNotFound, relPath)
	}

	rc, err := entry.file.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: open %q: %w", ErrInvalidArchive, entry.info.RawName, err)
	}
	defer func() { _ = rc.Close() }()

	capLimit := a.limits.MaxEntryBytes
	hitBudgetLimit := false
	if remainingBudget < capLimit {
		capLimit = remainingBudget
		hitBudgetLimit = true
	}

	data, err := io.ReadAll(io.LimitReader(rc, capLimit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read %q: %w", ErrInvalidArchive, entry.info.RawName, err)
	}
	if int64(len(data)) > capLimit {
		if hitBudgetLimit {
			return nil, fmt.Errorf("%w: cumulative decompression budget (%d bytes) exceeded reading %q", ErrArchiveTooLarge, a.limits.MaxDecompressedReadBytes, entry.info.RawName)
		}
		return nil, fmt.Errorf("%w: actual decompressed size of %q exceeds limit %d", ErrEntryTooLarge, entry.info.RawName, a.limits.MaxEntryBytes)
	}

	a.mu.Lock()
	a.decompressedRead += int64(len(data))
	a.mu.Unlock()

	return data, nil
}

func sanitizeLookupPath(raw string) (string, error) {
	if strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, `\`) {
		return "", fmt.Errorf("%w: directory lookup %q is invalid", ErrUnsafePath, raw)
	}
	return sanitizeEntryPath(raw, false)
}

func sanitizeEntryPath(raw string, allowTrailingSlash bool) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("%w: empty path", ErrUnsafePath)
	}
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: invalid UTF-8 in path %q", ErrUnsafePath, raw)
	}
	for i := range len(raw) {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return "", fmt.Errorf("%w: control character in path %q", ErrUnsafePath, raw)
		}
	}
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, `\`) {
		return "", fmt.Errorf("%w: absolute path %q", ErrUnsafePath, raw)
	}
	if len(raw) >= 2 && isASCIIAlpha(raw[0]) && raw[1] == ':' {
		return "", fmt.Errorf("%w: drive-prefixed path %q", ErrUnsafePath, raw)
	}

	trimmed := raw
	if allowTrailingSlash {
		trimmed = strings.TrimRight(trimmed, `/\`)
		if trimmed == "" {
			return "", fmt.Errorf("%w: root directory entry %q", ErrUnsafePath, raw)
		}
	}

	parts := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == '/' || r == '\\'
	})
	if len(parts) == 0 {
		return "", fmt.Errorf("%w: empty path %q", ErrUnsafePath, raw)
	}
	// Reject repeated/empty path separators like "foo//bar" or "foo\\bar".
	totalLen := len(parts) - 1
	for _, seg := range parts {
		totalLen += len(seg)
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: unsafe segment %q in %q", ErrUnsafePath, seg, raw)
		}
	}
	if totalLen != len(trimmed) {
		return "", fmt.Errorf("%w: redundant separator in %q", ErrUnsafePath, raw)
	}

	return strings.Join(parts, "/"), nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIgnoredArchiveMetadata(cleanPath string) bool {
	lower := strings.ToLower(cleanPath)
	if strings.HasPrefix(lower, "__macosx/") {
		return true
	}
	idx := strings.LastIndexByte(lower, '/')
	base := lower
	if idx >= 0 {
		base = lower[idx+1:]
	}
	return base == ".ds_store" || base == "thumbs.db"
}

func detectSingleWrapperDir[T any](items []T, pathOf func(T) string) string {
	var wrapper string
	for _, item := range items {
		p := pathOf(item)
		slash := strings.IndexByte(p, '/')
		if slash <= 0 {
			return ""
		}
		top := p[:slash]
		if wrapper == "" {
			wrapper = top
		} else if !strings.EqualFold(wrapper, top) {
			return ""
		}
	}
	return wrapper
}

func clampUint64ToInt64(v uint64) int64 {
	const maxInt64 = ^uint64(0) >> 1
	if v > maxInt64 {
		return int64(maxInt64)
	}
	return int64(v)
}
