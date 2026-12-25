//go:build !windows

package tools

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// DirSnapshot 是目录树的一次只读快照（非 Windows 降级实现）。
type DirSnapshot struct {
	FileCount     int               `json:"FileCount"`
	TotalBytes    int64             `json:"TotalBytes"`
	Files         map[string]int64  `json:"-"`
	Links         map[string]string `json:"-"`
	Occupied      []string          `json:"Occupied"`
	ReparsePoints []string          `json:"ReparsePoints"`
	LatestFile    string            `json:"LatestFile"`
}

func ScanDir(root string, checkOccupied bool) (*DirSnapshot, error) {
	snap := &DirSnapshot{Files: map[string]int64{}, Links: map[string]string{}}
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
			return nil
		}
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			snap.ReparsePoints = append(snap.ReparsePoints, rel)
			return nil
		}
		if d.IsDir() {
			return nil
		}
		snap.FileCount++
		snap.TotalBytes += info.Size()
		snap.Files[rel] = info.Size()
		snap.LatestFile = rel
		return nil
	})
	return snap, err
}

func AvailableBytes(path string) (int64, error) { return 0, errors.New("仅 Windows 支持磁盘可用空间查询") }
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
	return true
}
func IsPathOccupied(p string) bool { return false }
