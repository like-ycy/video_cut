package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"videocut/internal/appearance"
	"videocut/internal/export"
	"videocut/internal/ffmpeg"
	"videocut/internal/fsutil"
	"videocut/internal/preview"
	"videocut/internal/thumbnail"
	"videocut/internal/updatecore"
	"videocut/internal/version"
	"videocut/internal/video"
)

// 事件名，前端通过 EventsOn 监听。
const (
	EventVideoOpened   = "video:opened"
	EventVideoFailed   = "video:failed"
	EventPreviewReady  = "preview:ready"
	EventThumbProgress = "thumb:progress"
	EventThumbDone     = "thumb:done"
	EventExportStart   = "export:start"
	EventExportProg    = "export:progress"
	EventExportDone    = "export:done"
	EventExportFailed  = "export:failed"
)

// 支持的视频扩展名（其他格式以实际探测结果决定）。
var supportedExt = map[string]bool{
	"mp4": true, "mov": true, "mkv": true, "m4v": true, "webm": true, "avi": true, "ts": true, "flv": true, "wmv": true,
}

// App 是暴露给前端的绑定对象。
type App struct {
	Updates        *updatecore.Service
	updateReserved bool

	ctx context.Context

	media  *preview.Server
	thumbs *thumbnail.Manager

	mu          sync.Mutex
	jobsMu      sync.Mutex
	info        *video.MediaInfo
	tmpRoot     string
	mediaBase   string // 本地媒体服务地址，如 http://127.0.0.1:52341
	openSeq     int
	openReqSeq  int
	exportSeq   int
	closing     bool
	openCancel  context.CancelFunc
	openProbeWG sync.WaitGroup

	proxyCancel  context.CancelFunc
	proxyDone    chan struct{}
	exportCancel context.CancelFunc
	exportDone   chan struct{}
	exporting    bool
}

// NewApp 创建带私有缓存目录的 App 实例。
func NewApp() (*App, error) {
	tmpRoot, err := os.MkdirTemp("", "videocut-")
	if err != nil {
		return nil, fmt.Errorf("创建临时目录失败: %w", err)
	}
	thumbDir := filepath.Join(tmpRoot, "thumbs")
	if err := os.MkdirAll(thumbDir, 0o700); err != nil {
		_ = os.RemoveAll(tmpRoot)
		return nil, fmt.Errorf("创建缩略图目录失败: %w", err)
	}

	a := &App{
		tmpRoot: tmpRoot,
		media:   preview.New(thumbDir),
		thumbs:  thumbnail.New(thumbDir),
	}
	a.initUpdates()
	return a, nil
}

// ServiceStartup 在应用启动时调用。
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.ctx = ctx

	// 提前解析一次 FFmpeg，失败时前端打开视频会立刻得到可读原因
	if p, err := ffmpeg.Resolve(); err != nil {
		a.logErrorf("FFmpeg 未找到: %v", err)
	} else {
		a.logInfof("FFmpeg: %s", p.FFmpeg)
	}

	// 启动本地媒体服务（仅监听 127.0.0.1）
	base, err := a.media.Start()
	if err != nil {
		a.logErrorf("媒体服务启动失败: %v", err)
	} else {
		a.mu.Lock()
		a.mediaBase = base
		a.mu.Unlock()
		a.logInfof("媒体服务: %s", base)
	}

	// 启动后异步检查更新，不阻塞界面启动
	updatecore.Start(a.Updates)
	return nil
}

// ServiceShutdown 在应用退出时清理临时文件并停止任务。
func (a *App) ServiceShutdown() error {
	a.stopOpenProbe()
	a.jobsMu.Lock()
	a.cancelPreviewTasks()
	a.cancelExportAndWait()
	a.jobsMu.Unlock()
	a.media.Close()
	updatecore.Close(a.Updates)
	if a.tmpRoot != "" {
		_ = os.RemoveAll(a.tmpRoot)
	}
	return nil
}

func (a *App) emit(event string, payload any) {
	if a.ctx == nil {
		return
	}
	if desktop := application.Get(); desktop != nil {
		desktop.Event.Emit(event, payload)
	}
}

func (a *App) logInfof(format string, args ...any) {
	if desktop := application.Get(); desktop != nil && desktop.Logger != nil {
		desktop.Logger.Info(fmt.Sprintf(format, args...))
	}
}

