package crud

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/pagination"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

type handler[T any] struct {
	opts       Opts[T]
	filterable map[string]struct{}
}

func (h *handler[T]) sortable(field string) bool {
	for _, f := range h.opts.Sortable {
		if f == field {
			return true
		}
	}
	return false
}

func (h *handler[T]) viewOne(row *T) any {
	if h.opts.ToResponse == nil {
		return row
	}
	return firstElem(h.opts.ToResponse([]*T{row}))
}

func (h *handler[T]) runHook(hook func(row *T) error, row *T) error {
	if hook == nil {
		return nil
	}
	return hook(row)
}

func (h *handler[T]) beforeUpdate(row *T) error {
	if h.opts.BeforeUpdate != nil {
		return h.opts.BeforeUpdate(row)
	}
	return h.runHook(h.opts.AfterUpdate, row) // 向后兼容：没配 BeforeUpdate 时仍在事务外执行原 AfterUpdate 做校验
}

type listMeta struct {
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
	Sort     string         `json:"sort"`
	Order    string         `json:"order"`
	Filter   map[string]any `json:"filter"`
	Keyword  string         `json:"keyword"`

	Like map[string]any `json:"like"`
}

func RegisterActions[T any](rg *web.RouterGroup, prefix string, opts Opts[T], toggle *ToggleOpts) *web.RouterGroup {
	h := &handler[T]{opts: opts, filterable: buildFilterable[T](opts.Filterable)}
	g := rg.Group("/" + prefix)
	if opts.V1ListHandler != nil {

		g.POST("/list", func(c *web.Context) {
			envelope.MetaToQuery(c)
			opts.V1ListHandler(c)
		})
	} else {
		g.POST("/list", h.listAction)
	}
	g.POST("/get", h.getAction)
	if opts.V1CreateHandler != nil {

		g.POST("/create", opts.V1CreateHandler)
	} else {
		g.POST("/create", h.createAction)
	}
	g.POST("/update", h.updateAction)
	g.POST("/delete", h.deleteAction)
	g.POST("/batchCreate", h.batchCreateAction)
	g.POST("/batchDelete", h.batchDeleteAction)
	if toggle != nil {
		g.POST("/status", h.statusAction(toggle))
	}
	return g
}

func (h *handler[T]) listAction(c *web.Context) {
	var meta listMeta
	envelope.GetMeta(c, &meta)
	q := pagination.Query{Page: meta.Page, PageSize: meta.PageSize}
	if q.Page < 1 {
		q.Page = pagination.DefaultPage
	}
	if q.PageSize < 1 || q.PageSize > pagination.MaxPageSize {
		q.PageSize = pagination.DefaultPageSize
	}

	db, err := requestDB(c)
	if err != nil {
		failInternal(c, "查询", err)
		return
	}
	base := db.Model(new(T))
	if kw := strings.TrimSpace(meta.Keyword); kw != "" && len(h.opts.Searchable) > 0 {
		ors := make([]string, 0, len(h.opts.Searchable))
		args := make([]any, 0, len(h.opts.Searchable))
		for _, f := range h.opts.Searchable {
			ors = append(ors, f+" LIKE ?")
			args = append(args, "%"+kw+"%")
		}
		base = base.Where(strings.Join(ors, " OR "), args...)
	}
	for _, f := range h.opts.Searchable {
		v, ok := meta.Like[f]
		if !ok {
			continue
		}
		s := strings.TrimSpace(fmt.Sprintf("%v", v))
		if s != "" {
			base = base.Where(f+" LIKE ?", "%"+s+"%")
		}
	}
	for k, v := range meta.Filter {
		if v == nil {
			continue
		}
		col := strings.ToLower(camelToSnake(strings.TrimSpace(k)))
		if _, ok := h.filterable[col]; !ok {
			fail(c, http.StatusBadRequest, "不支持的过滤字段: "+k)
			return
		}
		base = base.Where(col+" = ?", v)
	}
	if sf := meta.Sort; sf != "" && h.sortable(sf) {
		dir := "ASC"
		if strings.EqualFold(meta.Order, "desc") {
			dir = "DESC"
		}
		base = base.Order(sf + " " + dir)
	} else {
		if h.opts.DefaultOrder != "" {
			base = base.Order(h.opts.DefaultOrder)
		} else {
			base = base.Order("id DESC")
		}
	}

	var list []*T
	total, err := pagination.Paginate[*T](base, &list, q)
	if err != nil {
		failInternal(c, "查询", err)
		return
	}
	var items any = list
	if h.opts.ToResponse != nil {
		items = h.opts.ToResponse(list)
	}
	renv.Success(c, pagination.New(items, total, q))
}

