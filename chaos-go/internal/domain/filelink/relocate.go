package filelink

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"chaos-go/pkg/tools"
)

const (
	jobRunning   = "running"
	jobSucceeded = "succeeded"
	jobFailed    = "failed"
	jobCanceled  = "canceled"
)

var (
	ErrJobRunning  = errors.New("已有搬迁任务正在执行，请等待完成")
	ErrJobNotFound = errors.New("搬迁任务不存在")
)

type RelocateRequest struct {
	OriginPath      string `json:"OriginPath"`
	DestinationPath string `json:"DestinationPath"`
	Remark          string `json:"Remark"`
}

type RelocatePrecheck struct {
	SourceBytes   int64    `json:"SourceBytes"`
	FileCount     int      `json:"FileCount"`
	FreeBytes     int64    `json:"FreeBytes"`
	SameVolume    bool     `json:"SameVolume"`
	ReparsePoints []string `json:"ReparsePoints"`
}

type RelocateJob struct {
	JobID       string    `json:"JobID"`
	Status      string    `json:"Status"`
	Stage       string    `json:"Stage"`
	StageText   string    `json:"StageText"`
	Percent     int       `json:"Percent"`
	CopiedBytes int64     `json:"CopiedBytes"`
	TotalBytes  int64     `json:"TotalBytes"`
	CurrentFile string    `json:"CurrentFile"`
	Message     string    `json:"Message"`
	Error       string    `json:"Error"`
	Occupied    []string  `json:"Occupied"`
	StartedAt   string    `json:"StartedAt"`
	FinishedAt  string    `json:"FinishedAt"`
	Result      *FileLink `json:"Result,omitempty"`
}

type relocateManager struct {
	mu        sync.Mutex
	job       *RelocateJob
	canceled  bool
	cancelCtx context.CancelFunc
}

var relocateMgr = &relocateManager{}

func nowStr() string { return time.Now().Format(time.RFC3339) }

func cloneJob(j *RelocateJob) *RelocateJob {
	if j == nil {
		return nil
	}
	c := *j
	c.Occupied = append([]string{}, j.Occupied...)
	if j.Result != nil {
		r := *j.Result
		c.Result = &r
	}
	return &c
}

func (m *relocateManager) start(ctx context.Context, req RelocateRequest) (*RelocateJob, error) {
	origin, dest, err := normalizeRelocate(req)
	if err != nil {
		return nil, err
	}
	if err := validateRelocateContext(ctx, origin, dest); err != nil {
		return nil, err
	}

	m.mu.Lock()
	if m.job != nil && m.job.Status == jobRunning {
		m.mu.Unlock()
		return nil, ErrJobRunning
	}
	job := &RelocateJob{
		JobID:     tools.UUID(),
		Status:    jobRunning,
		Stage:     "precheck",
		StageText: "预检中",
		Percent:   1,
		Occupied:  []string{},
		StartedAt: nowStr(),
	}
	m.job = job
	m.canceled = false
	m.cancelCtx = nil
	snapshot := cloneJob(job)
	m.mu.Unlock()

	go m.run(job, origin, dest, strings.TrimSpace(req.Remark))
	return snapshot, nil
}

func (m *relocateManager) status(jobID string) (*RelocateJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || m.job.JobID != jobID {
		return nil, ErrJobNotFound
	}
	return cloneJob(m.job), nil
}

func (m *relocateManager) cancelJob(jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || m.job.JobID != jobID {
		return ErrJobNotFound
	}
	if m.job.Status != jobRunning {
		return errors.New("任务已结束，无需取消")
	}
	if m.job.Stage != "precheck" && m.job.Stage != "copy" {
		return errors.New("当前阶段不可取消，以免造成数据不一致")
	}
	m.canceled = true
	if m.cancelCtx != nil {
		m.cancelCtx()
	}
	return nil
}

func (m *relocateManager) patch(jobID string, fn func(*RelocateJob)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job != nil && m.job.JobID == jobID {
		fn(m.job)
	}
}

func (m *relocateManager) isCanceled(jobID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.canceled && m.job != nil && m.job.JobID == jobID
}

func (m *relocateManager) bindCancel(jobID string, cancel context.CancelFunc) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job != nil && m.job.JobID == jobID {
		m.cancelCtx = cancel
		if m.canceled {
			cancel()
		}
	}
}

