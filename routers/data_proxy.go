// Package routers data_proxy.go
package routers

import (
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/jwtToken"
	"hot_keyword/routers/middleware"
	"hot_keyword/services"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/kataras/iris/v12"
)

const (
	// maxBatchDataQueries 单次批量查询最大条数。
	maxBatchDataQueries = 20
	// maxBatchConcurrency 单次批量查询最大并发度。
	maxBatchConcurrency = 5
	// maxBatchResponseBytes 单次批量查询响应体总字节上限（8 MB）。
	maxBatchResponseBytes = 8 * 1024 * 1024
)

// DataQueryItem 描述单条受控上游数据查询请求项。
type DataQueryItem struct {
	// 结果映射键名（批量查询时用于区分每条查询结果）。
	Key string `json:"key"`
	// 目标上游连接器名称。
	Upstream string `json:"upstream"`
	// 目标相对路径。
	Path string `json:"path"`
	// HTTP 请求方法（GET 或 POST，默认 GET）。
	Method string `json:"method,omitempty"`
	// 查询参数。
	Query map[string]interface{} `json:"query,omitempty"`
	// 请求体参数。
	Body map[string]interface{} `json:"body,omitempty"`
}

// DataQueryRequest 支持单条或批量受控上游数据查询。
type DataQueryRequest struct {
	// 批量查询列表。
	Queries []DataQueryItem `json:"queries,omitempty"`
	// 单条查询兼容字段：上游名称。
	Upstream string `json:"upstream,omitempty"`
	// 单条查询兼容字段：请求路径。
	Path string `json:"path,omitempty"`
	// 单条查询兼容字段：请求方法。
	Method string `json:"method,omitempty"`
	// 单条查询兼容字段：查询参数。
	Query map[string]interface{} `json:"query,omitempty"`
	// 单条查询兼容字段：请求体参数。
	Body map[string]interface{} `json:"body,omitempty"`
}

// DataQueryResultItem 描述单条上游查询的返回结果。
type DataQueryResultItem struct {
	// 是否执行成功。
	OK bool `json:"ok"`
	// 上游 HTTP 状态码。
	StatusCode int `json:"status_code,omitempty"`
	// 上游返回的业务数据。
	Data interface{} `json:"data,omitempty"`
	// 失败时的机器可读错误码。
	ErrorCode string `json:"error_code,omitempty"`
	// 是否需要重新登录鉴权（上游返回 401 时为 true）。
	AuthRequired bool `json:"auth_required,omitempty"`
	// 失败时的错误提示。
	Msg string `json:"msg,omitempty"`
	// 上游调用耗时（毫秒）。
	LatencyMS int64 `json:"latency_ms,omitempty"`
}

