package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := map[string]Kind{
		"a.PNG":     KindImage,
		"photo.jpg": KindImage,
		"clip.mkv":  KindVideo,
		"movie.MP4": KindVideo,
		"notes.txt": KindOther,
		"noext":     KindOther,
	}
	for path, want := range cases {
		if got := Classify(path); got != want {
			t.Errorf("Classify(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestNaturalLess(t *testing.T) {
	if !NaturalLess("img2.png", "img10.png") {
		t.Error("img2 should sort before img10")
	}
	if NaturalLess("img10.png", "img2.png") {
		t.Error("img10 should not sort before img2")
	}
	if !NaturalLess("A1.jpg", "a2.jpg") {
		t.Error("case-insensitive natural order")
	}
}

func TestScanDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b10.jpg", "b2.png", "clip.mp4", "skip.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items := ScanDir(dir)
	if len(items) != 3 {
		t.Fatalf("ScanDir = %d items, want 3: %v", len(items), items)
	}
	if items[0].Name() != "b2.png" || items[1].Name() != "b10.jpg" || items[2].Name() != "clip.mp4" {
		t.Errorf("order = %v", []string{items[0].Name(), items[1].Name(), items[2].Name()})
	}
}

func TestFormatSize(t *testing.T) {
	if got := FormatSize(512); got != "512 B" {
		t.Errorf("FormatSize(512) = %q", got)
	}
	if got := FormatSize(1536); got != "1.5 KB" {
		t.Errorf("FormatSize(1536) = %q", got)
	}
}
