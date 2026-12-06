// Package services gtt_internal_client.go
package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/config"
	"hot_keyword/models"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	// gttInternalDefaultTimeout 普通 S2S 数据接口超时时间。
	gttInternalDefaultTimeout = 15 * time.Second
	// gttInternalLongTimeout 聚合/同步导出类 S2S 接口超时时间。
	gttInternalLongTimeout = 45 * time.Second
	// gttInternalDownloadTimeout 附件流下载超时时间。
	gttInternalDownloadTimeout = 90 * time.Second
)

// GTTInternalEnvelope 对应 gtt_bk /internal/v1 统一明文 JSON 响应信封。
type GTTInternalEnvelope struct {
	// 语义业务码：0 表示成功，40001/40002/40003/40101/40401/40901/42901/50001 表示错误。
	Code int `json:"code"`
	// 可读消息。
	Message string `json:"message"`
	// 链路追踪 ID。
	RequestID string `json:"request_id"`
	// 原始业务数据 JSON（延迟反序列化以保持无损透传）。
	Data json.RawMessage `json:"data"`
}

// GTTInternalResponse 封装单次 S2S 调用的完整响应信息。
type GTTInternalResponse struct {
	// HTTP 状态码（200 / 202 等）。
	StatusCode int
	// 信封业务码（成功为 0）。
	Code int
	// 信封消息。
	Message string
	// 链路追踪 ID。
	RequestID string
	// 解码后的业务数据对象（map / slice / 基本类型）。
	Data interface{}
	// 原始 data JSON 字节（供需要强类型反序列化的调用方使用）。
	RawData json.RawMessage
	// 本次调用耗时（毫秒）。
	LatencyMS int64
}

// GTTInternalClientOptions 描述一次 S2S 调用的可选覆盖参数。
type GTTInternalClientOptions struct {
	// 可选链路追踪 ID（空则自动生成 UUID）。
	RequestID string
	// 可选上游操作人标识（写入 X-Actor-Id，仅用于归属索引与监控分组）。
	ActorID string
	// 可选查询参数。
	Query map[string]string
	// 可选单次请求超时覆盖。
	Timeout time.Duration
}

