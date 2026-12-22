package envelope_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/web"
)

type echoPayload struct {
	Name string `json:"name"`
}

func TestBindSupportsEnvelopeAndPlainBody(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	g.POST("/echo", func(c *web.Context) {
		var p echoPayload
		if err := envelope.Bind(c, &p); err != nil {
			c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, p)
	})

	cases := []struct {
		name string
		body string
		want string
	}{
		{name: "plain body", body: `{"name":"plain"}`, want: "plain"},
		{name: "envelope body", body: `{"action":"echo","data":{"name":"wrapped"},"meta":{}}`, want: "wrapped"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/echo", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			var got echoPayload
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("响应解析失败: %v, body=%s", err, rec.Body.String())
			}
			if got.Name != tc.want {
				t.Fatalf("name = %q, want %q", got.Name, tc.want)
			}
		})
	}
}
