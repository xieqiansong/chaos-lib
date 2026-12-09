package captcha

import (
	"log/slog"
	"net/http"

	"chaos-go/internal/framework/web"
)

// 脚本期望的响应格式。注意：不复用 chaos-go 的 envelope 响应，
// 因为油猴脚本有自己严格的 code 约定（530/531/532/533）和描述字段。

const (
	CodeHostHasRule     = 531
	CodeHostHasRuleAlt  = 532
	CodeHostBlacklist   = 530
	CodeHostNoRule      = 533
)

type scriptResp struct {
	Code        int         `json:"code"`
	Data        interface{} `json:"data"`
	Description string      `json:"description,omitempty"`
	ShowTime    int         `json:"showTime,omitempty"`
}

func writeScriptResp(c *web.Context, resp scriptResp) {
	c.JSON(http.StatusOK, resp)
}

// QueryRuleHandler 脚本启动时调用，查询 host 对应的规则。
// POST /captchaHostQuery  body: {"host","path","idcard"}
func QueryRuleHandler(c *web.Context) {
	var req struct {
		Host   string `json:"host"`
		Path   string `json:"path"`
		Idcard string `json:"idcard"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Host == "" || req.Idcard == "" {
		writeScriptResp(c, scriptResp{Code: CodeHostNoRule, Data: nil, Description: "参数缺失"})
		return
	}

	// 先看是否黑名单
	blocked, err := BlockedByHost(req.Idcard, req.Host)
	if err != nil {
		slog.Error("captchaHostQuery block查询失败", "err", err)
	}
	if blocked {
		writeScriptResp(c, scriptResp{Code: CodeHostBlacklist, Data: nil})
		return
	}

	rules, err := ListActiveByHost(req.Idcard, req.Host)
	if err != nil {
		slog.Error("captchaHostQuery 规则查询失败", "err", err)
		writeScriptResp(c, scriptResp{Code: CodeHostNoRule, Data: nil, Description: "数据库不可用"})
		return
	}
	if len(rules) == 0 {
		writeScriptResp(c, scriptResp{Code: CodeHostNoRule, Data: nil})
		return
	}
	writeScriptResp(c, scriptResp{Code: CodeHostHasRule, Data: rules})
}

// AddRuleHandler 手动添加规则 / 自动拉黑时调用。
// POST /captchaHostAdd  body: CaptchaRule 字段
func AddRuleHandler(c *web.Context) {
	var req struct {
		Host               string `json:"host"`
		Path               string `json:"path"`
		Title              string `json:"title"`
		Idcard             string `json:"idcard"`
		OcrType            int    `json:"ocr_type"`
		Type               *int   `json:"type"` // 用指针区分"没传"和"传了 0"
		ImgSelector        string `json:"img"`
		InputSelector      string `json:"input"`
		BigImageSelector   string `json:"big_image"`
		SmallImageSelector string `json:"small_image"`
		MoveItemSelector   string `json:"move_item"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Host == "" || req.Idcard == "" {
		writeScriptResp(c, scriptResp{Code: CodeHostNoRule, Data: nil, Description: "参数缺失"})
		return
	}

	isBlacklist := req.Type != nil && *req.Type == 0
	if isBlacklist {
		// 黑名单：删除 host 下所有规则 + 插入一条 type=0 的占位记录
		if err := DeleteByHost(req.Idcard, req.Host); err != nil {
			slog.Error("captchaHostDel 删除失败", "err", err)
		}
		rule := &CaptchaRule{
			Idcard: req.Idcard,
			Host:   req.Host,
			Type:   RuleTypeBlocked,
		}
		if err := SaveRule(rule); err != nil {
			slog.Error("captchaHostAdd 黑名单保存失败", "err", err)
		}
		writeScriptResp(c, scriptResp{Code: CodeHostHasRule, Data: nil, Description: "已加入黑名单"})
		return
	}

	rule := &CaptchaRule{
		Idcard:             req.Idcard,
		Host:               req.Host,
		Path:               req.Path,
		Title:              req.Title,
		OcrType:            req.OcrType,
		Type:               RuleTypeNormal,
		ImgSelector:        req.ImgSelector,
		InputSelector:      req.InputSelector,
		BigImageSelector:   req.BigImageSelector,
		SmallImageSelector: req.SmallImageSelector,
		MoveItemSelector:   req.MoveItemSelector,
	}
	if err := SaveRule(rule); err != nil {
		slog.Error("captchaHostAdd 规则保存失败", "err", err)
		writeScriptResp(c, scriptResp{Code: CodeHostNoRule, Data: nil, Description: "保存失败: " + err.Error()})
		return
	}
	writeScriptResp(c, scriptResp{Code: CodeHostHasRule, Data: nil})
}

// DelRuleHandler 删除 host 下全部规则（含黑名单）。
// POST /captchaHostDel  body: {"host","idcard"}
func DelRuleHandler(c *web.Context) {
	var req struct {
		Host   string `json:"host"`
		Idcard string `json:"idcard"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Host == "" || req.Idcard == "" {
		writeScriptResp(c, scriptResp{Code: CodeHostNoRule, Data: nil, Description: "参数缺失"})
		return
	}
	if err := DeleteByHost(req.Idcard, req.Host); err != nil {
		slog.Error("captchaHostDel 删除失败", "err", err)
		writeScriptResp(c, scriptResp{Code: CodeHostNoRule, Data: nil, Description: "删除失败"})
		return
	}
	writeScriptResp(c, scriptResp{Code: CodeHostHasRule, Data: nil})
}

// recognizeResp /hello 接口专用响应格式，与 captchaHostQuery 系列不同：
// 脚本检查的是顶层 valid 字段（L1064: if (!data.valid)）。
type recognizeResp struct {
	Valid       bool        `json:"valid"`
	Data        interface{} `json:"data"`
	Description string      `json:"description,omitempty"`
	ShowTime    int         `json:"showTime,omitempty"`
}

func writeRecognizeResp(c *web.Context, resp recognizeResp) {
	c.JSON(http.StatusOK, resp)
}

// RecognizeHandler OCR 识别入口。占位实现：不做真正的图像识别，
// 返回 mock 结果让脚本能完整走通链路。后续接入 OCR 引擎时替换此处逻辑。
// POST /hello
func RecognizeHandler(c *web.Context) {
	var req struct {
		Img             string `json:"img"`
		BigImage        string `json:"big_image"`
		SmallImage      string `json:"small_image"`
		BigImageWidth   int    `json:"big_image_width"`
		SmallImageWidth int    `json:"small_image_width"`
		OcrType         int    `json:"ocr_type"`
		IdCard          string `json:"idCard"`
		Version         string `json:"version"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		writeRecognizeResp(c, recognizeResp{Valid: false, Description: "请求格式错误"})
		return
	}

	slog.Info("captcha hello 请求", "ocr_type", req.OcrType, "img_len", len(req.Img), "small_len", len(req.SmallImage))

	// === 占位实现 ===
	// 图形验证码：返回固定 mock 文本
	// 滑动拼图/滑块行为：返回固定 mock 距离
	// 正式接入 OCR 引擎后替换此处逻辑
	switch req.OcrType {
	case OcrTypeImage:
		writeRecognizeResp(c, recognizeResp{
			Valid:       true,
			Data:        "ABCD",
			Description: "OCR 引擎未接入，占位返回",
			ShowTime:    1500,
		})
	case OcrTypeSlidePuzzle:
		mockDistance := req.BigImageWidth/2 - req.SmallImageWidth/2
		writeRecognizeResp(c, recognizeResp{
			Valid:       true,
			Data:        mockDistance,
			Description: "OCR 引擎未接入，占位返回",
			ShowTime:    1500,
		})
	case OcrTypeSlideAction:
		writeRecognizeResp(c, recognizeResp{
			Valid:       true,
			Data:        100, // mock 固定滑动距离
			Description: "OCR 引擎未接入，占位返回",
			ShowTime:    1500,
		})
	default:
		writeRecognizeResp(c, recognizeResp{
			Valid:       false,
			Description: "未知 ocr_type",
		})
	}
}