// DataQueryProxyHandler 统一受控内网 BFF 数据查询路由（POST /api/v1/data/query）。
func DataQueryProxyHandler(ctx iris.Context) {
	appID, err := middleware.RequireTenantAppID(ctx)
	if err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
		return
	}

	// 实时校验租户 upstream 能力矩阵
	if allowed, capabilityErr := services.EnsureAppCapability(appID, []string{"upstream"}); capabilityErr != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		_ = ctx.JSON(iris.Map{"code": 500, "error_code": "CAPABILITY_CHECK_FAILED", "msg": "能力状态检查失败"})
		return
	} else if !allowed {
		ctx.StatusCode(iris.StatusForbidden)
		_ = ctx.JSON(iris.Map{
			"code":                  403,
			"error_code":            "CAPABILITY_DISABLED",
			"msg":                   "当前小程序未启用 upstream 上游数据代理能力",
			"required_capabilities": []string{"upstream"},
		})
		return
	}

	var req DataQueryRequest
	if err := ctx.ReadJSON(&req); err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "error_code": "INVALID_ARGUMENT", "msg": "查询参数 JSON 解析失败"})
		return
	}

	// 提取当前用户身份上下文（可选登录，未登录或 Token 校验失败时必须清空 authHeader）
	var userID int64
	openID := ctx.Values().GetString("open_id")
	rawAuthHeader := ctx.GetHeader("Authorization")
	authHeader := ""
	if strings.HasPrefix(rawAuthHeader, "Bearer ") {
		tokenStr := strings.TrimPrefix(rawAuthHeader, "Bearer ")
		if _, user, claims, tokenErr := jwtToken.ValidateTokenSessionAndTenant(tokenStr, appID); tokenErr == nil {
			authHeader = rawAuthHeader
			if user != nil {
				userID = user.ID
				if user.WechatOpenID != "" {
					openID = user.WechatOpenID
				}
			}
			if openID == "" {
				if oid, ok := claims["openId"].(string); ok {
					openID = oid
				}
			}
		} else {
			authHeader = ""
		}
	}

	// 单条查询模式
	if len(req.Queries) == 0 {
		if strings.TrimSpace(req.Upstream) == "" || strings.TrimSpace(req.Path) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "error_code": "INVALID_ARGUMENT", "msg": "请提供 queries 列表或单条 upstream/path 参数"})
			return
		}
		res, callErr := services.ExecuteUpstreamCall(ctx.Request().Context(), appID, userID, openID, authHeader, services.UpstreamCallRequest{
			Upstream: req.Upstream,
			Path:     req.Path,
			Method:   req.Method,
			Query:    req.Query,
			Body:     req.Body,
		})
		if callErr != nil {
			status, errorCode := actionErrorStatus(callErr)
			ctx.StatusCode(status)
			_ = ctx.JSON(iris.Map{"code": status, "error_code": errorCode, "msg": callErr.Error()})
			return
		}
		if res.StatusCode == http.StatusUnauthorized {
			ctx.StatusCode(iris.StatusUnauthorized)
			_ = ctx.JSON(iris.Map{
				"code":          401,
				"error_code":    "UNAUTHORIZED",
				"auth_required": true,
				"msg":           "登录已过期或需要重新授权",
				"status_code":   res.StatusCode,
				"latency_ms":    res.LatencyMS,
				"data":          res.Data,
			})
			return
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			errMsg, errDetail := extractUpstreamErrorText(res.Data, res.StatusCode)
			ctx.StatusCode(res.StatusCode)
			payload := iris.Map{
				"code":        res.StatusCode,
				"error_code":  upstreamHTTPStatusErrorCode(res.StatusCode),
				"msg":         errMsg,
				"status_code": res.StatusCode,
				"latency_ms":  res.LatencyMS,
				"data":        res.Data,
			}
			if errDetail != "" {
				payload["detail"] = errDetail
			}
			_ = ctx.JSON(payload)
			return
		}
		_ = ctx.JSON(iris.Map{
			"code":        0,
			"msg":         "success",
			"status_code": res.StatusCode,
			"latency_ms":  res.LatencyMS,
			"data":        res.Data,
		})
		return
	}

	if len(req.Queries) > maxBatchDataQueries {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "error_code": "INVALID_ARGUMENT", "msg": "单次批量查询数量不能超过 20 条"})
		return
	}

	// 批量并发查询模式：预加载一次租户配置、限制并发度与整批响应体总字节上限
	upstreams, loadErr := services.LoadTenantUpstreams(appID)
	if loadErr != nil {
		ctx.StatusCode(iris.StatusServiceUnavailable)
		_ = ctx.JSON(iris.Map{"code": 503, "error_code": "UNAVAILABLE", "msg": loadErr.Error()})
		return
	}

	proxySvc := services.NewUpstreamProxyService()
	results := make(map[string]DataQueryResultItem, len(req.Queries))
	sem := make(chan struct{}, maxBatchConcurrency)
	var totalBytes int
	var mu sync.Mutex
	var wg sync.WaitGroup
	reqCtx := ctx.Request().Context()

	for idx, item := range req.Queries {
		key := strings.TrimSpace(item.Key)
		if key == "" {
			key = strings.TrimSpace(item.Upstream) + ":" + strings.TrimSpace(item.Path)
			if key == ":" {
				key = "q_" + strconv.Itoa(idx)
			}
		}
		wg.Add(1)
		go func(resultKey string, q DataQueryItem) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			upstreamName := strings.TrimSpace(q.Upstream)
			var res *services.UpstreamCallResult
			var callErr error
			if upstreamName == "" {
				callErr = &services.DomainError{Code: "INVALID_ARGUMENT", Message: "upstream 不能为空"}
			} else if cfg, exists := upstreams[upstreamName]; !exists {
				callErr = &services.DomainError{Code: "NOT_FOUND", Message: "上游 " + upstreamName + " 未配置"}
			} else {
				authCtx := services.UpstreamAuthContext{
					AppID:      appID,
					UserID:     userID,
					OpenID:     openID,
					AuthHeader: authHeader,
					Upstream:   upstreamName,
				}
				res, callErr = proxySvc.ExecuteWithConfig(reqCtx, cfg, authCtx, services.UpstreamCallRequest{
					Upstream: upstreamName,
					Path:     q.Path,
					Method:   q.Method,
					Query:    q.Query,
					Body:     q.Body,
				})
			}

			var entry DataQueryResultItem
			var entryBytes int
			if callErr != nil {
				var domainErr *services.DomainError
				if errors.As(callErr, &domainErr) {
					entry = DataQueryResultItem{
						OK:        false,
						ErrorCode: domainErr.Code,
						Msg:       domainErr.Message,
					}
				} else {
					_, code := actionErrorStatus(callErr)
					entry = DataQueryResultItem{
						OK:        false,
						ErrorCode: code,
						Msg:       callErr.Error(),
					}
				}
			} else if res.StatusCode < 200 || res.StatusCode >= 300 {
				errCode := extractUpstreamBusinessErrorCode(res.Data, res.StatusCode)
				errMsg, _ := extractUpstreamErrorText(res.Data, res.StatusCode)
				authRequired := res.StatusCode == http.StatusUnauthorized
				if authRequired && errMsg == fmt.Sprintf("上游服务返回异常状态码: %d", res.StatusCode) {
					errMsg = "登录已过期或需要重新授权"
				}
				entry = DataQueryResultItem{
					OK:           false,
					StatusCode:   res.StatusCode,
					ErrorCode:    errCode,
					AuthRequired: authRequired,
					Msg:          errMsg,
					Data:         res.Data,
					LatencyMS:    res.LatencyMS,
				}
			} else {
				entry = DataQueryResultItem{
					OK:         true,
					StatusCode: res.StatusCode,
					Data:       res.Data,
					LatencyMS:  res.LatencyMS,
				}
			}
			// 无论 2xx 还是非 2xx，只要携带 Data 响应体均计入 8 MB 总预算
			if entry.Data != nil {
				if encoded, err := json.Marshal(entry.Data); err == nil {
					entryBytes = len(encoded)
				}
			}
			mu.Lock()
			if entryBytes > 0 && totalBytes+entryBytes > maxBatchResponseBytes {
				results[resultKey] = DataQueryResultItem{
					OK:        false,
					ErrorCode: "BATCH_RESPONSE_TOO_LARGE",
					Msg:       "批量查询累计响应体超过 8 MB 安全上限",
				}
			} else {
				totalBytes += entryBytes
				results[resultKey] = entry
			}
			mu.Unlock()
		}(key, item)
	}
	wg.Wait()

	_ = ctx.JSON(iris.Map{
		"code": 0,
		"msg":  "success",
		"data": iris.Map{
			"results": results,
		},
	})
}

