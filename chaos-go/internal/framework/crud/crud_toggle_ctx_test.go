package crud_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type toggleItem struct {
	crud.BaseModel
	Status bool
}

func (toggleItem) TableName() string { return "toggle_items" }

type ctxKey struct{}

func TestToggleSetterCtxPrecedence(t *testing.T) {
	db := testutil.NewTestDB(t, &toggleItem{})
	row := &toggleItem{Status: false}
	if err := db.Create(row).Error; err != nil {
		t.Fatal(err)
	}

	called := ""
	var gotCtxVal any
	r := web.NewRouter()
	mw := func(c *web.Context) {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxKey{}, "req-ctx"))
		c.Next()
	}
	g := r.Group("/api/v1")
	g.Use(mw, envelope.Middleware())
	crud.RegisterActions[toggleItem](g, "toggle-items", crud.Opts[toggleItem]{}, &crud.ToggleOpts{
		Setter: func(id int, status bool) (any, error) {
			called = "setter"
			return nil, nil
		},
		SetterCtx: func(ctx context.Context, id int, status bool) (any, error) {
			called = "setterCtx"
			gotCtxVal = ctx.Value(ctxKey{})
			if err := db.Model(&toggleItem{}).Where("id = ?", id).Update("status", status).Error; err != nil {
				return nil, err
			}
			var row toggleItem
			if err := db.First(&row, "id = ?", id).Error; err != nil {
				return nil, err
			}
			return row, nil
		},
	})

	body, _ := json.Marshal(map[string]any{"action": "status", "data": map[string]any{"id": row.ID, "status": true}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/toggle-items/status", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Status bool `json:"Status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	if out.Code != 0 || called != "setterCtx" || gotCtxVal != "req-ctx" || !out.Data.Status {
		t.Fatalf("SetterCtx 未优先/未拿到 ctx: called=%q ctxVal=%v out=%+v", called, gotCtxVal, out)
	}
}
