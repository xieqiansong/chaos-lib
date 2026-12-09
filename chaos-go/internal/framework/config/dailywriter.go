package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// DailyWriter 是一个 io.Writer，按日期自动切换日志文件，并清理过期日志。
// basePath 形如 "logs/app.log"，实际写入文件为 "logs/app-2026-12-09.log"。
// retentionDays <= 0 表示不清理。
type DailyWriter struct {
	mu            sync.Mutex
	basePath      string   // 原始配置路径，如 "logs/app.log"
	stem          string   // 不含扩展名的基础名，如 "logs/app"
	ext           string   // 扩展名（含点），如 ".log"；无扩展名则为空
	dir           string   // 目录部分
	retentionDays int
	currentFile   *os.File
	currentDate   string // YYYY-MM-DD
}

// NewDailyWriter 创建一个按天轮转的日志 Writer。
func NewDailyWriter(basePath string, retentionDays int) (*DailyWriter, error) {
	absPath, err := filepath.Abs(basePath)
	if err != nil {
		return nil, fmt.Errorf("resolve log path: %w", err)
	}

	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create log dir %s: %w", dir, err)
	}

	ext := filepath.Ext(absPath)
	stem := strings.TrimSuffix(absPath, ext)

	dw := &DailyWriter{
		basePath:      absPath,
		stem:          stem,
		ext:           ext,
		dir:           dir,
		retentionDays: retentionDays,
	}

	if err := dw.rotate(); err != nil {
		return nil, err
	}

	if retentionDays > 0 {
		go dw.cleanupLoop()
	}
	return dw, nil
}

// Write 实现 io.Writer。
func (dw *DailyWriter) Write(p []byte) (int, error) {
	dw.mu.Lock()
	defer dw.mu.Unlock()

	today := time.Now().Format("2006-01-02")
	if today != dw.currentDate {
		if err := dw.rotate(); err != nil {
			return 0, err
		}
	}
	return dw.currentFile.Write(p)
}

// Close 关闭当前文件。
func (dw *DailyWriter) Close() error {
	dw.mu.Lock()
	defer dw.mu.Unlock()
	if dw.currentFile != nil {
		return dw.currentFile.Close()
	}
	return nil
}

// rotate 关闭旧文件、打开当天的新文件（调用方需持锁）。
func (dw *DailyWriter) rotate() error {
	today := time.Now().Format("2006-01-02")
	target := fmt.Sprintf("%s-%s%s", dw.stem, today, dw.ext)

	if dw.currentFile != nil {
		_ = dw.currentFile.Close()
		dw.currentFile = nil
	}

	f, err := os.OpenFile(target, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open daily log %s: %w", target, err)
	}
	dw.currentFile = f
	dw.currentDate = today
	return nil
}

// cleanupLoop 定时清理过期日志文件。启动时立即清理一次，之后每天 00:05 执行。
func (dw *DailyWriter) cleanupLoop() {
	dw.cleanupOnce()

	for {
		// 计算到下一个 00:05 的间隔
		now := time.Now()
		next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 5, 0, 0, now.Location())
		time.Sleep(time.Until(next))
		dw.cleanupOnce()
	}
}

// logFileRegex 匹配 stem-YYYY-MM-DD.ext 格式的日志文件。
// stem 是转义后的基础路径（不含扩展名），取文件名部分做匹配。
func (dw *DailyWriter) buildRegex() *regexp.Regexp {
	stemName := filepath.Base(dw.stem)
	pattern := fmt.Sprintf(`^%s-(\d{4}-\d{2}-\d{2})%s$`, regexp.QuoteMeta(stemName), regexp.QuoteMeta(dw.ext))
	return regexp.MustCompile(pattern)
}

// cleanupOnce 扫描日志目录，删除超过 retentionDays 的过期文件。
func (dw *DailyWriter) cleanupOnce() {
	if dw.retentionDays <= 0 {
		return
	}

	entries, err := os.ReadDir(dw.dir)
	if err != nil {
		return
	}

	re := dw.buildRegex()
	cutoff := time.Now().AddDate(0, 0, -dw.retentionDays)
	cutoffStr := cutoff.Format("2006-01-02")

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := re.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		if m[1] < cutoffStr {
			path := filepath.Join(dw.dir, e.Name())
			_ = os.Remove(path)
		}
	}
}

// _ 确保 DailyWriter 实现 io.Writer（编译期断言）。
var _ io.Writer = (*DailyWriter)(nil)

// 保留工具函数：按日期排序日志文件（供外部调试/运维接口使用）。
func listLogFiles(dw *DailyWriter) ([]string, error) {
	entries, err := os.ReadDir(dw.dir)
	if err != nil {
		return nil, err
	}
	re := dw.buildRegex()
	var files []string
	for _, e := range entries {
		if !e.IsDir() && re.MatchString(e.Name()) {
			files = append(files, filepath.Join(dw.dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}
