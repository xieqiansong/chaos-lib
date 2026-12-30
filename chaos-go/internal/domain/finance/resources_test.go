package finance

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
	"gorm.io/gorm"
)

type resResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type resPage[T any] struct {
	List       []T `json:"list"`
	Pagination struct {
		Page       int   `json:"page"`
		PageSize   int   `json:"page_size"`
		Total      int64 `json:"total"`
		TotalPages int   `json:"total_pages"`
	} `json:"pagination"`
}

func resCall(t *testing.T, h http.Handler, path string, data any, meta map[string]any) resResp {
	t.Helper()
	if meta == nil {
		meta = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": meta})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out resResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v body=%s", path, err, rec.Body.String())
	}
	return out
}

func resSetup(t *testing.T) (*gorm.DB, http.Handler) {
	t.Helper()
	db := testutil.NewTestDB(t, &Account{}, &Installment{}, &Category{}, &Transaction{}, &Debt{}, &Income{}, &Deposit{}, &Asset{}, &BalanceObserve{}, &TransactionLink{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	registerResourceRoutes(g)
	registerTransactionRoutes(g) // 观察点测试需要交易创建 / 删除联动重算
	return db, r
}

func resOK(t *testing.T, path string, resp resResp) {
	t.Helper()
	if resp.Code != 0 {
		t.Fatalf("%s 应成功，got code=%d message=%s", path, resp.Code, resp.Message)
	}
}

func resDecode[T any](t *testing.T, path string, resp resResp) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(resp.Data, &v); err != nil {
		t.Fatalf("%s decode data: %v raw=%s", path, err, string(resp.Data))
	}
	return v
}

func resApprox(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("%s: got %v want %v", label, got, want)
	}
}

func resCreateAccount(t *testing.T, h http.Handler, fields map[string]any) Account {
	t.Helper()
	path := "/api/v1/finance-accounts/create"
	resp := resCall(t, h, path, fields, nil)
	resOK(t, path, resp)
	return resDecode[Account](t, path, resp)
}

func TestResCategoryDuplicate(t *testing.T) {
	_, h := resSetup(t)
	path := "/api/v1/finance-categories/create"

	r1 := resCall(t, h, path, map[string]any{"Name": "餐饮", "Kind": CategoryKindExpense}, nil)
	resOK(t, path, r1)
	c1 := resDecode[Category](t, path, r1)
	if c1.ID == 0 {
		t.Fatalf("分类创建未返回 ID")
	}

	dup := resCall(t, h, path, map[string]any{"Name": "餐饮", "Kind": CategoryKindExpense}, nil)
	if dup.Code == 0 || !strings.Contains(dup.Message, "已存在") {
		t.Fatalf("同 kind+name 重复应失败，got %+v", dup)
	}

	r2 := resCall(t, h, path, map[string]any{"Name": "餐饮", "Kind": CategoryKindIncome}, nil)
	resOK(t, path, r2)

	r3 := resCall(t, h, path, map[string]any{"Name": "交通", "Kind": CategoryKindExpense}, nil)
	resOK(t, path, r3)
	c3 := resDecode[Category](t, path, r3)

	updPath := "/api/v1/finance-categories/update"
	updSelf := resCall(t, h, updPath, map[string]any{"id": c3.ID, "Name": "交通"}, nil)
	resOK(t, updPath, updSelf)

	listPath := "/api/v1/finance-categories/list"
	listResp := resCall(t, h, listPath, map[string]any{}, map[string]any{"page": 1, "pageSize": 20})
	resOK(t, listPath, listResp)
	page := resDecode[resPage[Category]](t, listPath, listResp)
	if len(page.List) != 3 {
		t.Fatalf("分类列表应有 3 条，got %d", len(page.List))
	}
	// kind ASC, id ASC → expense: 餐饮(1), 交通(3) → income: 餐饮(2)
	wantNames := []string{"餐饮", "交通", "餐饮"}
	wantKinds := []string{CategoryKindExpense, CategoryKindExpense, CategoryKindIncome}
	for i := range wantNames {
		if page.List[i].Name != wantNames[i] || page.List[i].Kind != wantKinds[i] {
			t.Fatalf("分类顺序错误 idx=%d got=%+v", i, page.List[i])
		}
	}
}

