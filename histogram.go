package main

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sync"

	xdraw "golang.org/x/image/draw"

	"github.com/nsgo-dev/nsgo/core"
)

// histSource decodes a downscaled copy of the current picture on a
// goroutine and holds its RGB histograms for the panel's canvas. Decoding
// is best-effort: formats Go cannot read simply show an empty panel (the
// picture itself still shows through NSGo's WIC/imagedecode path).
type histSource struct {
	viewer *viewer
	path   string

	mu    sync.Mutex
	done  bool
	rHist [256]int
	gHist [256]int
	bHist [256]int
	total int
	mean  [3]float64
}

func (s *histSource) ensure() {
	s.mu.Lock()
	if s.done {
		s.mu.Unlock()
		return
	}
	s.done = true
	s.mu.Unlock()
	go s.load()
}

func (s *histSource) load() {
	f, err := os.Open(s.path)
	if err != nil {
		return
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return
	}
	// Downscale to at most 256px on the long side: plenty for a histogram
	// and fast for huge photos.
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	const maxDim = 256
	if w > maxDim || h > maxDim {
		scale := float64(maxDim) / float64(max(w, h))
		nw, nh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.BiLinear.Scale(dst, dst.Rect, img, b, xdraw.Src, nil)
		img = dst
		b = img.Bounds()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path != s.viewer.currentPath() {
		return
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			s.rHist[uint8(r>>8)]++
			s.gHist[uint8(g>>8)]++
			s.bHist[uint8(bl>>8)]++
			s.total++
		}
	}
	if s.total > 0 {
		for i := range s.rHist {
			s.mean[0] += float64(s.rHist[i]) * float64(i)
			s.mean[1] += float64(s.gHist[i]) * float64(i)
			s.mean[2] += float64(s.bHist[i]) * float64(i)
		}
		for c := range s.mean {
			s.mean[c] /= float64(s.total)
		}
	}
}

func (v *viewer) currentPath() string {
	it, ok := v.current()
	if !ok {
		return ""
	}
	return it.Path
}

func (s *histSource) draw(d *core.Drawing, size core.Size) {
	s.ensure()
	w, h := float32(size.Width), float32(size.Height)
	if w <= 0 || h <= 0 {
		return
	}
	s.mu.Lock()
	maxv := 1
	for i := range s.rHist {
		if s.rHist[i] > maxv {
			maxv = s.rHist[i]
		}
		if s.gHist[i] > maxv {
			maxv = s.gHist[i]
		}
		if s.bHist[i] > maxv {
			maxv = s.bHist[i]
		}
	}
	bars := [3]struct {
		hist *[256]int
		col  core.Color
	}{
		{&s.rHist, core.RGBA(0xef4444, 0.75)},
		{&s.gHist, core.RGBA(0x22c55e, 0.75)},
		{&s.bHist, core.RGBA(0x3b82f6, 0.75)},
	}
	s.mu.Unlock()
	if maxv <= 1 {
		return
	}
	bw := w / 256
	for _, b := range bars {
		d.SetFillColor(b.col)
		d.BeginPath()
		for i, n := range b.hist {
			bh := float32(n) / float32(maxv) * h
			if bh < 0.5 {
				continue
			}
			x := float32(i) * bw
			d.Rect(x, h-bh, bw+0.5, bh)
		}
		d.Fill()
	}
	// Baseline.
	d.SetStrokeColor(core.RGBA(0xffffff, 0.25))
	d.SetLineWidth(1)
	d.BeginPath()
	d.MoveTo(0, h)
	d.LineTo(w, h)
	d.Stroke()
}

func (s *histSource) statsLine() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total == 0 {
		return "载入中…"
	}
	return fmt.Sprintf("R %d · G %d · B %d", int(s.mean[0]+0.5), int(s.mean[1]+0.5), int(s.mean[2]+0.5))
}
