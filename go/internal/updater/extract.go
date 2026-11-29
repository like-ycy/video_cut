package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// extractUpdatePackage 按扩展名解压更新包到 destDir。
// 支持 .zip（当前约定）与 .tar.gz（兼容旧 Release）。
func extractUpdatePackage(pkgPath, destDir string) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("创建解压目录失败: %w", err)
	}
	name := strings.ToLower(filepath.Base(pkgPath))
	switch {
	case strings.HasSuffix(name, ".zip"):
		return extractZip(pkgPath, destDir)
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		return extractTarGz(pkgPath, destDir)
	default:
		return fmt.Errorf("不支持的更新包格式: %s", filepath.Base(pkgPath))
	}
}

// extractAttempt 是一次「调系统工具解压」的尝试。
type extractAttempt struct {
	bin  string
	args []string
}

// runAttempts 依次尝试各系统工具，每次尝试前清空目标目录；任一成功即返回 true。
//
// 必须先清空：ditto 解了一半失败、接着 unzip 在同一个半成品目录里继续，
// 得到的树是两次解压叠加的结果，既不是旧包也不是新包。失败后污染目录
// 继续回退，比直接失败更危险。
func runAttempts(destDir string, attempts []extractAttempt) (bool, error) {
	for _, a := range attempts {
		if err := resetDir(destDir); err != nil {
			return false, err
		}
		cmd := exec.Command(a.bin, a.args...)
		if err := cmd.Run(); err == nil {
			return true, nil
		}
	}
	return false, nil
}

// resetDir 清空目录内容但保留目录本身。
func resetDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(dir, 0o755)
		}
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// extractTarGz 解压 tar.gz 到 destDir。
// 优先使用系统 tar，以更好保留 macOS .app 的权限与符号链接；失败时回退到纯 Go 解压。
func extractTarGz(pkgPath, destDir string) error {
	var attempts []extractAttempt
	if tarPath, err := exec.LookPath("tar"); err == nil {
		attempts = append(attempts, extractAttempt{tarPath, []string{"-xzf", pkgPath, "-C", destDir}})
	}
	ok, err := runAttempts(destDir, attempts)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if err := resetDir(destDir); err != nil {
		return err
	}
	return extractTarGzGo(pkgPath, destDir)
}

func extractTarGzGo(pkgPath, destDir string) error {
	f, err := os.Open(pkgPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		target, err := safeJoin(destDir, hdr.Name)
		if err != nil {
			return err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := ensureParentInside(destDir, target); err != nil {
				return err
			}
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := ensureParentInside(destDir, target); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := ensureParentInside(destDir, target); err != nil {
				return err
			}
			// 链接目标必须在解压目录内，否则后续条目能借它写到目录外。
			// 合法的 .app framework 相对链接（../Frameworks/...）解析后仍在根内，照旧允许。
			if !linkWithinRoot(destDir, target, hdr.Linkname) {
				return fmt.Errorf("更新包里的符号链接指向解压目录之外: %s -> %s", hdr.Name, hdr.Linkname)
			}
			_ = os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		default:
			// 忽略设备文件、FIFO 等更新包中不应出现的类型
		}
	}
	return nil
}

// extractZip 解压 zip 到 destDir。
// 优先系统工具以更好还原权限与符号链接；失败时回退到 Go archive/zip。
func extractZip(pkgPath, destDir string) error {
	var attempts []extractAttempt
	// macOS：ditto 对 .app 内符号链接/扩展属性最稳妥
	if ditto, err := exec.LookPath("ditto"); err == nil {
		attempts = append(attempts, extractAttempt{ditto, []string{"-x", "-k", pkgPath, destDir}})
	}
	// 常见系统 unzip
	if unzip, err := exec.LookPath("unzip"); err == nil {
		attempts = append(attempts, extractAttempt{unzip, []string{"-qq", "-o", pkgPath, "-d", destDir}})
	}
	// Windows / 部分环境的 bsdtar 也能解 zip
	if tarPath, err := exec.LookPath("tar"); err == nil {
		attempts = append(attempts, extractAttempt{tarPath, []string{"-xf", pkgPath, "-C", destDir}})
	}
	ok, err := runAttempts(destDir, attempts)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if err := resetDir(destDir); err != nil {
		return err
	}
	return extractZipGo(pkgPath, destDir)
}