func TestResAccountListOrderAndCascadeDelete(t *testing.T) {
	_, h := resSetup(t)

	wx := resCreateAccount(t, h, map[string]any{"Name": "微信零钱", "Type": AccountTypeDebit, "Bank": "微信"})
	resCreateAccount(t, h, map[string]any{"Name": "招商银行", "Type": AccountTypeDebit, "Bank": "招商银行"})
	resCreateAccount(t, h, map[string]any{"Name": "余额宝", "Type": AccountTypeInvestment, "Bank": "支付宝"})
	resCreateAccount(t, h, map[string]any{"Name": "微信零钱通", "Type": AccountTypeDebit, "Bank": "微信"})
	resCreateAccount(t, h, map[string]any{"Name": "农商行", "Type": AccountTypeCredit, "Bank": "农商行"})

	listPath := "/api/v1/finance-accounts/list"
	resp := resCall(t, h, listPath, map[string]any{}, map[string]any{"page": 1, "pageSize": 20})
	resOK(t, listPath, resp)
	page := resDecode[resPage[Account]](t, listPath, resp)
	want := []string{"微信零钱", "微信零钱通", "余额宝", "农商行", "招商银行"}
	if len(page.List) != len(want) {
		t.Fatalf("账户列表长度错误: %d", len(page.List))
	}
	for i, name := range want {
		if page.List[i].Name != name {
			t.Fatalf("账户排序错误 idx=%d got=%s want=%s", i, page.List[i].Name, name)
		}
	}
	if page.Pagination.Total != 5 || page.Pagination.TotalPages != 1 {
		t.Fatalf("分页信息错误: %+v", page.Pagination)
	}

	// keyword 过滤 name/bank
	kwResp := resCall(t, h, listPath, map[string]any{}, map[string]any{"page": 1, "pageSize": 20, "keyword": "微信"})
	resOK(t, listPath, kwResp)
	kwPage := resDecode[resPage[Account]](t, listPath, kwResp)
	if len(kwPage.List) != 2 || kwPage.Pagination.Total != 2 {
		t.Fatalf("keyword 过滤结果错误: %+v", kwPage)
	}

	// 分页
	p2 := resCall(t, h, listPath, map[string]any{}, map[string]any{"page": 2, "pageSize": 2})
	resOK(t, listPath, p2)
	p2Page := resDecode[resPage[Account]](t, listPath, p2)
	if len(p2Page.List) != 2 || p2Page.List[0].Name != "余额宝" || p2Page.Pagination.TotalPages != 3 {
		t.Fatalf("分页切片错误: %+v", p2Page)
	}

	// 删除账户级联软删分期
	instPath := "/api/v1/finance-installments/create"
	instResp := resCall(t, h, instPath, map[string]any{
		"AccountID": wx.ID, "Title": "账单分期", "TotalAmount": 600, "TotalPeriods": 3,
		"StartDate": "2099-01-10T00:00:00Z",
	}, nil)
	resOK(t, instPath, instResp)
	inst := resDecode[InstallmentOut](t, instPath, instResp)

	delPath := "/api/v1/finance-accounts/delete"
	delResp := resCall(t, h, delPath, map[string]any{"id": wx.ID}, nil)
	resOK(t, delPath, delResp)

	getInst := resCall(t, h, "/api/v1/finance-installments/get", map[string]any{"id": inst.ID}, nil)
	if getInst.Code != 40400 {
		t.Fatalf("账户删除后分期应被级联软删（40400），got %+v", getInst)
	}
}

