// Package routers index.go
package routers

import (
	"hot_keyword/routers/middleware"
	"hot_keyword/services"
	"os"
	"strings"

	"github.com/23233/ggg/logger"
	"github.com/23233/ggg/ut"
	"github.com/iris-contrib/middleware/csrf"
	"github.com/kataras/iris/v12"
)

// csrfSecretKey 读取 CSRF Cookie 签名密钥；未配置时使用进程内随机密钥，禁止在仓库写死。
func csrfSecretKey() []byte {
	if value := strings.TrimSpace(os.Getenv("CSRF_SECRET")); value != "" {
		return []byte(value)
	}
	logger.JM.Warnf("环境变量 CSRF_SECRET 未配置，已生成进程内随机 CSRF 密钥")
	return []byte("sdui_csrf_" + ut.RandomStr(24))
}

func RegisterRouters(party iris.Party) {
	// 添加路由

	// CSRF 保护作为 web 子 Party 的首个中间件传入，确保中间件切片独立。
	cs := csrf.Protect(
		csrfSecretKey(),
		csrf.CookieName("csrfToken"),
	)

	// 纯web
	web := party.Party("/", cs)
	web.Use(middleware.I18nMiddleware)
	web.Use(middleware.InjectViewData)

	web.Get("/", func(ctx iris.Context) {
		_ = ctx.View("index.html")
	})

	// 容器编排与负载均衡使用的无鉴权健康探针。
	party.Get("/healthz", HealthHandler)

	// 注册 gtt_bk 出站异步事件 Webhook 接收端点（独立 HMAC 验签，跳过前端 CSRF 与租户头中间件）。
	party.Post("/internal/webhooks/gtt", GTTWebhookReceiveHandler)

	// 注册 API 路由
	registerAPIRoutes(party)

	// 管理后台可视化页面统一经服务端 Cookie 鉴权门禁：未登录仅返回零业务信息暴露的极简登录页
	party.Get("/admin", renderProtectedAdminPage("admin.html"))
	party.Get("/admin/gtt", renderProtectedAdminPage("admin_gtt.html"))
}

// renderProtectedAdminPage 对管理后台 HTML 页面执行服务端登录门禁：
// 未携带有效 admin_token Cookie 时仅下发极简 admin_login.html，严禁向未授权访客暴露任何后台 DOM、菜单或 API 结构。
func renderProtectedAdminPage(viewName string) iris.Handler {
	authService := services.NewAdminAuthService()
	return func(ctx iris.Context) {
		ctx.Header("Cache-Control", "no-store, no-cache, must-revalidate")
		ctx.Header("Pragma", "no-cache")
		ctx.Header("X-Robots-Tag", "noindex, nofollow")
		ctx.Header("X-Frame-Options", "DENY")

		tokenStr := strings.TrimSpace(ctx.GetCookie("admin_token"))
		if tokenStr == "" {
			_ = ctx.View("admin_login.html")
			return
		}
		if _, err := authService.ParseAdminToken(tokenStr); err != nil {
			ctx.RemoveCookie("admin_token", iris.CookiePath("/"))
			_ = ctx.View("admin_login.html")
			return
		}
		_ = ctx.View(viewName)
	}
}