func (a *App) logErrorf(format string, args ...any) {
	if desktop := application.Get(); desktop != nil && desktop.Logger != nil {
		desktop.Logger.Error(fmt.Sprintf(format, args...))
	}
}

// isExporting 报告当前是否处于导出中。
func (a *App) isExporting() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.exporting
}

// handleDroppedFiles 处理整窗口拖入的文件：一次只接受一个视频。
func (a *App) handleDroppedFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	if len(paths) > 1 {
		a.emit(EventVideoFailed, "一次只能处理一个视频")
		return
	}
	// 探测视频可能耗时数秒，放到后台，避免阻塞窗口事件循环。
	path := paths[0]
	go func() { _ = a.OpenPath(path) }()
}

// confirmCloseWhileExporting 弹出确认框：继续导出，或取消导出后执行 onConfirm。
func (a *App) confirmCloseWhileExporting(onConfirm func()) {
	desktop := application.Get()
	if desktop == nil {
		return
	}
	dialog := desktop.Dialog.Question().
		SetTitle("正在导出视频").
		SetMessage("导出尚未完成，关闭窗口将取消本次导出。确定要关闭吗？")
	confirm := dialog.AddButton("取消导出并关闭")
	keep := dialog.AddButton("继续导出")
	dialog.SetDefaultButton(keep)
	dialog.SetCancelButton(keep)
	confirm.OnClick(func() {
		go func() {
			a.CancelExport()
			onConfirm()
		}()
	})
	dialog.Show()
}

// EnvInfo 返回运行环境信息，用于排查问题。
type EnvInfo struct {
	FFmpeg  string `json:"ffmpeg"`
	FFprobe string `json:"ffprobe"`
	OK      bool   `json:"ok"`
}

// GetEnv 返回 FFmpeg 路径信息。
func (a *App) GetEnv() EnvInfo {
	p, err := ffmpeg.Resolve()
	if err != nil {
		return EnvInfo{OK: false}
	}
	return EnvInfo{FFmpeg: p.FFmpeg, FFprobe: p.FFprobe, OK: true}
}

// OpenVideoDialog 打开系统文件选择框并载入视频。
func (a *App) OpenVideoDialog() error {
	desktop := application.Get()
	if a.ctx == nil || desktop == nil {
		return fmt.Errorf("应用尚未就绪")
	}
	path, err := desktop.Dialog.OpenFile().
		SetTitle("选择视频").
		AddFilter("视频文件", "*.mp4;*.mov;*.mkv;*.m4v;*.webm;*.avi").
		PromptForSingleSelection()
	if err != nil {
		return err
	}
	if path == "" {
		return nil // 用户取消
	}
	return a.OpenPath(path)
}

// OpenPath 载入指定路径的视频（系统选择框或拖放共用）。
func (a *App) OpenPath(path string) error {
	if a.ctx == nil {
		return fmt.Errorf("应用尚未就绪")
	}
	seq, probeCtx, err := a.beginOpenProbe()
	if err != nil {
		return err
	}
	defer a.finishOpenProbe(seq)

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	if !supportedExt[ext] {
		a.emitOpenFailure(seq, "暂不支持该文件格式，请先转换为 MP4 / MOV / MKV")
		return nil
	}

	info, err := video.Probe(probeCtx, path)
	if err != nil {
		if probeCtx.Err() == nil {
			a.emitOpenFailure(seq, err.Error())
		}
		return nil
	}
	if probeCtx.Err() != nil {
		return nil
	}

	a.jobsMu.Lock()
	defer a.jobsMu.Unlock()
	if !a.commitOpenProbe(seq, info) {
		return nil
	}

	// 切换视频前等待旧任务退出，避免结果或缓存回写到新视频。
	a.cancelExportAndWait()
	a.cancelPreviewTasks()
	a.clearProxyCache()
	a.media.SetOriginal(path)
	a.emit(EventVideoOpened, map[string]interface{}{"seq": seq, "info": info})
	a.startThumbnails(seq, path, info.Duration)

	// WebView 无法直接播放时，后台生成预览代理
	if info.NeedsProxy {
		a.startProxy(seq, path)
	}

	return nil
}

