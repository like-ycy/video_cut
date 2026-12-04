//go:build windows

package fsutil

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
)

// PublishNoReplace 原子发布临时文件；目标已存在时不会覆盖。
func PublishNoReplace(tmp, final string) error {
	from, err := windows.UTF16PtrFromString(tmp)
	if err != nil {
		return fmt.Errorf("无法安全发布文件: %w", err)
	}
	to, err := windows.UTF16PtrFromString(final)
	if err != nil {
		return fmt.Errorf("无法安全发布文件: %w", err)
	}
	err = windows.MoveFileEx(from, to, 0)
	if errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return ErrTargetExists
	}
	if err != nil {
		return fmt.Errorf("无法安全发布文件: %w", err)
	}
	return nil
}

// ReplaceFile 原子地把 tmp 替换到 final，final 可以是正在打开的源文件。
// 预览服务可能还有 Range 请求未释放句柄，遇到共享冲突时短暂重试。
func ReplaceFile(tmp, final string) error {
	from, err := windows.UTF16PtrFromString(tmp)
	if err != nil {
		return fmt.Errorf("无法安全替换文件: %w", err)
	}
	to, err := windows.UTF16PtrFromString(final)
	if err != nil {
		return fmt.Errorf("无法安全替换文件: %w", err)
	}

	var last error
	for i := 0; i < 10; i++ {
		last = windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING)
		if last == nil {
			return nil
		}
		if !errors.Is(last, windows.ERROR_SHARING_VIOLATION) && !errors.Is(last, windows.ERROR_ACCESS_DENIED) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("无法安全替换文件: %w", last)
}
