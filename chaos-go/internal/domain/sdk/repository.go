package sdk

import (
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

func ListSdkSources() ([]SdkSource, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var srcs []SdkSource
	if err := g.Find(&srcs).Error; err != nil {
		return nil, err
	}
	return srcs, nil
}

func FindSdkSource(name string) (*SdkSource, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var s SdkSource
	if err := g.Where("name = ?", name).First(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSdkNotFound
		}
		return nil, err
	}
	return &s, nil
}

func SetCurrentVersion(name, target string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&SdkSource{}).Where("name = ?", name).
		Update("current", target).Error
}

func CountSdkSourceByName(name string) (int64, error) {
	g, err := db()
	if err != nil {
		return 0, err
	}
	var count int64
	if err := g.Model(&SdkSource{}).Where("name = ?", name).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func CreateSdkSource(s *SdkSource) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(s).Error
}

func UpdateSdkSource(name string, updates map[string]any) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&SdkSource{}).Where("name = ?", name).
		Updates(updates).Error
}

func DeleteSdkSource(name string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Where("name = ?", name).Delete(&SdkSource{}).Error
}
