// Command nshview is a fast, good-looking image and video viewer for Windows:
// every common picture format (through WIC and the NSGo image decoders) and
// every common movie container (through Media Foundation), with a thumbnail
// strip, a live histogram, zoom/pan/rotate and keyboard navigation.
package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"nshview/internal/media"
)

func main() {
	nsgo.Run(App,
		nsgo.WindowSize(1280, 800),
		nsgo.Appearance(core.AppearanceDark),
		nsgo.WindowTitleBar(core.TitleBarDefault, 0),
	)
}

// viewer holds the playlist and what the window shows.
type viewer struct {
	app       *core.Scope
	items     *core.Signal[[]media.Item]
	index     *core.Signal[int]
	zoom      *core.Signal[float32] // 0 = fit
	panX      *core.Signal[float32]
	panY      *core.Signal[float32]
	rot       *core.Signal[int] // quarter turns, 0..3 clockwise
	showHist  *core.Signal[bool]
	imgSize   *core.Signal[core.Size]
	imgErr    *core.Signal[string]
	dragging  *core.Signal[bool]
	lastX     *core.Signal[float32]
	lastY     *core.Signal[float32]
	videoRef  *core.Ref
	videoInfo *core.Signal[string]
	videoErr  *core.Signal[string]
}

func (v *viewer) current() (media.Item, bool) {
	items, idx := v.items.Get(), v.index.Get()
	if idx < 0 || idx >= len(items) {
		return media.Item{}, false
	}
	return items[idx], true
}

func (v *viewer) resetView() {
	v.zoom.Set(0)
	v.panX.Set(0)
	v.panY.Set(0)
	v.rot.Set(0)
	v.imgErr.Set("")
	v.videoErr.Set("")
}

func (v *viewer) openPath(path string) {
	items, idx := media.ScanAround(path)
	if len(items) == 0 {
		if media.IsMedia(path) {
			v.items.Set([]media.Item{{Path: path, Kind: media.Classify(path)}})
			v.index.Set(0)
			v.resetView()
		}
		return
	}
	v.items.Set(items)
	if idx < 0 {
		idx = 0
		// The opened file may not be media (a dropped folder's first media
		// neighbour is what ScanAround lists); keep the requested file when
		// it is media by appending it in name order.
		if it := (media.Item{Path: path, Kind: media.Classify(path)}); it.Kind != media.KindOther {
			found := false
			for _, x := range items {
				if x.Path == path {
					found = true
				}
			}
			if !found {
				items = append(items, it)
				v.items.Set(items)
			}
		}
	}
	v.index.Set(idx)
	v.resetView()
}

func (v *viewer) openFiles(paths []string) {
	for _, p := range paths {
		if media.IsMedia(p) {
			v.openPath(p)
			return
		}
	}
	// A folder was dropped or passed: show its first media file.
	for _, p := range paths {
		if items := media.ScanDir(p); len(items) > 0 {
			v.items.Set(items)
			v.index.Set(0)
			v.resetView()
			return
		}
	}
}

func (v *viewer) next() {
	n := len(v.items.GetUntracked())
	i := v.index.GetUntracked()
	if n > 0 && i < n-1 {
		v.index.Set(i + 1)
		v.resetView()
	}
}

func (v *viewer) prev() {
	i := v.index.GetUntracked()
	if i > 0 {
		v.index.Set(i - 1)
		v.resetView()
	}
}

func (v *viewer) fitZoom() { v.zoom.Set(0); v.panX.Set(0); v.panY.Set(0) }

func (v *viewer) zoomIn() {
	z := v.zoom.GetUntracked()
	if z == 0 {
		z = 1.5
	} else {
		z *= 1.25
	}
	if z > 16 {
		z = 16
	}
	v.zoom.Set(z)
}

func (v *viewer) zoomOut() {
	z := v.zoom.GetUntracked()
	if z == 0 {
		z = 0.8
	} else {
		z /= 1.25
	}
	if z < 0.05 {
		z = 0.05
	}
	v.zoom.Set(z)
}

