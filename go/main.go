package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"videocut/internal/updatecore"
	"videocut/internal/version"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if updatecore.RunHelper() {
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(version.Version)
		return
	}
	app, err := NewApp()
	if err != nil {
		log.Printf("Error: %v", err)
		return
	}

	frontend, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatalf("加载前端资源：%v", err)
	}

	// v3 的 AssetOptions 只有一个 Handler 入口（不再有 v2 的「先 Assets 再 Handler」回退）。
	// /media/* 交给本地媒体服务，其余请求交给嵌入的 Vite 产物 / dev server 代理。
	assetsHandler := application.AssetFileServerFS(frontend)
	mediaHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s := app.mediaServer(); s != nil {
			s.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/media/") {
			mediaHandler.ServeHTTP(w, r)
			return
		}
		assetsHandler.ServeHTTP(w, r)
	})

	var desktop *application.App
	desktop = application.New(application.Options{
		Name:        "视频裁剪",
		Description: "本地视频裁剪工具",
		Services: []application.Service{
			application.NewService(app),
			application.NewService(app.Updates),
		},
		Assets: application.AssetOptions{
			Handler: handler,
		},
		// Cmd+Q / 应用菜单退出也走这里：导出中先拦下并询问，避免任务被意外中断。
		ShouldQuit: func() bool {
			if !app.isExporting() {
				return true
			}
			go app.confirmCloseWhileExporting(func() {
				if d := application.Get(); d != nil {
					d.Quit()
				}
			})
			return false
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// v3 默认丢弃生产日志；保留降级路径的 warning，便于排查启动问题。
		Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
	})

	windowOptions := application.WebviewWindowOptions{
		Title:     "视频裁剪",
		Width:     1440,
		Height:    900,
		MinWidth:  1024,
		MinHeight: 720,
		URL:       "/",
		// WebView 加载前的占位底色；亮/暗切换由前端 CSS 负责。
		BackgroundColour: application.NewRGB(248, 250, 252),
		EnableFileDrop:   true,
	}
	win := desktop.Window.NewWithOptions(windowOptions)

	// 整窗口接收文件拖放（前端根元素带 data-file-drop-target）。
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		app.handleDroppedFiles(event.Context().DroppedFiles())
	})

	// 导出进行中拦截窗口关闭，询问用户是否放弃。
	win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !app.isExporting() {
			return
		}
		event.Cancel()
		go app.confirmCloseWhileExporting(func() {
			win.Close()
		})
	})

	if err := desktop.Run(); err != nil {
		log.Printf("Error: %v", err)
	}
}
