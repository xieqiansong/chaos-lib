//go:build windows

package tools

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// accessDelete 是 Win32 的 DELETE 访问权限；用最小权限探测目标是否可被删除。
const accessDelete = 0x00010000

// DirSnapshot 是目录树的一次只读快照，用于搬迁前的空间估算、完整性校验和占用探测。
type DirSnapshot struct {
	FileCount     int               `json:"FileCount"`
	TotalBytes    int64             `json:"TotalBytes"`
	Files         map[string]int64  `json:"-"`
	Links         map[string]string `json:"-"`
	Occupied      []string          `json:"Occupied"`
	ReparsePoints []string          `json:"ReparsePoints"`
	LatestFile    string            `json:"LatestFile"`
}

// ScanDir 扫描目录树，统计文件数/字节数、识别重解析点；checkOccupied 为真时同时探测
// 每个文件与目录是否可被删除（被其他进程以不含 FILE_SHARE_DELETE 的方式打开即视为占用）。
// 探测只打开句柄并立即关闭，不读文件内容、不修改任何数据。
func ScanDir(root string, checkOccupied bool) (*DirSnapshot, error) {
	snap := &DirSnapshot{
		Files: make(map[string]int64),
		Links: make(map[string]string),
	}
	var latestMod int64
	root = filepath.Clean(root)

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel == "." {
			if checkOccupied && !canDelete(p) {
				snap.Occupied = append(snap.Occupied, rel)
			}
			return nil
		}
		rel = filepath.ToSlash(rel)

		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			snap.ReparsePoints = append(snap.ReparsePoints, rel)
			if li, err := GetLinkInfo(p); err == nil && li.IsLink {
				snap.Links[rel] = li.Target
			}
		}

		if d.IsDir() {
			if checkOccupied && !canDelete(p) {
				snap.Occupied = append(snap.Occupied, rel)
			}
			return nil
		}

		snap.FileCount++
		snap.TotalBytes += info.Size()
		snap.Files[rel] = info.Size()
		if info.ModTime().UnixNano() > latestMod {
			latestMod = info.ModTime().UnixNano()
			snap.LatestFile = rel
		}
		if checkOccupied && !canDelete(p) {
			snap.Occupied = append(snap.Occupied, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return snap, nil
}

// canDelete 请求 DELETE 权限打开路径并立即关闭，用于判断是否存在会阻止删除的进程句柄。
func canDelete(p string) bool {
	ptr, err := windows.UTF16PtrFromString(winLongPath(p))
	if err != nil {
		return false
	}
	flags := uint32(windows.FILE_FLAG_BACKUP_SEMANTICS | windows.FILE_FLAG_OPEN_REPARSE_POINT)
	h, err := windows.CreateFile(
		ptr,
		accessDelete,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		flags,
		0,
	)
	if err != nil {
		// 只读文件本身不会阻止 robocopy /MIR 删除，但会让 DELETE 权限请求返回
		// ERROR_ACCESS_DENIED；只有共享冲突或真正的权限不足才视为占用。
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			if attrs, aerr := windows.GetFileAttributes(ptr); aerr == nil && attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
				return true
			}
		}
		return false
	}
	return windows.CloseHandle(h) == nil
}

// winLongPath 为绝对路径补 \\?\ 前缀，避免长路径与 Win32 MAX_PATH 限制。
func winLongPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	if filepath.IsAbs(p) {
		return `\\?\` + p
	}
	return p
}

// AvailableBytes 返回指定路径所在卷的可用字节数。路径尚不存在时向上查找已存在的祖先。
func AvailableBytes(path string) (int64, error) {
	vol := filepath.VolumeName(path)
	if vol == "" {
		return 0, fmt.Errorf("无法识别路径所在卷: %s", path)
	}
	p, err := windows.UTF16PtrFromString(vol + string(filepath.Separator))
	if err != nil {
		return 0, err
	}
	var freeBytes, totalBytes, totalFreeBytes uint64
	if err := windows.GetDiskFreeSpaceEx(p, &freeBytes, &totalBytes, &totalFreeBytes); err != nil {
		return 0, fmt.Errorf("查询磁盘可用空间失败: %w", err)
	}
	return int64(freeBytes), nil
}

// SnapshotsEqual 逐文件比对两份快照是否一致（相对路径、大小及重解析点目标）。
func SnapshotsEqual(a, b *DirSnapshot) bool {
	if a == nil || b == nil {
		return false
	}
	if a.FileCount != b.FileCount || a.TotalBytes != b.TotalBytes || len(a.Files) != len(b.Files) {
		return false
	}
	for rel, size := range a.Files {
		if other, ok := b.Files[rel]; !ok || other != size {
			return false
		}
	}
	if len(a.Links) != len(b.Links) {
		return false
	}
	for rel, target := range a.Links {
		if other, ok := b.Links[rel]; !ok || !strings.EqualFold(other, target) {
			return false
		}
	}
	return true
}

// IsPathOccupied 探测单个路径是否存在阻止删除的占用。
func IsPathOccupied(p string) bool {
	return !canDelete(p)
}