func (v *viewer) rotateCW()  { v.rot.Set((v.rot.GetUntracked() + 1) % 4) }
func (v *viewer) rotateCCW() { v.rot.Set((v.rot.GetUntracked() + 3) % 4) }

func (v *viewer) deleteCurrent(cx *core.Scope) {
	it, ok := v.current()
	if !ok {
		return
	}
	desktop.TrashFile(cx, it.Path, func(_ string, err error) {
		if err != nil {
			v.imgErr.Set("move to recycle bin failed: " + err.Error())
			return
		}
		items := v.items.GetUntracked()
		idx := v.index.GetUntracked()
		next := make([]media.Item, 0, len(items)-1)
		for i, x := range items {
			if i != idx {
				next = append(next, x)
			}
		}
		v.items.Set(next)
		if idx >= len(next) && idx > 0 {
			v.index.Set(idx - 1)
		}
		v.resetView()
	})
}

// App is the app function: it wires the menu, the shortcuts and the main
// window, which is the viewer itself.
func App(app *core.Scope) {
	v := &viewer{
		app:       app,
		items:     core.NewSignal(app, []media.Item{}),
		index:     core.NewSignal(app, 0),
		zoom:      core.NewSignal(app, float32(0)),
		panX:      core.NewSignal(app, float32(0)),
		panY:      core.NewSignal(app, float32(0)),
		rot:       core.NewSignal(app, 0),
		showHist:  core.NewSignal(app, true),
		imgSize:   core.NewSignal(app, core.Size{}),
		imgErr:    core.NewSignal(app, ""),
		dragging:  core.NewSignal(app, false),
		lastX:     core.NewSignal(app, float32(0)),
		lastY:     core.NewSignal(app, float32(0)),
		videoRef:  &core.Ref{},
		videoInfo: core.NewSignal(app, ""),
		videoErr:  core.NewSignal(app, ""),
	}
	desktop.OnOpenFiles(app, v.openFiles)
	app.Effect(func() { desktop.SetApplicationMenu(app, v.menu()) })
	nsgo.SetMainView(app, func(cx *core.Scope) core.Node { return v.root(cx) })
}

func (v *viewer) menu() []desktop.MenuItem {
	return []desktop.MenuItem{
		{Label: "File", Items: []desktop.MenuItem{
			{Label: "打开图片或视频…", Shortcut: "mod+o", OnSelect: func() { v.pickFiles() }},
			{Label: "打开文件夹…", Shortcut: "mod+shift+o", OnSelect: func() { v.pickDir() }},
			{Separator: true},
			{Label: "移到回收站", Shortcut: "delete", OnSelect: func() { v.deleteCurrent(v.app) }},
			{Separator: true},
			{Role: desktop.MenuQuit},
		}},
		{Label: "View", Items: []desktop.MenuItem{
			{Label: "适应窗口", Shortcut: "0", OnSelect: v.fitZoom},
			{Label: "100%", Shortcut: "1", OnSelect: func() { v.zoom.Set(1) }},
			{Label: "放大", Shortcut: "mod+=", OnSelect: v.zoomIn},
			{Label: "缩小", Shortcut: "mod+-", OnSelect: v.zoomOut},
			{Separator: true},
			{Label: "顺时针旋转", Shortcut: "r", OnSelect: v.rotateCW},
			{Label: "逆时针旋转", Shortcut: "shift+r", OnSelect: v.rotateCCW},
			{Separator: true},
			{Label: "直方图", Shortcut: "h", Checkable: true, Checked: v.showHist.GetUntracked(), OnSelect: func() { v.showHist.Set(!v.showHist.GetUntracked()) }},
			{Label: "全屏", Shortcut: "f", OnSelect: func() { desktop.ToggleFullScreen(v.app) }},
		}},
		{Label: "Navigate", Items: []desktop.MenuItem{
			{Label: "上一张", Shortcut: "left", OnSelect: v.prev},
			{Label: "下一张", Shortcut: "right", OnSelect: v.next},
		}},
	}
}

