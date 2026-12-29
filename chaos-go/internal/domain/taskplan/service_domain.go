package taskplan

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

var (
	validDomains = map[TaskPlanDomain]bool{
		TaskPlanDomainGeneral:  true,
		TaskPlanDomainWork:     true,
		TaskPlanDomainLearning: true,
	}
	validWorkStates = map[WorkState]bool{
		WorkStateInbox:           true,
		WorkStateThisWeek:        true,
		WorkStateDeveloping:      true,
		WorkStatePendingDeploy:   true,
		WorkStateWaitingFrontend: true,
		WorkStateWaitingTest:     true,
		WorkStateWaitingOther:    true,
		WorkStateDone:            true,
	}
	validLearningStates = map[LearningState]bool{
		LearningStateQueued:     true,
		LearningStatePracticing: true,
		LearningStateReviewing:  true,
		LearningStateMastered:   true,
	}
	validPriorityLevels = map[PriorityLevel]int{
		PriorityP0: 9,
		PriorityP1: 7,
		PriorityP2: 5,
		PriorityP3: 3,
	}
)

func normalizeDomain(domain TaskPlanDomain) (TaskPlanDomain, error) {
	if domain == "" {
		return TaskPlanDomainGeneral, nil
	}
	if !validDomains[domain] {
		return "", &InvalidStateError{Msg: "无效的分域，有效值: general / work / learning"}
	}
	return domain, nil
}

// defaultWorkflowState 分域业务状态的初始值：工作从收件箱开始，学习从待学开始。
func defaultWorkflowState(domain TaskPlanDomain) *string {
	var state string
	switch domain {
	case TaskPlanDomainWork:
		state = string(WorkStateInbox)
	case TaskPlanDomainLearning:
		state = string(LearningStateQueued)
	default:
		return nil
	}
	return &state
}

// validateDomainFields 校验分域字段，并把工作 P0–P3 映射到数值 priority。
// 掌握度刻意不在创建/普通修改中开放，只能通过 UpdateMastery 在人工确认后写入。
func validateDomainFields(domain TaskPlanDomain, state, level *string, priority *int, meta *PlanMeta) (int, error) {
	d, err := normalizeDomain(domain)
	if err != nil {
		return 0, err
	}
	if state != nil && *state != "" {
		switch d {
		case TaskPlanDomainWork:
			if !validWorkStates[WorkState(*state)] {
				return 0, &InvalidStateError{Msg: "无效的工作状态，有效值: inbox / this_week / developing / pending_deploy / waiting_frontend / waiting_test / waiting_other / done"}
			}
		case TaskPlanDomainLearning:
			if !validLearningStates[LearningState(*state)] {
				return 0, &InvalidStateError{Msg: "无效的学习状态，有效值: queued / practicing / reviewing / mastered"}
			}
		default:
			return 0, &InvalidStateError{Msg: "通用分域不支持业务状态，请先指定 domain=work 或 learning"}
		}
	}
	if level != nil && *level != "" {
		if d != TaskPlanDomainWork {
			return 0, &InvalidStateError{Msg: "P0–P3 优先级仅适用于工作分域"}
		}
		if _, ok := validPriorityLevels[PriorityLevel(*level)]; !ok {
			return 0, &InvalidStateError{Msg: "无效的优先级，有效值: P0 / P1 / P2 / P3"}
		}
	}
	if err := validatePlanMeta(d, meta); err != nil {
		return 0, err
	}
	score := 5
	if priority != nil {
		score = *priority
	}
	if level != nil && *level != "" {
		score = validPriorityLevels[PriorityLevel(*level)]
	}
	return score, nil
}

func hasWorkMeta(meta *PlanMeta) bool {
	return meta.SourceType != "" || meta.NextAction != "" || meta.Blocker != "" ||
		meta.Workload != "" || meta.ArchiveRef != "" || meta.ProposedAt != "" ||
		meta.BoardNote != "" || meta.DueText != ""
}

func hasLearningMeta(meta *PlanMeta) bool {
	return meta.Topic != "" || meta.QuestionRef != "" || meta.AnswerRef != "" ||
		meta.AnalysisRef != "" || meta.MasteryNote != "" || len(meta.ReviewIntervalsDays) > 0 ||
		meta.ConfirmedAt != nil
}

// validatePlanMeta 域特有字段只能出现在对应分域，避免把学习字段写进工作计划或反之。
func validatePlanMeta(domain TaskPlanDomain, meta *PlanMeta) error {
	if meta == nil {
		return nil
	}
	switch domain {
	case TaskPlanDomainGeneral:
		if hasWorkMeta(meta) || hasLearningMeta(meta) {
			return &InvalidStateError{Msg: "域特有字段需先指定 domain=work 或 learning"}
		}
	case TaskPlanDomainWork:
		if hasLearningMeta(meta) {
			return &InvalidStateError{Msg: "学习域字段仅适用于 domain=learning"}
		}
	case TaskPlanDomainLearning:
		if hasWorkMeta(meta) {
			return &InvalidStateError{Msg: "工作域字段仅适用于 domain=work"}
		}
		for _, d := range meta.ReviewIntervalsDays {
			if d <= 0 {
				return &InvalidStateError{Msg: "复习间隔天数必须为正整数"}
			}
		}
	}
	return nil
}

func encodePlanMeta(meta *PlanMeta) (*string, error) {
	if meta == nil {
		return nil, nil
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return nil, &InvalidStateError{Msg: "扩展属性序列化失败"}
	}
	s := string(raw)
	return &s, nil
}