// isPublicShareDownloadPath 判断目标下载路径是否为允许免登录访问的公开分享报告下载白名单。
func isPublicShareDownloadPath(upstreamName, targetPath string) bool {
	if strings.TrimSpace(upstreamName) != "gtt_analytics" {
		return false
	}
	cleanPath := strings.TrimRight(strings.TrimSpace(targetPath), "/")
	return cleanPath == "/mini_analysis/song_trace_report/download" ||
		cleanPath == "/mini_analysis/playlist_export/download"
}

// DataDownloadProxyHandler 受控加密文件下载代理接口（GET /api/v1/data/download），
// 对公开分享报告下载路径放行免登录，其余路径强制登录鉴权并校验上游白名单，透传文件流与 Content-Disposition。
func DataDownloadProxyHandler(ctx iris.Context) {
	appID, err := middleware.RequireTenantAppID(ctx)
	if err != nil {
		appID = ctx.Values().GetString(jwtToken.JwtAppId)
	}
	if strings.TrimSpace(appID) == "" {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "error_code": "INVALID_ARGUMENT", "msg": "缺少租户 app_id"})
		return
	}

	upstreamName := strings.TrimSpace(ctx.URLParam("upstream"))
	if upstreamName == "" {
		upstreamName = "gtt_analytics"
	}
	targetPath := strings.TrimSpace(ctx.URLParam("path"))
	if targetPath == "" {
		targetPath = "/download"
	}
	if err := services.ValidateUpstreamPath(targetPath); err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "error_code": "INVALID_ARGUMENT", "msg": err.Error()})
		return
	}

	// 可选解析登录会话（与 DataQueryProxyHandler 保持同一鉴权标准，校验失败必须清空 authHeader）
	var userID int64
	openID := ""
	authHeader := ""
	if rawAuthHeader := ctx.GetHeader("Authorization"); strings.HasPrefix(rawAuthHeader, "Bearer ") {
		tokenStr := strings.TrimPrefix(rawAuthHeader, "Bearer ")
		if _, user, claims, tokenErr := jwtToken.ValidateTokenSessionAndTenant(tokenStr, appID); tokenErr == nil {
			authHeader = rawAuthHeader
			if user != nil {
				userID = user.ID
				if user.WechatOpenID != "" {
					openID = user.WechatOpenID
				}
			}
			if openID == "" {
				if oid, ok := claims["openId"].(string); ok {
					openID = oid
				}
			}
		}
	}

	isLoggedIn := userID > 0 && openID != "" && !strings.HasPrefix(openID, "guest_")
	if !isLoggedIn && !isPublicShareDownloadPath(upstreamName, targetPath) {
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "error_code": "UNAUTHORIZED", "auth_required": true, "msg": "请先登录后再下载文件"})
		return
	}

	if allowed, capabilityErr := services.EnsureAppCapability(appID, []string{"upstream"}); capabilityErr != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		_ = ctx.JSON(iris.Map{"code": 500, "error_code": "CAPABILITY_CHECK_FAILED", "msg": "能力状态检查失败"})
		return
	} else if !allowed {
		ctx.StatusCode(iris.StatusForbidden)
		_ = ctx.JSON(iris.Map{"code": 403, "error_code": "CAPABILITY_DISABLED", "msg": "当前小程序未启用 upstream 上游数据代理能力"})
		return
	}

	queryMap := make(map[string]interface{})
	for k, vals := range ctx.Request().URL.Query() {
		if k == "upstream" || k == "path" || len(vals) == 0 {
			continue
		}
		queryMap[k] = vals[0]
	}

	res, err := services.ExecuteUpstreamDownload(ctx.Request().Context(), appID, userID, openID, authHeader, services.UpstreamCallRequest{
		Upstream: upstreamName,
		Path:     targetPath,
		Method:   http.MethodGet,
		Query:    queryMap,
	})
	if err != nil {
		status, errorCode := actionErrorStatus(err)
		ctx.StatusCode(status)
		_ = ctx.JSON(iris.Map{"code": status, "error_code": errorCode, "msg": err.Error()})
		return
	}
	if res.StatusCode == http.StatusUnauthorized {
		if res.Stream != nil {
			_ = res.Stream.Close()
		}
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "error_code": "UNAUTHORIZED", "auth_required": true, "msg": "登录已过期或需要重新授权"})
		return
	}

	safeCT := sanitizeDownloadContentType(res.ContentType)
	safeDisposition := enforceAttachmentDisposition(res.ContentDisposition)
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Header("Cache-Control", "private, no-store")
	ctx.Header("Content-Disposition", safeDisposition)
	ctx.StatusCode(res.StatusCode)
	ctx.ContentType(safeCT)
	if res.Stream != nil {
		defer res.Stream.Close()
		if _, copyErr := io.Copy(ctx.ResponseWriter(), res.Stream); copyErr != nil {
			log.Printf("[DataDownloadProxy] 流式下载透传中断，主动断连防返回损坏文件: upstream=%s path=%s err=%v", upstreamName, targetPath, copyErr)
			panic(http.ErrAbortHandler)
		}
		return
	}
	_, _ = ctx.Write(res.Body)
}