func (v *viewer) pickFiles() {
	v.app.PickFiles(core.PickFilesOptions{
		Multiple:  false,
		Types:     []string{"image/*", "video/*"},
		TypesName: "图片和视频",
		Title:     "打开图片或视频",
		Button:    "打开",
	}, func(files []core.File, err error) {
		if err != nil || len(files) == 0 {
			return
		}
		v.openPath(files[0].Path)
	})
}

func (v *viewer) pickDir() {
	v.app.PickDirectories(core.PickDirectoriesOptions{
		Title:  "打开文件夹",
		Button: "打开",
	}, func(dirs []core.Directory, err error) {
		if err != nil || len(dirs) == 0 {
			return
		}
		if items := media.ScanDir(dirs[0].Path); len(items) > 0 {
			v.items.Set(items)
			v.index.Set(0)
			v.resetView()
		}
	})
}

// root is the whole window: toolbar, stage, thumbnail strip, status bar.
func (v *viewer) root(cx *core.Scope) core.Node {
	v.bindKeys(cx)
	colors := ui.ColorsOf(cx)
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width: core.Pct(100), Height: core.Pct(100),
				Background: colors.Background(), Color: colors.Text(),
				Direction: core.Column,
			}
		},
		Children: []core.Node{
			v.toolbar(cx),
			core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row}, Children: []core.Node{
				v.stage(cx),
			}},
			v.thumbStrip(cx),
			v.statusBar(cx),
		},
	}
}

func (v *viewer) bindKeys(cx *core.Scope) {
	cx.OnKeyWith("right", core.KeyOptions{YieldsToMenu: true}, v.next)
	cx.OnKeyWith("left", core.KeyOptions{YieldsToMenu: true}, v.prev)
	cx.OnKeyWith("space", core.KeyOptions{YieldsToMenu: true}, v.next)
	cx.OnKeyWith("pagedown", core.KeyOptions{YieldsToMenu: true}, v.next)
	cx.OnKeyWith("pageup", core.KeyOptions{YieldsToMenu: true}, v.prev)
	cx.OnKeyWith("home", core.KeyOptions{YieldsToMenu: true}, func() {
		if len(v.items.GetUntracked()) > 0 {
			v.index.Set(0)
			v.resetView()
		}
	})
	cx.OnKeyWith("end", core.KeyOptions{YieldsToMenu: true}, func() {
		n := len(v.items.GetUntracked())
		if n > 0 {
			v.index.Set(n - 1)
			v.resetView()
		}
	})
	cx.OnKey("0", v.fitZoom)
	cx.OnKey("1", func() { v.zoom.Set(1) })
	cx.OnKey("r", v.rotateCW)
	cx.OnKeyWith("shift+r", core.KeyOptions{YieldsToMenu: true}, v.rotateCCW)
	cx.OnKey("f", func() { desktop.ToggleFullScreen(cx) })
	cx.OnKey("escape", func() { desktop.SetFullScreen(cx, false) })
	cx.OnKey("delete", func() { v.deleteCurrent(cx) })
	cx.OnKey("h", func() { v.showHist.Set(!v.showHist.GetUntracked()) })
	cx.OnKey("=", v.zoomIn)
	cx.OnKey("-", v.zoomOut)
}

