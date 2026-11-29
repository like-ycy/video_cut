package ffmpeg

import "fmt"

// stderrTailLimit 是保留的 stderr 尾部大小。
//
// FFmpeg 的诊断信息集中在末尾（编码器报错、容器错误都在最后几行），
// 前面多是逐帧警告。碰到损坏输入时解码头会持续刷屏，无上限的 bytes.Buffer
// 能几百 MB 地吃内存，这里只留尾部固定容量。
const stderrTailLimit = 64 << 10

// tailBuffer 是只保留最后 limit 字节的 io.Writer。
//
// 并发说明：exec 保证写完 stderr 之后 cmd.Wait 才返回，而 Error.Output
// 只在 Wait 返回后读取，因此不需要加锁——加锁反而会在每个日志片段上抢一次。
type tailBuffer struct {
	buf       []byte
	limit     int
	truncated bool
}

func newTailBuffer() *tailBuffer {
	return &tailBuffer{limit: stderrTailLimit}
}

// Write 实现 io.Writer，永远返回 len(p)，不向 FFmpeg 报错。
func (t *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if n >= t.limit {
		// 单次写入就超过上限：只留这一段尾部，前面的整段丢掉。
		t.buf = append(t.buf[:0], p[n-t.limit:]...)
		t.truncated = true
		return n, nil
	}
	if overflow := len(t.buf) + n - t.limit; overflow > 0 {
		// 从头丢 overflow 字节，保留最近的窗口。目标区间在源之前，append 按 memmove 语义安全。
		t.buf = append(t.buf[:0], t.buf[overflow:]...)
		t.truncated = true
	}
	t.buf = append(t.buf, p...)
	return n, nil
}

// String 返回保留的诊断文本，被截断时带上标记，避免误以为这就是完整日志。
func (t *tailBuffer) String() string {
	if t.truncated {
		return fmt.Sprintf("[日志过大，仅保留末尾 %dKB]\n%s", t.limit>>10, t.buf)
	}
	return string(t.buf)
}
