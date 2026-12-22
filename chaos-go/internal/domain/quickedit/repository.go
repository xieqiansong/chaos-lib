package quickedit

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

func TakeSnapshot(fileID int, content string) (*QuickEditSnapshot, error) {
	snapshot := QuickEditSnapshot{
		FileID:    fileID,
		Content:   content,
		SizeBytes: len([]byte(content)),
		CreatedAt: time.Now(),
	}
	g, err := db()
	if err != nil {
		return nil, err
	}
	if err := g.Create(&snapshot).Error; err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func FindFileByID(id int) (*QuickEditFile, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var file QuickEditFile
	if err := g.First(&file, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrFileNotFound
		}
		return nil, err
	}
	return &file, nil
}

func GetLatestSnapshot(fileID int) (*QuickEditSnapshot, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var latest QuickEditSnapshot
	err = g.Where("file_id = ?", fileID).Order("created_at DESC, id DESC").First(&latest).Error
	if err != nil {
		return nil, err
	}
	return &latest, nil
}

func ListFiles() ([]QuickEditFile, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var files []QuickEditFile
	if err := g.Order("created_at DESC, id DESC").Find(&files).Error; err != nil {
		return nil, err
	}
	return files, nil
}

func FindFileByPath(absPath string) (*QuickEditFile, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var existing QuickEditFile
	if err := g.Where("file_path = ?", absPath).First(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func CreateFile(file *QuickEditFile) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(file).Error
}

func DeleteFile(id int) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Delete(&QuickEditFile{}, "id = ?", id).Error
}

func UpdateFileUpdatedAt(id int, t time.Time) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&QuickEditFile{}).Where("id = ?", id).Update("updated_at", t).Error
}

func ListSnapshots(fileID int, q pagination.Query) ([]QuickEditSnapshot, int64, error) {
	g, err := db()
	if err != nil {
		return nil, 0, err
	}
	var snaps []QuickEditSnapshot
	total, err := pagination.Paginate(
		g.Where("file_id = ?", fileID).Order("created_at DESC, id DESC"),
		&snaps,
		q,
	)
	if err != nil {
		return nil, 0, err
	}
	return snaps, total, nil
}

func FindSnapshot(fileID, snapID int) (*QuickEditSnapshot, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var snap QuickEditSnapshot
	if err := g.Where("id = ? AND file_id = ?", snapID, fileID).First(&snap).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSnapshotNotFound
		}
		return nil, err
	}
	return &snap, nil
}