func (v *viewer) toolbar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	caption := func(s string) core.Node {
		return core.Text{Content: s, StyleFunc: func() core.Style {
			return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
		}}
	}
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4,
				Padding: core.All(6), Background: colors.Surface(),
				BorderWidth: 1, BorderColor: colors.Line(),
			}
		},
		Children: []core.Node{
			ui.Button{Text: "打开", Icon: func() *core.SVG { return lucide.FolderOpen }, OnPress: v.pickFiles, TestID: "open"},
			ui.Button{Text: "文件夹", Icon: func() *core.SVG { return lucide.FolderOpen }, OnPress: v.pickDir, TestID: "open-dir"},
			core.View{Style: core.Style{Width: core.Pt(8)}},
			ui.IconButton{Icon: func() *core.SVG { return lucide.ChevronLeft }, Label: "上一张", Tooltip: func() string { return "上一张 (←)" }, OnPress: v.prev, TestID: "prev", Disabled: func() bool { return v.index.Get() <= 0 }},
			ui.IconButton{Icon: func() *core.SVG { return lucide.ChevronRight }, Label: "下一张", Tooltip: func() string { return "下一张 (→)" }, OnPress: v.next, TestID: "next", Disabled: func() bool { return v.index.Get() >= len(v.items.Get())-1 }},
			core.View{Style: core.Style{Width: core.Pt(8)}},
			ui.Button{Text: "适应", Icon: func() *core.SVG { return lucide.Maximize }, OnPress: v.fitZoom, TestID: "fit"},
			ui.Button{TextFunc: func() string {
				z := v.zoom.Get()
				if z == 0 {
					return "适应"
				}
				return fmt.Sprintf("%d%%", int(z*100+0.5))
			}, OnPress: func() { v.zoom.Set(1) }, TestID: "zoom-label"},
			ui.IconButton{Icon: func() *core.SVG { return lucide.ZoomOut }, Label: "缩小", Tooltip: func() string { return "缩小 (-)" }, OnPress: v.zoomOut, TestID: "zoom-out"},
			ui.IconButton{Icon: func() *core.SVG { return lucide.ZoomIn }, Label: "放大", Tooltip: func() string { return "放大 (+)" }, OnPress: v.zoomIn, TestID: "zoom-in"},
			core.View{Style: core.Style{FlexGrow: 1}},
			ui.IconButton{Icon: func() *core.SVG { return lucide.RotateCcw }, Label: "逆时针旋转", Tooltip: func() string { return "逆时针旋转 (Shift+R)" }, OnPress: v.rotateCCW, TestID: "rot-ccw"},
			ui.IconButton{Icon: func() *core.SVG { return lucide.RotateCw }, Label: "顺时针旋转", Tooltip: func() string { return "顺时针旋转 (R)" }, OnPress: v.rotateCW, TestID: "rot-cw"},
			ui.IconButton{Icon: func() *core.SVG { return lucide.Info }, Label: "直方图", Tooltip: func() string { return "直方图 (H)" }, OnPress: func() { v.showHist.Set(!v.showHist.GetUntracked()) }, TestID: "hist-toggle", Selected: func() bool { return v.showHist.Get() }},
			ui.IconButton{Icon: func() *core.SVG { return lucide.Maximize }, Label: "全屏", Tooltip: func() string { return "全屏 (F)" }, OnPress: func() { desktop.ToggleFullScreen(cx) }, TestID: "fullscreen"},
			core.View{Style: core.Style{Width: core.Pt(8)}},
			caption("nshview"),
		},
	}
}

func (v *viewer) stage(cx *core.Scope) core.Node {
	it, ok := v.current()
	if !ok || len(v.items.Get()) == 0 {
		return v.emptyState(cx)
	}
	if it.Kind == media.KindVideo {
		return v.videoStage(cx, it)
	}
	return v.imageStage(cx, it)
}

func (v *viewer) emptyState(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 14,
				Background: colors.Background(),
			}
		},
		Children: []core.Node{
			core.Icon{SVG: lucide.Image, Style: core.Style{Width: core.Pt(56), Height: core.Pt(56), Color: colors.Faint()}},
			core.Text{Content: "打开图片或视频开始浏览", StyleFunc: func() core.Style {
				return ui.TypeHeading.Merge(core.Style{Color: colors.Text()})
			}},
			core.Text{Content: "支持 PNG / JPG / GIF / WebP / BMP / TIFF / AVIF / HEIC / SVG 等图片，以及 MP4 / MKV / WebM / MOV / AVI 等视频。把文件或文件夹拖到窗口上即可打开。", StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted(), TextAlign: core.TextAlignCenter})
			}},
			ui.Button{Text: "打开文件", Icon: func() *core.SVG { return lucide.FolderOpen }, OnPress: v.pickFiles, TestID: "empty-open"},
		},
	}
}

