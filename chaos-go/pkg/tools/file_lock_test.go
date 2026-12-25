package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanDirAndSnapshotsEqual(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.bin"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "b.bin"), make([]byte, 25), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := ScanDir(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if snap.FileCount != 2 || snap.TotalBytes != 125 {
		t.Fatalf("目录统计不正确: %+v", snap)
	}

	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "a.bin"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(other, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "sub", "b.bin"), make([]byte, 25), 0o644); err != nil {
		t.Fatal(err)
	}
	equal, err := ScanDir(other, false)
	if err != nil {
		t.Fatal(err)
	}
	if !SnapshotsEqual(snap, equal) {
		t.Fatal("相同内容的两份快照应判等")
	}

	if err := os.WriteFile(filepath.Join(other, "sub", "b.bin"), make([]byte, 26), 0o644); err != nil {
		t.Fatal(err)
	}
	diff, err := ScanDir(other, false)
	if err != nil {
		t.Fatal(err)
	}
	if SnapshotsEqual(snap, diff) {
		t.Fatal("文件大小不同时快照不应判等")
	}
}
