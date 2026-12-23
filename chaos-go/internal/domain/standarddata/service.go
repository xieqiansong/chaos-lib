package standarddata

import "context"

import "strconv"

func ToggleStatus(ctx context.Context, id int, status bool) (any, error) {
	sid := strconv.Itoa(id)
	if _, err := FindActiveByID(ctx, sid); err != nil {
		return nil, err
	}
	return SetStatus(ctx, sid, status)
}
