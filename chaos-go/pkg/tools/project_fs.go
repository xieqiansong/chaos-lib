package tools

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func RemoveDirSafe(path string) error {
	return forceRemoveAll(path)
}

func forceRemoveAll(path string) error {
	const maxAttempts = 3
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if _, err := os.Stat(path); err != nil {
			return nil
		}

		clearReadOnly(path)

		if runtime.GOOS == "windows" {
			lastErr = rmdirWindows(path)
		} else {
			lastErr = os.RemoveAll(path)
		}

		if _, err := os.Stat(path); err != nil {
			return nil
		}

		time.Sleep(time.Duration(200*(attempt+1)) * time.Millisecond)
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("目录删除后仍然存在，可能有进程（编辑器 / git fsmonitor / 杀毒软件）占用: %s", path)
	}
	return lastErr
}

func clearReadOnly(root string) {
	_ = filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		_ = os.Chmod(p, 0o700)
		return nil
	})
}

func rmdirWindows(path string) error {
	// 清属性后直接用标准库的原生删除，替代两次 cmd 子进程调用。
	clearReadOnly(path)
	if err := os.RemoveAll(path); err != nil {
		if _, statErr := os.Stat(path); statErr != nil {
			return nil
		}
		return fmt.Errorf("删除目录失败: %w", err)
	}
	return nil
}

func MoveProjectFolder(oldAbs, newAbs string) error {
	if oldAbs == newAbs {
		return nil
	}
	if info, err := os.Stat(oldAbs); err != nil || !info.IsDir() {

		return nil
	}
	if _, err := os.Stat(newAbs); err == nil {
		return fmt.Errorf("目标目录已存在: %s", newAbs)
	}

	if parent := filepath.Dir(newAbs); parent != "" {
		if mkErr := os.MkdirAll(parent, 0o755); mkErr != nil {
			return fmt.Errorf("创建目标父目录失败: %v", mkErr)
		}
	}

	if cerr := copyDir(oldAbs, newAbs); cerr != nil {

		_ = RemoveDirSafe(newAbs)
		return fmt.Errorf("复制目录失败: %v", cerr)
	}
	return nil
}

func copyDir(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, srcInfo.Mode()|0o700); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			if cerr := copyDir(srcPath, dstPath); cerr != nil {
				return cerr
			}
			continue
		}

		if cerr := copyFile(srcPath, dstPath); cerr != nil {
			return cerr
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return err
	}

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
