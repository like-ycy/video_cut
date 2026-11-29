package ffmpeg

import (
	"context"
	"errors"
	"io"
	"os/exec"
)

// Process 是带 stderr 捕获的已启动进程。
type Process struct {
	cmd    *exec.Cmd
	stderr *tailBuffer
}

// Start 启动一个可从 stdout 读取进度的进程（用于 ffmpeg -progress pipe:1）。
func Start(ctx context.Context, bin string, args []string) (*Process, io.ReadCloser, error) {
	cmd := Command(ctx, bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	process := &Process{cmd: cmd, stderr: newTailBuffer()}
	cmd.Stderr = process.stderr
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return process, stdout, nil
}

// Wait 等待进程结束，保留 FFmpeg 的 stderr，并优先返回取消原因。
func (p *Process) Wait(ctx context.Context) error {
	if err := p.cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &Error{Err: err, Output: p.stderr.String()}
	}
	return nil
}

// Run 执行 ffmpeg / ffprobe 并等待结束，返回组合后的错误输出（用于技术详情）。
func Run(ctx context.Context, bin string, args []string) error {
	cmd := Command(ctx, bin, args...)
	stderr := newTailBuffer()
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &Error{Err: err, Output: stderr.String()}
	}
	return nil
}

// Output 执行 ffprobe 并返回其标准输出（用于读取关键帧、时长等信息）。
func Output(ctx context.Context, bin string, args ...string) ([]byte, error) {
	cmd := Command(ctx, bin, args...)
	stderr := newTailBuffer()
	cmd.Stderr = stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Err: err, Output: stderr.String()}
	}
	return out, nil
}

// Error 携带 FFmpeg 原始输出的错误类型。
type Error struct {
	Err    error
	Output string
}

// Error 实现 error 接口，仅返回可读摘要，不含 FFmpeg 原始日志。
func (e *Error) Error() string {
	return e.Err.Error()
}

// Unwrap 返回底层错误。
func (e *Error) Unwrap() error { return e.Err }

// OutputOf 从错误中提取 FFmpeg 原始输出，供"技术详情"展示。
//
// 必须用 errors.As 而不是裸类型断言：调用方会把 *Error 包进自己的业务错误
// （%w 包装），裸断言只能在顶层拿到 *Error，包装一层就永远返回空串。
func OutputOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Output
	}
	return ""
}
