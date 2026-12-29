package taskflow

import (
	"encoding/json"
	"time"

	"github.com/open-spaced-repetition/go-fsrs"
)

// FSRS 算法本体交给官方实现；本文件只做模型 ↔ 算法卡的双向映射。
// 与旧 taskplan 不同：全量持久化 Due / ElapsedDays / ScheduledDays，
// 学习步数与到期时间不再在两次复习之间丢失。

type fsrsRating = fsrs.Rating

const (
	fsrsAgain = fsrs.Again
	fsrsEasy  = fsrs.Easy
	fsrsNew   = fsrs.New
)

var fsrsParams = fsrs.DefaultParam()

func cardToFSRS(c *Card) fsrs.Card {
	card := fsrs.Card{
		Due:           c.Due,
		Stability:     c.Stability,
		Difficulty:    c.Difficulty,
		ElapsedDays:   uint64(max(c.ElapsedDays, 0)),
		ScheduledDays: uint64(max(c.ScheduledDays, 0)),
		Reps:          uint64(max(c.Reps, 0)),
		Lapses:        uint64(max(c.Lapses, 0)),
		State:         fsrs.State(c.State),
	}
	if c.LastReviewAt != nil {
		card.LastReview = *c.LastReviewAt
	} else {
		card.State = fsrs.New
	}
	return card
}

func applyFSRSToCard(src fsrs.Card, dst *Card, now time.Time) {
	dst.Due = src.Due
	dst.Stability = src.Stability
	dst.Difficulty = src.Difficulty
	dst.ElapsedDays = int(src.ElapsedDays)
	dst.ScheduledDays = int(src.ScheduledDays)
	dst.Reps = int(src.Reps)
	dst.Lapses = int(src.Lapses)
	dst.State = int(src.State)
	dst.LastReviewAt = &now
}

// decodeParams 解析策略参数 JSON；空 / 非法 JSON 返回空 map（策略侧按缺省处理）。
func decodeParams(raw string) map[string]any {
	out := map[string]any{}
	if raw == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func encodeParams(params map[string]any) (string, error) {
	if len(params) == 0 {
		return "{}", nil
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return "", &InvalidStateError{Msg: "排期参数序列化失败"}
	}
	return string(raw), nil
}