package taskflow

import (
	"encoding/json"
	"time"
)

// ---------- 模型 → DTO ----------

func decodeMeta(raw string) map[string]any {
	out := map[string]any{}
	if raw == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func encodeMeta(meta map[string]any) (string, error) {
	if len(meta) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return "", &InvalidStateError{Msg: "扩展属性序列化失败"}
	}
	return string(raw), nil
}

// mergeMeta 按字段合并：非空值覆盖，空值表示不修改（与旧模块语义一致）。
func mergeMeta(base string, patch map[string]any) map[string]any {
	out := decodeMeta(base)
	for k, v := range patch {
		if v == nil || v == "" {
			continue
		}
		out[k] = v
	}
	return out
}

func taskToView(t *Task) TaskView {
	v := TaskView{
		ID:            t.ID,
		ProjectID:     t.ProjectID,
		ParentID:      t.ParentID,
		Kind:          t.Kind,
		KindName:      t.Kind,
		Title:         t.Title,
		Notes:         t.Notes,
		Status:        string(t.Status),
		WorkflowState: t.WorkflowState,
		Priority:      string(t.Priority),
		DueAt:         t.DueAt,
		Link:          t.Link,
		RawLink:       t.RawLink,
		ContentSize:   t.ContentSize,
		Mastery:       t.Mastery,
		OrderNum:      t.OrderNum,
		Archived:      t.Archived,
		CreatedAt:     t.CreatedAt,
		UpdatedAt:     t.UpdatedAt,
	}
	if typ, err := GetType(t.Kind); err == nil {
		v.KindName = typ.Name
	}
	if meta := decodeMeta(t.Meta); len(meta) > 0 {
		v.Meta = meta
	}
	return v
}

func scheduleToView(s *Schedule) *ScheduleView {
	if s == nil {
		return nil
	}
	return &ScheduleView{
		Strategy:   string(s.Strategy),
		Params:     decodeParams(s.Params),
		Lookahead:  s.Lookahead,
		MissPolicy: string(s.MissPolicy),
	}
}

func cardToView(c *Card) *CardView {
	if c == nil {
		return nil
	}
	v := &CardView{
		Reps:         c.Reps,
		Lapses:       c.Lapses,
		State:        c.State,
		Stability:    c.Stability,
		Difficulty:   c.Difficulty,
		LastReviewAt: c.LastReviewAt,
	}
	if !c.Due.IsZero() {
		v.Due = &c.Due
	}
	return v
}

func occToView(o *Occurrence, now time.Time) OccurrenceView {
	v := OccurrenceView{
		ID:          o.ID,
		TaskID:      o.TaskID,
		Status:      string(o.Status),
		ScheduledAt: o.ScheduledAt,
		StartedAt:   o.StartedAt,
		CompletedAt: o.CompletedAt,
		Deadline:    o.Deadline,
		Rating:      o.Rating,
		IsOverdue:   o.Deadline != nil && now.After(*o.Deadline) && (o.Status == OccScheduled || o.Status == OccInProgress),
	}
	if outcome := decodeMeta(o.Outcome); len(outcome) > 0 {
		v.Outcome = outcome
	}
	return v
}

func rowToView(row OccurrenceRow, now time.Time) OccurrenceView {
	v := occToView(&row.Occurrence, now)
	v.TaskTitle = row.TaskTitle
	v.Kind = row.Kind
	v.TaskStatus = string(row.TaskStatus)
	v.Priority = string(row.Priority)
	v.WorkflowState = row.WorkflowState
	v.ProjectID = row.ProjectID
	v.ProjectName = row.ProjectName
	v.DueAt = row.DueAt
	v.Mastery = row.Mastery
	v.Link = row.Link
	v.RawLink = row.RawLink
	v.ContentSize = row.ContentSize
	v.FsrsReps = row.FsrsReps
	v.FsrsLastReviewAt = row.FsrsLastReviewAt
	if meta := decodeMeta(row.MetaRaw); len(meta) > 0 {
		v.Meta = meta
	}
	return v
}

func projectToView(p Project) ProjectView {
	return ProjectView{
		ID:        p.ID,
		ParentID:  p.ParentID,
		Name:      p.Name,
		OrderNum:  p.OrderNum,
		Remark:    p.Remark,
		Archived:  p.Archived,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

func eventToView(e Event) EventView {
	v := EventView{
		ID:           e.ID,
		TaskID:       e.TaskID,
		OccurrenceID: e.OccurrenceID,
		Type:         e.Type,
		Actor:        e.Actor,
		CreatedAt:    e.CreatedAt,
	}
	if payload := decodeMeta(e.Payload); len(payload) > 0 {
		v.Payload = payload
	}
	return v
}