func (a *App) beginOpenProbe() (int, context.Context, error) {
	a.mu.Lock()
	if a.closing || a.updateReserved {
		a.mu.Unlock()
		return 0, nil, fmt.Errorf("应用正在关闭")
	}
	previousCancel := a.openCancel
	a.openReqSeq++
	seq := a.openReqSeq
	ctx, cancel := context.WithCancel(a.ctx)
	a.openCancel = cancel
	a.openProbeWG.Add(1)
	a.mu.Unlock()
	if previousCancel != nil {
		previousCancel()
	}
	return seq, ctx, nil
}

func (a *App) finishOpenProbe(seq int) {
	a.mu.Lock()
	if a.openReqSeq == seq {
		a.openCancel = nil
	}
	a.mu.Unlock()
	a.openProbeWG.Done()
}

func (a *App) commitOpenProbe(seq int, info *video.MediaInfo) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing || a.openReqSeq != seq {
		return false
	}
	a.openSeq = seq
	a.info = info
	return true
}

func (a *App) isCurrentOpenProbe(seq int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.closing && a.openReqSeq == seq
}

func (a *App) emitOpenFailure(seq int, message string) {
	if a.isCurrentOpenProbe(seq) {
		a.emit(EventVideoFailed, message)
	}
}

func (a *App) stopOpenProbe() {
	a.mu.Lock()
	a.closing = true
	cancel := a.openCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.openProbeWG.Wait()
}

// startThumbnails 启动缩略图生成任务。
func (a *App) startThumbnails(seq int, path string, duration float64) {
	a.thumbs.Start(path, duration, 15,
		func(done, total int) {
			if a.currentOpen(seq) {
				a.emit(EventThumbProgress, map[string]int{"seq": seq, "done": done, "total": total})
			}
		},
		func(items []thumbnail.Item, err error) {
			if !a.currentOpen(seq) {
				return
			}
			if err != nil {
				a.emit(EventThumbDone, map[string]interface{}{"seq": seq, "items": []thumbnail.Item{}, "error": err.Error()})
				return
			}
			// 补全为可访问的完整地址
			a.mu.Lock()
			base := a.mediaBase
			a.mu.Unlock()
			full := make([]thumbnail.Item, len(items))
			for i, it := range items {
				full[i] = it
				full[i].URL = base + it.URL
			}
			a.emit(EventThumbDone, map[string]interface{}{"seq": seq, "items": full, "error": ""})
		},
	)
}

func (a *App) startProxy(seq int, path string) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	a.mu.Lock()
	a.proxyCancel = cancel
	a.proxyDone = done
	a.mu.Unlock()

	go func() {
		defer close(done)
		defer func() {
			a.mu.Lock()
			if a.proxyDone == done {
				a.proxyCancel = nil
				a.proxyDone = nil
			}
			a.mu.Unlock()
		}()

		out, err := preview.BuildProxy(ctx, path, filepath.Join(a.tmpRoot, "proxy"))
		if ctx.Err() != nil {
			return
		}
		if err != nil || out == "" {
			if a.currentOpen(seq) {
				a.emit(EventPreviewReady, map[string]interface{}{"seq": seq, "ready": false})
			}
			return
		}
		a.mu.Lock()
		if a.openSeq != seq {
			a.mu.Unlock()
			return
		}
		a.media.SetCurrent(out)
		a.mu.Unlock()
		a.emit(EventPreviewReady, map[string]interface{}{"seq": seq, "ready": true})
	}()
}

func (a *App) currentOpen(seq int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.openSeq == seq
}

func (a *App) cancelPreviewTasks() {
	a.thumbs.Cancel()
	a.cancelProxyAndWait()
}

func (a *App) cancelProxyAndWait() {
	a.mu.Lock()
	cancel := a.proxyCancel
	done := a.proxyDone
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// clearProxyCache 删除上一个视频遗留的预览代理。
// 必须在探测成功之后调用：打开失败时要保留当前视频继续播放。
func (a *App) clearProxyCache() {
	if a.tmpRoot == "" {
		return
	}
	_ = os.RemoveAll(filepath.Join(a.tmpRoot, "proxy"))
}

// ClearMedia 关闭当前视频并释放预览相关任务与缓存。
func (a *App) ClearMedia() {
	a.mu.Lock()
	a.openReqSeq++
	openCancel := a.openCancel
	a.openCancel = nil
	a.mu.Unlock()
	if openCancel != nil {
		openCancel()
	}

	a.jobsMu.Lock()
	defer a.jobsMu.Unlock()

	a.thumbs.Clear()
	a.cancelProxyAndWait()
	a.clearProxyCache()
	a.media.Clear()
	a.mu.Lock()
	a.info = nil
	a.openSeq++
	a.mu.Unlock()
}

// CurrentMediaURL 返回当前视频的完整访问地址，带序号避免浏览器缓存旧内容。
func (a *App) CurrentMediaURL() string {
	a.mu.Lock()
	base := a.mediaBase
	a.mu.Unlock()
	return fmt.Sprintf("%s/media/current?n=%d", base, a.media.Revision())
}

// GetMediaInfo 返回当前视频信息。
func (a *App) GetMediaInfo() *video.MediaInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.info
}