func (v *viewer) imageStage(cx *core.Scope, it media.Item) core.Node {
	src := core.ImageSource{URI: it.Path}
	rot := v.rot.Get()
	zoom := v.zoom.Get()
	panX, panY := v.panX.Get(), v.panY.Get()
	// The canvas redraws when any signal it reads changes.
	canvas := core.Canvas{
		Style: core.Style{FlexGrow: 1},
		StyleFunc: func() core.Style {
			return core.Style{FlexGrow: 1}
		},
		Draw: func(d *core.Drawing, size core.Size) {
			w, h := float32(size.Width), float32(size.Height)
			if w <= 0 || h <= 0 {
				return
			}
			zw, zh := w, h
			if rot%2 == 1 {
				zw, zh = h, w
			}
			scale := float32(1)
			if zoom == 0 {
				iw := float32(v.imgSize.GetUntracked().Width)
				ih := float32(v.imgSize.GetUntracked().Height)
				if iw <= 0 || ih <= 0 {
					iw, ih = 800, 600
				}
				sx, sy := zw/iw, zh/ih
				scale = sx
				if sy < scale {
					scale = sy
				}
			} else {
				scale = zoom
			}
			d.Save()
			d.Translate(w/2+panX, h/2+panY)
			d.Rotate(float32(rot) * 1.5707963)
			d.Scale(scale, scale)
			imgW := float32(v.imgSize.GetUntracked().Width)
			imgH := float32(v.imgSize.GetUntracked().Height)
			if imgW <= 0 || imgH <= 0 {
				imgW, imgH = zw/scale, zh/scale
			}
			if zoom != 0 && zoom > 1 {
				// At 100%+ magnification, nearest-neighbour keeps pixels
				// crisp; below it, smooth scaling is kinder.
				d.SetImageSmoothing(false)
			}
			d.DrawImageIn(src, -imgW/2, -imgH/2, imgW, imgH)
			d.Restore()
		},
	}
	// Pan by dragging: pointer down records the start, move pans.
	stage := core.View{
		Style: core.Style{FlexGrow: 1, Overflow: core.Hidden},
		OnMouseDown: func(ev core.MouseButtonEvent) {
			if ev.Button == core.MouseButtonLeft {
				v.dragging.Set(true)
				v.lastX.Set(float32(ev.Position.X))
				v.lastY.Set(float32(ev.Position.Y))
			}
		},
		OnMouseMove: func(ev core.MouseEvent) {
			if !v.dragging.GetUntracked() {
				return
			}
			x, y := float32(ev.Position.X), float32(ev.Position.Y)
			v.panX.Set(v.panX.GetUntracked() + (x - v.lastX.GetUntracked()))
			v.panY.Set(v.panY.GetUntracked() + (y - v.lastY.GetUntracked()))
			v.lastX.Set(x)
			v.lastY.Set(y)
		},
		OnMouseUp: func(ev core.MouseButtonEvent) {
			v.dragging.Set(false)
		},
		OnWheel: func(ev core.WheelEvent) {
			if ev.Touchpad {
				return
			}
			dy := float32(ev.Delta.Y)
			if dy == 0 {
				return
			}
			// Delta is positive downward: wheel up zooms in.
			factor := float32(1)
			if dy < 0 {
				factor = 1.12
			} else {
				factor = 1 / 1.12
			}
			z := v.zoom.GetUntracked()
			if z == 0 {
				z = 1
			}
			nz := z * factor
			if nz < 0.05 {
				nz = 0.05
			}
			if nz > 16 {
				nz = 16
			}
			if nz == z {
				return
			}
			// Keep the picture point under the cursor stationary.
			ratio := nz / z
			cx, cy := float32(ev.Position.X), float32(ev.Position.Y)
			v.panX.Set((v.panX.GetUntracked()-cx)*ratio + cx)
			v.panY.Set((v.panY.GetUntracked()-cy)*ratio + cy)
			v.zoom.Set(nz)
		},
		Children: []core.Node{canvas},
	}
	// Measure the real image size once, through the platform loader.
	probe := core.Image{
		Source: src,
		Style:  core.Style{Width: core.Pt(1), Height: core.Pt(1), Opacity: core.Alpha(0)},
		OnLoad: func(px core.Size) {
			if v.imgSize.GetUntracked() != px {
				v.imgSize.Set(px)
			}
			v.imgErr.Set("")
		},
		OnError: func(err error) {
			v.imgErr.Set(err.Error())
		},
	}
	children := []core.Node{stage, probe}
	if v.imgErr.Get() != "" {
		children = append(children, core.View{
			Style: core.Style{Position: core.Absolute, Top: core.Pt(12), Left: core.Pt(12),
				Padding: core.All(10), Background: ui.ColorsOf(cx).Danger(), CornerRadius: 8},
			Children: []core.Node{
				core.Text{Content: "无法显示：" + v.imgErr.Get(), StyleFunc: func() core.Style {
					return ui.TypeCaption.Merge(core.Style{Color: core.RGB(0xffffff)})
				}},
			},
		})
	}
	if v.showHist.Get() {
		children = append(children, v.histogramPanel(cx, it))
	}
	return core.View{
		Style:    core.Style{FlexGrow: 1, Direction: core.Column},
		Children: children,
	}
}