func extractZipGo(pkgPath, destDir string) error {
	r, err := zip.OpenReader(pkgPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		target, err := safeJoin(destDir, f.Name)
		if err != nil {
			return err
		}

		mode := f.Mode()
		if f.FileInfo().IsDir() {
			if err := ensureParentInside(destDir, target); err != nil {
				return err
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}

		if mode&fs.ModeSymlink != 0 {
			if err := ensureParentInside(destDir, target); err != nil {
				return err
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			linkTarget, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			if !linkWithinRoot(destDir, target, string(linkTarget)) {
				return fmt.Errorf("更新包里的符号链接指向解压目录之外: %s -> %s", f.Name, linkTarget)
			}
			_ = os.Remove(target)
			if err := os.Symlink(string(linkTarget), target); err != nil {
				return err
			}
			continue
		}

		if err := ensureParentInside(destDir, target); err != nil {
			return err
		}
		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			return err
		}
		if _, copyErr := io.Copy(out, rc); copyErr != nil {
			rc.Close()
			out.Close()
			return copyErr
		}
		if err := rc.Close(); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
	}
	return nil
}

func safeJoin(base, name string) (string, error) {
	target := filepath.Join(base, filepath.FromSlash(name))
	cleanBase := filepath.Clean(base)
	cleanTarget := filepath.Clean(target)
	if cleanTarget != cleanBase && !strings.HasPrefix(cleanTarget, cleanBase+string(filepath.Separator)) {
		return "", fmt.Errorf("非法压缩包路径: %s", name)
	}
	return target, nil
}

// lexicalWithin 只做字面比较，不跟随符号链接。
func lexicalWithin(root, target string) bool {
	cleanRoot := filepath.Clean(root)
	cleanTarget := filepath.Clean(target)
	return cleanTarget == cleanRoot ||
		strings.HasPrefix(cleanTarget, cleanRoot+string(filepath.Separator))
}

// linkWithinRoot 判断符号链接「会指向哪里」，按链接所在目录解析成绝对路径后再比对。
//
// 只做字面解析、不要求目标已存在：更新包里 Versions/Current -> A 这种链接，
// 目标可能排在后面的条目里，先 EvalSymlinks 会把合法链接也拒掉。
func linkWithinRoot(root, linkPath, linkTarget string) bool {
	if strings.TrimSpace(linkTarget) == "" {
		return false
	}
	if filepath.IsAbs(linkTarget) {
		return lexicalWithin(root, linkTarget)
	}
	return lexicalWithin(root, filepath.Join(filepath.Dir(linkPath), filepath.FromSlash(linkTarget)))
}

// ensureParentInside 在创建条目之前，确认父目录解析符号链接后仍在 root 内。
//
// safeJoin 只能拦住字面上的 ../。真正的逃逸来自「先建链接再写文件」：
// 压缩包里放 escape -> ../outside，再放 escape/proof.txt，字面路径完全合法，
// 但 os.OpenFile 会顺着 escape 写到目标目录之外。父目录此刻已经存在，
// 所以这里可以安心用 EvalSymlinks 拿真实路径。
func ensureParentInside(root, target string) error {
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("无法解析解压目录: %w", err)
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return fmt.Errorf("无法解析条目父目录: %w", err)
	}
	if resolvedParent != resolvedRoot &&
		!strings.HasPrefix(resolvedParent, resolvedRoot+string(filepath.Separator)) {
		return fmt.Errorf("压缩包条目写到解压目录之外: %s", target)
	}
	return nil
}
