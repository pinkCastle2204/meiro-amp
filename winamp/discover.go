package winamp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SkinListing describes a local .wsz archive candidate found by DiscoverSkins.
// Archives are validated on demand rather than keeping all decoded previews in RAM.
type SkinListing struct {
	Name string
	Path string
	Size int64
}

// DiscoverSkins finds valid-extension .wsz archives in dirs sorted by display name.
// Non-existent directories are ignored cleanly without error.
func DiscoverSkins(dirs ...string) []SkinListing {
	seen := make(map[string]struct{})
	var out []SkinListing

	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range entries {
			if de.IsDir() {
				continue
			}
			name := de.Name()
			if !strings.EqualFold(filepath.Ext(name), ".wsz") {
				continue
			}
			fullPath := filepath.Join(dir, name)
			absPath, err := filepath.Abs(fullPath)
			if err != nil {
				absPath = fullPath
			}
			if _, dup := seen[absPath]; dup {
				continue
			}
			seen[absPath] = struct{}{}
			info, err := de.Info()
			var size int64
			if err == nil {
				size = info.Size()
			}
			display := strings.TrimSuffix(name, filepath.Ext(name))
			out = append(out, SkinListing{
				Name: display,
				Path: absPath,
				Size: size,
			})
		}
	}

	slices.SortFunc(out, func(a, b SkinListing) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return out
}
