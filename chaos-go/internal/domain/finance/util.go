package finance

import (
	"math"
	"time"
)

// round2 四舍五入保留两位小数。
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// dateOnly 截断到当天零点（本地时区）。
func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// parseDateParam 解析 "YYYY-MM-DD" 或 RFC3339 时间字符串；空串返回 nil。
func parseDateParam(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &t, nil
		}
	}
	return nil, ErrInvalidParam
}

// formatDateStr 将时间格式化为 "YYYY-MM-DD"；nil 返回空串。
func formatDateStr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}
