// Package routers webview.go
package routers

import (
	"crypto/subtle"
	"hot_keyword/jwtToken"
	"hot_keyword/routers/middleware"
	"hot_keyword/services"
	"os"
	"strings"

	"github.com/kataras/iris/v12"
)

type createWebViewTicketRequest struct {
	URLKey string            `json:"url_key"`
	Query  map[string]string `json:"query,omitempty"`
}

type consumeWebViewTicketRequest struct {
	Ticket string `json:"ticket"`
}

// ResolveWebViewHandler 按 url_key 返回当前租户已登记的公开 WebView 地址。
// 页面只接收 url_key，不接受任意 URL，避免外部路径注入。
func ResolveWebViewHandler(ctx iris.Context) {
	appID, err := middleware.RequireTenantAppID(ctx)
	if err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
		return
	}
	urlKey := strings.TrimSpace(ctx.URLParam("url_key"))
	if urlKey == "" {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": "WebView url_key 不能为空"})
		return
	}
	if allowed, capabilityErr := services.EnsureAppCapability(appID, []string{"webview"}); capabilityErr != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		_ = ctx.JSON(iris.Map{"code": 500, "error_code": "CAPABILITY_CHECK_FAILED", "msg": "能力状态检查失败"})
		return
	} else if !allowed {
		ctx.StatusCode(iris.StatusForbidden)
		_ = ctx.JSON(iris.Map{"code": 403, "error_code": "CAPABILITY_DISABLED", "msg": "当前小程序未启用 WebView 能力"})
		return
	}
	entry, err := services.ValidateWebViewKey(appID, urlKey)
	if err != nil {
		ctx.StatusCode(iris.StatusNotFound)
		_ = ctx.JSON(iris.Map{"code": 404, "error_code": "WEBVIEW_NOT_FOUND", "msg": err.Error()})
		return
	}
	passthrough := map[string]string{}
	for key, values := range ctx.Request().URL.Query() {
		if len(values) > 0 {
			passthrough[key] = values[0]
		}
	}
	resolvedURL, err := services.AppendSafeWebViewQuery(entry.URL, passthrough)
	if err != nil {
		resolvedURL = entry.URL
	}
	_ = ctx.JSON(iris.Map{"code": 0, "data": iris.Map{
		"url_key": entry.URLKey,
		"url":     resolvedURL,
		"title":   entry.Purpose,
	}})
}

// CreateWebViewTicketHandler 为已登录小程序用户创建一次性 WebView 地址。
func CreateWebViewTicketHandler(ctx iris.Context) {
	appID, err := middleware.RequireTenantAppID(ctx)
	if err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
		return
	}
	if allowed, capabilityErr := services.EnsureAppCapability(appID, []string{"webview"}); capabilityErr != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		_ = ctx.JSON(iris.Map{"code": 500, "error_code": "CAPABILITY_CHECK_FAILED", "msg": "能力状态检查失败"})
		return
	} else if !allowed {
		ctx.StatusCode(iris.StatusForbidden)
		_ = ctx.JSON(iris.Map{"code": 403, "error_code": "CAPABILITY_DISABLED", "msg": "当前小程序未启用 WebView 能力"})
		return
	}
	var req createWebViewTicketRequest
	if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.URLKey) == "" {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": "WebView url_key 不能为空"})
		return
	}
	authHeader := ctx.GetHeader("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": "请先完成微信登录"})
		return
	}
	_, user, _, err := jwtToken.ValidateTokenSessionAndTenant(strings.TrimPrefix(authHeader, "Bearer "), appID)
	if err != nil || user == nil || user.ID <= 0 {
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": "登录态无效，请重新授权"})
		return
	}
	entry, err := services.ValidateWebViewKey(appID, req.URLKey)
	if err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
		return
	}
	baseURL := entry.URL
	if len(req.Query) > 0 {
		if appended, appendErr := services.AppendSafeWebViewQuery(baseURL, req.Query); appendErr == nil {
			baseURL = appended
		}
	}
	target, err := services.NewWebViewTicketService().CreateTicket(appID, user.ID, baseURL)
	if err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
		return
	}
	_ = ctx.JSON(iris.Map{"code": 0, "data": iris.Map{"url": target, "expires_in": 120}})
}

// ConsumeWebViewTicketHandler 原子消费 WebView 票据，供目标 H5 后端反向解析用户身份。
// 支持 POST（Body 传 ticket）及兼容 GET（Query 传 ticket），强制 Cache-Control: no-store 并校验租户/内部鉴权。
func ConsumeWebViewTicketHandler(ctx iris.Context) {
	ctx.Header("Cache-Control", "no-store")

	// 若服务端配置了 WEBVIEW_TICKET_SECRET，强制校验内部调用方密钥（常量时间比对）
	if expectedSecret := strings.TrimSpace(os.Getenv("WEBVIEW_TICKET_SECRET")); expectedSecret != "" {
		providedSecret := strings.TrimSpace(ctx.GetHeader("X-Internal-Secret"))
		if subtle.ConstantTimeCompare([]byte(providedSecret), []byte(expectedSecret)) != 1 {
			ctx.StatusCode(iris.StatusUnauthorized)
			_ = ctx.JSON(iris.Map{"code": 401, "msg": "缺少或无效的内部票据消费凭证"})
			return
		}
	}

	rawTicket := strings.TrimSpace(ctx.URLParam("ticket"))
	if ctx.Method() == iris.MethodPost {
		var req consumeWebViewTicketRequest
		if err := ctx.ReadJSON(&req); err == nil && strings.TrimSpace(req.Ticket) != "" {
			rawTicket = strings.TrimSpace(req.Ticket)
		}
	}
	if rawTicket == "" {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": "WebView ticket 不能为空"})
		return
	}

	ticket, err := services.NewWebViewTicketService().ConsumeTicket(rawTicket)
	if err != nil {
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": err.Error()})
		return
	}

	// 若请求显式指定了租户 AppID，强制校验票据归属租户一致性
	if requestedAppID := strings.TrimSpace(middleware.GetTenantAppID(ctx)); requestedAppID != "" && ticket.AppID != "" && ticket.AppID != requestedAppID {
		ctx.StatusCode(iris.StatusForbidden)
		_ = ctx.JSON(iris.Map{"code": 403, "msg": "票据所属租户与当前请求租户不匹配"})
		return
	}

	_ = ctx.JSON(iris.Map{"code": 0, "data": iris.Map{
		"app_id":     ticket.AppID,
		"user_id":    ticket.UserID,
		"target_url": ticket.TargetURL,
	}})
}