// sharedGTTInternalTransport 专供运维通过 GTT_INTERNAL_BASE_URL 显式配置的受信任 VPC/内网 S2S 通道使用，
// 避免受公网第三方上游代理 SSRF 策略拦截，且与通用代理 Transport 物理隔离。
var sharedGTTInternalTransport = &http.Transport{
	Proxy: http.ProxyFromEnvironment,
	DialContext: (&net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          100,
	MaxIdleConnsPerHost:   32,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   5 * time.Second,
	ExpectContinueTimeout: 1 * time.Second,
}

// GTTInternalClient 面向 gtt_bk /internal/v1 纯数据引擎的 S2S 明文 JSON 客户端。
type GTTInternalClient struct {
	// 目标 gtt_bk 根地址（不含尾部斜杠）。
	BaseURL string
	// 共享强随机访问令牌（写入 X-Internal-Token）。
	Token string
	// 可选 HMAC-SHA256 防重放签名密钥。
	HMACSecret string
	// 是否允许拨号内网/私网地址（仅当 BaseURL 来自运维显式环境变量或配置文件 GTT_INTERNAL_BASE_URL 时开启）。
	AllowPrivateHost bool
	// 可选自定义 HTTP Transport（未指定时按 AllowPrivateHost 自动选择内网或公网安全 Transport）。
	Transport http.RoundTripper
	// 可选时间函数（供单元测试固定时间戳）。
	Now func() time.Time
}

// validateGTTInternalBaseURL 校验 S2S 客户端根地址合法性：运维显式配置允许内网 http/https，租户回退地址继续受公网 SSRF 校验约束。
func (c *GTTInternalClient) validateBaseURL() error {
	raw := strings.TrimSpace(c.BaseURL)
	if raw == "" {
		return errors.New("gtt_bk S2S 客户端未配置 BaseURL")
	}
	if !c.AllowPrivateHost {
		return validateUpstreamRuntimeBaseURL("gtt_internal", raw)
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
		return errors.New("GTT_INTERNAL_BASE_URL 格式无效，仅支持 http/https 地址")
	}
	if parsed.User != nil {
		return errors.New("GTT_INTERNAL_BASE_URL 禁止包含内嵌认证凭据")
	}
	return nil
}

// NewGTTInternalClient 基于环境配置与可选租户上游 BaseURL 创建 S2S 客户端。
func NewGTTInternalClient(fallbackBaseURL string) *GTTInternalClient {
	allowPrivate := false
	baseURL := strings.TrimSpace(os.Getenv("GTT_INTERNAL_BASE_URL"))
	if baseURL != "" {
		allowPrivate = true
	}
	if baseURL == "" && config.Cfg != nil {
		baseURL = strings.TrimSpace(config.Cfg.GTTInternalBaseURL)
		if baseURL != "" {
			allowPrivate = true
		}
	}
	if baseURL == "" {
		baseURL = strings.TrimSpace(fallbackBaseURL)
	}
	token := strings.TrimSpace(os.Getenv("GTT_INTERNAL_TOKEN"))
	if token == "" && config.Cfg != nil {
		token = strings.TrimSpace(config.Cfg.GTTInternalToken)
	}
	hmacSecret := strings.TrimSpace(os.Getenv("GTT_INTERNAL_HMAC_SECRET"))
	if hmacSecret == "" && config.Cfg != nil {
		hmacSecret = strings.TrimSpace(config.Cfg.GTTInternalHMACSecret)
	}
	var tr http.RoundTripper = sharedUpstreamTransport
	if allowPrivate {
		tr = sharedGTTInternalTransport
	}
	return &GTTInternalClient{
		BaseURL:          strings.TrimRight(baseURL, "/"),
		Token:            token,
		HMACSecret:       hmacSecret,
		AllowPrivateHost: allowPrivate,
		Transport:        tr,
		Now:              time.Now,
	}
}

// NewGTTInternalClientForTenant 自动从环境变量或租户配置解析 gtt_bk 地址并构造 S2S 客户端。
func NewGTTInternalClientForTenant(appID string) (*GTTInternalClient, error) {
	fallbackBase := ""
	if strings.TrimSpace(appID) != "" {
		if configs, err := loadTenantUpstreams(appID); err == nil {
			if cfg, ok := configs["gtt_analytics"]; ok {
				fallbackBase = cfg.BaseURL
			}
		}
	}
	cli := NewGTTInternalClient(fallbackBase)
	if cli.BaseURL == "" {
		return nil, domainError("UNAVAILABLE", "未配置 gtt_bk 内部接口地址（GTT_INTERNAL_BASE_URL）")
	}
	if cli.Token == "" {
		return nil, domainError("UNAVAILABLE", "未配置 gtt_bk 内部访问令牌（GTT_INTERNAL_TOKEN）")
	}
	return cli, nil
}

// ComputeGTTInternalSignature 严格按照 gtt_bk 契约计算 S2S HMAC-SHA256 请求签名：
// hex(HMAC-SHA256(secret, UPPER(METHOD) + "\n" + URL_PATH + "\n" + TIMESTAMP + "\n" + sha256_hex(RAW_BODY)))。
// 注意 URL_PATH 严禁包含 query string。
func ComputeGTTInternalSignature(secret, method, urlPath, timestamp string, body []byte) string {
	bodySum := sha256.Sum256(body)
	canonical := fmt.Sprintf("%s\n%s\n%s\n%s",
		strings.ToUpper(strings.TrimSpace(method)),
		urlPath,
		strings.TrimSpace(timestamp),
		hex.EncodeToString(bodySum[:]),
	)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

// DoJSON 执行一次 /internal/v1 明文 JSON 请求，并自动完成鉴权、可选 HMAC 签名与语义错误码映射。
func (c *GTTInternalClient) DoJSON(ctx context.Context, method, urlPath string, body interface{}, opts *GTTInternalClientOptions) (*GTTInternalResponse, error) {
	if c == nil || strings.TrimSpace(c.BaseURL) == "" {
		return nil, domainError("UNAVAILABLE", "gtt_bk S2S 客户端未配置 BaseURL")
	}
	if strings.TrimSpace(c.Token) == "" {
		return nil, domainError("UNAVAILABLE", "gtt_bk S2S 客户端未配置 X-Internal-Token")
	}
	if err := ValidateUpstreamPath(urlPath); err != nil {
		return nil, domainError("INVALID_ARGUMENT", err.Error())
	}
	if err := c.validateBaseURL(); err != nil {
		return nil, domainError("FORBIDDEN", err.Error())
	}

	upperMethod := strings.ToUpper(strings.TrimSpace(method))
	if upperMethod == "" {
		upperMethod = http.MethodGet
	}

	var rawBody []byte
	var bodyReader io.Reader
	if body != nil && (upperMethod == http.MethodPost || upperMethod == http.MethodPut || upperMethod == http.MethodPatch) {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("序列化 S2S 请求体失败: %v", err))
		}
		rawBody = encoded
		bodyReader = bytes.NewReader(rawBody)
	} else if upperMethod == http.MethodPost || upperMethod == http.MethodPut {
		rawBody = []byte("{}")
		bodyReader = bytes.NewReader(rawBody)
	}

	parsedURL, err := url.Parse(strings.TrimRight(c.BaseURL, "/") + urlPath)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造 S2S 请求地址失败: %v", err))
	}
	if opts != nil && len(opts.Query) > 0 {
		q := parsedURL.Query()
		for k, v := range opts.Query {
			if strings.TrimSpace(k) != "" && v != "" {
				q.Set(k, v)
			}
		}
		parsedURL.RawQuery = q.Encode()
	}

	httpReq, err := http.NewRequestWithContext(ctx, upperMethod, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造 S2S HTTP 请求失败: %v", err))
	}

	reqID := ""
	actorID := ""
	timeout := gttInternalDefaultTimeout
	if opts != nil {
		reqID = strings.TrimSpace(opts.RequestID)
		actorID = strings.TrimSpace(opts.ActorID)
		if opts.Timeout > 0 {
			timeout = opts.Timeout
		}
	}
	if reqID == "" {
		reqID = "req_" + uuid.NewString()
	}

	signPath := parsedURL.Path
	if signPath == "" {
		signPath = urlPath
	}
	c.applyHeaders(httpReq, upperMethod, signPath, rawBody, reqID, actorID)

	client := c.httpClient(timeout)
	start := time.Now()
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, domainError("UPSTREAM_ERROR", fmt.Sprintf("调用 gtt_bk 内部接口失败: %v", err))
	}
	defer resp.Body.Close()

	respBytes, readErr := readLimitedBody(resp.Body)
	latencyMS := time.Since(start).Milliseconds()
	if readErr != nil {
		return nil, domainError("UPSTREAM_ERROR", readErr.Error())
	}

	var env GTTInternalEnvelope
	if decErr := json.Unmarshal(respBytes, &env); decErr != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, domainError("UPSTREAM_ERROR", fmt.Sprintf("gtt_bk 内部接口返回非 JSON 异常（HTTP %d）", resp.StatusCode))
		}
		return &GTTInternalResponse{
			StatusCode: resp.StatusCode,
			RequestID:  reqID,
			Data:       decodeJSONOrText(respBytes),
			LatencyMS:  latencyMS,
		}, nil
	}
	if env.RequestID == "" {
		env.RequestID = reqID
	}

	// 语义错误码转换：注意绝不把 40101 透传为前端 UNAUTHORIZED（避免误踢小程序用户登出）
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || env.Code != 0 {
		return nil, mapGTTInternalError(resp.StatusCode, env.Code, env.Message)
	}

	var decodedData interface{}
	if len(bytes.TrimSpace(env.Data)) > 0 && string(bytes.TrimSpace(env.Data)) != "null" {
		_ = json.Unmarshal(env.Data, &decodedData)
	}
	return &GTTInternalResponse{
		StatusCode: resp.StatusCode,
		Code:       env.Code,
		Message:    env.Message,
		RequestID:  env.RequestID,
		Data:       decodedData,
		RawData:    env.Data,
		LatencyMS:  latencyMS,
	}, nil
}