// upstreamHTTPStatusErrorCode 将上游非 2xx HTTP 状态码映射为标准机器可读错误码。
func upstreamHTTPStatusErrorCode(statusCode int) string {
	switch statusCode {
	case http.StatusBadRequest:
		return "INVALID_ARGUMENT"
	case http.StatusUnauthorized:
		return "UNAUTHORIZED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusTooManyRequests:
		return "RATE_LIMITED"
	case http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusGatewayTimeout:
		return "UNAVAILABLE"
	default:
		return "UPSTREAM_ERROR"
	}
}

// extractUpstreamErrorText 从上游非 2xx 响应体中提取原始 msg 与 detail，避免吞错。
func extractUpstreamErrorText(data interface{}, statusCode int) (string, string) {
	var msg, detail string
	if obj, ok := data.(map[string]interface{}); ok {
		for _, key := range []string{"msg", "message", "error"} {
			if s, ok := obj[key].(string); ok && strings.TrimSpace(s) != "" {
				msg = strings.TrimSpace(s)
				break
			}
		}
		if d, ok := obj["detail"].(string); ok && strings.TrimSpace(d) != "" {
			detail = strings.TrimSpace(d)
		}
	} else if text, ok := data.(string); ok && strings.TrimSpace(text) != "" {
		msg = strings.TrimSpace(text)
	}
	if msg == "" {
		msg = fmt.Sprintf("上游服务返回异常状态码: %d", statusCode)
	}
	return msg, detail
}