func decodePlanMeta(raw *string) PlanMeta {
	var meta PlanMeta
	if raw == nil || *raw == "" {
		return meta
	}
	_ = json.Unmarshal([]byte(*raw), &meta)
	return meta
}

// mergePlanMeta 合并字段：非空字符串/切片覆盖原值，空值表示不修改。
func mergePlanMeta(base PlanMeta, patch PlanMeta) PlanMeta {
	if patch.SourceType != "" {
		base.SourceType = patch.SourceType
	}
	if patch.NextAction != "" {
		base.NextAction = patch.NextAction
	}
	if patch.Blocker != "" {
		base.Blocker = patch.Blocker
	}
	if patch.Workload != "" {
		base.Workload = patch.Workload
	}
	if patch.ArchiveRef != "" {
		base.ArchiveRef = patch.ArchiveRef
	}
	if patch.ProposedAt != "" {
		base.ProposedAt = patch.ProposedAt
	}
	if patch.BoardNote != "" {
		base.BoardNote = patch.BoardNote
	}
	if patch.DueText != "" {
		base.DueText = patch.DueText
	}
	if patch.Topic != "" {
		base.Topic = patch.Topic
	}
	if patch.QuestionRef != "" {
		base.QuestionRef = patch.QuestionRef
	}
	if patch.AnswerRef != "" {
		base.AnswerRef = patch.AnswerRef
	}
	if patch.AnalysisRef != "" {
		base.AnalysisRef = patch.AnalysisRef
	}
	if patch.MasteryNote != "" {
		base.MasteryNote = patch.MasteryNote
	}
	if len(patch.ReviewIntervalsDays) > 0 {
		base.ReviewIntervalsDays = append([]int(nil), patch.ReviewIntervalsDays...)
	}
	if patch.ConfirmedAt != nil {
		base.ConfirmedAt = patch.ConfirmedAt
	}
	return base
}

// syncStatusWithWorkflowState 让业务状态与执行生命周期保持一致：
//   - 工作：inbox 保持 created；this_week/developing/等待类/待上线 进入 started；done 同步 completed。
//   - 学习：queued 保持 created；practicing/reviewing 进入 started；mastered 同步 completed。
func syncStatusWithWorkflowState(plan *TaskPlan, state *string, now time.Time) {
	if state == nil || *state == "" {
		return
	}
	switch plan.Domain {
	case TaskPlanDomainWork:
		switch WorkState(*state) {
		case WorkStateDone:
			plan.Status = TaskPlanStatusCompleted
			plan.UpdatedAt = now
		case WorkStateInbox:
			// 收件箱尚未进入执行态，不改 Status
		default:
			if plan.Status == TaskPlanStatusCreated {
				plan.Status = TaskPlanStatusStarted
				plan.UpdatedAt = now
			}
		}
	case TaskPlanDomainLearning:
		switch LearningState(*state) {
		case LearningStateMastered:
			plan.Status = TaskPlanStatusCompleted
			plan.UpdatedAt = now
		case LearningStateQueued:
			// 待学尚未进入执行态，不改 Status
		default:
			if plan.Status == TaskPlanStatusCreated {
				plan.Status = TaskPlanStatusStarted
				plan.UpdatedAt = now
			}
		}
	}
}

func isTerminalWorkflowState(domain TaskPlanDomain, state *string) bool {
	if state == nil {
		return false
	}
	switch domain {
	case TaskPlanDomainWork:
		return WorkState(*state) == WorkStateDone
	case TaskPlanDomainLearning:
		return LearningState(*state) == LearningStateMastered
	}
	return false
}

// UpdateMastery 人工确认后写入学习掌握度（0–5）与依据，禁止 Agent 自动调用。
func UpdateMastery(ctx context.Context, id int, req MasteryUpdateRequest) (*MasteryResponse, error) {
	if !req.Confirm {
		return nil, &InvalidStateError{Msg: "掌握度变更需人工确认（confirm=true）"}
	}
	if req.Mastery < 0 || req.Mastery > 5 {
		return nil, &InvalidStateError{Msg: "掌握度须为 0–5 的整数"}
	}
	analysisRef := strings.TrimSpace(req.AnalysisRef)
	reason := strings.TrimSpace(req.Reason)
	if analysisRef == "" && reason == "" {
		return nil, &InvalidStateError{Msg: "掌握度变更必须记录依据（analysisRef 或 reason）"}
	}

	plan, err := FindActiveTaskPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Domain != TaskPlanDomainLearning {
		return nil, &InvalidStateError{Msg: "仅学习分域的计划支持掌握度"}
	}
	if plan.Status == TaskPlanStatusCompleted || plan.Status == TaskPlanStatusArchived {
		return nil, &InvalidStateError{Msg: "已完成/已归档的计划不可更新掌握度"}
	}

	now := time.Now()
	meta := decodePlanMeta(plan.Meta)
	if analysisRef != "" {
		meta.AnalysisRef = analysisRef
	}
	if reason != "" {
		meta.MasteryNote = reason
	}
	meta.ConfirmedAt = &now
	metaRaw, err := encodePlanMeta(&meta)
	if err != nil {
		return nil, err
	}
	updates := map[string]interface{}{
		"mastery":    req.Mastery,
		"meta":       metaRaw,
		"updated_at": now,
	}
	if err := UpdateTaskPlanColumns(ctx, id, updates); err != nil {
		return nil, err
	}
	return &MasteryResponse{
		PlanID:      id,
		Mastery:     req.Mastery,
		AnalysisRef: meta.AnalysisRef,
		Reason:      meta.MasteryNote,
		ConfirmedAt: now,
	}, nil
}
