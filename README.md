# nshview

Windows 上高速、好看的图片和视频查看器。基于 [NSGo](https://github.com/nsgo-dev/nsgo)（原生视图引擎，Go 后端移植自 NSH）构建：图片走系统 WIC 解码 + 内置 imagedecode 兜底，视频走 Windows Media Foundation 硬件解码，均为原生零拷贝纹理上屏的路线。

## 功能

- **全格式图片**：PNG / JPG / GIF / WebP（含动画）/ BMP / TIFF / ICO / CUR / AVIF / HEIC / SVG / APNG / JFIF / PNM / QOI / HDR / EXR / DDS / TGA 等（Windows 系统编解码器能开的全开，系统没有的走内置解码器）
- **全格式视频**：MP4 / MKV / WebM / MOV / AVI / WMV / MPG / TS / 3GP / FLV 等容器，H.264 / HEVC / VP9 / AV1 等编码（取决于系统是否装了对应编解码器扩展）
- 打开文件夹后按自然顺序（img2 在 img10 前面）浏览同目录全部媒体
- 底部缩略图条（点击跳转），视频显示为胶片占位
- 右上角实时 RGB 直方图面板（H 键开关）
- 鼠标滚轮以光标为中心缩放（5%–1600%），拖拽平移，放大后按住拖动；双击按钮在「适应窗口 / 100%」间切换
- 旋转查看（R / Shift+R，顺/逆时针 90°）
- 键盘：←/→/空格/PageUp/PageDown/Home/End 翻页，0 适应，1 是 100%，+/- 缩放，F 全屏，Esc 退出全屏，Delete 移到回收站，H 直方图
- 命令行打开：`nshview.exe 图片.jpg 视频.mp4 文件夹\`
- 拖拽文件到窗口上打开

## 构建

本项目不要求本地编译，推到 GitHub 后由 GitHub Actions（`.github/workflows/build.yml`，windows-latest）在云端构建：

1. 触发：push 到 `main`，或手动 `workflow_dispatch`，或推 tag `v*`
2. 产物：`nshview-windows-x64-portable.zip`（解压即用，免安装）；推 tag 时同时发 GitHub Release

本地构建（可选，需 Go 1.27+）：

```powershell
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
nsgo build -target windows_x64   # 产物在 dist\nshview-<version>-windows_x64\
nsgo dev                           # 本地热重载运行
```

注意：`go.mod` 里 nsgo 目前锁的是占位版本 `v0.0.0`，首次本地或 CI 构建前需要先跑一次 `go get github.com/nsgo-dev/nsgo@latest && go mod tidy` 把 `go.sum` 和真实版本写进去；Actions 里也可以改成先 tidy 再 build（见 workflow 里的安装步骤）。

## 结构

- `main.go` — 查看器主界面（工具栏 / 舞台 / 缩略图条 / 状态栏、菜单、快捷键、滚轮缩放、拖拽平移）
- `histogram.go` — 直方图数据源与 Canvas 绘制
- `internal/media/` — 扩展名分类、全格式表、文件夹扫描与自然排序（纯标准库，可独立测试）
- `nsgo.yaml` — 应用标识、Windows 目标、文件类型注册