// ExportVideo 执行导出：先弹出目录选择对话框，再后台裁剪。
// 选择与源视频相同的目录时，导出成功后用裁剪结果替换原文件；
// 选择其他目录时保留原文件名，不覆盖已有文件。
// 返回 "started" 表示任务已启动；返回空串表示用户在目录选择对话框中取消。
// 导出结果通过事件通知前端。
func (a *App) ExportVideo(mode string, start, end float64) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("应用尚未就绪")
	}
	a.mu.Lock()
	if a.updateReserved {
		a.mu.Unlock()
		return "", fmt.Errorf("更新正在应用，请稍候")
	}
	info := a.info
	exporting := a.exporting
	openSeq := a.openSeq
	a.mu.Unlock()

	if info == nil {
		return "", fmt.Errorf("请先打开视频")
	}
	if exporting {
		return "", fmt.Errorf("正在导出，请稍候")
	}

	// 模式白名单与导出层保持一致：以前这里是「不是 exact 就当 fast」，
	// 而 export.Run 是「不是 fast 就当 exact」，拼错的值会静默换成另一种裁剪方式。
	var m export.Mode
	switch mode {
	case "exact":
		m = export.ModeExact
	case "fast", "":
		m = export.ModeFast
	default:
		return "", fmt.Errorf("不支持的导出模式: %s", mode)
	}

	src := a.media.Original()
	if src == "" {
		src = info.Path
	}
	if info.Duration > 0 && end > info.Duration {
		end = info.Duration
	}
	if end-start < 1 {
		return "", fmt.Errorf("保留时长至少需要 1 秒")
	}

	// 目录选择对话框：允许导出到其他磁盘（如从移动硬盘导到本机固态），
	// 避免 FFmpeg 边读移动硬盘边写移动硬盘造成速度骤降。
	desktop := application.Get()
	if desktop == nil {
		return "", fmt.Errorf("应用尚未就绪")
	}
	dirDialog := desktop.Dialog.OpenFile().
		SetTitle("选择导出目录").
		CanCreateDirectories(true).
		CanChooseDirectories(true).
		CanChooseFiles(false)
	if defaultDir := filepath.Dir(src); defaultDir != "" {
		dirDialog.SetDirectory(defaultDir)
	}
	dir, err := dirDialog.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", nil // 用户取消
	}

	// 与源文件同目录时，导出成功后用裁剪结果替换原文件；
	// 跨目录导出保留原文件名，已有同名文件时追加序号，绝不覆盖。
	name := filepath.Base(src)
	replace := fsutil.SameFile(dir, filepath.Dir(src))
	final := filepath.Join(dir, name)
	if replace {
		final = src
	} else if _, err := os.Stat(final); err == nil {
		final = fsutil.UniqueTarget(dir, name, []string{src})
	}

	a.jobsMu.Lock()
	defer a.jobsMu.Unlock()
	a.mu.Lock()
	if a.exporting || a.updateReserved {
		a.mu.Unlock()
		return "", fmt.Errorf("正在导出，请稍候")
	}
	if a.openSeq != openSeq {
		a.mu.Unlock()
		return "", fmt.Errorf("视频已切换，请重新导出")
	}
	a.mu.Unlock()

	// 导出不需要预览，先释放代理与缩略图任务占用的 CPU、磁盘和缓存文件。
	a.cancelPreviewTasks()
	a.emit(EventPreviewReady, map[string]interface{}{"seq": openSeq, "ready": false})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	a.mu.Lock()
	if a.updateReserved {
		a.mu.Unlock()
		cancel()
		return "", fmt.Errorf("更新正在应用，请稍候")
	}
	a.exportCancel = cancel
	a.exportDone = done
	a.exporting = true
	a.exportSeq++
	seq := a.exportSeq
	a.mu.Unlock()

	a.emit(EventExportStart, map[string]interface{}{"mode": string(m), "seq": seq})

	go func() {
		defer func() {
			a.mu.Lock()
			if a.exportDone == done {
				a.exporting = false
				a.exportCancel = nil
				a.exportDone = nil
			}
			a.mu.Unlock()
			close(done)
		}()

		audioCodec := ""
		if len(info.AudioCodecs) > 0 {
			audioCodec = info.AudioCodecs[0]
		}
		req := export.Request{
			Src:            src,
			Mode:           m,
			Start:          start,
			End:            end,
			Output:         final,
			ReplaceSrc:     replace,
			VideoCodec:     info.VideoCodec,
			AudioCodec:     audioCodec,
			SubtitleCount:  info.SubtitleCount,
			SubtitleCodecs: info.SubtitleCodecs,
			ChapterCount:   info.ChapterCount,
			Rotation:       info.Rotation,
		}

		onProg := func(p export.Progress) {
			a.emit(EventExportProg, map[string]interface{}{"seq": seq, "progress": p})
		}

		result, err := export.Run(ctx, req, onProg)
		if err != nil {
			if ctx.Err() != nil {
				a.emit(EventExportFailed, map[string]interface{}{
					"message": "已取消导出",
					"detail":  "",
					"seq":     seq,
				})
				return
			}
			a.emit(EventExportFailed, map[string]interface{}{
				"message": err.Error(),
				"detail":  ffmpeg.OutputOf(err),
				"seq":     seq,
			})
			return
		}

		a.emit(EventExportDone, map[string]interface{}{"seq": seq, "result": result})
	}()

	return "started", nil
}