// PrecheckRelocate 返回搬迁前的源目录规模、目标卷剩余空间及嵌套重解析点提示。
func PrecheckRelocate(ctx context.Context, req RelocateRequest) (*RelocatePrecheck, error) {
	origin, dest, err := normalizeRelocate(req)
	if err != nil {
		return nil, err
	}
	if err := validateRelocateContext(ctx, origin, dest); err != nil {
		return nil, err
	}
	snap, err := tools.ScanDir(origin, false)
	if err != nil {
		return nil, fmt.Errorf("扫描原目录失败: %w", err)
	}
	free, _ := tools.AvailableBytes(dest)
	return &RelocatePrecheck{
		SourceBytes:   snap.TotalBytes,
		FileCount:     snap.FileCount,
		FreeBytes:     free,
		SameVolume:    sameVolume(origin, dest),
		ReparsePoints: append([]string{}, snap.ReparsePoints...),
	}, nil
}

func StartRelocate(ctx context.Context, req RelocateRequest) (*RelocateJob, error) {
	return relocateMgr.start(ctx, req)
}

func RelocateStatus(jobID string) (*RelocateJob, error) {
	return relocateMgr.status(jobID)
}

func CancelRelocate(jobID string) error {
	return relocateMgr.cancelJob(jobID)
}

func normalizeRelocate(req RelocateRequest) (string, string, error) {
	rawOrigin := strings.TrimSpace(req.OriginPath)
	rawDest := strings.TrimSpace(req.DestinationPath)
	if rawOrigin == "" || rawDest == "" {
		return "", "", errors.New("原路径和目标路径不能为空")
	}
	origin := filepath.Clean(rawOrigin)
	dest := filepath.Clean(rawDest)
	if !filepath.IsAbs(origin) || !filepath.IsAbs(dest) {
		return "", "", errors.New("请填写完整的绝对路径")
	}
	if strings.EqualFold(origin, dest) {
		return "", "", errors.New("原路径和目标路径不能相同")
	}
	if isSubPath(origin, dest) || isSubPath(dest, origin) {
		return "", "", errors.New("原路径与目标路径不能互为父子目录")
	}
	if isVolumeRoot(origin) || isVolumeRoot(dest) {
		return "", "", errors.New("不能对盘符根目录执行搬迁")
	}
	return origin, dest, nil
}

func isVolumeRoot(p string) bool {
	return strings.EqualFold(filepath.VolumeName(p)+string(filepath.Separator), p)
}

func isSubPath(child, parent string) bool {
	c := strings.TrimSuffix(filepath.Clean(child), string(filepath.Separator))
	p := strings.TrimSuffix(filepath.Clean(parent), string(filepath.Separator))
	if strings.EqualFold(c, p) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(c), strings.ToLower(p)+string(filepath.Separator))
}

func sameVolume(a, b string) bool {
	return strings.EqualFold(filepath.VolumeName(a), filepath.VolumeName(b))
}

func validateRelocateContext(ctx context.Context, origin, dest string) error {
	info, err := os.Stat(origin)
	if err != nil {
		return fmt.Errorf("原路径不存在: %s", origin)
	}
	if !info.IsDir() {
		return errors.New("原路径必须是目录")
	}
	if li, err := tools.GetLinkInfo(origin); err == nil && li.IsLink {
		return errors.New("原路径已是目录联接，请直接编辑已有记录")
	}
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("目标路径已存在: %s", dest)
	}
	conflict, err := hasPathConflict(ctx, origin, dest)
	if err != nil {
		return err
	}
	if conflict {
		return errors.New("路径已在文件链接记录中，请核对后再试")
	}
	return nil
}