// DownloadStream 代理下载 /internal/v1/jobs/{job_id}/download 附件流，保持 32MB 流式上限。
func (c *GTTInternalClient) DownloadStream(ctx context.Context, urlPath string, opts *GTTInternalClientOptions) (*UpstreamDownloadResult, error) {
	if c == nil || strings.TrimSpace(c.BaseURL) == "" || strings.TrimSpace(c.Token) == "" {
		return nil, domainError("UNAVAILABLE", "gtt_bk S2S 客户端未配置完整")
	}
	if err := ValidateUpstreamPath(urlPath); err != nil {
		return nil, domainError("INVALID_ARGUMENT", err.Error())
	}
	if err := c.validateBaseURL(); err != nil {
		return nil, domainError("FORBIDDEN", err.Error())
	}

	parsedURL, err := url.Parse(strings.TrimRight(c.BaseURL, "/") + urlPath)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", err.Error())
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", err.Error())
	}
	reqID := "req_" + uuid.NewString()
	actorID := ""
	if opts != nil {
		if strings.TrimSpace(opts.RequestID) != "" {
			reqID = strings.TrimSpace(opts.RequestID)
		}
		actorID = strings.TrimSpace(opts.ActorID)
	}
	signPath := parsedURL.Path
	if signPath == "" {
		signPath = urlPath
	}
	c.applyHeaders(httpReq, http.MethodGet, signPath, nil, reqID, actorID)

	client := c.httpClient(gttInternalDownloadTimeout)
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, domainError("UPSTREAM_ERROR", "请求 gtt_bk 文件下载流失败，请稍后重试")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		rawErr, _ := readLimitedBody(resp.Body)
		var env GTTInternalEnvelope
		if json.Unmarshal(rawErr, &env) == nil && env.Code != 0 {
			return nil, mapGTTInternalError(resp.StatusCode, env.Code, env.Message)
		}
		return nil, domainError("UPSTREAM_ERROR", fmt.Sprintf("文件下载失败（HTTP %d）", resp.StatusCode))
	}
	if resp.ContentLength > maxUpstreamDownloadBytes {
		_ = resp.Body.Close()
		return nil, domainError("PAYLOAD_TOO_LARGE", "下载文件超过 32 MB 安全大小限制")
	}
	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct == "" {
		ct = "application/json; charset=utf-8"
	}
	return &UpstreamDownloadResult{
		StatusCode:         resp.StatusCode,
		ContentType:        ct,
		ContentDisposition: resp.Header.Get("Content-Disposition"),
		Stream: &limitedReadCloser{
			reader:   io.LimitReader(resp.Body, maxUpstreamDownloadBytes+1),
			closer:   resp.Body,
			maxBytes: maxUpstreamDownloadBytes,
		},
		MaxBytes: maxUpstreamDownloadBytes,
	}, nil
}

