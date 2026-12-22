package captcha

import (
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var (
	ErrDBUnavailable = errors.New("captcha: database unavailable")
)

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

// BlockedByHost 检查该 idcard 在 host 上是否被拉黑。
func BlockedByHost(idcard, host string) (bool, error) {
	g, err := db()
	if err != nil {
		return false, err
	}
	var count int64
	if err := g.Model(&CaptchaRule{}).
		Where("idcard = ? AND host = ? AND type = ?", idcard, host, RuleTypeBlocked).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListActiveByHost 返回该 idcard 在 host 上所有启用的规则。
func ListActiveByHost(idcard, host string) ([]CaptchaRule, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var rows []CaptchaRule
	if err := g.Where("idcard = ? AND host = ? AND type = ?", idcard, host, RuleTypeNormal).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// SaveRule 新增或更新一条规则。
// 唯一性约束：(idcard, host, ocr_type) + selector 字段。
func SaveRule(rule *CaptchaRule) error {
	g, err := db()
	if err != nil {
		return err
	}
	var existing CaptchaRule
	// 先按 idcard + host + ocr_type + host 唯一选择器查
	q := g.Where("idcard = ? AND host = ? AND ocr_type = ?", rule.Idcard, rule.Host, rule.OcrType)
	switch rule.OcrType {
	case OcrTypeImage:
		q = q.Where("img_selector = ?", rule.ImgSelector)
	case OcrTypeSlidePuzzle:
		q = q.Where("big_image_selector = ? AND small_image_selector = ?", rule.BigImageSelector, rule.SmallImageSelector)
	case OcrTypeSlideAction:
		q = q.Where("move_item_selector = ?", rule.MoveItemSelector)
	}
	err = q.First(&existing).Error
	if err == nil {
		// 存在则更新（主要更新 type）
		rule.ID = existing.ID
		return g.Save(rule).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return g.Create(rule).Error
	}
	return err
}

// DeleteByHost 删除该 idcard 在 host 下的全部规则（含黑名单）。
func DeleteByHost(idcard, host string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Where("idcard = ? AND host = ?", idcard, host).Delete(&CaptchaRule{}).Error
}
