package middleware

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// 元数据守卫：body 与 query 两条路都要拦（GET /api/scan/port/single?target=…）
// 的目标在 query 里，此前只查 body 会被绕过）；恢复后的 body 必须可读。
func TestMetadataTargetGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var bodyOK bool
	build := func() *gin.Engine {
		r := gin.New()
		r.Use(MetadataTargetGuard())
		r.POST("/api/scan/x", func(c *gin.Context) {
			buf := make([]byte, 512)
			n, _ := c.Request.Body.Read(buf)
			bodyOK = strings.Contains(string(buf[:n]), "10.0.0.1")
			c.String(200, "ok")
		})
		r.GET("/api/scan/x", func(c *gin.Context) { c.String(200, "ok") })
		return r
	}

	// 1) body 含元数据地址 → 400
	r := build()
	req := httptest.NewRequest("POST", "/api/scan/x", strings.NewReader(`{"target":"169.254.169.254"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("body 含元数据地址应 400，实际 %d", w.Code)
	}

	// 2) query 含元数据地址 → 400（此前绕过面）
	r = build()
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/scan/x?target=169.254.169.254&port=80", nil))
	if w.Code != 400 {
		t.Fatalf("query 含元数据地址应 400，实际 %d", w.Code)
	}

	// 3) query 含阿里云元数据 → 400
	r = build()
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/scan/x?target=100.100.100.200", nil))
	if w.Code != 400 {
		t.Fatalf("query 含阿里云元数据应 400，实际 %d", w.Code)
	}

	// 4) 正常目标放行，body 完整可读
	r = build()
	bodyOK = false
	w = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/api/scan/x", strings.NewReader(`{"target":"10.0.0.1","pad":"`+strings.Repeat("x", 2048)+`"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("正常目标应放行，实际 %d", w.Code)
	}
	if !bodyOK {
		t.Fatalf("守卫恢复 body 后 handler 应能读到完整内容")
	}
}