func TestResAccountObserveReconcile(t *testing.T) {
	db, h := resSetup(t)
	// Balance/LqtYield 是推算余额系统缓存：创建时忽略入参归零，更新时 Protected 不可写
	lqt := resCreateAccount(t, h, map[string]any{
		"Name": "微信零钱通", "Bank": "微信", "Type": AccountTypeInvestment, "Balance": 999,
	})
	bank := resCreateAccount(t, h, map[string]any{
		"Name": "招商银行", "Bank": "招商银行", "Type": AccountTypeDebit, "Balance": 888,
	})
	if lqt.Balance != 0 {
		t.Fatalf("账户创建应忽略 Balance 入参，got %v", lqt.Balance)
	}

	updPath := "/api/v1/finance-accounts/update"
	updResp := resCall(t, h, updPath, map[string]any{"id": lqt.ID, "Note": "x", "Balance": 5555.5, "LqtYield": 1.2}, nil)
	resOK(t, updPath, updResp)
	if got := resDecode[Account](t, updPath, updResp); got.Balance != 0 || got.LqtYield != 0 {
		t.Fatalf("Balance/LqtYield 应为 Protected 字段不可写入，got %+v", got)
	}

	lqtID, bankID := lqt.ID, bank.ID
	day := func(s string) time.Time {
		tm, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatalf("parse date %s: %v", s, err)
		}
		return tm
	}
	rows := []Transaction{
		{TxDate: day("2026-01-05"), Amount: -100, Direction: DirectionExpense, IsEffective: true, AccountID: &lqtID},
		{TxDate: day("2026-01-10"), Amount: 200, Direction: DirectionIncome, IsEffective: true, AccountID: &lqtID},
		{TxDate: day("2026-02-01"), Amount: -30, Direction: "", IsEffective: true, AccountID: &lqtID},
		{TxDate: day("2026-02-05"), Amount: 40, Direction: "", IsEffective: true, AccountID: &lqtID},
		{TxDate: day("2026-02-10"), Amount: 50, Direction: DirectionNeutral, IsEffective: true, AccountID: &lqtID, TransferToAccountID: &bankID},
		{TxDate: day("2026-02-15"), Amount: 20, Direction: DirectionNeutral, IsEffective: true, AccountID: &lqtID, TransferToAccountID: &lqtID}, // 自转不改变余额
		{TxDate: day("2026-03-10"), Amount: 30, Direction: DirectionNeutral, IsEffective: true, AccountID: &bankID, TransferToAccountID: &lqtID},
		{TxDate: day("2026-04-01"), Amount: -500, Direction: DirectionExpense, IsEffective: false, AccountID: &lqtID},
		{TxDate: day("2026-03-15"), Amount: -80, Direction: DirectionExpense, IsEffective: true, AccountID: &bankID},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("insert transactions: %v", err)
	}

	// ── 无观察点：零基线，推算余额 = 全部净流 ──
	recPath := "/api/v1/finance-accounts/reconcile"
	recResp := resCall(t, h, recPath, map[string]any{}, nil)
	resOK(t, recPath, recResp)
	var recs []ReconcileRow
	if err := json.Unmarshal(recResp.Data, &recs); err != nil {
		t.Fatalf("decode reconcile: %v raw=%s", err, string(recResp.Data))
	}
	if len(recs) != 2 || recs[0].Name != "微信零钱通" || recs[1].Name != "招商银行" {
		t.Fatalf("核对行数/排序错误: %+v", recs)
	}
	gotLqt, gotBank := recs[0], recs[1]

	if gotLqt.HasObserve || gotLqt.ObserveCount != 0 || gotLqt.LatestObserveDate != "" || gotLqt.LastDiff != nil {
		t.Fatalf("无观察点时不应有点位信息: %+v", gotLqt)
	}
	if gotLqt.SinceTxCount != 7 || gotLqt.SinceIneffective != 1 {
		t.Fatalf("lqt 期间笔数错误: %+v", gotLqt)
	}
	resApprox(t, "lqt SinceExpense", gotLqt.SinceExpense, 130)
	resApprox(t, "lqt SinceIncome", gotLqt.SinceIncome, 240)
	resApprox(t, "lqt SinceTransferIn", gotLqt.SinceTransferIn, 30)
	resApprox(t, "lqt SinceTransferOut", gotLqt.SinceTransferOut, 50) // 自转不计
	resApprox(t, "lqt SinceNetChange", gotLqt.SinceNetChange, 90)
	resApprox(t, "lqt ComputedBalance", gotLqt.ComputedBalance, 90)
	if gotLqt.SinceFirstTxDate != "2026-01-05" || gotLqt.SinceLastTxDate != "2026-03-10" {
		t.Fatalf("lqt 期间日期错误: %s ~ %s", gotLqt.SinceFirstTxDate, gotLqt.SinceLastTxDate)
	}

	if gotBank.SinceTxCount != 3 || gotBank.SinceIneffective != 0 {
		t.Fatalf("bank 期间笔数错误: %+v", gotBank)
	}
	resApprox(t, "bank SinceExpense", gotBank.SinceExpense, 80)
	resApprox(t, "bank SinceTransferIn", gotBank.SinceTransferIn, 50)
	resApprox(t, "bank SinceTransferOut", gotBank.SinceTransferOut, 30)
	resApprox(t, "bank SinceNetChange", gotBank.SinceNetChange, -60)
	resApprox(t, "bank ComputedBalance", gotBank.ComputedBalance, -60)

	// ── 观察点 1：零钱通 2026-03-01 日末余额 200 ──
	obsPath := "/api/v1/finance-observes/create"
	obsYield := 5.5
	obs1Resp := resCall(t, h, obsPath, map[string]any{
		"accountId": lqt.ID, "observedAt": "2026-03-01", "balance": 200, "lqtYield": obsYield, "note": "月初盘点",
	}, nil)
	resOK(t, obsPath, obs1Resp)
	obs1 := resDecode[BalanceObserve](t, obsPath, obs1Resp)
	if obs1.ID == 0 || obs1.Source != ObserveSourceManual || obs1.LqtYield == nil || *obs1.LqtYield != 5.5 {
		t.Fatalf("观察点创建结果错误: %+v", obs1)
	}

	// 创建后余额缓存重算：200 + 点后净流 30 = 230
	getPath := "/api/v1/finance-accounts/get"
	getResp := resCall(t, h, getPath, map[string]any{"id": lqt.ID}, nil)
	resOK(t, getPath, getResp)
	resApprox(t, "观察点后账户缓存", resDecode[Account](t, getPath, getResp).Balance, 230)

	recResp = resCall(t, h, recPath, map[string]any{}, nil)
	resOK(t, recPath, recResp)
	if err := json.Unmarshal(recResp.Data, &recs); err != nil {
		t.Fatalf("decode reconcile: %v", err)
	}
	gotLqt = recs[0]
	if !gotLqt.HasObserve || gotLqt.ObserveCount != 1 || gotLqt.LatestObserveDate != "2026-03-01" {
		t.Fatalf("观察点概况错误: %+v", gotLqt)
	}
	resApprox(t, "lqt LatestObserveBalance", gotLqt.LatestObserveBalance, 200)
	resApprox(t, "lqt ComputedBalance(点后净流30)", gotLqt.ComputedBalance, 230)
	resApprox(t, "lqt SinceNetChange", gotLqt.SinceNetChange, 30)
	if gotLqt.SinceTxCount != 1 {
		t.Fatalf("lqt 点后笔数应为 1: %+v", gotLqt)
	}
	// 最近区间差异：首点 vs 零基线 = 200 − (0 + 60 + 5.5收益) = 134.5（零钱通收益加回期望，差异只剩真漏账）
	if gotLqt.LastDiff == nil {
		t.Fatalf("应有区间差异: %+v", gotLqt)
	}
	resApprox(t, "lqt LastDiffvs00", *gotLqt.LastDiff, 134.5)

	// 观察点列表：filter account_id
	listObs := resCall(t, h, "/api/v1/finance-observes/list", map[string]any{}, map[string]any{
		"page": 1, "pageSize": 20, "filter": map[string]any{"account_id": lqt.ID},
	})
	resOK(t, "obs list", listObs)
	obsPage := resDecode[resPage[BalanceObserve]](t, "obs list", listObs)
	if len(obsPage.List) != 1 || obsPage.List[0].ID != obs1.ID {
		t.Fatalf("观察点列表错误: %+v", obsPage)
	}

	// ── 观察点 2：2026-04-01 日末余额 260、累计收益 9.9 → 区间差异 260 −(200+30+4.4)=25.6 ──
	obs2Resp := resCall(t, h, obsPath, map[string]any{
		"accountId": lqt.ID, "observedAt": "2026-04-01T12:00:00+08:00", "balance": 260, "lqtYield": 9.9,
	}, nil)
	resOK(t, obsPath, obs2Resp)
	obs2 := resDecode[BalanceObserve](t, obsPath, obs2Resp)
	if got := obs2.ObservedAt.Format("2006-01-02"); got != "2026-04-01" {
		t.Fatalf("ISO8601 日期应归一化到当日: %s", got)
	}

	recResp = resCall(t, h, recPath, map[string]any{}, nil)
	resOK(t, recPath, recResp)
	_ = json.Unmarshal(recResp.Data, &recs)
	gotLqt = recs[0]
	resApprox(t, "lqt ComputedBalance(两点)", gotLqt.ComputedBalance, 260)
	resApprox(t, "lqt LastDiff(含收益增量)", *gotLqt.LastDiff, 25.6)

	// ── 序列分析：基线 + 两点 + 尾段 ──
	anaPath := "/api/v1/finance-observes/analysis"
	anaResp := resCall(t, h, anaPath, map[string]any{"accountId": lqt.ID}, nil)
	resOK(t, anaPath, anaResp)
	ana := resDecode[ObserveAnalysis](t, anaPath, anaResp)
	if ana.AccountName != "微信零钱通" || len(ana.Points) != 3 {
		t.Fatalf("分析点数错误: %+v", ana)
	}
	base, p1, p2 := ana.Points[0], ana.Points[1], ana.Points[2]
	if base.ID != 0 || base.Source != "baseline" || base.ObservedAt != "2026-01-04" || base.Balance != 0 || base.Diff != nil {
		t.Fatalf("隐式基线错误: %+v", base)
	}
	if p1.ID != obs1.ID || p1.TxCount != 6 || p1.Diff == nil {
		t.Fatalf("首点区间错误: %+v", p1)
	}
	resApprox(t, "p1 NetFlow", *p1.NetFlow, 60)
	resApprox(t, "p1 YieldDelta", p1.YieldDelta, 5.5)
	resApprox(t, "p1 Expected", *p1.Expected, 65.5)
	resApprox(t, "p1 Diff", *p1.Diff, 134.5)
	if p2.ID != obs2.ID || p2.TxCount != 1 || p2.Diff == nil {
		t.Fatalf("次点区间错误: %+v", p2)
	}
	resApprox(t, "p2 NetFlow", *p2.NetFlow, 30)
	resApprox(t, "p2 YieldDelta", p2.YieldDelta, 4.4)
	resApprox(t, "p2 Expected", *p2.Expected, 234.4)
	resApprox(t, "p2 Diff", *p2.Diff, 25.6)
	resApprox(t, "ana SinceNetChange", ana.SinceNetChange, 0)
	resApprox(t, "ana ComputedBalance", ana.ComputedBalance, 260)

	// ── 异常分支 ──
	dup := resCall(t, h, obsPath, map[string]any{"accountId": lqt.ID, "observedAt": "2026-03-01", "balance": 1}, nil)
	if dup.Code == 0 || !strings.Contains(dup.Message, "已存在") {
		t.Fatalf("同日重复应拒绝: %+v", dup)
	}
	missing := resCall(t, h, obsPath, map[string]any{"accountId": 999999, "observedAt": "2026-05-01", "balance": 1}, nil)
	if missing.Code != 40400 || missing.Message != "账户不存在" {
		t.Fatalf("不存在账户应 40400: %+v", missing)
	}
	badDate := resCall(t, h, obsPath, map[string]any{"accountId": lqt.ID, "observedAt": "not-a-date", "balance": 1}, nil)
	if badDate.Code == 0 || !strings.Contains(badDate.Message, "日期格式不正确") {
		t.Fatalf("非法日期应拒绝: %+v", badDate)
	}

	// ── 删除观察点：缓存重算 ──
	delObs := resCall(t, h, "/api/v1/finance-observes/delete", map[string]any{"id": obs1.ID}, nil)
	resOK(t, "obs delete", delObs)
	getResp = resCall(t, h, getPath, map[string]any{"id": lqt.ID}, nil)
	resOK(t, getPath, getResp)
	resApprox(t, "删除点后缓存(260+0)", resDecode[Account](t, getPath, getResp).Balance, 260)

	anaResp = resCall(t, h, anaPath, map[string]any{"accountId": lqt.ID}, nil)
	resOK(t, anaPath, anaResp)
	ana = resDecode[ObserveAnalysis](t, anaPath, anaResp)
	if len(ana.Points) != 2 {
		t.Fatalf("删除后分析点数应为 2: %+v", ana)
	}
	p1 = ana.Points[1]
	if p1.TxCount != 7 || p1.Diff == nil {
		t.Fatalf("删除后区间错误: %+v", p1)
	}
	resApprox(t, "删除后 p1 NetFlow", *p1.NetFlow, 90)
	resApprox(t, "删除后 p1 YieldDelta", p1.YieldDelta, 9.9)
	resApprox(t, "删除后 p1 Expected", *p1.Expected, 99.9)
	resApprox(t, "删除后 p1 Diff", *p1.Diff, 160.1)

	// ── 交易创建 / 删除联动重算 ──
	txCreatePath := "/api/v1/finance-transactions/create"
	txResp := resCall(t, h, txCreatePath, map[string]any{
		"TxDate": "2026-05-01T00:00:00Z", "Amount": 100, "Direction": DirectionIncome, "IsEffective": true, "AccountID": lqt.ID,
	}, nil)
	resOK(t, txCreatePath, txResp)
	getResp = resCall(t, h, getPath, map[string]any{"id": lqt.ID}, nil)
	resOK(t, getPath, getResp)
	resApprox(t, "交易创建后缓存(260+100)", resDecode[Account](t, getPath, getResp).Balance, 360)

	txDelResp := resCall(t, h, "/api/v1/finance-transactions/delete", map[string]any{"id": resDecode[TransactionOut](t, txCreatePath, txResp).ID}, nil)
	resOK(t, "tx delete", txDelResp)
	getResp = resCall(t, h, getPath, map[string]any{"id": lqt.ID}, nil)
	resOK(t, getPath, getResp)
	resApprox(t, "交易删除后缓存回落", resDecode[Account](t, getPath, getResp).Balance, 260)
}

