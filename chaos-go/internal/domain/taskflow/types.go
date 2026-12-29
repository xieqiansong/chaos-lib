package taskflow

import (
	"context"
	"fmt"
	"sort"
)

// ---------- 工作流规格 ----------

// StateSpec 业务状态声明。Terminal 状态触发「任务完成」单向投影。
type StateSpec struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Terminal bool   `json:"terminal,omitempty"`
}

// WorkflowSpec 业务状态机：只允许显式流转，Transitions 集中校验；
// 与任务生命周期单向投影（终态 ⇒ 任务完成），不做双向同步。
type WorkflowSpec struct {
	Initial     string              `json:"initial"`
	States      []StateSpec         `json:"states"`
	Transitions map[string][]string `json:"transitions"`
}

func (w *WorkflowSpec) ValidateState(state string) bool {
	for _, s := range w.States {
		if s.Key == state {
			return true
		}
	}
	return false
}

func (w *WorkflowSpec) IsTerminal(state string) bool {
	for _, s := range w.States {
		if s.Key == state {
			return s.Terminal
		}
	}
	return false
}

// TerminalState 返回第一个终态 key；无终态返回空串。
func (w *WorkflowSpec) TerminalState() string {
	for _, s := range w.States {
		if s.Terminal {
			return s.Key
		}
	}
	return ""
}

func (w *WorkflowSpec) CanTransition(from, to string) bool {
	if !w.ValidateState(to) {
		return false
	}
	if from == to {
		return true
	}
	for _, allowed := range w.Transitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

// ---------- 完成载荷规格 ----------

// OutcomeField 完成时需要提交的字段声明，前端据此渲染完成弹窗。
type OutcomeField struct {
	Name     string `json:"name"`
	Type     string `json:"type"` // text / rating / ai / bool
	Label    string `json:"label"`
	Required bool   `json:"required,omitempty"`
}

type OutcomeSpec struct {
	Fields []OutcomeField `json:"fields"`
}

// Validate 校验完成载荷：required 字段必须非空；rating 必须为 1–4。
func (o OutcomeSpec) Validate(outcome map[string]any) error {
	for _, f := range o.Fields {
		v, ok := outcome[f.Name]
		if f.Required && (!ok || v == nil || v == "") {
			return &InvalidStateError{Msg: fmt.Sprintf("完成载荷缺少必填字段: %s", f.Name)}
		}
		if f.Type == "rating" && ok && v != nil {
			r, err := toInt(v)
			if err != nil || r < 1 || r > 4 {
				return &InvalidStateError{Msg: "评分必须为 1–4 的整数（1=Again 2=Hard 3=Good 4=Easy）"}
			}
		}
	}
	return nil
}

// ---------- 类型注册表 ----------

// TaskType 任务类型 = 排期默认值 × 业务工作流 × 完成载荷 的组合。
// 新增类型只需 RegisterType 一行；核心服务只认注册表，不认识具体类型。
type TaskType struct {
	Kind            string        `json:"kind"`
	Name            string        `json:"name"`
	Description     string        `json:"description"`
	DefaultStrategy StrategyKind  `json:"defaultStrategy"`
	Workflow        *WorkflowSpec `json:"workflow,omitempty"`
	Outcome         OutcomeSpec   `json:"outcome"`
	// CompletesTask 一次性语义：实例完成 ⇒ 任务完成（重复类型为 false）。
	CompletesTask bool `json:"completesTask"`
	// OnComplete 可选钩子：实例完成后的类型特有副作用（内置类型均为 nil）。
	OnComplete func(ctx context.Context, task *Task, occ *Occurrence) error `json:"-"`
}

var typeRegistry = map[string]*TaskType{}

// RegisterType 登记任务类型；重复 kind 直接 panic（启动期错误）。
func RegisterType(t *TaskType) {
	if t.Kind == "" {
		panic("taskflow: 空 kind 的类型登记")
	}
	if _, dup := typeRegistry[t.Kind]; dup {
		panic("taskflow: 重复登记类型 " + t.Kind)
	}
	typeRegistry[t.Kind] = t
}

func GetType(kind string) (*TaskType, error) {
	t, ok := typeRegistry[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTypeUnknown, kind)
	}
	return t, nil
}