// run 以异步任务方式执行「预检 → 复制/同卷改名 → 校验与占用探测 → 删源 → 建联接与落库」。
func (m *relocateManager) run(job *RelocateJob, origin, dest, remark string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.bindCancel(job.JobID, cancel)

	patch := func(fn func(*RelocateJob)) { m.patch(job.JobID, fn) }
	fail := func(err error, occupied []string) {
		if len(occupied) > 100 {
			occupied = append(append([]string{}, occupied[:100]...), fmt.Sprintf("…其余 %d 个路径已省略", len(occupied)-100))
		} else {
			occupied = append([]string{}, occupied...)
		}
		patch(func(j *RelocateJob) {
			j.Status = jobFailed
			j.Error = err.Error()
			j.Occupied = occupied
			j.FinishedAt = nowStr()
		})
		slog.Error("目录搬迁失败", "origin", origin, "dest", dest, "err", err)
	}
	canceled := func() {
		patch(func(j *RelocateJob) {
			j.Status = jobCanceled
			j.Stage = "canceled"
			j.StageText = "已取消"
			j.Message = "任务已取消"
			j.FinishedAt = nowStr()
		})
	}

	// 阶段 1：预检（0-5%）
	if m.isCanceled(job.JobID) {
		canceled()
		return
	}
	baseline, err := tools.ScanDir(origin, false)
	if err != nil {
		fail(fmt.Errorf("扫描原目录失败: %w", err), nil)
		return
	}
	if free, err := tools.AvailableBytes(dest); err == nil && free > 0 && free < baseline.TotalBytes {
		fail(fmt.Errorf("目标盘可用空间不足（需要约 %s，可用 %s）", formatBytes(baseline.TotalBytes), formatBytes(free)), nil)
		return
	}
	patch(func(j *RelocateJob) {
		j.TotalBytes = baseline.TotalBytes
		j.Percent = 5
		j.StageText = "预检完成"
	})

	sameVol := sameVolume(origin, dest)

	// 阶段 2：搬移（5-75%）
	patch(func(j *RelocateJob) {
		j.Stage = "copy"
		j.StageText = "复制文件"
		j.Percent = 6
	})
	if sameVol {
		if occupied := occupiedList(origin); len(occupied) > 0 {
			fail(fmt.Errorf("检测到 %d 个被占用的文件/目录，请先关闭相关程序后重试", len(occupied)), occupied)
			return
		}
		if err := os.Rename(origin, dest); err != nil {
			fail(fmt.Errorf("同卷移动失败，可能存在占用或权限问题: %w", err), occupiedList(origin))
			return
		}
		patch(func(j *RelocateJob) {
			j.CopiedBytes = baseline.TotalBytes
			j.Percent = 75
		})
	} else {
		done := make(chan error, 1)
		go func() {
			_, robocopyErr := runRobocopy(ctx, origin, dest, copyFlags()...)
			done <- robocopyErr
		}()
		ticker := time.NewTicker(1200 * time.Millisecond)
	copyLoop:
		for {
			select {
			case err := <-done:
				ticker.Stop()
				if m.isCanceled(job.JobID) {
					_ = mirrorRemoveDir(context.Background(), dest)
					canceled()
					return
				}
				if err != nil {
					_ = mirrorRemoveDir(context.Background(), dest)
					fail(fmt.Errorf("复制文件失败: %w", err), occupiedList(origin))
					return
				}
				patch(func(j *RelocateJob) {
					j.CopiedBytes = j.TotalBytes
					j.Percent = 75
					j.CurrentFile = ""
				})
				break copyLoop
			case <-ticker.C:
				if snap, scanErr := tools.ScanDir(dest, false); scanErr == nil {
					pct := 6 + int(float64(70)*float64(snap.TotalBytes)/float64(maxInt64(baseline.TotalBytes, 1)))
					if pct > 74 {
						pct = 74
					}
					patch(func(j *RelocateJob) {
						j.CopiedBytes = snap.TotalBytes
						j.CurrentFile = snap.LatestFile
						j.Percent = pct
					})
				}
			}
		}
	}

	// 阶段 3：校验 + 占用探测（75-88%）
	patch(func(j *RelocateJob) {
		j.Stage = "verify"
		j.StageText = "校验完整性并检测占用"
		j.Percent = 78
		j.CurrentFile = ""
	})
	if m.isCanceled(job.JobID) {
		if !sameVol {
			_ = mirrorRemoveDir(context.Background(), dest)
		}
		canceled()
		return
	}
	if sameVol {
		destSnap, err := tools.ScanDir(dest, false)
		if err != nil || !tools.SnapshotsEqual(baseline, destSnap) {
			fail(errors.New("移动后目录内容与预检不一致，请检查数据"), nil)
			return
		}
	} else {
		originSnap, err := tools.ScanDir(origin, true)
		if err != nil {
			fail(fmt.Errorf("校验原目录失败: %w", err), nil)
			return
		}
		if len(originSnap.Occupied) > 0 {
			fail(fmt.Errorf("检测到 %d 个被占用的文件/目录，请先关闭相关程序后重试（目标副本已保留）", len(originSnap.Occupied)), originSnap.Occupied)
			return
		}
		if !tools.SnapshotsEqual(baseline, originSnap) {
			fail(errors.New("复制过程中源目录发生变化，已保留目标副本，请重试"), nil)
			return
		}
		destSnap, err := tools.ScanDir(dest, false)
		if err != nil || !tools.SnapshotsEqual(originSnap, destSnap) {
			fail(errors.New("源目录与目标副本校验不一致，已保留副本，未删除源文件"), nil)
			return
		}
	}
	patch(func(j *RelocateJob) { j.Percent = 88 })

	// 阶段 4：删除源目录（88-96%）
	patch(func(j *RelocateJob) {
		j.Stage = "remove"
		j.StageText = "删除原位置文件"
		j.Percent = 90
	})
	if !sameVol {
		if occupied := occupiedList(origin); len(occupied) > 0 {
			fail(fmt.Errorf("删除前检测到 %d 个被占用的文件/目录，请手动清理后重试（目标副本已保留）", len(occupied)), occupied)
			return
		}
		if err := mirrorRemoveDir(ctx, origin); err != nil {
			fail(fmt.Errorf("删除原位置文件失败，请手动清理后重试（目标副本已保留）: %w", err), occupiedList(origin))
			return
		}
	}
	patch(func(j *RelocateJob) { j.Percent = 96 })

	// 阶段 5：建 Junction 并落库（96-100%）
	patch(func(j *RelocateJob) {
		j.Stage = "link"
		j.StageText = "创建目录联接并登记"
	})
	link := &FileLink{SourcePath: dest, TargetPath: origin, Status: true, Remark: remark}
	if err := tools.CreateJunction(origin, dest); err != nil {
		fail(fmt.Errorf("创建目录联接失败，目标副本已保留: %w", err), nil)
		return
	}
	if err := createLink(context.Background(), link); err != nil {
		_ = os.Remove(origin)
		if rbErr := rollbackRelocate(context.Background(), dest, origin); rbErr != nil {
			fail(fmt.Errorf("登记失败且数据回退失败，请手动检查路径: %v；回退错误: %v", err, rbErr), nil)
		} else {
			fail(fmt.Errorf("登记文件链接失败，已将数据搬回原位置: %w", err), nil)
		}
		return
	}
	patch(func(j *RelocateJob) {
		j.Status = jobSucceeded
		j.Stage = "done"
		j.StageText = "搬迁完成"
		j.Percent = 100
		j.Message = fmt.Sprintf("已释放原位置空间，目录联接创建成功（%s）", formatBytes(baseline.TotalBytes))
		j.Result = link
		j.FinishedAt = nowStr()
	})
}

