// Package media classifies image and video files by extension and scans
// folders into an ordered playlist. It has no UI dependency, so it can be
// tested and vetted without the NSGo backend.
package media

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Kind says whether a file is a picture or a movie.
type Kind int

const (
	KindOther Kind = iota
	KindImage
	KindVideo
)

// ImageExts are the picture extensions nshview offers. On Windows these
// decode through WIC (the system imaging codecs) with the NSGo imagedecode
// fallback for SVG/KTX2/animated formats WIC does not play.
var ImageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".bmp": true, ".dib": true, ".tif": true, ".tiff": true, ".ico": true,
	".cur": true, ".avif": true, ".heic": true, ".heif": true, ".jxl": true,
	".svg": true, ".svgz": true, ".apng": true, ".jfif": true, ".pnm": true,
	".pgm": true, ".ppm": true, ".pbm": true, ".qoi": true, ".hdr": true,
	".exr": true, ".dds": true, ".tga": true, ".pcx": true, ".xbm": true,
	".xpm": true, ".ktx2": true, ".jp2": true, ".j2k": true, ".wbmp": true,
}

// VideoExts are the movie extensions nshview offers. Playback goes through
// the platform player (Media Foundation on Windows); containers the system
// cannot decode report an error in the viewer instead of failing silently.
var VideoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mov": true, ".mkv": true, ".webm": true,
	".avi": true, ".wmv": true, ".asf": true, ".mpg": true, ".mpeg": true,
	".mpe": true, ".mpv": true, ".3gp": true, ".3g2": true, ".3gpp": true,
	".ts": true, ".m2ts": true, ".mts": true, ".m2t": true, ".flv": true,
	".f4v": true, ".rmvb": true, ".rm": true, ".vob": true, ".ogv": true,
	".m3u8": true,
}

// ExtOf returns the lower-cased extension of path, with the dot.
func ExtOf(path string) string {
	return strings.ToLower(filepath.Ext(path))
}

// Classify reports the kind of the file at path by its extension.
func Classify(path string) Kind {
	ext := ExtOf(path)
	switch {
	case ImageExts[ext]:
		return KindImage
	case VideoExts[ext]:
		return KindVideo
	default:
		return KindOther
	}
}

// IsMedia reports whether path names a supported picture or movie.
func IsMedia(path string) bool { return Classify(path) != KindOther }

// IsImage reports whether path names a picture.
func IsImage(path string) bool { return Classify(path) == KindImage }

// IsVideo reports whether path names a movie.
func IsVideo(path string) bool { return Classify(path) == KindVideo }

// Item is one file in a playlist.
type Item struct {
	Path string
	Kind Kind
	Size int64
}

// Name is the file's base name.
func (it Item) Name() string { return filepath.Base(it.Path) }

// Ext is the file's lower-cased extension with the dot.
func (it Item) Ext() string { return ExtOf(it.Path) }

// Dir is the folder holding the file.
func (it Item) Dir() string { return filepath.Dir(it.Path) }

// ScanDir lists the media files directly in dir (not recursive), ordered
// by natural name (img2 before img10), with same-kind neighbours kept
// together by that order. It returns nil when dir cannot be read.
func ScanDir(dir string) []Item {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var items []Item
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		kind := Classify(e.Name())
		if kind == KindOther {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, Item{Path: filepath.Join(dir, e.Name()), Kind: kind, Size: info.Size()})
	}
	sort.Slice(items, func(i, j int) bool {
		return NaturalLess(items[i].Name(), items[j].Name())
	})
	return items
}

// ScanAround lists dir like ScanDir and returns the index of path in it,
// or -1 when path is not a media file in dir.
func ScanAround(path string) ([]Item, int) {
	items := ScanDir(filepath.Dir(path))
	for i, it := range items {
		if samePath(it.Path, path) {
			return items, i
		}
	}
	return items, -1
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 == nil && err2 == nil {
		return filepath.Clean(aa) == filepath.Clean(bb)
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// NaturalLess reports whether a sorts before b in natural order: runs of
// digits compare by value, everything else by lower-cased runes.
func NaturalLess(a, b string) bool {
	ar, br := []rune(a), []rune(b)
	ia, ib := 0, 0
	for ia < len(ar) && ib < len(br) {
		ca, cb := ar[ia], br[ib]
		if isDigit(ca) && isDigit(cb) {
			ja, jb := ia, ib
			for ja < len(ar) && isDigit(ar[ja]) {
				ja++
			}
			for jb < len(br) && isDigit(br[jb]) {
				jb++
			}
			na := trimZeros(ar[ia:ja])
			nb := trimZeros(br[ib:jb])
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if c := compareRunes(na, nb); c != 0 {
				return c < 0
			}
			// Same numeric value: fewer leading zeros first.
			if (ja - ia) != (jb - ib) {
				return (ja - ia) < (jb - ib)
			}
			ia, ib = ja, jb
			continue
		}
		la, lb := lowerRune(ca), lowerRune(cb)
		if la != lb {
			return la < lb
		}
		ia++
		ib++
	}
	if ia < len(ar) {
		return false
	}
	if ib < len(br) {
		return true
	}
	return a < b
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func lowerRune(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

func trimZeros(rs []rune) []rune {
	i := 0
	for i < len(rs)-1 && rs[i] == '0' {
		i++
	}
	return rs[i:]
}

func compareRunes(a, b []rune) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	default:
		return 0
	}
}

// FormatSize renders a byte count for the status bar.
func FormatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return itoa(n) + " B"
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return trimFloat(float64(n)/float64(div)) + " " + string("KMGTPE"[exp]) + "B"
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func trimFloat(f float64) string {
	s := itoa(int64(f))
	frac := int64((f - float64(int64(f))) * 10)
	if frac != 0 {
		return s + "." + itoa(frac)
	}
	return s
}