func (v *viewer) videoStage(cx *core.Scope, it media.Item) core.Node {
	video := core.Video{
		Source:     it.Path,
		Ref:        v.videoRef,
		Controls:   true,
		ResizeMode: core.Contain,
		Style:      core.Style{FlexGrow: 1},
		OnLoad: func(info core.VideoInfo) {
			v.videoInfo.Set(fmt.Sprintf("%s · %dx%d · %s", it.Name(), int(info.Size.Width), int(info.Size.Height), formatDuration(info.Duration)))
			v.videoErr.Set("")
		},
		OnError: func(err error) {
			v.videoErr.Set(err.Error())
		},
		OnProgress: func(pos, dur time.Duration) {},
	}
	title := core.Text{ContentFunc: func() string {
		if s := v.videoInfo.Get(); s != "" {
			return s
		}
		return it.Name()
	}, StyleFunc: func() core.Style {
		return ui.TypeCaption.Merge(core.Style{Color: ui.ColorsOf(cx).Light()})
	}}
	children := []core.Node{video}
	if v.videoErr.Get() != "" {
		children = append(children, core.View{
			Style: core.Style{Position: core.Absolute, Top: core.Pt(12), Left: core.Pt(12),
				Padding: core.All(10), Background: ui.ColorsOf(cx).Danger(), CornerRadius: 8},
			Children: []core.Node{
				core.Text{ContentFunc: func() string {
					return "无法播放：" + v.videoErr.Get() + "（可能缺少系统编解码器扩展）"
				},
					StyleFunc: func() core.Style { return ui.TypeCaption.Merge(core.Style{Color: core.RGB(0xffffff)}) }},
			},
		})
	}
	return core.View{
		Style: core.Style{FlexGrow: 1, Direction: core.Column, Background: core.RGB(0x000000)},
		Children: []core.Node{
			core.View{Style: core.Style{Padding: core.All(8), AlignItems: core.AlignCenter}, Children: []core.Node{title}},
			core.View{Style: core.Style{FlexGrow: 1}, Children: children},
		},
	}
}