func TestResInstallmentCreatePay(t *testing.T) {
	_, h := resSetup(t)
	acc := resCreateAccount(t, h, map[string]any{"Name": "招行信用卡", "Type": AccountTypeCredit})

	createPath := "/api/v1/finance-installments/create"
	resp := resCall(t, h, createPath, map[string]any{
		"AccountID": acc.ID, "Title": "手机分期", "TotalAmount": 1000, "TotalPeriods": 3,
		"StartDate": "2099-01-15T00:00:00Z",
	}, nil)
	resOK(t, createPath, resp)
	out := resDecode[InstallmentOut](t, createPath, resp)
	if out.ID == 0 || out.Title != "手机分期" || out.Status != InstallmentStatusActive {
		t.Fatalf("分期创建结果错误: %+v", out)
	}
	resApprox(t, "installment PeriodAmount", out.PeriodAmount, 333.33)
	if out.RemainingPeriods != 3 || out.NextDueDate != "2099-01-15" {
		t.Fatalf("分期派生字段错误: rem=%d due=%s", out.RemainingPeriods, out.NextDueDate)
	}
	resApprox(t, "installment RemainingAmount", out.RemainingAmount, 999.99)

	// 起始日 31 号 → 到期日取 28 号
	start31 := resCall(t, h, createPath, map[string]any{
		"AccountID": acc.ID, "Title": "31号分期", "TotalAmount": 200, "TotalPeriods": 2,
		"StartDate": "2099-01-31T00:00:00Z",
	}, nil)
	resOK(t, createPath, start31)
	out31 := resDecode[InstallmentOut](t, createPath, start31)
	resApprox(t, "31号分期 PeriodAmount", out31.PeriodAmount, 100)
	if out31.NextDueDate != "2099-01-28" {
		t.Fatalf("31 号起始的下期到期日应为 2099-01-28，got %s", out31.NextDueDate)
	}

	// get 同样返回派生字段
	getPath := "/api/v1/finance-installments/get"
	getResp := resCall(t, h, getPath, map[string]any{"id": out.ID}, nil)
	resOK(t, getPath, getResp)
	got := resDecode[InstallmentOut](t, getPath, getResp)
	if got.NextDueDate != "2099-01-15" || got.RemainingPeriods != 3 {
		t.Fatalf("get 派生字段错误: %+v", got)
	}

	payPath := "/api/v1/finance-installments/pay"
	p1 := resCall(t, h, payPath, map[string]any{"id": out.ID}, nil)
	resOK(t, payPath, p1)
	o1 := resDecode[InstallmentOut](t, payPath, p1)
	if o1.PaidPeriods != 1 || o1.Status != InstallmentStatusActive || o1.RemainingPeriods != 2 || o1.NextDueDate != "2099-02-15" {
		t.Fatalf("还一期结果错误: %+v", o1)
	}
	resApprox(t, "还剩2期金额", o1.RemainingAmount, 666.66)

	p2 := resCall(t, h, payPath, map[string]any{"id": out.ID}, nil)
	resOK(t, payPath, p2)
	o2 := resDecode[InstallmentOut](t, payPath, p2)
	if o2.PaidPeriods != 2 || o2.Status != InstallmentStatusActive || o2.RemainingPeriods != 1 || o2.NextDueDate != "2099-03-15" {
		t.Fatalf("还二期结果错误: %+v", o2)
	}
	resApprox(t, "还剩1期金额", o2.RemainingAmount, 333.33)

	p3 := resCall(t, h, payPath, map[string]any{"id": out.ID}, nil)
	resOK(t, payPath, p3)
	o3 := resDecode[InstallmentOut](t, payPath, p3)
	if o3.PaidPeriods != 3 || o3.Status != InstallmentStatusDone || o3.RemainingPeriods != 0 || o3.NextDueDate != "" {
		t.Fatalf("结清结果错误: %+v", o3)
	}
	resApprox(t, "结清剩余金额", o3.RemainingAmount, 0)

	miss := resCall(t, h, payPath, map[string]any{"id": 999999}, nil)
	if miss.Code != 40400 || miss.Message != "分期不存在" {
		t.Fatalf("不存在分期应返回 40400: %+v", miss)
	}
}

