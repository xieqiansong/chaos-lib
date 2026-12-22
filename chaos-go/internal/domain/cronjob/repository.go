package cronjob

import (
	"errors"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/pagination"
	"gorm.io/gorm"
)

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

func FindJobByID(id int) (CronJob, error) {
	g, err := db()
	if err != nil {
		return CronJob{}, err
	}
	var job CronJob
	if err := g.First(&job, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return CronJob{}, ErrJobNotFound
		}
		return CronJob{}, err
	}
	return job, nil
}

func FindEnabledJobs() ([]CronJob, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var jobs []CronJob
	if err := g.Where("enabled = ?", true).Find(&jobs).Error; err != nil {
		return nil, err
	}
	return jobs, nil
}

func UpdateJobEnabled(id int, enabled bool) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&CronJob{}).Where("id = ?", id).Updates(map[string]any{
		"enabled":    enabled,
		"updated_at": time.Now(),
	}).Error
}

func CreateRun(run *CronJobRun) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(run).Error
}

func UpdateJobRunResult(jobID int, finished time.Time, status string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&CronJob{}).Where("id = ?", jobID).Updates(map[string]any{
		"last_run_at": &finished,
		"last_status": status,
		"updated_at":  finished,
	}).Error
}

func FindLatestRun(jobID int) (CronJobRun, error) {
	g, err := db()
	if err != nil {
		return CronJobRun{}, err
	}
	var latest CronJobRun
	if err := g.Where("job_id = ?", jobID).Order("started_at DESC").First(&latest).Error; err != nil {
		return CronJobRun{}, err
	}
	return latest, nil
}

func FindRuns(jobID int, q pagination.Query) ([]CronJobRun, int64, error) {
	g, err := db()
	if err != nil {
		return nil, 0, err
	}
	var list []CronJobRun
	base := g.Model(&CronJobRun{}).Where("job_id = ?", jobID).Order("started_at DESC")
	total, err := pagination.Paginate(base, &list, q)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func CountJobs() (int64, error) {
	g, err := db()
	if err != nil {
		return 0, err
	}
	var count int64
	if err := g.Model(&CronJob{}).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func CreateJobs(jobs []CronJob) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(&jobs).Error
}
