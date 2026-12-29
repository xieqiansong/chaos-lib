package taskflow

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

func CreateProject(ctx context.Context, req CreateProjectRequest) (*ProjectView, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, &InvalidStateError{Msg: "项目名称不能为空"}
	}
	if req.ParentID != nil {
		if _, err := FindProject(ctx, *req.ParentID); err != nil {
			return nil, err
		}
	}
	orderNum := 0
	if req.OrderNum != nil {
		orderNum = *req.OrderNum
	}
	p := Project{
		ParentID: req.ParentID,
		Name:     strings.TrimSpace(req.Name),
		OrderNum: orderNum,
		Remark:   req.Remark,
	}
	if err := CreateProjectRow(ctx, &p); err != nil {
		return nil, fmt.Errorf("创建项目失败: %w", err)
	}
	v := projectToView(p)
	return &v, nil
}

func UpdateProject(ctx context.Context, id int, req UpdateProjectRequest) (*ProjectView, error) {
	p, err := FindProject(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, &InvalidStateError{Msg: "项目名称不能为空"}
		}
		p.Name = strings.TrimSpace(*req.Name)
	}
	if req.Remark != nil {
		p.Remark = *req.Remark
	}
	if req.OrderNum != nil {
		p.OrderNum = *req.OrderNum
	}
	if req.Archived != nil {
		p.Archived = *req.Archived
	}
	if req.ParentID != nil {
		if *req.ParentID == id {
			return nil, &InvalidStateError{Msg: "项目不能作为自己的子项目"}
		}
		if _, err := FindProject(ctx, *req.ParentID); err != nil {
			return nil, err
		}
		descendants, err := CollectDescendantProjectIDs(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, d := range descendants {
			if d == *req.ParentID {
				return nil, &InvalidStateError{Msg: "不能把项目挂到自己的子项目下"}
			}
		}
		p.ParentID = req.ParentID
	}
	if err := SaveProject(ctx, p); err != nil {
		return nil, fmt.Errorf("更新项目失败: %w", err)
	}
	v := projectToView(*p)
	return &v, nil
}

func DeleteProject(ctx context.Context, id int) error {
	if _, err := FindProject(ctx, id); err != nil {
		return err
	}
	children, err := CountChildProjects(ctx, id)
	if err != nil {
		return err
	}
	if children > 0 {
		return &InvalidStateError{Msg: "存在子项目，无法删除"}
	}
	tasks, err := CountTasksInProject(ctx, id)
	if err != nil {
		return err
	}
	if tasks > 0 {
		return &InvalidStateError{Msg: "项目下仍有任务，无法删除"}
	}
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Delete(&Project{}, "id = ?", id).Error
}

func ListProjectViews(ctx context.Context) ([]ProjectView, error) {
	rows, err := ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ProjectView, 0, len(rows))
	for _, p := range rows {
		out = append(out, projectToView(p))
	}
	return out, nil
}

// ProjectTreeViews 项目树（按 order_num / id 排序）。
func ProjectTreeViews(ctx context.Context) ([]ProjectView, error) {
	rows, err := ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	childrenMap := map[int][]Project{}
	var roots []Project
	for _, p := range rows {
		if p.ParentID == nil {
			roots = append(roots, p)
		} else {
			childrenMap[*p.ParentID] = append(childrenMap[*p.ParentID], p)
		}
	}
	sortByOrder := func(list []Project) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].OrderNum != list[j].OrderNum {
				return list[i].OrderNum < list[j].OrderNum
			}
			return list[i].ID < list[j].ID
		})
	}
	sortByOrder(roots)
	for _, c := range childrenMap {
		sortByOrder(c)
	}
	var build func(p Project) ProjectView
	build = func(p Project) ProjectView {
		v := projectToView(p)
		for _, c := range childrenMap[p.ID] {
			v.Children = append(v.Children, build(c))
		}
		return v
	}
	out := make([]ProjectView, 0, len(roots))
	for _, r := range roots {
		out = append(out, build(r))
	}
	return out, nil
}