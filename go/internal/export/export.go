// Package export 负责两种模式的裁剪导出：极速（流复制）与精准（重编码）。
package export

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"videocut/internal/ffmpeg"
	"videocut/internal/fsutil"
	"videocut/internal/video"
)

// Mode 是导出模式。
type Mode string

const (
	ModeFast  Mode = "fast"
	ModeExact Mode = "exact"
)

// Request 是一次导出请求。Output 已经是经过重名处理后的最终路径。
type Request struct {
	Src    string  `json:"src"`
	Mode   Mode    `json:"mode"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Output string  `json:"output"`
	// 源媒体的编码信息，用于判断极速模式能否走混合裁剪。
	VideoCodec    string `json:"videoCodec"`
	AudioCodec    string `json:"audioCodec"`
	SubtitleCount int    `json:"subtitleCount"`
	// SubtitleCodecs 按轨道顺序记录字幕编码，决定能 copy、能转 mov_text、
	// 还是只能丢弃并告警。老调用方不传时按「数量有、编码未知」处理。
	SubtitleCodecs []string `json:"subtitleCodecs"`
	ChapterCount   int      `json:"chapterCount"`
}

// Result 是导出成功后的结果。
type Result struct {
	OutputPath     string   `json:"outputPath"`
	OutputName     string   `json:"outputName"`
	Mode           Mode     `json:"mode"`
	RequestedStart float64  `json:"requestedStart"`
	RequestedEnd   float64  `json:"requestedEnd"`
	ActualDuration float64  `json:"actualDuration"`
	SizeBytes      int64    `json:"sizeBytes"`
	Warnings       []string `json:"warnings"`
}

// Progress 是导出进度回调参数。
type Progress struct {
	Percent float64 `json:"percent"`
	ETASec  float64 `json:"etaSeconds"`
}

// Run 执行导出。ctx 取消时立即终止 FFmpeg 并清理临时文件。
// onProgress 可能为 nil（极速模式无需百分比）。
func Run(ctx context.Context, req Request, onProgress func(Progress)) (*Result, error) {
	if req.Src == "" || req.Output == "" {
		return nil, fmt.Errorf("导出参数不完整")
	}
	if fsutil.SameFile(req.Src, req.Output) {
		return nil, fmt.Errorf("不能覆盖原文件，请另选文件名")
	}
	if err := normalizeRequest(&req); err != nil {
		return nil, err
	}

	paths, err := ffmpeg.Resolve()
	if err != nil {
		return nil, err
	}

	tmp, err := fsutil.CreateTemp(req.Output)
	if err != nil {
		return nil, fmt.Errorf("裁剪失败，无法创建临时文件: %w", err)
	}
	cleanup := func() { fsutil.RemoveQuiet(tmp) }

	duration := req.End - req.Start
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(req.Output), "."))

	var warnings []string
	var runErr error

	if req.Mode == ModeFast {
		runErr = runFast(ctx, *paths, req, tmp, duration, ext, &warnings)
	} else {
		runErr = runExact(ctx, paths.FFmpeg, req, tmp, duration, ext, &warnings, onProgress)
	}

	if runErr != nil {
		cleanup()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, readableError(runErr)
	}

	// 校验输出文件
	info, statErr := os.Stat(tmp)
	if statErr != nil || info.Size() == 0 {
		cleanup()
		return nil, fmt.Errorf("裁剪失败，输出文件无效")
	}

	if ctx.Err() != nil {
		cleanup()
		return nil, ctx.Err()
	}

	// 读取真实输出时长。探测失败时不能将请求时长伪报为实际时长。
	mi, probeErr := video.Probe(ctx, tmp)
	if probeErr != nil || mi.Duration <= 0 {
		cleanup()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("裁剪失败，无法确认输出时长")
	}
	actualDur := mi.Duration
	size := info.Size()
	if ctx.Err() != nil {
		cleanup()
		return nil, ctx.Err()
	}

	if err := fsutil.PublishNoReplace(tmp, req.Output); err != nil {
		cleanup()
		if errors.Is(err, fsutil.ErrTargetExists) {
			return nil, fmt.Errorf("裁剪失败，目标文件已存在，请重新选择文件名")
		}
		return nil, fmt.Errorf("裁剪失败，无法安全写入目标位置")
	}

	return &Result{
		OutputPath:     req.Output,
		OutputName:     filepath.Base(req.Output),
		Mode:           req.Mode,
		RequestedStart: req.Start,
		RequestedEnd:   req.End,
		ActualDuration: actualDur,
		SizeBytes:      size,
		Warnings:       warnings,
	}, nil
}

// normalizeRequest 集中校验并归一化导出参数。
//
// 以前这里只判断 End-Start < 1：NaN 能穿过去（NaN 的比较恒为 false），
// 负起点也不会被拦——fmtTS 只把 -ss 钳到 0，时长仍按原负起点算，
// 成片会比所选区间多出一段。模式白名单也放在这里，避免 app 层与导出层
// 各自 fallback（一层当 fast、一层当 exact）。
func normalizeRequest(req *Request) error {
	switch req.Mode {
	case ModeFast, ModeExact:
	case "":
		// 老调用方不传模式时保持此前的默认语义：非 exact 即 fast，
		// 但不接受拼错的值，免得静默变成另一种裁剪方式。
		req.Mode = ModeFast
	default:
		return fmt.Errorf("不支持的导出模式: %s", req.Mode)
	}
	if !isFinite(req.Start) || !isFinite(req.End) {
		return fmt.Errorf("裁剪时间无效")
	}
	if req.Start < 0 {
		// 负起点钳到 0 而不是报错：时间轴拖动偶尔会算出 -0.x 秒，
		// 钳位后时长与实际起点一致，不会再多导出一段。
		req.Start = 0
	}
	if req.End <= req.Start {
		return fmt.Errorf("终点必须晚于起点")
	}
	if req.End-req.Start < 1 {
		return fmt.Errorf("保留时长至少需要 1 秒")
	}
	return nil
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// runFast 极速模式：默认流复制，不重编码。
// 源为 H.264 + AAC 时先尝试混合裁剪（见 runSmart）：纯复制必须从起点之前的关键帧
// 开始，成片会多带一段内容，部分播放器（PotPlayer 硬解等）在这类文件上快进会卡在一帧；
// 混合裁剪只重编码开头到下一个关键帧的一小段，成片首帧就是关键帧，兼容性等同重新编码。
func runFast(ctx context.Context, paths ffmpeg.Paths, req Request, out string, duration float64, ext string, warnings *[]string) error {
	if smartEligible(req) {
		err := runSmart(ctx, paths, req, out, ext)
		if err == nil {
			// 混合裁剪走的是 TS 中间文件拼接，章节与字幕都带不过去。
			// 字幕在 smartEligible 已经挡掉，章节只能在这里说明。
			if req.ChapterCount > 0 {
				*warnings = append(*warnings, "章节信息未保留（混合裁剪以 TS 片段拼接）")
			}
			return nil
		}
		if ctx.Err() != nil {
			return err
		}
		// 混合裁剪不可用时，退回原来的纯复制
	}

	base := []string{"-y", "-ss", fmtTS(req.Start), "-i", req.Src, "-t", fmtTS(duration)}
	common := []string{"-map_metadata", "0", "-map_chapters", "0"}

	if needsFastStart(ext) {
		common = append(common, "-movflags", "+faststart")
	}

	// 首选：所有流全部复制，尽量不丢字幕、章节、附件
	full := append([]string{}, base...)
	full = append(full, "-map", "0", "-c", "copy", "-avoid_negative_ts", "make_zero")
	full = append(full, common...)
	full = append(full, out)

	if err := ffmpeg.Run(ctx, paths.FFmpeg, full); err == nil {
		return nil
	}

	// 回退：只保留视频与音频，明确告知其他内容未保留
	av := append([]string{}, base...)
	av = append(av, "-map", "0:v:0", "-map", "0:a?", "-c", "copy", "-avoid_negative_ts", "make_zero")
	av = append(av, common...)
	av = append(av, out)

	if err := ffmpeg.Run(ctx, paths.FFmpeg, av); err != nil {
		return err
	}
	*warnings = append(*warnings, "部分字幕或附加信息未能保留")
	return nil
}

// 混合裁剪允许重编码的开头长度上限。超过说明关键帧间隔过大，退回纯复制。
const maxSmartHeadSec = 30.0

// 关键帧扫描窗口（秒）。只扫描起点之后的一小段，避免整片扫描。
const keyframeScanWindow = 120.0

// runSmart 混合裁剪：重编码 [start, 下一个关键帧) 这一小段，其后原样复制，最后无损拼接。
// 任何一步失败都返回错误，由调用方退回纯复制。
func runSmart(ctx context.Context, paths ffmpeg.Paths, req Request, out string, ext string) error {
	cut, err := firstKeyframeAfter(ctx, paths.FFprobe, req.Src, req.Start)
	if err != nil {
		return err
	}
	headDur := cut - req.Start
	// 起点已经（几乎）落在关键帧上：纯复制本身就是干净的，无需重编码。
	// 关键帧落在终点之后：整段比一个关键帧间隔还短，同样交给纯复制。
	if headDur <= 0.02 || cut >= req.End-0.05 || headDur > maxSmartHeadSec {
		return fmt.Errorf("不适合混合裁剪")
	}

	// MPEG-TS 中 H.264 参数集会在关键帧附近带入码流，避免 MP4 concat 只沿用头段
	// extradata，导致尾段使用另一套 SPS/PPS 时硬解码器卡住。TS 同时统一到 90 kHz 时间基准。
	head, err := fsutil.CreateTempWithExt(req.Output, ".ts")
	if err != nil {
		return err
	}
	body, err := fsutil.CreateTempWithExt(req.Output, ".ts")
	if err != nil {
		fsutil.RemoveQuiet(head)
		return err
	}
	list, err := fsutil.CreateTempWithExt(req.Output, ".txt")
	if err != nil {
		fsutil.RemoveQuiet(head)
		fsutil.RemoveQuiet(body)
		return err
	}
	defer func() {
		fsutil.RemoveQuiet(head)
		fsutil.RemoveQuiet(body)
		fsutil.RemoveQuiet(list)
	}()

	// 开头：重编码。输入侧 -ss 会精确跳到起点，编码后第一帧是关键帧，时间戳从 0 开始。
	headArgs := []string{
		"-y", "-ss", fmtTS(req.Start), "-i", req.Src, "-t", fmtTS(headDur),
		"-map", "0:v:0", "-map", "0:a?",
	}
	headArgs = append(headArgs, headVideoArgs()...)
	headArgs = append(headArgs,
		"-x264-params", "repeat-headers=1",
		"-c:a", "aac", "-b:a", "192k",
		"-f", "mpegts", "-muxpreload", "0", "-muxdelay", "0",
		"-avoid_negative_ts", "make_zero",
	)
	headArgs = append(headArgs, head)
	if err := ffmpeg.Run(ctx, paths.FFmpeg, headArgs); err != nil {
		return err
	}

	// 其余：起点正好是关键帧，复制后时间戳自然从 0 开始，不会带入多余片段。
	// 这里不能用 -avoid_negative_ts：它会让 FFmpeg 把关键帧之前的画面一并保留，
	// 成片就会多出一段、与开头重编码的部分重复。
	bodyArgs := []string{"-y"}
	// Matroska 的输入前 seek 可能保留关键帧前的包（即使 -avoid_negative_ts），
	// 造成 body 比请求时长多出一个 GOP。非 MP4 容器改用输入后 seek，准确丢弃前置包。
	if needsFastStart(strings.TrimPrefix(strings.ToLower(filepath.Ext(req.Src)), ".")) {
		bodyArgs = append(bodyArgs, "-ss", fmtTS(cut), "-i", req.Src)
	} else {
		bodyArgs = append(bodyArgs, "-i", req.Src, "-ss", fmtTS(cut))
	}
	bodyArgs = append(bodyArgs,
		"-t", fmtTS(req.End-cut),
		"-map", "0:v:0", "-map", "0:a?",
		"-c", "copy", "-bsf:v", "h264_mp4toannexb",
		"-f", "mpegts", "-muxpreload", "0", "-muxdelay", "0",
		"-avoid_negative_ts", "make_zero",
	)
	bodyArgs = append(bodyArgs, body)
	if err := ffmpeg.Run(ctx, paths.FFmpeg, bodyArgs); err != nil {
		return err
	}

	if err := writeConcatList(list, []string{head, body}); err != nil {
		return err
	}
	concatArgs := []string{
		"-y", "-f", "concat", "-safe", "0", "-i", list,
		"-map", "0", "-c", "copy", "-avoid_negative_ts", "make_zero", "-fflags", "+genpts",
	}
	if needsFastStart(ext) {
		// AAC 从 MPEG-TS 解出后需要转回 MP4/MOV 的 AudioSpecificConfig。
		concatArgs = append(concatArgs, "-bsf:a", "aac_adtstoasc")
	}
	if needsFastStart(ext) {
		concatArgs = append(concatArgs, "-movflags", "+faststart")
	}
	concatArgs = append(concatArgs, out)
	return ffmpeg.Run(ctx, paths.FFmpeg, concatArgs)
}

// smartEligible 判断能否使用混合裁剪。只支持 H.264 视频与 AAC（或无）音轨：
// 开头重编码出来的流必须和后面复制的流完全一致才能无损拼接，其它编码一律退回纯复制。
// 有字幕轨时也不走混合方式，避免字幕被静默丢弃。
func smartEligible(req Request) bool {
	if req.SubtitleCount > 0 {
		return false
	}
	switch strings.ToLower(req.VideoCodec) {
	case "h264", "avc1":
	default:
		return false
	}
	if req.AudioCodec == "" {
		return true
	}
	return strings.ToLower(req.AudioCodec) == "aac"
}

// headVideoArgs 返回 H.264 开头片段的编码参数。
func headVideoArgs() []string {
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "18"}
}

// firstKeyframeAfter 返回视频流中第一个不早于 t 的关键帧时间。
func firstKeyframeAfter(ctx context.Context, bin, src string, t float64) (float64, error) {
	if t < 0 {
		t = 0
	}
	args := []string{
		"-v", "error",
		"-select_streams", "v:0",
		"-skip_frame", "nokey",
		"-show_entries", "frame=pts_time",
		"-of", "csv=p=0",
		"-read_intervals", fmt.Sprintf("%.3f%%+%.0f", t, keyframeScanWindow),
		src,
	}
	out, err := ffmpeg.Output(ctx, bin, args...)
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
		if line == "" || line == "N/A" {
			continue
		}
		v, err := strconv.ParseFloat(line, 64)
		if err != nil {
			continue
		}
		if v >= t-0.02 {
			return v, nil
		}
	}
	return 0, fmt.Errorf("起点之后 %.0f 秒内未找到关键帧", keyframeScanWindow)
}

// writeConcatList 写 ffmpeg concat 列表文件。
// 路径统一写成正斜杠：Windows 的反斜杠会被 concat 解复用器当成转义字符。
func writeConcatList(path string, files []string) error {
	var b strings.Builder
	for _, f := range files {
		b.WriteString("file '")
		b.WriteString(strings.ReplaceAll(filepath.ToSlash(f), "'", `'\''`))
		b.WriteString("'\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

// needsFastStart 判断该容器是否需要把索引移到文件头部。
func needsFastStart(ext string) bool {
	return ext == "mp4" || ext == "mov" || ext == "m4v"
}

// chapterCapable 判断容器能否承载章节。
func chapterCapable(ext string) bool {
	return ext == "mkv" || needsFastStart(ext)
}

// subtitleTextCodecs 是可以转成 MP4 mov_text 的文本字幕编码。
// 位图字幕（PGS / DVD sub）不在其中：mov_text 装不了，只能明确告知丢弃。
var subtitleTextCodecs = map[string]bool{
	"subrip": true, "srt": true, "ass": true, "ssa": true,
	"webvtt": true, "mov_text": true, "text": true,
	"subviewer": true, "microdvd": true,
}

// exactSubtitleArgs 计算精准模式的字幕映射参数，并把因此产生的变化写进警告。
//
// 三种结局：
//   - MKV：能 copy 的一律 copy（MKV 极宽容，只有 mov_text 装不进去）；
//   - MP4/MOV/M4V：文本字幕统一转 mov_text，样式会丢，按需告警；
//   - 其它容器（webm/avi/ts/flv/wmv）：不承载字幕，明确告知丢弃。
//
// 以前只有 MKV 分支有 -map 0:s?，其余容器静默丢掉字幕，返回的 warnings 还是空数组。
func exactSubtitleArgs(req Request, ext string) ([]string, []string) {
	if req.SubtitleCount <= 0 {
		return nil, nil
	}
	// 只有数量、没有编码（老调用方或 probe 未给出）：沿用最保守的老行为。
	if len(req.SubtitleCodecs) == 0 {
		if ext == "mkv" {
			return []string{"-map", "0:s?", "-c:s", "copy"}, nil
		}
		return nil, []string{"字幕未保留（该输出格式不支持内嵌字幕）"}
	}
	if len(req.SubtitleCodecs) != req.SubtitleCount {
		// 编码清单不完整时不敢猜哪条能留，按整体不支持处理。
		if ext == "mkv" {
			return []string{"-map", "0:s?", "-c:s", "copy"}, nil
		}
		return nil, []string{"字幕未保留（无法确认字幕格式是否兼容该输出）"}
	}

	keep := make([]int, 0, len(req.SubtitleCodecs))
	dropped, converted := 0, 0
	for i, codec := range req.SubtitleCodecs {
		c := strings.ToLower(codec)
		if ext == "mkv" {
			if c != "mov_text" {
				keep = append(keep, i)
			} else {
				dropped++
			}
			continue
		}
		if needsFastStart(ext) && subtitleTextCodecs[c] {
			keep = append(keep, i)
			if c != "mov_text" {
				converted++
			}
			continue
		}
		dropped++
	}

	args := make([]string, 0, len(keep)*2+2)
	for _, i := range keep {
		args = append(args, "-map", fmt.Sprintf("0:s:%d", i))
	}
	var warnings []string
	if len(keep) > 0 {
		if ext == "mkv" {
			args = append(args, "-c:s", "copy")
		} else {
			args = append(args, "-c:s", "mov_text")
		}
	}
	if converted > 0 {
		warnings = append(warnings, "字幕已转为 mov_text，样式可能丢失")
	}
	if dropped > 0 {
		if needsFastStart(ext) {
			warnings = append(warnings, fmt.Sprintf("%d 条图形字幕未保留（MP4/MOV 只支持文本字幕）", dropped))
		} else {
			warnings = append(warnings, fmt.Sprintf("%d 条字幕未保留（该输出格式不支持内嵌字幕）", dropped))
		}
	}
	return args, warnings
}

// runExact 精准模式：固定高质量重编码，严格按所选时间裁剪。
func runExact(ctx context.Context, bin string, req Request, out string, duration float64, ext string,
	warnings *[]string, onProgress func(Progress)) error {

	args := []string{
		"-y",
		"-ss", fmtTS(req.Start), "-i", req.Src,
		"-t", fmtTS(duration),
		"-map", "0:v:0", "-map", "0:a?",
		"-c:v", "libx264", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "192k",
		"-map_metadata", "0",
	}

	// 字幕与章节：能留的留、能转的转，留不下的必须写进 warnings。
	// 以前只在 MKV 里映射字幕，MP4/MOV 直接丢掉且不吭声，用户以为保住了。
	subArgs, subWarnings := exactSubtitleArgs(req, ext)
	args = append(args, subArgs...)
	*warnings = append(*warnings, subWarnings...)
	if req.ChapterCount > 0 && chapterCapable(ext) {
		args = append(args, "-map_chapters", "0")
	} else if req.ChapterCount > 0 {
		*warnings = append(*warnings, "章节信息未保留（该输出格式不支持章节）")
	}

	if needsFastStart(ext) {
		args = append(args, "-movflags", "+faststart")
	}

	args = append(args, "-progress", "pipe:1", "-nostats", out)

	cmd, stdout, err := ffmpeg.Start(ctx, bin, args)
	if err != nil {
		return err
	}

	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		if onProgress == nil {
			_, _ = io.Copy(io.Discard, stdout)
			return
		}
		readProgress(stdout, duration, onProgress)
	}()

	runErr := cmd.Wait(ctx)
	<-progressDone
	return runErr
}

// readProgress 解析 ffmpeg -progress 输出并回调百分比与预计剩余时间。
func readProgress(r io.Reader, totalDur float64, onProgress func(Progress)) {
	scanner := bufio.NewScanner(r)
	start := time.Now()
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "out_time_us=") {
			v, err := strconv.ParseFloat(strings.TrimPrefix(line, "out_time_us="), 64)
			if err != nil || totalDur <= 0 {
				continue
			}
			sec := v / 1e6
			percent := sec / totalDur * 100
			if percent < 0 {
				percent = 0
			}
			if percent > 99.5 {
				percent = 99.5
			}
			elapsed := time.Since(start).Seconds()
			var eta float64
			if percent > 1 {
				eta = elapsed * (100 - percent) / percent
			}
			onProgress(Progress{Percent: percent, ETASec: eta})
		}
	}
}

// readable 是「一句人话 + 原始错误链」的包装。
// Error() 只返回给用户看的那句，Unwrap 保留 *ffmpeg.Error，
// 这样 UI 的提示干净，技术详情仍由 ffmpeg.OutputOf 取得到。
type readable struct {
	msg string
	err error
}

func (e *readable) Error() string { return e.msg }
func (e *readable) Unwrap() error { return e.err }

// readableError 把 FFmpeg 错误转成一行可读原因，同时保留原始错误链。
//
// 以前这里造一个全新 error，原始 *ffmpeg.Error 被丢掉，app.go 靠
// ffmpeg.OutputOf(err) 取的「技术详情」永远是空串。也不能简单用 %w 拼后缀：
// 那会把 "exit status 1" 之类贴到用户看到的提示后面。
func readableError(err error) error {
	detail := ffmpeg.OutputOf(err)
	lower := strings.ToLower(detail + " " + err.Error())
	switch {
	// 只看明确的 ENOSPC 文案：以前还匹配裸 "disk"，/Volumes/Disk2/... 这种
	// 路径会被误报成磁盘空间不足，把真正的问题盖掉。
	case strings.Contains(lower, "no space left"),
		strings.Contains(lower, "not enough space"),
		strings.Contains(lower, "disk full"):
		return &readable{"裁剪失败，磁盘空间不足", err}
	case strings.Contains(lower, "permission"), strings.Contains(lower, "denied"):
		return &readable{"裁剪失败，没有写入该位置的权限", err}
	case strings.Contains(lower, "invalid data"), strings.Contains(lower, "error while decoding"):
		return &readable{"裁剪失败，视频数据有问题", err}
	case strings.Contains(lower, "exit status 1"):
		return &readable{"裁剪失败，FFmpeg 无法处理该视频", err}
	default:
		return &readable{"裁剪失败，请重试或改用精准模式", err}
	}
}

// fmtTS 把秒数格式化为 FFmpeg 接受的时间戳。
func fmtTS(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%.3f", sec)
}
