package finance

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
	"gorm.io/gorm"
)

type txHTTPResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type txPageResp struct {
	List       []TransactionOut `json:"list"`
	Pagination struct {
		Page       int   `json:"page"`
		PageSize   int   `json:"page_size"`
		Total      int64 `json:"total"`
		TotalPages int   `json:"total_pages"`
	} `json:"pagination"`
}

func txTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	d := testutil.NewTestDB(t,
		&Account{}, &Installment{}, &Category{}, &Transaction{},
		&Debt{}, &Income{}, &Deposit{}, &Asset{}, &BalanceObserve{},
		&TransactionLink{},
	)
	if err := EnsureDefaultCategories(context.Background()); err != nil {
		t.Fatalf("EnsureDefaultCategories: %v", err)
	}
	return d
}

func txTestRouter() http.Handler {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	return r
}

func txCall(t *testing.T, h http.Handler, path string, data any, meta map[string]any) txHTTPResp {
	t.Helper()
	payload := map[string]any{"action": "call", "data": data}
	if meta != nil {
		payload["meta"] = meta
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out txHTTPResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v (body=%s)", path, err, rec.Body.String())
	}
	return out
}

func txLocalDate(y int, m time.Month, d int) string {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local).Format(time.RFC3339)
}

func txDecodeList(t *testing.T, resp txHTTPResp) txPageResp {
	t.Helper()
	if resp.Code != 0 {
		t.Fatalf("list 失败: %+v", resp)
	}
	var page txPageResp
	if err := json.Unmarshal(resp.Data, &page); err != nil {
		t.Fatalf("decode list: %v (data=%s)", err, string(resp.Data))
	}
	return page
}