// CancelExport 取消进行中的导出。
func (a *App) CancelExport() {
	a.jobsMu.Lock()
	a.cancelExportAndWait()
	a.jobsMu.Unlock()
}

// cancelExportAndWait 终止 FFmpeg 进程，并等待导出清理临时文件。
func (a *App) cancelExportAndWait() {
	a.mu.Lock()
	cancel := a.exportCancel
	done := a.exportDone
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// RevealInFolder 在系统文件管理器中显示文件。
func (a *App) RevealInFolder(path string) error {
	return fsutil.Reveal(path)
}

// mediaServer 返回媒体服务，供 main.go 挂载到资源服务器。
// 使用小写开头，避免被暴露为前端可调用的方法。
func (a *App) mediaServer() *preview.Server {
	return a.media
}

// GetAppVersion 返回当前软件版本号。
func (a *App) GetAppVersion() string {
	return version.GetVersion()
}

// GetSystemAppearance 返回操作系统当前外观。
// macOS 读原生 AppleInterfaceStyle；其他平台返回空字符串，由前端用 prefers-color-scheme。
func (a *App) GetSystemAppearance() string {
	return appearance.Get()
}

// CheckUpdate 手动触发检查更新。
func (a *App) CheckUpdate() (*updatecore.UpdateInfo, error) {
	err := a.Updates.Check()
	return a.Updates.LegacyInfo(), err
}

// GetPendingUpdate 返回启动检查得到的更新信息，避免前端监听事件前错过通知。
func (a *App) GetPendingUpdate() *updatecore.UpdateInfo { return a.Updates.LegacyInfo() }

// DownloadUpdate 开始下载更新包，支持可选的国内镜像加速。
func (a *App) DownloadUpdate(useProxy bool) error { return a.Updates.Download([]string{"app"}) }

// CancelUpdateDownload 取消进行中的更新下载。
func (a *App) CancelUpdateDownload() { a.Updates.Cancel() }

// ApplyUpdateAndRestart 执行安装更新并重启应用。
func (a *App) ApplyUpdateAndRestart() error { return a.Updates.Apply([]string{"app"}) }

// OpenURL 在系统默认浏览器中打开指定链接。
func (a *App) OpenURL(targetURL string) {
	if a.ctx == nil || targetURL == "" {
		return
	}
	if desktop := application.Get(); desktop != nil {
		if err := desktop.Browser.OpenURL(targetURL); err != nil {
			a.logErrorf("打开外部链接失败: %v", err)
		}
	}
}
