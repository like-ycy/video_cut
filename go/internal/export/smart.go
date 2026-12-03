package export

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"videocut/internal/ffmpeg"
)

const maxSmartHeadSec = 30.0

type splicePlan struct {
	decodeFrom float64 // 已验证的前置 IDR 之前；没有时从片头解码。
	cut        float64 // IDR 的显示时间，已相对容器起点归零。
	dts        int64   // 原视频时间基准下该包的解码时间。
	found      bool
}

// scanIDR 让 H.264 解析器只留下 IDR slice（NAL type 5）。
// 开放式 GOP 中带 recovery point 的普通 I 帧同样可能有 K 标记，但不能在这里接入。
func scanIDR(ctx context.Context, bin string, req Request) (splicePlan, error) {
	var plan splicePlan
	from := math.Max(0, req.Start-maxSmartHeadSec)
	until := math.Min(req.End, req.Start+maxSmartHeadSec)
	data, err := ffmpeg.Output(ctx, bin, "-v", "error", "-copyts", "-start_at_zero",
		"-ss", fmtTS(from), "-i", req.Src, "-to", fmtTS(until), "-map", "0:v:0",
		"-c:v", "copy", "-copytb", "1", "-bsf:v", "filter_units=pass_types=5",
		"-avoid_negative_ts", "disabled", "-f", "framecrc", "-")
	if err != nil {
		return plan, err
	}
	var tick float64
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "#tb 0:") {
			var num, den int64
			if _, err := fmt.Sscanf(line, "#tb 0: %d/%d", &num, &den); err != nil || num <= 0 || den <= 0 {
				return plan, fmt.Errorf("无法读取视频时间基准")
			}
			tick = float64(num) / float64(den)
			continue
		}
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		var stream, dts, pts, duration, size int64
		if _, err := fmt.Sscanf(line, "%d, %d, %d, %d, %d,", &stream, &dts, &pts, &duration, &size); err != nil || tick == 0 {
			return plan, fmt.Errorf("无法确认 IDR 包时间")
		}
		if size == 0 {
			continue
		}
		at := float64(pts) * tick
		if at < req.Start-0.0000005 {
			// 输入 seek 稍早于 IDR，解码器一定能读到完整的刷新帧。
			plan.decodeFrom = math.Max(0, at-0.001)
			continue
		}
		if at < req.End && at <= until {
			plan.cut, plan.dts, plan.found = at, dts, true
		}
		break
	}
	return plan, nil
}

// runSmart 在源时间线上裁出两段视频。临时 TS 保留呈现时间和 H.264 参数集，
// 音轨从原片一次复制，避免音频预滚和编码延迟改变视频拼接位置。
func runSmart(ctx context.Context, paths ffmpeg.Paths, req Request, out, ext string, plan splicePlan) error {
	dir, err := os.MkdirTemp(filepath.Dir(out), ".videocut-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	head, body, list := filepath.Join(dir, "head.ts"), filepath.Join(dir, "body.ts"), filepath.Join(dir, "list.txt")
	tsArgs := []string{"-f", "mpegts", "-mpegts_copyts", "1", "-muxdelay", "0", "-avoid_negative_ts", "disabled"}
	// 对齐到解码顺序中的精确包。输入 seek 只用于减少读取，不决定复制边界。
	from := math.Max(0, plan.cut-1)
	bodyArgs := []string{"-y", "-copyts", "-start_at_zero", "-ss", fmtTS(from), "-i", req.Src,
		"-to", fmtTS(req.End), "-map", "0:v:0", "-c:v", "copy", "-copytb", "1",
		"-bsf:v", fmt.Sprintf("noise=drop='lt(dts,%d)',h264_mp4toannexb", plan.dts)}
	bodyArgs = append(bodyArgs, tsArgs...)
	if err := ffmpeg.Run(ctx, paths.FFmpeg, append(bodyArgs, body)); err != nil {
		return err
	}
	first, err := firstVideoPTS(ctx, paths.FFprobe, body)
	if err != nil || math.Abs(first-plan.cut) > 1.0/90000 {
		return fmt.Errorf("主体未从选定的 IDR 开始")
	}

	videoInput := []string{"-i", body}
	if plan.cut > req.Start+0.0000005 {
		trim := "trim=start=" + fmtTS(req.Start) + ":end=" + fmtTS(plan.cut)
		headArgs := []string{"-y", "-xerror", "-copyts", "-start_at_zero", "-ss", fmtTS(plan.decodeFrom), "-i", req.Src,
			"-map", "0:v:0", "-vf", trim, "-fps_mode", "passthrough", "-enc_time_base:v", "1:90000",
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-x264-params", "repeat-headers=1"}
		headArgs = append(headArgs, tsArgs...)
		if err := ffmpeg.Run(ctx, paths.FFmpeg, append(headArgs, head)); err != nil {
			return err
		}
		info, err := os.Stat(head)
		if err != nil {
			return err
		}
		// 起点可能在 IDR 前不足一帧，半开区间内没有画面，此时主体就是完整选区。
		if info.Size() > 0 {
			first, err = firstVideoPTS(ctx, paths.FFprobe, head)
			if err != nil || first < req.Start-1.0/90000 || first >= plan.cut {
				return fmt.Errorf("无法确认重编码开头的时间范围")
			}
			contents := "file head.ts\nduration " + fmtTS(plan.cut-first) + "\nfile body.ts\n"
			if err := os.WriteFile(list, []byte(contents), 0600); err != nil {
				return err
			}
			videoInput = []string{"-f", "concat", "-safe", "1", "-i", list}
		}
	}
	join := append([]string{"-y", "-itsoffset", fmtTS(first - req.Start)}, videoInput...)
	duration := fmtTS(req.End - req.Start)
	join = append(join, "-ss", fmtTS(req.Start), "-i", req.Src,
		"-map", "0:v:0", "-map", "1:a?", "-c", "copy",
		"-bsf:a", "noise=drop='lt(pts*tb,0)+gte(pts*tb,"+duration+")'",
		"-t", duration, "-map_metadata", "1", "-map_chapters", "-1")
	if needsFastStart(ext) {
		join = append(join, "-movflags", "+faststart")
	}
	return ffmpeg.Run(ctx, paths.FFmpeg, append(join, out))
}

// firstVideoPTS 读取实际写入 TS 的首个视频包，同时确认它可随机访问。
func firstVideoPTS(ctx context.Context, bin, file string) (float64, error) {
	out, err := ffmpeg.Output(ctx, bin, "-v", "error", "-f", "mpegts", "-select_streams", "v:0",
		"-read_intervals", "%+#1", "-show_packets", "-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", file)
	if err != nil {
		return 0, err
	}
	fields := strings.Split(strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0], ",")
	if len(fields) < 2 || !strings.Contains(fields[1], "K") {
		return 0, fmt.Errorf("片段缺少首个关键帧")
	}
	pts, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || !isFinite(pts) {
		return 0, fmt.Errorf("片段首个视频包的时间无效")
	}
	return pts, nil
}