// ListTypes 按 kind 排序返回全部类型元数据（供前端渲染）。
func ListTypes() []*TaskType {
	out := make([]*TaskType, 0, len(typeRegistry))
	for _, t := range typeRegistry {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// ---------- 内置类型 ----------

func workWorkflow() *WorkflowSpec {
	return &WorkflowSpec{
		Initial: "inbox",
		States: []StateSpec{
			{Key: "inbox", Label: "收件箱"},
			{Key: "this_week", Label: "本周待办"},
			{Key: "developing", Label: "开发中"},
			{Key: "pending_deploy", Label: "待上线"},
			{Key: "waiting_frontend", Label: "等待前端"},
			{Key: "waiting_test", Label: "等待测试"},
			{Key: "waiting_other", Label: "等待他人"},
			{Key: "done", Label: "已完成", Terminal: true},
		},
		Transitions: map[string][]string{
			"inbox":            {"this_week", "developing"},
			"this_week":        {"developing", "waiting_frontend", "waiting_test", "waiting_other", "inbox"},
			"developing":       {"pending_deploy", "waiting_frontend", "waiting_test", "waiting_other", "this_week"},
			"pending_deploy":   {"done", "developing"},
			"waiting_frontend": {"developing", "this_week"},
			"waiting_test":     {"developing", "this_week"},
			"waiting_other":    {"developing", "this_week"},
			"done":             {},
		},
	}
}

func learningWorkflow() *WorkflowSpec {
	return &WorkflowSpec{
		Initial: "queued",
		States: []StateSpec{
			{Key: "queued", Label: "待学"},
			{Key: "practicing", Label: "练习中"},
			{Key: "reviewing", Label: "复习中"},
			{Key: "mastered", Label: "已掌握", Terminal: true},
		},
		Transitions: map[string][]string{
			"queued":     {"practicing"},
			"practicing": {"reviewing", "queued"},
			"reviewing":  {"practicing", "mastered"},
			"mastered":   {},
		},
	}
}

func init() {
	RegisterType(&TaskType{
		Kind: "todo", Name: "待办", Description: "一次性任务，完成即结束",
		DefaultStrategy: StrategyManual, CompletesTask: true,
	})
	RegisterType(&TaskType{
		Kind: "work", Name: "工作项", Description: "带业务看板流转的一次性工作项",
		DefaultStrategy: StrategyManual, Workflow: workWorkflow(), CompletesTask: true,
		Outcome: OutcomeSpec{Fields: []OutcomeField{{Name: "note", Type: "text", Label: "完成备注"}}},
	})
	RegisterType(&TaskType{
		Kind: "card", Name: "记忆卡", Description: "FSRS 间隔重复，完成需评分",
		DefaultStrategy: StrategyFSRS, Workflow: learningWorkflow(),
		Outcome: OutcomeSpec{Fields: []OutcomeField{
			{Name: "rating", Type: "rating", Label: "回忆评分", Required: true},
			{Name: "answer", Type: "text", Label: "我的回忆"},
			{Name: "ai", Type: "ai", Label: "AI 评分结果"},
		}},
	})
	RegisterType(&TaskType{
		Kind: "reading", Name: "重读", Description: "固定间隔重读文章 / 文档",
		DefaultStrategy: StrategyInterval,
	})
	RegisterType(&TaskType{
		Kind: "habit", Name: "习惯打卡", Description: "周期打卡，连续天数由完成记录派生",
		DefaultStrategy: StrategyCron,
		Outcome: OutcomeSpec{Fields: []OutcomeField{{Name: "note", Type: "text", Label: "打卡备注"}}},
	})
	RegisterType(&TaskType{
		Kind: "report", Name: "周期汇报", Description: "周期性提交文字汇报（周报 / 巡检记录等）",
		DefaultStrategy: StrategyCron,
		Outcome: OutcomeSpec{Fields: []OutcomeField{{Name: "note", Type: "text", Label: "汇报内容", Required: true}}},
	})
}