func TestTransactionHTTPListCreateSummary(t *testing.T) {
	d := txTestDB(t)
	r := txTestRouter()

	var mealCat Category
	if err := d.Where("kind = ? AND name = ?", CategoryKindExpense, "餐饮美食").First(&mealCat).Error; err != nil {
		t.Fatalf("查询分类失败: %v", err)
	}
	acc := Account{Name: "微信零钱", Bank: "微信", Type: AccountTypeDebit}
	if err := d.Create(&acc).Error; err != nil {
		t.Fatalf("创建账户失败: %v", err)
	}

	// 1) create 未传 IsEffective → 默认 true，且附带分类 / 账户名称
	created1 := txCall(t, r, "/api/v1/finance-transactions/create", map[string]any{
		"TxDate":      txLocalDate(2024, 1, 15),
		"Amount":      -35.5,
		"Direction":   DirectionExpense,
		"Source":      SourceWechat,
		"Counterpart": "美团",
		"Description": "午餐",
		"CategoryID":  mealCat.ID,
		"AccountID":   acc.ID,
	}, nil)
	if created1.Code != 0 {
		t.Fatalf("create 失败: %+v", created1)
	}
	var tx1 TransactionOut
	if err := json.Unmarshal(created1.Data, &tx1); err != nil {
		t.Fatalf("decode created1: %v (data=%s)", err, string(created1.Data))
	}
	if !tx1.IsEffective {
		t.Errorf("create 省略 IsEffective 时应默认为 true: %+v", tx1)
	}
	if tx1.CategoryName != "餐饮美食" || tx1.AccountName != "微信零钱" {
		t.Errorf("create 返回的分类/账户名称不正确: %+v", tx1)
	}
	if tx1.ID == 0 {
		t.Fatalf("create 应返回新 ID")
	}

	// 2) create 显式 IsEffective=false → 保存为 false
	created2 := txCall(t, r, "/api/v1/finance-transactions/create", map[string]any{
		"TxDate":      txLocalDate(2024, 1, 20),
		"Amount":      -99,
		"Direction":   DirectionExpense,
		"Source":      SourceAlipay,
		"Counterpart": "某店",
		"Description": "购物",
		"CategoryID":  mealCat.ID,
		"AccountID":   acc.ID,
		"IsEffective": false,
	}, nil)
	if created2.Code != 0 {
		t.Fatalf("create 显式 false 失败: %+v", created2)
	}
	var tx2 TransactionOut
	if err := json.Unmarshal(created2.Data, &tx2); err != nil {
		t.Fatalf("decode created2: %v", err)
	}
	if tx2.IsEffective {
		t.Errorf("create 显式 IsEffective=false 应保存为 false: %+v", tx2)
	}
	gotTx2 := txCall(t, r, "/api/v1/finance-transactions/get", map[string]any{"ID": tx2.ID}, nil)
	if gotTx2.Code != 0 {
		t.Fatalf("get 失败: %+v", gotTx2)
	}
	var tx2Get Transaction
	if err := json.Unmarshal(gotTx2.Data, &tx2Get); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if tx2Get.IsEffective {
		t.Errorf("get 应返回 IsEffective=false")
	}

	// 3) create 无分类交易（未分类）
	created3 := txCall(t, r, "/api/v1/finance-transactions/create", map[string]any{
		"TxDate":      txLocalDate(2024, 2, 10),
		"Amount":      -10,
		"Direction":   DirectionExpense,
		"Source":      SourceJD,
		"Counterpart": "未知商户",
		"Description": "其他",
		"AccountID":   acc.ID,
	}, nil)
	if created3.Code != 0 {
		t.Fatalf("create 无分类失败: %+v", created3)
	}
	var tx3 TransactionOut
	if err := json.Unmarshal(created3.Data, &tx3); err != nil {
		t.Fatalf("decode created3: %v", err)
	}
	if !tx3.IsEffective {
		t.Errorf("create tx3 默认应为 true")
	}

	// 默认列表：tx_date DESC, id DESC；分页默认 1/20
	page := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{}, map[string]any{"page": 1, "pageSize": 20}))
	if page.Pagination.Total != 3 || len(page.List) != 3 {
		t.Fatalf("默认列表 total=%d len=%d, want 3/3", page.Pagination.Total, len(page.List))
	}
	if page.List[0].ID != tx3.ID || page.List[1].ID != tx2.ID || page.List[2].ID != tx1.ID {
		t.Errorf("默认排序不正确: got ids %d,%d,%d want %d,%d,%d",
			page.List[0].ID, page.List[1].ID, page.List[2].ID, tx3.ID, tx2.ID, tx1.ID)
	}
	if page.List[2].CategoryName != "餐饮美食" || page.List[2].AccountName != "微信零钱" {
		t.Errorf("列表行分类/账户名称不正确: %+v", page.List[2])
	}
	if page.List[0].CategoryName != "" || page.List[0].AccountName != "微信零钱" {
		t.Errorf("无分类行应为空分类名、账户名正常: %+v", page.List[0])
	}

	// 分页 page=2 pageSize=2
	page2 := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{}, map[string]any{"page": 2, "pageSize": 2}))
	if page2.Pagination.Total != 3 || page2.Pagination.TotalPages != 2 || len(page2.List) != 1 || page2.List[0].ID != tx1.ID {
		t.Errorf("分页结果不正确: %+v", page2)
	}

	// query 日期区间过滤
	pageRange := txDecodeList(t, txCall(t, r,
		"/api/v1/finance-transactions/list?start=2024-02-01&end=2024-02-29", map[string]any{}, nil))
	if len(pageRange.List) != 1 || pageRange.List[0].ID != tx3.ID {
		t.Errorf("query 日期过滤不正确: %+v", pageRange)
	}

	// meta startDate/endDate（camelCase）
	pageMetaRange := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{},
		map[string]any{"startDate": "2024-01-16", "endDate": "2024-01-31"}))
	if len(pageMetaRange.List) != 1 || pageMetaRange.List[0].ID != tx2.ID {
		t.Errorf("meta 日期过滤不正确: %+v", pageMetaRange)
	}

	// isEffective=false（meta 布尔）
	pageIneff := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{},
		map[string]any{"isEffective": false}))
	if len(pageIneff.List) != 1 || pageIneff.List[0].ID != tx2.ID {
		t.Errorf("isEffective=false 过滤不正确: %+v", pageIneff)
	}
	// is_effective=true（query snake_case）
	pageEff := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list?is_effective=true", map[string]any{}, nil))
	if len(pageEff.List) != 2 {
		t.Errorf("is_effective=true 应返回 2 条, got %d", len(pageEff.List))
	}

	// categoryId 过滤（meta camelCase）
	pageCat := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{},
		map[string]any{"categoryId": mealCat.ID}))
	if len(pageCat.List) != 2 {
		t.Errorf("categoryId 过滤应返回 2 条, got %d", len(pageCat.List))
	}
	// category_id 过滤（query snake_case）
	pageCatQ := txDecodeList(t, txCall(t, r,
		"/api/v1/finance-transactions/list?category_id="+jsonInt(mealCat.ID), map[string]any{}, nil))
	if len(pageCatQ.List) != 2 {
		t.Errorf("category_id 过滤应返回 2 条, got %d", len(pageCatQ.List))
	}

	// account_id 过滤
	pageAcc := txDecodeList(t, txCall(t, r,
		"/api/v1/finance-transactions/list?account_id="+jsonInt(acc.ID), map[string]any{}, nil))
	if len(pageAcc.List) != 3 {
		t.Errorf("account_id 过滤应返回 3 条, got %d", len(pageAcc.List))
	}
	// accountId 过滤（meta camelCase）
	pageAccMeta := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{},
		map[string]any{"accountId": acc.ID}))
	if len(pageAccMeta.List) != 3 {
		t.Errorf("accountId meta 过滤应返回 3 条, got %d", len(pageAccMeta.List))
	}

	// source 过滤
	pageSrc := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list?source="+SourceWechat, map[string]any{}, nil))
	if len(pageSrc.List) != 1 || pageSrc.List[0].ID != tx1.ID {
		t.Errorf("source 过滤不正确: %+v", pageSrc)
	}

	// keyword 搜索
	pageKw := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{},
		map[string]any{"keyword": "美团"}))
	if len(pageKw.List) != 1 || pageKw.List[0].ID != tx1.ID {
		t.Errorf("keyword 搜索不正确: %+v", pageKw)
	}

	// 非法日期参数 → 40001
	badDate := txCall(t, r, "/api/v1/finance-transactions/list?start=2024/13/40", map[string]any{}, nil)
	if badDate.Code != 40001 {
		t.Errorf("非法日期应返回 40001: %+v", badDate)
	}

	// summary：只统计生效交易，按分类名分组，未分类归"未分类"
	sumResp := txCall(t, r, "/api/v1/finance-transactions/summary",
		map[string]any{"start": "2024-01-01", "end": "2024-02-29"}, nil)
	if sumResp.Code != 0 {
		t.Fatalf("summary 失败: %+v", sumResp)
	}
	var sum []TransactionSummary
	if err := json.Unmarshal(sumResp.Data, &sum); err != nil {
		t.Fatalf("decode summary: %v (data=%s)", err, string(sumResp.Data))
	}
	if len(sum) != 2 {
		t.Fatalf("summary 分组数 = %d, want 2: %+v", len(sum), sum)
	}
	// amount DESC: -10 > -35.5 → 未分类在前
	if sum[0].Category != "未分类" || sum[0].Amount != -10 || sum[0].Count != 1 {
		t.Errorf("summary[0] 不正确: %+v", sum[0])
	}
	if sum[1].Category != "餐饮美食" || sum[1].Amount != -35.5 || sum[1].Count != 1 {
		t.Errorf("summary[1] 不正确: %+v", sum[1])
	}

	// summary 仅一月：tx2 不生效被排除
	sumJanResp := txCall(t, r, "/api/v1/finance-transactions/summary",
		map[string]any{"start": "2024-01-01", "end": "2024-01-31"}, nil)
	if sumJanResp.Code != 0 {
		t.Fatalf("summary 一月失败: %+v", sumJanResp)
	}
	var sumJan []TransactionSummary
	if err := json.Unmarshal(sumJanResp.Data, &sumJan); err != nil {
		t.Fatalf("decode summary Jan: %v", err)
	}
	if len(sumJan) != 1 || sumJan[0].Category != "餐饮美食" || sumJan[0].Amount != -35.5 || sumJan[0].Count != 1 {
		t.Errorf("summary 一月不正确: %+v", sumJan)
	}

	// summary 缺参 / 非法日期 → 40001
	missing := txCall(t, r, "/api/v1/finance-transactions/summary", map[string]any{"start": "2024-01-01"}, nil)
	if missing.Code != 40001 {
		t.Errorf("summary 缺 end 应返回 40001: %+v", missing)
	}
	invalid := txCall(t, r, "/api/v1/finance-transactions/summary",
		map[string]any{"start": "bad", "end": "2024-01-31"}, nil)
	if invalid.Code != 40001 {
		t.Errorf("summary 非法日期应返回 40001: %+v", invalid)
	}

	// update patch 把 IsEffective 改为 false
	upd := txCall(t, r, "/api/v1/finance-transactions/update",
		map[string]any{"ID": tx1.ID, "IsEffective": false}, nil)
	if upd.Code != 0 {
		t.Fatalf("update 失败: %+v", upd)
	}
	gotUpd := txCall(t, r, "/api/v1/finance-transactions/get", map[string]any{"ID": tx1.ID}, nil)
	if gotUpd.Code != 0 {
		t.Fatalf("get after update 失败: %+v", gotUpd)
	}
	var tx1After Transaction
	if err := json.Unmarshal(gotUpd.Data, &tx1After); err != nil {
		t.Fatalf("decode updated tx: %v", err)
	}
	if tx1After.IsEffective {
		t.Errorf("update 后 IsEffective 应为 false")
	}

	// summary 现在应只剩未分类
	sumAfterResp := txCall(t, r, "/api/v1/finance-transactions/summary",
		map[string]any{"start": "2024-01-01", "end": "2024-02-29"}, nil)
	if sumAfterResp.Code != 0 {
		t.Fatalf("summary after update 失败: %+v", sumAfterResp)
	}
	var sumAfter []TransactionSummary
	if err := json.Unmarshal(sumAfterResp.Data, &sumAfter); err != nil {
		t.Fatalf("decode summary after: %v", err)
	}
	if len(sumAfter) != 1 || sumAfter[0].Category != "未分类" {
		t.Errorf("update 后 summary 不正确: %+v", sumAfter)
	}

	// 软删后列表不再返回
	if del := txCall(t, r, "/api/v1/finance-transactions/delete", map[string]any{"ID": tx3.ID}, nil); del.Code != 0 {
		t.Fatalf("delete 失败: %+v", del)
	}
	pageAfterDel := txDecodeList(t, txCall(t, r, "/api/v1/finance-transactions/list", map[string]any{}, nil))
	if pageAfterDel.Pagination.Total != 2 {
		t.Errorf("删除后 total = %d, want 2", pageAfterDel.Pagination.Total)
	}
}

func jsonInt(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}
