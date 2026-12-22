package captcha

import (
	"chaos-go/internal/framework/crud"
)

// CaptchaRule 存储用户手动添加或自动探测到的验证码识别规则。
// 一条规则绑定一个验证码图片元素、一个输入框元素和所属域名。
type CaptchaRule struct {
	crud.BaseModel
	Idcard  string `json:"idcard" gorm:"size:32;index;not null"`
	Host    string `json:"host" gorm:"size:255;index;not null"`
	Path    string `json:"path" gorm:"type:text"`
	Title   string `json:"title" gorm:"size:512"`
	OcrType int    `json:"ocr_type" gorm:"not null;default:1"` // 1=英数, 4=滑动拼图, 5=滑块行为
	Type    int    `json:"type" gorm:"not null"`               // 1=正常, 0=黑名单（不能加 default:1，否则 0 会被 GORM 替换成 1）

	// 英数验证码字段
	ImgSelector   string `json:"img" gorm:"type:text"`
	InputSelector string `json:"input" gorm:"type:text"`

	// 滑动拼图字段
	BigImageSelector   string `json:"big_image" gorm:"type:text"`
	SmallImageSelector string `json:"small_image" gorm:"type:text"`

	// 滑块行为 / 滑动拼图共用
	MoveItemSelector string `json:"move_item" gorm:"type:text"`
}

func (CaptchaRule) TableName() string { return "captcha_rule" }

// OcrType 常量，和油猴脚本中的 ocr_type 对齐。
const (
	OcrTypeImage       = 1 // 英数图片验证码
	OcrTypeSlidePuzzle = 4 // 滑动拼图验证码
	OcrTypeSlideAction = 5 // 滑块行为验证码
)

// RuleType 常量。
const (
	RuleTypeNormal  = 1 // 正常规则
	RuleTypeBlocked = 0 // 黑名单
)
