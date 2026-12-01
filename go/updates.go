package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"videocut/internal/ffmpeg"
	"videocut/internal/updatecore"
	"videocut/internal/version"
)

func (a *App) initUpdates() {
	base, _ := os.UserConfigDir()
	base = filepath.Join(base, "videocut")
	a.toolPaths = map[string]string{}
	if b, e := os.ReadFile(filepath.Join(base, "tools.json")); e == nil {
		_ = json.Unmarshal(b, &a.toolPaths)
	}
	ffmpeg.Configure(a.toolPaths["ffmpeg"], a.toolPaths["ffprobe"])
	dir := filepath.Join(base, "updates")
	recoveryErr := updatecore.Recover(dir)
	a.Updates = updatecore.New(updatecore.Options{Project: "video_cut", Repo: "like-ycy/video_cut", Version: version.Version, PublicKey: "340xxWi1UjSHLcEAw8A9kgM9KVBHQHBs/UXw0UkbP+M=", DataDir: dir, AppName: "videocut", ExeName: "videocut",
		Reserve: func(ids []string) (func(), error) {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.exporting || a.openCancel != nil || a.proxyCancel != nil {
				return nil, errors.New("正在处理视频，请等待任务结束")
			}
			if a.updateReserved {
				return nil, errors.New("正在更新")
			}
			a.updateReserved = true
			return func() { a.mu.Lock(); a.updateReserved = false; a.mu.Unlock() }, nil
		},
		Quit: func() { wr.Quit(a.ctx) }, PickFile: func() (string, error) {
			return wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "选择可执行文件"})
		}, ToolNames: []string{"ffmpeg", "ffprobe"}, ReadTools: func() map[string]string {
			a.mu.Lock()
			defer a.mu.Unlock()
			return map[string]string{"ffmpeg": a.toolPaths["ffmpeg"], "ffprobe": a.toolPaths["ffprobe"]}
		}, SaveTools: func(values map[string]string) error {
			b, err := json.Marshal(values)
			if err != nil {
				return err
			}
			if err = os.MkdirAll(base, 0700); err != nil {
				return err
			}
			if err = os.WriteFile(filepath.Join(base, "tools.json"), b, 0600); err != nil {
				return err
			}
			a.mu.Lock()
			a.toolPaths = values
			a.mu.Unlock()
			ffmpeg.Configure(values["ffmpeg"], values["ffprobe"])
			return nil
		},
	})
	if recoveryErr != nil {
		a.Updates.ReportRecoveryError(recoveryErr.Error())
	}
}