// applyHeaders 统一写入 S2S 认证头、链路追踪头、Actor 头与可选 HMAC-SHA256 签名头。
func (c *GTTInternalClient) applyHeaders(req *http.Request, method, urlPath string, rawBody []byte, reqID, actorID string) {
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	req.Header.Set("X-Internal-Token", c.Token)
	req.Header.Set("X-Request-Id", reqID)
	if actorID != "" {
		req.Header.Set("X-Actor-Id", actorID)
	}
	if secret := strings.TrimSpace(c.HMACSecret); secret != "" {
		now := time.Now()
		if c.Now != nil {
			now = c.Now()
		}
		ts := strconv.FormatInt(now.Unix(), 10)
		sig := ComputeGTTInternalSignature(secret, method, urlPath, ts, rawBody)
		req.Header.Set("X-Timestamp", ts)
		req.Header.Set("X-Signature", sig)
	}
}

func (c *GTTInternalClient) httpClient(timeout time.Duration) *http.Client {
	tr := c.Transport
	if tr == nil {
		if c.AllowPrivateHost {
			tr = sharedGTTInternalTransport
		} else {
			tr = sharedUpstreamTransport
		}
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// mapGTTInternalError 将 gtt_bk /internal/v1 语义错误码映射为平台标准 DomainError。
func mapGTTInternalError(httpStatus, bizCode int, msg string) error {
	cleanMsg := strings.TrimSpace(msg)
	if cleanMsg == "" {
		cleanMsg = fmt.Sprintf("数据引擎返回异常（HTTP %d / code %d）", httpStatus, bizCode)
	}
	switch bizCode {
	case 40001, 40002, 40003:
		return domainError("INVALID_ARGUMENT", cleanMsg)
	case 40101:
		// 内部服务间令牌或签名错误归属服务端通道异常，不可映射为小程序用户 UNAUTHORIZED
		return domainError("UPSTREAM_ERROR", "数据引擎内部鉴权校验失败: "+cleanMsg)
	case 40401:
		return domainError("NOT_FOUND", cleanMsg)
	case 40901:
		return domainError("CONFLICT", cleanMsg)
	case 42901:
		return domainError("RATE_LIMITED", cleanMsg)
	case 50001:
		return domainError("UPSTREAM_ERROR", cleanMsg)
	}
	switch httpStatus {
	case http.StatusBadRequest:
		return domainError("INVALID_ARGUMENT", cleanMsg)
	case http.StatusNotFound:
		return domainError("NOT_FOUND", cleanMsg)
	case http.StatusConflict:
		return domainError("CONFLICT", cleanMsg)
	case http.StatusTooManyRequests:
		return domainError("RATE_LIMITED", cleanMsg)
	case http.StatusServiceUnavailable:
		return domainError("UNAVAILABLE", cleanMsg)
	default:
		return domainError("UPSTREAM_ERROR", cleanMsg)
	}
}

// IsValidGTTBatchKey 校验切流批次键是否属于 batch1 ~ batch6。
func IsValidGTTBatchKey(batchKey string) bool {
	switch strings.ToLower(strings.TrimSpace(batchKey)) {
	case "batch1", "batch2", "batch3", "batch4", "batch5", "batch6":
		return true
	default:
		return false
	}
}

// EnsureGTTActorID 生成推荐方案 A 的 X-Actor-Id：
// 已关联的老分析用户优先沿用 upstream_user_links.upstream_uid，纯新用户（含仅 music 建档用户）使用 hkm:<app_id>:<user_id>。
func EnsureGTTActorID(appID string, userID int64, openID string) (string, error) {
	appID = strings.TrimSpace(appID)
	openID = strings.TrimSpace(openID)
	if strings.HasPrefix(openID, "guest_") {
		openID = ""
	}
	if link, err := ResolveOrClaimUpstreamUserLink(appID, "gtt_analytics", userID, openID); err == nil && link != nil {
		uid := strings.TrimSpace(link.UpstreamUID)
		if uid != "" && (strings.EqualFold(strings.TrimSpace(link.UpstreamUserType), "analysis") || !strings.HasPrefix(uid, "music-")) {
			return uid, nil
		}
	}
	if userID > 0 {
		return fmt.Sprintf("hkm:%s:%d", appID, userID), nil
	}
	return "", errors.New("无法解析有效的用户 ActorID")
}

// EnsureGTTMusicUserLink 确保用户在 gtt_bk 音乐平台 PG 表中已建档并同步至 upstream_user_links，
// 供 /mini/u/info 与 /mini/u/music/* 的 gtt_jwt_mint 鉴权无缝签发短期 JWT（保护老 analysis 映射不被覆盖）。
func EnsureGTTMusicUserLink(ctx context.Context, appID, upstream string, userID int64, openID, unionID, telPhone string) (*models.UpstreamUserLink, error) {
	appID = strings.TrimSpace(appID)
	upstream = strings.TrimSpace(upstream)
	if upstream == "" {
		upstream = "gtt_analytics"
	}
	openID = strings.TrimSpace(openID)
	telPhone = strings.TrimSpace(telPhone)
	if appID == "" || openID == "" || strings.HasPrefix(openID, "guest_") || strings.HasPrefix(openID, "phone:") {
		return nil, nil
	}
	// 1. 已有映射且本次无需同步手机号时直接复用（零 RTT）
	existing, err := ResolveOrClaimUpstreamUserLink(appID, upstream, userID, openID)
	if err == nil && existing != nil && strings.TrimSpace(existing.UpstreamUID) != "" && telPhone == "" {
		return existing, nil
	}
	// 2. 调用 gtt_bk S2S 接口幂等建档或同步手机号
	client, cliErr := NewGTTInternalClientForTenant(appID)
	if cliErr != nil {
		return existing, cliErr
	}
	reqBody := map[string]interface{}{
		"open_id": openID,
	}
	if strings.TrimSpace(unionID) != "" {
		reqBody["union_id"] = strings.TrimSpace(unionID)
	}
	if telPhone != "" {
		reqBody["tel_phone"] = telPhone
	}
	resp, callErr := client.DoJSON(ctx, http.MethodPost, "/internal/v1/music-users/ensure", reqBody, &GTTInternalClientOptions{
		Timeout: 5 * time.Second,
	})
	if callErr != nil {
		return existing, callErr
	}
	obj, _ := resp.Data.(map[string]interface{})
	musicUID := gttString(obj, "uid")
	if musicUID == "" {
		return existing, nil
	}
	// 3. 写入 upstream_user_links（保护既有 analysis 老 VIP 映射不被 music 覆写）
	upsertUpstreamUserLinkOnLogin(appID, upstream, userID, openID, musicUID, "music")
	if updated, rErr := ResolveOrClaimUpstreamUserLink(appID, upstream, userID, openID); rErr == nil && updated != nil {
		return updated, nil
	}
	return &models.UpstreamUserLink{
		AppID:            appID,
		Upstream:         upstream,
		UserID:           userID,
		WechatOpenID:     openID,
		UpstreamUID:      musicUID,
		UpstreamUserType: "music",
	}, nil
}
