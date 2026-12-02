// Package services wechat_token.go
package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	// maxWechatAPIResponseBytes 微信接口单次响应体最大读取字节数（1 MB）。
	maxWechatAPIResponseBytes = 1 << 20
	// wechatTokenRefreshBufferSeconds 提前刷新缓冲时间（300 秒）。
	wechatTokenRefreshBufferSeconds = 300
)

var (
	// wechatStableTokenEndpoint 微信稳定版 access_token 接口地址（支持单元测试覆盖）。
	wechatStableTokenEndpoint = "https://api.weixin.qq.com/cgi-bin/stable_token"

	// sharedWechatHTTPTransport 微信官方 API 共享 HTTP 连接池。
	sharedWechatHTTPTransport = &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}

	// sharedWechatHTTPClient 微信官方 API 共享 HTTP 客户端。
	sharedWechatHTTPClient = &http.Client{
		Timeout:   10 * time.Second,
		Transport: sharedWechatHTTPTransport,
	}

	// wechatSecretParamRegexp 兜底匹配日志或错误文本中的敏感查询参数。
	wechatSecretParamRegexp = regexp.MustCompile(`(?i)(secret|access_token|appsecret)=([^&\s"']+)`)

	wechatTokenCache = struct {
		sync.RWMutex
		items map[string]wechatTokenEntry
	}{items: make(map[string]wechatTokenEntry)}

	wechatTokenFlight singleflight.Group
)

type wechatTokenEntry struct {
	Token     string
	ExpiresAt time.Time
}

// SanitizeWechatError 对微信 HTTP/SDK 错误进行严格脱敏，防止 *url.Error 中的 secret/access_token 泄露。
func SanitizeWechatError(err error) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		cleanURL := sanitizeWechatURL(urlErr.URL)
		inner := ""
		if urlErr.Err != nil {
			inner = wechatSecretParamRegexp.ReplaceAllString(urlErr.Err.Error(), "$1=***")
		}
		if cleanURL != "" {
			return fmt.Sprintf("%s %s: %s", urlErr.Op, cleanURL, inner)
		}
		return fmt.Sprintf("%s: %s", urlErr.Op, inner)
	}
	return wechatSecretParamRegexp.ReplaceAllString(err.Error(), "$1=***")
}

// sanitizeWechatURL 仅保留 scheme://host/path，剥离全部 query 参数与用户信息。
func sanitizeWechatURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return wechatSecretParamRegexp.ReplaceAllString(raw, "$1=***")
	}
	return parsed.Scheme + "://" + parsed.Host + parsed.Path
}

// wechatTokenCacheKey 生成包含 appID 与 secret 摘要的缓存键，避免密钥轮换后命中旧令牌。
func wechatTokenCacheKey(appID, appSecret string) string {
	sum := sha256.Sum256([]byte(appSecret))
	return appID + ":" + hex.EncodeToString(sum[:4])
}

// ClearWechatAccessTokenCache 清空微信 access_token 内存缓存（供密钥轮换或单元测试使用）。
func ClearWechatAccessTokenCache() {
	wechatTokenCache.Lock()
	wechatTokenCache.items = make(map[string]wechatTokenEntry)
	wechatTokenCache.Unlock()
}

// GetWechatAccessToken 获取指定租户的微信稳定版 access_token（POST /cgi-bin/stable_token）。
// 内置 ExpiresIn-300s 内存缓存与 singleflight 防并发击穿，并对所有错误严格脱敏。
func GetWechatAccessToken(ctx context.Context, appID, appSecret string) (string, error) {
	appID = strings.TrimSpace(appID)
	appSecret = strings.TrimSpace(appSecret)
	if appID == "" || appSecret == "" || strings.Contains(strings.ToLower(appSecret), "placeholder") {
		return "", errors.New("租户未配置有效的微信 AppID 或 AppSecret")
	}

	cacheKey := wechatTokenCacheKey(appID, appSecret)
	now := time.Now()
	wechatTokenCache.RLock()
	cached, ok := wechatTokenCache.items[cacheKey]
	wechatTokenCache.RUnlock()
	if ok && cached.Token != "" && now.Before(cached.ExpiresAt) {
		return cached.Token, nil
	}

	ch := wechatTokenFlight.DoChan(cacheKey, func() (interface{}, error) {
		// double-check 缓存，避免排队请求重复打向微信接口
		wechatTokenCache.RLock()
		c, hit := wechatTokenCache.items[cacheKey]
		wechatTokenCache.RUnlock()
		if hit && c.Token != "" && time.Now().Before(c.ExpiresAt) {
			return c.Token, nil
		}

		reqPayload, marshalErr := json.Marshal(map[string]interface{}{
			"grant_type":    "client_credential",
			"appid":         appID,
			"secret":        appSecret,
			"force_refresh": false,
		})
		if marshalErr != nil {
			return "", errors.New("序列化微信 stable_token 请求参数失败")
		}

		// 使用独立超时上下文，避免首个调用方取消导致所有并发等待请求级联失败
		reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		httpReq, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, wechatStableTokenEndpoint, bytes.NewReader(reqPayload))
		if reqErr != nil {
			return "", fmt.Errorf("构造微信 stable_token 请求失败: %s", SanitizeWechatError(reqErr))
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, doErr := sharedWechatHTTPClient.Do(httpReq)
		if doErr != nil {
			return "", fmt.Errorf("请求微信 stable_token 失败: %s", SanitizeWechatError(doErr))
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("微信 stable_token 接口返回异常状态码: %d", resp.StatusCode)
		}

		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxWechatAPIResponseBytes+1))
		if readErr != nil {
			return "", fmt.Errorf("读取微信 stable_token 响应失败: %s", SanitizeWechatError(readErr))
		}
		if len(bodyBytes) > maxWechatAPIResponseBytes {
			return "", errors.New("微信 stable_token 响应体超过安全大小限制")
		}

		var result struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
			ErrCode     int    `json:"errcode"`
			ErrMsg      string `json:"errmsg"`
		}
		if decErr := json.Unmarshal(bodyBytes, &result); decErr != nil {
			return "", errors.New("解析微信 stable_token 响应失败")
		}
		if result.ErrCode != 0 || strings.TrimSpace(result.AccessToken) == "" {
			return "", fmt.Errorf("获取微信 stable_token 失败: %d %s", result.ErrCode, result.ErrMsg)
		}

		ttlSeconds := result.ExpiresIn - wechatTokenRefreshBufferSeconds
		if ttlSeconds <= 0 {
			if result.ExpiresIn > 0 {
				ttlSeconds = result.ExpiresIn / 2
			}
			if ttlSeconds <= 0 {
				ttlSeconds = 60
			}
		}

		token := strings.TrimSpace(result.AccessToken)
		wechatTokenCache.Lock()
		wechatTokenCache.items[cacheKey] = wechatTokenEntry{
			Token:     token,
			ExpiresAt: time.Now().Add(time.Duration(ttlSeconds) * time.Second),
		}
		wechatTokenCache.Unlock()
		return token, nil
	})

	if ctx != nil {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case res := <-ch:
			if res.Err != nil {
				return "", res.Err
			}
			return res.Val.(string), nil
		}
	}
	res := <-ch
	if res.Err != nil {
		return "", res.Err
	}
	return res.Val.(string), nil
}