// sanitizeDownloadContentType 禁止 text/html 与 image/svg+xml 在下载响应中内联渲染。
func sanitizeDownloadContentType(raw string) string {
	ct := strings.TrimSpace(raw)
	if ct == "" {
		return "application/octet-stream"
	}
	lower := strings.ToLower(ct)
	if strings.Contains(lower, "text/html") || strings.Contains(lower, "image/svg+xml") {
		return "application/octet-stream"
	}
	return ct
}

// extractUpstreamBusinessErrorCode 优先从上游非 2xx 响应体中提取业务 error_code，未提供时回退标准 HTTP 错误码。
func extractUpstreamBusinessErrorCode(data interface{}, statusCode int) string {
	if obj, ok := data.(map[string]interface{}); ok {
		if raw, exists := obj["error_code"]; exists {
			if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return upstreamHTTPStatusErrorCode(statusCode)
}

// enforceAttachmentDisposition 过滤换行控制符并使用 mime.ParseMediaType 严谨重写为 Content-Disposition: attachment。
func enforceAttachmentDisposition(raw string) string {
	cleaned := strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(strings.TrimSpace(raw))
	if cleaned == "" {
		return "attachment"
	}
	_, params, err := mime.ParseMediaType(cleaned)
	if err != nil {
		return "attachment"
	}
	formatted := mime.FormatMediaType("attachment", params)
	if formatted == "" {
		return "attachment"
	}
	return formatted
}
