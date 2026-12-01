// Package ffmpeg 负责检查 ffmpeg / ffprobe 是否可用。
package ffmpeg

import (
	"fmt"
	"sync"

	"videocut/internal/updatecore"
)

// Paths 保存传给 exec 的命令路径。
type Paths struct {
	FFmpeg  string
	FFprobe string
}

// Resolve 检查 ffmpeg 与 ffprobe 是否都可找到。
// 显式配置优先，未配置时使用系统 PATH。
func Resolve() (*Paths, error) {
	ffmpegPath, ffmpegErr := lookBinary("ffmpeg")
	ffprobePath, ffprobeErr := lookBinary("ffprobe")

	switch {
	case ffmpegErr != nil && ffprobeErr != nil:
		return nil, fmt.Errorf("未找到 ffmpeg 和 ffprobe，请安装 FFmpeg 并加入系统 PATH，或在设置中指定可执行文件")
	case ffmpegErr != nil:
		return nil, fmt.Errorf("未找到 ffmpeg，请安装 FFmpeg 并加入系统 PATH，或在设置中指定可执行文件")
	case ffprobeErr != nil:
		return nil, fmt.Errorf("未找到 ffprobe，请安装 FFmpeg 并加入系统 PATH，或在设置中指定可执行文件")
	default:
		return &Paths{FFmpeg: ffmpegPath, FFprobe: ffprobePath}, nil
	}
}

func lookBinary(name string) (string, error) {
	configMu.RLock()
	p := toolOverrides[name]
	configMu.RUnlock()
	return updatecore.ResolveTool(name, p)
}

var configMu sync.RWMutex
var toolOverrides = map[string]string{}

func Configure(ffmpeg, ffprobe string) {
	configMu.Lock()
	defer configMu.Unlock()
	toolOverrides = map[string]string{"ffmpeg": ffmpeg, "ffprobe": ffprobe}
}
