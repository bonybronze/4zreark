package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/c1ayooo/4zreark/config"

	"github.com/gin-gonic/gin"
)

// 路由快照只覆盖「方法+路径+处理器名」，覆盖不到中间件链——拆分 setupRouter
// 时最怕的正是「路由对了、中间件挂错组」。本用例固定认证边界：
//   - 受保护路径：无 token 必须 401（AuthMiddleware 生效）；
//   - 公开路径：必须不是 401（没被误挂登录中间件）。
//
// 每类抽不同 register 函数的代表路径，拆分/搬块时这里就是守门员。
func TestAuthBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	config.LoadConfig("../config/config.yaml")
	r := SetupRouter()

	protected := []string{
		"/api/tasks",           // registerTaskRoutes
		"/api/assets",          // registerAssetRoutes
		"/api/intel",           // registerIntelRoutes
		"/api/nodes",           // registerInfraRoutes
		"/api/sentinel/repos",  // registerSentinelRoutes
		"/api/users",           // registerUserRoutes
		"/api/notify/configs",  // registerNotifyRoutes
		"/api/cruises",         // registerCruiseAndQueueRoutes（queue/* 是条件注册，不选）
		"/api/relations",       // registerGovernanceRoutes
		"/api/vulnerabilities", // registerVulnRoutes
		"/api/sources",         // registerSourcesRoutes
		"/api/system/version",  // registerAccountRoutes
	}
	public := []string{
		"/api/status",                // registerPublicRoutes
		"/api/auth/bootstrap",        // GET：公开
		"/api/system/no-such-public", // 不存在：404 也算「未被登录墙拦」
	}

	for _, p := range protected {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("受保护路径 %s 无 token 应 401，实际 %d（中间件链疑似被拆丢）", p, w.Code)
		}
	}
	for _, p := range public {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code == http.StatusUnauthorized {
			t.Errorf("公开路径 %s 不应 401（误挂了登录中间件）", p)
		}
	}
}