func occupiedList(path string) []string {
	snap, err := tools.ScanDir(path, true)
	if err != nil {
		return nil
	}
	return snap.Occupied
}

func copyFlags() []string {
	// /SJ /SL 确保嵌套的 Junction / 符号链接按链接本身复制，不跟随跳到其他分区。
	return []string{
		"/E", "/COPY:DAT", "/DCOPY:DAT", "/SJ", "/SL",
		"/MT:8", "/R:1", "/W:1", "/NP", "/NFL", "/NDL", "/NJH", "/NJS",
	}
}

func mirrorFlags() []string {
	return []string{"/MIR", "/SJ", "/SL", "/R:1", "/W:1", "/NP", "/NFL", "/NDL", "/NJH", "/NJS"}
}

// runRobocopy 调用 Windows 自带 robocopy；退出码 < 8 表示无复制/删除失败。
func runRobocopy(ctx context.Context, src, dst string, flags ...string) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("目录搬迁仅支持 Windows")
	}
	args := append([]string{src, dst}, flags...)
	out, err := exec.CommandContext(ctx, "robocopy", args...).CombinedOutput()
	text := string(out)
	if ctx.Err() != nil {
		return text, ctx.Err()
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() < 8 {
			return text, nil
		}
		return text, fmt.Errorf("robocopy 退出码 %d: %s", exitCode(err), tailLines(text, 8))
	}
	return text, nil
}

func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

func tailLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

// mirrorRemoveDir 用空目录镜像清空目标目录，再移除空目录本身；
// 相比 os.RemoveAll 可明确报告占用/权限失败，并按链接本身处理重解析点。
func mirrorRemoveDir(ctx context.Context, path string) error {
	empty, err := os.MkdirTemp("", "chaos-relocate-empty-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(empty)
	if _, err := runRobocopy(ctx, empty, path, mirrorFlags()...); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("移除空目录失败: %w", err)
	}
	return nil
}

// rollbackRelocate 在写库失败、联接点已移除后，把数据从新位置搬回原位置。
func rollbackRelocate(ctx context.Context, dest, origin string) error {
	if sameVolume(dest, origin) {
		return os.Rename(dest, origin)
	}
	if _, err := runRobocopy(ctx, dest, origin, copyFlags()...); err != nil {
		return err
	}
	destSnap, err := tools.ScanDir(dest, false)
	if err != nil {
		return err
	}
	originSnap, err := tools.ScanDir(origin, false)
	if err != nil || !tools.SnapshotsEqual(destSnap, originSnap) {
		return errors.New("回退校验不一致")
	}
	return mirrorRemoveDir(ctx, dest)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