func TestResDepositDerived(t *testing.T) {
	_, h := resSetup(t)
	path := "/api/v1/finance-deposits/create"

	fixedResp := resCall(t, h, path, map[string]any{
		"Name": "定期一年", "Type": DepositTypeFixed, "Principal": 10000, "AnnualRate": 3.65,
		"StartDate": "2026-01-01T00:00:00Z", "EndDate": "2026-04-11T00:00:00Z",
	}, nil)
	resOK(t, path, fixedResp)
	fixed := resDecode[DepositOut](t, path, fixedResp)
	if fixed.DaysHeld != 100 {
		t.Fatalf("定期持有天数应为 100，got %d", fixed.DaysHeld)
	}
	resApprox(t, "fixed EstimatedInterest", fixed.EstimatedInterest, 100)
	resApprox(t, "fixed EstimatedTotal", fixed.EstimatedTotal, 10100)

	floatResp := resCall(t, h, path, map[string]any{
		"Name": "浮动理财", "Type": DepositTypeWealth, "Principal": 5000, "IsFloating": true,
		"CurrentValue": 5600.5, "StartDate": "2026-01-01T00:00:00Z", "EndDate": "2026-04-11T00:00:00Z",
	}, nil)
	resOK(t, path, floatResp)
	floating := resDecode[DepositOut](t, path, floatResp)
	if floating.DaysHeld != 100 {
		t.Fatalf("浮动持有天数应为 100，got %d", floating.DaysHeld)
	}
	resApprox(t, "floating EstimatedInterest", floating.EstimatedInterest, 600.5)
	resApprox(t, "floating EstimatedTotal", floating.EstimatedTotal, 5600.5)
}