func (v *viewer) histogramPanel(cx *core.Scope, it media.Item) core.Node {
	colors := ui.ColorsOf(cx)
	src := &histSource{viewer: v, path: it.Path}
	return core.View{
		Style: core.Style{
			Position: core.Absolute, Top: core.Pt(12), Right: core.Pt(12),
			Width: core.Pt(220), Padding: core.All(10),
			Background: colors.Surface(), BorderColor: colors.Line(), BorderWidth: 1, CornerRadius: 10,
			Direction: core.Column, Gap: 6,
		},
		Children: []core.Node{
			core.Text{Content: "直方图", StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
			}},
			core.Canvas{
				Style: core.Style{Width: core.Pt(200), Height: core.Pt(96)},
				Draw: func(d *core.Drawing, size core.Size) {
					src.draw(d, size)
				},
			},
			core.Text{ContentFunc: func() string { return src.statsLine() }, StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
			}},
		},
	}
}

func (v *viewer) thumbStrip(cx *core.Scope) core.Node {
	items := v.items.Get()
	if len(items) == 0 {
		return core.View{Style: core.Style{Height: core.Pt(0)}}
	}
	colors := ui.ColorsOf(cx)
	idx := v.index.Get()
	var thumbs []core.Node
	for i, it := range items {
		i, it := i, it
		var box core.Node
		if it.Kind == media.KindVideo {
			box = core.View{
				Style: core.Style{Width: core.Pt(104), Height: core.Pt(64), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Background: colors.Inset(), CornerRadius: 6},
				Children: []core.Node{
					core.Icon{SVG: lucide.Film, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), Color: colors.Muted()}},
				},
			}
		} else {
			box = core.Image{
				Source:     core.ImageSource{URI: it.Path},
				ResizeMode: core.Cover,
				Style:      core.Style{Width: core.Pt(104), Height: core.Pt(64), CornerRadius: 6},
				Label:      it.Name(),
			}
		}
		thumbs = append(thumbs, core.View{
			StyleFunc: func() core.Style {
				st := core.Style{Padding: core.All(4), CornerRadius: 8, Direction: core.Column, AlignItems: core.AlignCenter, Gap: 2}
				if i == v.index.GetUntracked() {
					st.Background = colors.Raised()
					st.BorderColor = colors.Accent()
					st.BorderWidth = 1
				}
				return st
			},
			OnPress: func(ev core.PressEvent) {
				v.index.Set(i)
				v.resetView()
			},
			Children: []core.Node{
				box,
				core.Text{Content: shortName(it.Name(), 14), StyleFunc: func() core.Style {
					c := colors.Muted()
					if i == v.index.GetUntracked() {
						c = colors.Text()
					}
					return ui.TypeCaption.Merge(core.Style{Color: c, FontSize: 10})
				}},
			},
		})
	}
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Surface(), BorderWidth: 1, BorderColor: colors.Line(), Padding: core.All(6), Height: core.Pt(104)}
		},
		Children: []core.Node{
			core.Scroll{Horizontal: true, Style: core.Style{FlexGrow: 1}, Children: thumbs},
		},
	}
}

func (v *viewer) statusBar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16,
				Padding: core.All(6), Background: colors.Surface(),
				BorderWidth: 1, BorderColor: colors.Line(),
			}
		},
		Children: []core.Node{
			core.Text{ContentFunc: func() string {
				it, ok := v.current()
				if !ok {
					return "未打开文件"
				}
				parts := []string{it.Name()}
				if it.Kind == media.KindVideo {
					if s := v.videoInfo.Get(); s != "" {
						return s
					}
				} else if sz := v.imgSize.Get(); sz.Width > 0 {
					parts = append(parts, fmt.Sprintf("%dx%d", int(sz.Width), int(sz.Height)))
				}
				parts = append(parts, strings.ToUpper(strings.TrimPrefix(it.Ext(), ".")))
				parts = append(parts, media.FormatSize(it.Size))
				return strings.Join(parts, "  ·  ")
			}, StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
			}},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{ContentFunc: func() string {
				n := len(v.items.Get())
				if n == 0 {
					return ""
				}
				return fmt.Sprintf("%d / %d", v.index.Get()+1, n)
			}, StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
			}},
		},
	}
}

func shortName(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func formatDuration(d time.Duration) string {
	total := int(d.Seconds())
	if total < 60 {
		return fmt.Sprintf("%ds", total)
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}
