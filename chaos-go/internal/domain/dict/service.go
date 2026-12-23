package dict

import "context"

type DictNode struct {
	ID       int        `json:"ID"`
	Label    string     `json:"Label"`
	Value    string     `json:"Value"`
	ParentID int        `json:"ParentID"`
	Sort     int        `json:"Sort"`
	Status   bool       `json:"Status"`
	Children []DictNode `json:"Children,omitempty"`
}

type DictOption struct {
	ID       int    `json:"ID"`
	Label    string `json:"Label"`
	Value    string `json:"Value"`
	ParentID int    `json:"ParentID"`
}

func SetDictTypeStatus(ctx context.Context, id int, status bool) (any, error) {
	if _, err := FindDictTypeByID(ctx, id); err != nil {
		return nil, err
	}
	return UpdateDictTypeStatus(ctx, id, status)
}

func SetDictDataStatus(ctx context.Context, id int, status bool) (any, error) {
	if _, err := FindDictDataByID(ctx, id); err != nil {
		return nil, err
	}
	return UpdateDictDataStatus(ctx, id, status)
}

func BuildTree(ctx context.Context, typeCode string) ([]DictNode, error) {
	rows, err := ListByTypeCode(ctx, typeCode)
	if err != nil {
		return nil, err
	}
	return buildTree(rows), nil
}

func buildTree(rows []DictData) []DictNode {
	byID := make(map[int]*DictNode, len(rows))
	for i := range rows {
		r := &rows[i]
		byID[r.ID] = &DictNode{
			ID:       r.ID,
			Label:    r.Label,
			Value:    r.Value,
			ParentID: r.ParentID,
			Sort:     r.Sort,
			Status:   r.Status,
		}
	}

	roots := make([]DictNode, 0, len(rows))
	for _, n := range byID {
		if n.ParentID == 0 {
			roots = append(roots, *n)
			continue
		}
		if parent, ok := byID[n.ParentID]; ok {
			parent.Children = append(parent.Children, *n)
		} else {
			roots = append(roots, *n)
		}
	}
	return roots
}

func ListOptions(ctx context.Context, typeCode string) ([]DictOption, error) {
	rows, err := ListEnabledByTypeCode(ctx, typeCode)
	if err != nil {
		return nil, err
	}
	opts := make([]DictOption, 0, len(rows))
	for _, r := range rows {
		opts = append(opts, DictOption{
			ID:       r.ID,
			Label:    r.Label,
			Value:    r.Value,
			ParentID: r.ParentID,
		})
	}
	return opts, nil
}