func TestResAssetDerivedAndSummary(t *testing.T) {
	_, h := resSetup(t)
	path := "/api/v1/finance-assets/create"

	iphoneResp := resCall(t, h, path, map[string]any{
		"Name": "iPhone", "Category": "电子产品", "PurchaseDate": "2025-01-01T00:00:00Z",
		"PurchasePrice": 8000, "CurrentValue": 5000, "Condition": AssetConditionInUse,
	}, nil)
	resOK(t, path, iphoneResp)
	iphone := resDecode[AssetOut](t, path, iphoneResp)

	sofaResp := resCall(t, h, path, map[string]any{
		"Name": "沙发", "Category": "", "PurchaseDate": "2024-01-01T00:00:00Z",
		"PurchasePrice": 10000, "CurrentValue": 10000, "Condition": AssetConditionIdle, "Archived": true,
	}, nil)
	resOK(t, path, sofaResp)

	cameraResp := resCall(t, h, path, map[string]any{
		"Name": "相机", "Category": "电子产品", "PurchaseDate": "2025-06-01T00:00:00Z",
		"PurchasePrice": 3000, "CurrentValue": 4000, "Condition": AssetConditionIdle,
	}, nil)
	resOK(t, path, cameraResp)
	camera := resDecode[AssetOut](t, path, cameraResp)

	oldResp := resCall(t, h, path, map[string]any{
		"Name": "旧手机", "Category": "", "PurchaseDate": "2024-06-01T00:00:00Z",
		"PurchasePrice": 1000, "CurrentValue": 100, "Condition": AssetConditionStored,
	}, nil)
	resOK(t, path, oldResp)
	oldPhone := resDecode[AssetOut](t, path, oldResp)

	resApprox(t, "iphone Depreciation", iphone.Depreciation, 3000)
	resApprox(t, "iphone DepreciationPct", iphone.DepreciationPct, 37.5)
	resApprox(t, "camera Depreciation", camera.Depreciation, -1000)
	resApprox(t, "camera DepreciationPct", camera.DepreciationPct, -33.3)
	resApprox(t, "oldPhone Depreciation", oldPhone.Depreciation, 900)
	resApprox(t, "oldPhone DepreciationPct", oldPhone.DepreciationPct, 90)

	now := time.Now()
	ty, tm, td := now.Date()
	todayUTC := time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC)
	wantIPhoneDays := int(todayUTC.Sub(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	if iphone.DaysHeld != wantIPhoneDays {
		t.Fatalf("iphone DaysHeld got %d want %d", iphone.DaysHeld, wantIPhoneDays)
	}
	resApprox(t, "iphone YearsHeld", iphone.YearsHeld, round2(float64(wantIPhoneDays)/365.25))

	// 默认列表只含未归档，按 purchase_price DESC, id DESC
	listPath := "/api/v1/finance-assets/list"
	listResp := resCall(t, h, listPath, map[string]any{}, map[string]any{"page": 1, "pageSize": 20})
	resOK(t, listPath, listResp)
	active := resDecode[resPage[AssetOut]](t, listPath, listResp)
	wantActive := []string{"iPhone", "相机", "旧手机"}
	if len(active.List) != 3 || active.Pagination.Total != 3 {
		t.Fatalf("未归档资产列表数量错误: total=%d len=%d", active.Pagination.Total, len(active.List))
	}
	for i, name := range wantActive {
		if active.List[i].Name != name {
			t.Fatalf("资产排序错误 idx=%d got=%s want=%s", i, active.List[i].Name, name)
		}
	}

	// filter.archived=true 包含已归档
	archResp := resCall(t, h, listPath, map[string]any{}, map[string]any{
		"page": 1, "pageSize": 20, "filter": map[string]any{"archived": true},
	})
	resOK(t, listPath, archResp)
	archived := resDecode[resPage[AssetOut]](t, listPath, archResp)
	wantAll := []string{"沙发", "iPhone", "相机", "旧手机"}
	if len(archived.List) != 4 || archived.Pagination.Total != 4 {
		t.Fatalf("含归档资产列表数量错误: total=%d len=%d", archived.Pagination.Total, len(archived.List))
	}
	for i, name := range wantAll {
		if archived.List[i].Name != name {
			t.Fatalf("含归档排序错误 idx=%d got=%s want=%s", i, archived.List[i].Name, name)
		}
	}

	// filter.archived 字符串 "true" 也识别
	archStrResp := resCall(t, h, listPath, map[string]any{}, map[string]any{
		"page": 1, "pageSize": 20, "filter": map[string]any{"archived": "true"},
	})
	resOK(t, listPath, archStrResp)
	archStr := resDecode[resPage[AssetOut]](t, listPath, archStrResp)
	if len(archStr.List) != 4 {
		t.Fatalf("字符串 true 过滤应包含归档，got %d", len(archStr.List))
	}

	// summary 仅未归档
	sumPath := "/api/v1/finance-assets/summary"
	sumResp := resCall(t, h, sumPath, map[string]any{}, nil)
	resOK(t, sumPath, sumResp)
	sum := resDecode[AssetSummary](t, sumPath, sumResp)
	if sum.TotalCount != 3 {
		t.Fatalf("summary TotalCount got %d want 3", sum.TotalCount)
	}
	resApprox(t, "summary TotalPurchase", sum.TotalPurchase, 12000)
	resApprox(t, "summary TotalCurrent", sum.TotalCurrent, 9100)
	resApprox(t, "summary TotalDepreciation", sum.TotalDepreciation, 2900)

	elec, ok := sum.ByCategory["电子产品"]
	if !ok || elec.Count != 2 {
		t.Fatalf("summary 电子产品类目错误: %+v ok=%v", elec, ok)
	}
	resApprox(t, "电子产品 Purchase", elec.Purchase, 11000)
	resApprox(t, "电子产品 Current", elec.Current, 9000)
	resApprox(t, "电子产品 Depreciation", elec.Depreciation, 2000)

	other, ok := sum.ByCategory["其他"]
	if !ok || other.Count != 1 {
		t.Fatalf("summary 其他类目错误: %+v ok=%v", other, ok)
	}
	resApprox(t, "其他 Purchase", other.Purchase, 1000)
	resApprox(t, "其他 Current", other.Current, 100)
	resApprox(t, "其他 Depreciation", other.Depreciation, 900)

	inUse, ok := sum.ByCondition[AssetConditionInUse]
	if !ok || inUse.Count != 1 {
		t.Fatalf("summary in_use 状况错误: %+v ok=%v", inUse, ok)
	}
	resApprox(t, "in_use Purchase", inUse.Purchase, 8000)
	resApprox(t, "in_use Current", inUse.Current, 5000)

	if idle, ok := sum.ByCondition[AssetConditionIdle]; !ok || idle.Count != 1 || idle.Purchase != 3000 || idle.Current != 4000 {
		t.Fatalf("summary idle 状况错误: %+v ok=%v", idle, ok)
	}
	if stored, ok := sum.ByCondition[AssetConditionStored]; !ok || stored.Count != 1 || stored.Purchase != 1000 || stored.Current != 100 {
		t.Fatalf("summary stored 状况错误: %+v ok=%v", stored, ok)
	}
}

func TestResAssetListFiltersAndSort(t *testing.T) {
	_, h := resSetup(t)
	createPath := "/api/v1/finance-assets/create"

	makeAsset := func(fields map[string]any) AssetOut {
		t.Helper()
		resp := resCall(t, h, createPath, fields, nil)
		resOK(t, createPath, resp)
		return resDecode[AssetOut](t, createPath, resp)
	}

	makeAsset(map[string]any{
		"Name": "iPhone", "Category": "电子产品", "Location": "书房", "SerialNo": "SN-IPHONE-001",
		"PurchasePrice": 8000, "CurrentValue": 5000, "Condition": AssetConditionInUse,
	})
	makeAsset(map[string]any{
		"Name": "相机", "Category": "电子产品", "Location": "客厅", "PurchasePrice": 3000,
		"CurrentValue": 4000, "Condition": AssetConditionIdle, "AccountID": 9,
	})
	makeAsset(map[string]any{
		"Name": "旧手机", "Category": "", "Location": "储物间", "Note": "备用机",
		"PurchaseDate": "2024-06-01T00:00:00Z", "PurchasePrice": 1000, "CurrentValue": 100,
		"Condition": AssetConditionStored,
	})

	listPath := "/api/v1/finance-assets/list"
	listNames := func(meta map[string]any) []string {
		t.Helper()
		resp := resCall(t, h, listPath, map[string]any{}, meta)
		resOK(t, listPath, resp)
		page := resDecode[resPage[AssetOut]](t, listPath, resp)
		names := make([]string, 0, len(page.List))
		for _, a := range page.List {
			names = append(names, a.Name)
		}
		return names
	}
	assertNames := func(label string, got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v want %v", label, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v want %v", label, got, want)
			}
		}
	}

	// 默认：未归档 + purchase_price DESC
	assertNames("默认排序", listNames(map[string]any{"page": 1, "pageSize": 20}),
		[]string{"iPhone", "相机", "旧手机"})

	// keyword：名称 / 序列号 / 备注均可命中
	assertNames("keyword 序列号", listNames(map[string]any{"page": 1, "pageSize": 20, "keyword": "IPHONE-001"}),
		[]string{"iPhone"})
	assertNames("keyword 备注", listNames(map[string]any{"page": 1, "pageSize": 20, "keyword": "备用"}),
		[]string{"旧手机"})

	// filter：condition / category / account_id
	assertNames("condition", listNames(map[string]any{
		"page": 1, "pageSize": 20, "filter": map[string]any{"condition": AssetConditionIdle},
	}), []string{"相机"})
	assertNames("category", listNames(map[string]any{
		"page": 1, "pageSize": 20, "filter": map[string]any{"category": "电子产品"},
	}), []string{"iPhone", "相机"})
	assertNames("account_id", listNames(map[string]any{
		"page": 1, "pageSize": 20, "filter": map[string]any{"account_id": 9},
	}), []string{"相机"})
	// 字符串数字 also accepted
	assertNames("account_id 字符串", listNames(map[string]any{
		"page": 1, "pageSize": 20, "filter": map[string]any{"account_id": "9"},
	}), []string{"相机"})

	// sort：camelCase 字段 + ascending / descending
	assertNames("按购入价升序", listNames(map[string]any{
		"page": 1, "pageSize": 20, "sort": "PurchasePrice", "order": "ascending",
	}), []string{"旧手机", "相机", "iPhone"})
	assertNames("按购入价降序", listNames(map[string]any{
		"page": 1, "pageSize": 20, "sort": "purchase_price", "order": "descending",
	}), []string{"iPhone", "相机", "旧手机"})
}

