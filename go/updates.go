package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"videocut/internal/updatecore"
	"videocut/internal/version"
)

func (a *App) initUpdates() {
	base, _ := os.UserConfigDir()
	dir := filepath.Join(filepath.Join(base, "videocut"), "updates")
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
		Quit: func() {
			if desktop := application.Get(); desktop != nil {
				desktop.Quit()
			}
		},
		Notify: func(title, message string) {
			if a.ctx == nil {
				return
			}
			if desktop := application.Get(); desktop != nil {
				desktop.Dialog.Warning().SetTitle(title).SetMessage(message).Show()
			}
		},
	})
	if recoveryErr != nil {
		a.Updates.ReportRecoveryError(recoveryErr.Error())
	}
}
