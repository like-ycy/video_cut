//go:build linux

package fsutil

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// PublishNoReplace 原子发布临时文件；目标已存在时不会覆盖。
func PublishNoReplace(tmp, final string) error {
	err := unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, final, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EEXIST) {
		return ErrTargetExists
	}
	if err != nil {
		return fmt.Errorf("无法安全发布文件: %w", err)
	}
	return nil
}

// ReplaceFile 原子地把 tmp 替换到 final，final 可以是正在打开的源文件。
// 临时文件由 os.CreateTemp 创建（0600），替换前恢复原文件的权限位。
func ReplaceFile(tmp, final string) error {
	if info, err := os.Stat(final); err == nil {
		_ = os.Chmod(tmp, info.Mode().Perm())
	}
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf("无法安全替换文件: %w", err)
	}
	return nil
}