func TestResDebtRemainingAndIncome(t *testing.T) {
	_, h := resSetup(t)

	debtPath := "/api/v1/finance-debts/create"
	debtResp := resCall(t, h, debtPath, map[string]any{
		"Creditor": "银行", "Description": "装修贷", "TotalAmount": 5000, "PaidAmount": 1200,
	}, nil)
	resOK(t, debtPath, debtResp)
	debt := resDecode[DebtOut](t, debtPath, debtResp)
	if debt.ID == 0 {
		t.Fatalf("债务创建未返回 ID")
	}
	resApprox(t, "debt Remaining", debt.Remaining, 3800)

	debtListPath := "/api/v1/finance-debts/list"
	debtListResp := resCall(t, h, debtListPath, map[string]any{}, map[string]any{"page": 1, "pageSize": 20})
	resOK(t, debtListPath, debtListResp)
	debtPage := resDecode[resPage[DebtOut]](t, debtListPath, debtListResp)
	if len(debtPage.List) != 1 {
		t.Fatalf("债务列表应有 1 条，got %d", len(debtPage.List))
	}
	resApprox(t, "debt list Remaining", debtPage.List[0].Remaining, 3800)

	incPath := "/api/v1/finance-incomes/create"
	inc1 := resCall(t, h, incPath, map[string]any{
		"IncomeDate": "2026-01-15T00:00:00Z", "Source": "工资", "Amount": 8000,
	}, nil)
	resOK(t, incPath, inc1)
	inc2 := resCall(t, h, incPath, map[string]any{
		"IncomeDate": "2026-03-15T00:00:00Z", "Source": "奖金", "Amount": 2000,
	}, nil)
	resOK(t, incPath, inc2)

	incListPath := "/api/v1/finance-incomes/list"
	incListResp := resCall(t, h, incListPath, map[string]any{}, map[string]any{"page": 1, "pageSize": 20})
	resOK(t, incListPath, incListResp)
	incPage := resDecode[resPage[Income]](t, incListPath, incListResp)
	if len(incPage.List) != 2 {
		t.Fatalf("收入列表应有 2 条，got %d", len(incPage.List))
	}
	// income_date DESC
	if incPage.List[0].Source != "奖金" || incPage.List[1].Source != "工资" {
		t.Fatalf("收入默认排序错误: %+v", incPage.List)
	}
}
