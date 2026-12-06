// Package routers gtt_admin_test.go
package routers

import (
	"hot_keyword/models"
	"hot_keyword/services"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kataras/iris/v12"
)

func TestProtectedAdminPagesZeroExposureBeforeLogin(t *testing.T) {
	app := iris.New()
	app.RegisterView(iris.Django("../templates", ".html"))
	app.Get("/admin", renderProtectedAdminPage("admin.html"))
	app.Get("/admin/gtt", renderProtectedAdminPage("admin_gtt.html"))
	if err := app.Build(); err != nil {
		t.Fatalf("构建测试 Iris 应用失败: %v", err)
	}

	// 1. 未登录与携带伪造 Cookie 访问 /admin、/admin/gtt 时，严禁暴露任何后台工作台 DOM、菜单或业务 API
	forbiddenSnippets := []string{
		"SDUI 2.0 原语库",
		"歌推推运营管理台",
		"歌手盾托管",
		"MCP 令牌管理",
		"/api/v1/admin/gtt/",
		"/api/v1/admin/mcp-tokens",
		"/api/v1/admin/pages",
		"previewNavbar",
		"userSearchInput",
	}
	for _, targetPath := range []string{"/admin", "/admin/gtt"} {
		for _, cookieVal := range []string{"", "forged.invalid.jwt"} {
			req := httptest.NewRequest(http.MethodGet, targetPath, nil)
			if cookieVal != "" {
				req.AddCookie(&http.Cookie{Name: "admin_token", Value: cookieVal})
			}
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("path=%s cookie=%q 预期 200 返回极简登录页，实际=%d", targetPath, cookieVal, rec.Code)
			}
			if gotCC := rec.Header().Get("Cache-Control"); !strings.Contains(gotCC, "no-store") {
				t.Fatalf("path=%s 缺少 Cache-Control: no-store，实际=%q", targetPath, gotCC)
			}
			if gotRobots := rec.Header().Get("X-Robots-Tag"); !strings.Contains(gotRobots, "noindex") {
				t.Fatalf("path=%s 缺少 X-Robots-Tag: noindex，实际=%q", targetPath, gotRobots)
			}
			if gotFrame := rec.Header().Get("X-Frame-Options"); gotFrame != "DENY" {
				t.Fatalf("path=%s 缺少 X-Frame-Options: DENY，实际=%q", targetPath, gotFrame)
			}
			body := rec.Body.String()
			if !strings.Contains(body, `id="loginForm"`) {
				t.Fatalf("path=%s 未登录应返回极简登录页", targetPath)
			}
			for _, bad := range forbiddenSnippets {
				if strings.Contains(body, bad) {
					t.Fatalf("安全违规：未登录访问 %s (cookie=%q) 暴露了后台敏感片段 %q", targetPath, cookieVal, bad)
				}
			}
		}
	}

	// 2. 携带有效管理员 JWT Cookie 访问时，正常放行并渲染对应管理后台页面
	authSvc := services.NewAdminAuthService()
	validToken, err := authSvc.GenerateAdminToken(&models.AdminUser{
		ID:       1,
		Username: "root_admin",
		Role:     "super_admin",
	})
	if err != nil {
		t.Fatalf("签发测试管理员令牌失败: %v", err)
	}

	reqAdmin := httptest.NewRequest(http.MethodGet, "/admin", nil)
	reqAdmin.AddCookie(&http.Cookie{Name: "admin_token", Value: validToken})
	recAdmin := httptest.NewRecorder()
	app.ServeHTTP(recAdmin, reqAdmin)
	if !strings.Contains(recAdmin.Body.String(), "SDUI 2.0 原语库") || !strings.Contains(recAdmin.Body.String(), "/admin/gtt") {
		t.Fatalf("已登录访问 /admin 应正常渲染工作台并含歌推推运营台入口")
	}

	reqGTT := httptest.NewRequest(http.MethodGet, "/admin/gtt", nil)
	reqGTT.AddCookie(&http.Cookie{Name: "admin_token", Value: validToken})
	recGTT := httptest.NewRecorder()
	app.ServeHTTP(recGTT, reqGTT)
	if !strings.Contains(recGTT.Body.String(), "歌推推运营管理台") || !strings.Contains(recGTT.Body.String(), "userSearchInput") {
		t.Fatalf("已登录访问 /admin/gtt 应正常渲染歌推推运营管理台")
	}
}

func TestParseOptionalAdminTimeStrictValidation(t *testing.T) {
	if tm, err := parseOptionalAdminTime(""); err != nil || tm != nil {
		t.Fatalf("空串应返回 (nil, nil)，实际 tm=%v err=%v", tm, err)
	}
	if tm, err := parseOptionalAdminTime("2026-12-31 23:59:59"); err != nil || tm == nil {
		t.Fatalf("合法 CST 时间应解析成功，实际 tm=%v err=%v", tm, err)
	}
	if tm, err := parseOptionalAdminTime("not-a-valid-date"); err == nil || tm != nil {
		t.Fatalf("非法时间字符串必须报错阻断静默脏写，实际 tm=%v err=%v", tm, err)
	}
}