func (h *handler[T]) getAction(c *web.Context) {
	var req struct {
		ID int `json:"id"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	db, err := requestDB(c)
	if err != nil {
		failInternal(c, "查询", err)
		return
	}
	var row T
	if err := db.First(&row, "id = ?", req.ID).Error; err != nil {
		fail(c, http.StatusNotFound, "记录不存在")
		return
	}
	renv.Success(c, h.viewOne(&row))
}

func (h *handler[T]) createAction(c *web.Context) {
	ptr := new(T)
	if err := envelope.Bind(c, ptr); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	// 1. 事务外前置校验（可自由查 DB）
	hbStart := time.Now()
	if err := h.runHook(h.opts.BeforeCreate, ptr); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	slog.Debug("crud create: BeforeCreate hook", "cost_ms", time.Since(hbStart).Milliseconds())

	// 2. 事务：Begin → Create → Commit
	txStart := time.Now()
	db, err := requestDB(c)
	if err != nil {
		failInternal(c, "创建", err)
		return
	}
	tx := db.Begin()
	txBeginMs := time.Since(txStart).Milliseconds()
	if err := tx.Create(ptr).Error; err != nil {
		tx.Rollback()
		failInternal(c, "创建", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		failInternal(c, "创建", err)
		return
	}
	slog.Debug("crud create: tx finished", "begin_ms", txBeginMs, "total_ms", time.Since(txStart).Milliseconds())

	// 3. AfterCreate 放到 Commit 之后，只能做副作用操作。
	// hook 内可能独立写 DB（如 shareddata 落库）或做网络 IO，留在事务内会与 SQLite 单写锁互等，
	// 且连接池很小时会因嵌套取连接直接挂起。
	if err := h.runHook(h.opts.AfterCreate, ptr); err != nil {
		slog.Warn("crud create: AfterCreate hook failed (post-commit, cannot rollback)", "err", err)
	}
	renv.Success(c, h.viewOne(ptr))
}

func (h *handler[T]) updateAction(c *web.Context) {
	var idReq struct {
		ID int `json:"id"`
	}
	if err := envelope.Bind(c, &idReq); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}

	// 1. 事务外预读行 + 前置校验（hook 内可自由查 DB，不会与后续事务嵌套）
	preStart := time.Now()
	db, err := requestDB(c)
	if err != nil {
		failInternal(c, "更新", err)
		return
	}
	var ptr T
	if err := db.First(&ptr, "id = ?", idReq.ID).Error; err != nil {
		fail(c, http.StatusNotFound, "记录不存在")
		return
	}
	if err := h.beforeUpdate(&ptr); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	slog.Debug("crud update: pre-check done", "cost_ms", time.Since(preStart).Milliseconds())

	// 2. 解析 patch
	var patch map[string]any
	if err := envelope.Bind(c, &patch); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	for _, k := range []string{"ID", "id", "CreatedAt", "created_at", "UpdatedAt", "updated_at", "IsDeleted", "is_deleted"} {
		delete(patch, k)
	}
	for key := range patch {
		lk := camelToSnake(key)
		for _, p := range h.opts.Protected {
			if lk == camelToSnake(p) {
				delete(patch, key)
				break
			}
		}
	}

	// 3. 事务：Begin → Updates → 重读 → Commit
	txStart := time.Now()
	tx := db.Begin()
	txBeginMs := time.Since(txStart).Milliseconds()

	// 重新用 tx 读一次最新状态
	if err := tx.First(&ptr, "id = ?", idReq.ID).Error; err != nil {
		tx.Rollback()
		fail(c, http.StatusNotFound, "记录不存在")
		return
	}
	if err := tx.Model(&ptr).Updates(patch).Error; err != nil {
		tx.Rollback()
		failInternal(c, "更新", err)
		return
	}
	if err := tx.First(&ptr, "id = ?", idReq.ID).Error; err != nil {
		tx.Rollback()
		failInternal(c, "更新后重读", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		failInternal(c, "更新", err)
		return
	}
	slog.Debug("crud update: tx committed", "begin_ms", txBeginMs, "total_ms", time.Since(txStart).Milliseconds())

	// 4. AfterUpdate 放到 Commit 之后，只能做副作用操作
	if err := h.runHook(h.opts.AfterUpdate, &ptr); err != nil {
		slog.Warn("crud update: AfterUpdate hook failed (post-commit, cannot rollback)", "err", err)
	}
	renv.Success(c, h.viewOne(&ptr))
}

func (h *handler[T]) deleteAction(c *web.Context) {
	var req struct {
		ID int `json:"id"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	db, err := requestDB(c)
	if err != nil {
		failInternal(c, "删除", err)
		return
	}
	tx := db.Begin()
	var ptr T
	if err := tx.First(&ptr, "id = ?", req.ID).Error; err != nil {
		tx.Rollback()
		fail(c, http.StatusNotFound, "记录不存在")
		return
	}
	if err := tx.Delete(&ptr).Error; err != nil {
		tx.Rollback()
		failInternal(c, "删除", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		failInternal(c, "删除", err)
		return
	}
	// AfterDelete 放到 Commit 之后：hook 是副作用（停 daemon 转发 / 清理关联资源），
	// 不应该在持锁的事务内独立写 DB，否则 SQLite 单写锁下极易 SQLITE_BUSY。
	if err := h.runHook(h.opts.AfterDelete, &ptr); err != nil {
		slog.Warn("crud delete: AfterDelete hook failed (post-commit, cannot rollback)", "err", err)
	}
	renv.Success(c, nil)
}

func (h *handler[T]) batchCreateAction(c *web.Context) {
	var req struct {
		Items []T `json:"items"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	if len(req.Items) == 0 {
		fail(c, http.StatusBadRequest, "items 为空")
		return
	}
	// BeforeCreate 按契约在事务外执行，可自由查 DB；放进事务会与 SQLite 单写锁互等
	for i := range req.Items {
		if err := h.runHook(h.opts.BeforeCreate, &req.Items[i]); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
	}
	db, err := requestDB(c)
	if err != nil {
		failInternal(c, "批量创建", err)
		return
	}
	tx := db.Begin()
	if err := tx.Create(&req.Items).Error; err != nil {
		tx.Rollback()
		failInternal(c, "批量创建", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		failInternal(c, "批量创建", err)
		return
	}
	var items any = req.Items
	renv.Success(c, items)
}

func (h *handler[T]) batchDeleteAction(c *web.Context) {
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	if len(req.IDs) == 0 {
		fail(c, http.StatusBadRequest, "ids 为空")
		return
	}
	db, err := requestDB(c)
	if err != nil {
		failInternal(c, "批量删除", err)
		return
	}
	tx := db.Begin()
	if err := tx.Where("id IN ?", req.IDs).Delete(new(T)).Error; err != nil {
		tx.Rollback()
		failInternal(c, "批量删除", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		failInternal(c, "批量删除", err)
		return
	}
	renv.Success(c, nil)
}

func (h *handler[T]) statusAction(toggle *ToggleOpts) web.HandlerFunc {
	return func(c *web.Context) {
		var req struct {
			ID     int  `json:"id"`
			Status bool `json:"status"`
		}
		if err := envelope.Bind(c, &req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		var row any
		var err error
		if toggle.SetterCtx != nil {
			row, err = toggle.SetterCtx(c.Request.Context(), req.ID, req.Status)
		} else {
			row, err = toggle.Setter(req.ID, req.Status)
		}
		if err != nil {
			httpx.MapError(c, err, toggle.ErrRules)
			return
		}
		renv.Success(c, row)
	}
}
