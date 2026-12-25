package proxy

import (
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/pagination"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

type BrowserHistory struct {
	ID            string  `gorm:"primaryKey"`
	LastVisitTime float64 ``
	Title         string  ``
	TypeCount     int     ``
	// 注意：不要给 Url 加 gorm:"index"——存量 url 存在超长值（>2704 字节），PostgreSQL 上
	// btree 建索引会失败（SQLSTATE 54000）并中断 AutoMigrate；索引由 Migrate 钩子按方言补建。
	Url           string  ``
	VisitCount    int     ``
}

type BrowserHistoryVisit struct {
	ID               string  `gorm:"primaryKey"`
	HistoryID        string  ``
	IsLocal          bool    ``
	ReferringVisitID string  ``
	Transition       string  ``
	VisitID          string  ``
	VisitTime        float64 ``
}

func GetBrowserHistories(c *web.Context) {
	q := pagination.Parse(c)
	search := c.Query("search")

	histories, total, err := queryBrowserHistories(c.Request.Context(), search, q)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}

	renv.Success(c, pagination.New(histories, total, q))
}

func SaveBrowserHistory(c *web.Context) {
	var histories []BrowserHistory
	if err := envelope.Bind(c, &histories); err != nil {
		renv.Error(c, 400, err.Error())
		return
	}
	if len(histories) == 0 {
		renv.Error(c, 400, "数组不能为空")
		return
	}
	normalizeBrowserHistories(histories)
	if err := upsertBrowserHistories(c.Request.Context(), histories); err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, nil)
}

func SaveBrowserHistoryVisits(c *web.Context) {
	var visits []BrowserHistoryVisit
	if err := envelope.Bind(c, &visits); err != nil {
		renv.Error(c, 400, err.Error())
		return
	}
	if len(visits) == 0 {
		renv.Error(c, 400, "数组不能为空")
		return
	}
	uniqueList := normalizeBrowserVisits(visits)
	if err := upsertBrowserVisits(c.Request.Context(), uniqueList); err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, nil)
}
