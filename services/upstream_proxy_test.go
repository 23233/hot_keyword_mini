// Package services upstream_proxy_test.go
package services

import (
	"context"
	"encoding/json"
	"errors"
	"hot_keyword/config"
	"hot_keyword/models"
	"hot_keyword/pkg/gttcrypto"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func init() {
	allowPrivateDialInTests = true
}

func TestUpstreamProxy_PlainJSONAndAuthBridge(t *testing.T) {
	t.Setenv("UPSTREAM_SECRET_TEST_INTERNAL", "sec-internal-9988")

	var gotMethod, gotPath, gotQuerySong, gotTenant, gotUserID, gotOpenID, gotSecret string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuerySong = r.URL.Query().Get("song_id")
		gotTenant = r.Header.Get("X-Tenant-AppID")
		gotUserID = r.Header.Get("X-User-ID")
		gotOpenID = r.Header.Get("X-User-OpenID")
		gotSecret = r.Header.Get("X-Internal-Secret")

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code": 0,
			"data": map[string]interface{}{
				"song_id": gotQuerySong,
				"title":   "星辰大海",
			},
		})
	}))
	defer server.Close()

	cfg := APIUpstreamConfig{
		Enabled:              true,
		BaseURL:              server.URL,
		AllowedPrefixes:      []string{"/api/v1/"},
		AllowedMethods:       []string{"GET", "POST"},
		Transport:            UpstreamTransportPlainJSON,
		InternalSecretHeader: "X-Internal-Secret",
		InternalSecretEnv:    "UPSTREAM_SECRET_TEST_INTERNAL",
		AuthBridgeMode:       AuthBridgeModeIdentityHeaders,
	}

	svc := NewUpstreamProxyService()
	res, err := svc.ExecuteWithConfig(context.Background(), cfg, UpstreamAuthContext{
		AppID:  "wx_demo_app",
		UserID: 42,
		OpenID: "openid_abc",
	}, UpstreamCallRequest{
		Upstream: "catalog",
		Path:     "/api/v1/songs/detail",
		Method:   "GET",
		Query:    map[string]interface{}{"song_id": "s_1001"},
	})
	if err != nil {
		t.Fatalf("plain_json 上游调用失败: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("期望状态码 200，实际 %d", res.StatusCode)
	}
	if gotMethod != http.MethodGet || gotPath != "/api/v1/songs/detail" || gotQuerySong != "s_1001" {
		t.Fatalf("上游收到请求参数不匹配: method=%s path=%s song_id=%s", gotMethod, gotPath, gotQuerySong)
	}
	if gotTenant != "wx_demo_app" || gotUserID != "42" || gotOpenID != "openid_abc" || gotSecret != "sec-internal-9988" {
		t.Fatalf("身份桥接或内网密钥头不匹配: tenant=%s uid=%s openid=%s secret=%s", gotTenant, gotUserID, gotOpenID, gotSecret)
	}
}

func TestUpstreamProxy_GTTEncryptedV1RoundTrip(t *testing.T) {
	const testKey = "gtt-secret-key-2026"

	var gotHTTPMethod, gotGTTMethod, gotEncryptedFlag string
	var decryptedReq map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHTTPMethod = r.Method
		gotGTTMethod = r.Header.Get("X-GTT-Method")
		gotEncryptedFlag = r.Header.Get("X-GTT-Encrypted")

		var rawBody []byte
		if r.Method == http.MethodGet {
			rawBody = []byte(r.URL.Query().Get("secure_payload"))
		} else {
			var err error
			rawBody, err = io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("读取加密请求体失败: %v", err)
				return
			}
		}
		if !gttcrypto.IsEncryptedEnvelope(rawBody) {
			t.Errorf("期望上游收到加密信封，实际为明文: %s", string(rawBody))
			return
		}
		plainReq, err := gttcrypto.DecryptJSON(rawBody, testKey)
		if err != nil {
			t.Errorf("模拟 gtt_bk 解密请求失败: %v", err)
			return
		}
		_ = json.Unmarshal(plainReq, &decryptedReq)

		respPlain, _ := json.Marshal(map[string]interface{}{
			"code": 0,
			"data": map[string]interface{}{
				"echo_page":    decryptedReq["page"],
				"echo_keyword": decryptedReq["keyword"],
				"items":        []string{"热曲A", "热曲B"},
			},
		})
		respEncrypted, err := gttcrypto.EncryptJSON(respPlain, testKey)
		if err != nil {
			t.Errorf("模拟 gtt_bk 加密响应失败: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(respEncrypted)
	}))
	defer server.Close()

	cfg := APIUpstreamConfig{
		Enabled:         true,
		BaseURL:         server.URL,
		AllowedPrefixes: []string{"/gtt/"},
		AllowedMethods:  []string{"GET", "POST"},
		Transport:       UpstreamTransportGTTEncryptedV1,
		CryptoKey:       testKey,
	}

	svc := NewUpstreamProxyService()
	res, err := svc.ExecuteWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_gtt"}, UpstreamCallRequest{
		Upstream: "gtt_bk",
		Path:     "/gtt/songs/search",
		Method:   "GET",
		Query:    map[string]interface{}{"page": 2},
		Body:     map[string]interface{}{"keyword": "周杰伦"},
	})
	if err != nil {
		t.Fatalf("gtt_encrypted_v1 往返调用失败: %v", err)
	}
	if gotHTTPMethod != http.MethodGet || gotGTTMethod != http.MethodGet || gotEncryptedFlag != "1" {
		t.Fatalf("加密传输协议头不符合 gtt_bk 约定: http=%s gtt_method=%s encrypted=%s", gotHTTPMethod, gotGTTMethod, gotEncryptedFlag)
	}
	respMap, ok := res.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("期望解密后的响应为 JSON 对象，实际: %#v", res.Data)
	}
	dataObj, _ := respMap["data"].(map[string]interface{})
	if dataObj["echo_keyword"] != "周杰伦" {
		t.Fatalf("解密后响应字段不匹配: %#v", dataObj)
	}
}

func TestUpstreamProxy_SecurityGuards(t *testing.T) {
	svc := NewUpstreamProxyService()
	cfg := APIUpstreamConfig{
		Enabled:         true,
		BaseURL:         "http://127.0.0.1:18080",
		AllowedPrefixes: []string{"/api/v1/public/"},
		AllowedMethods:  []string{"GET"},
		Transport:       UpstreamTransportPlainJSON,
	}

	cases := []struct {
		name   string
		cfg    APIUpstreamConfig
		method string
		path   string
	}{
		{name: "路径穿越点点", cfg: cfg, method: "GET", path: "/api/v1/public/../secret"},
		{name: "双斜杠注入", cfg: cfg, method: "GET", path: "/api/v1/public//admin"},
		{name: "反斜杠注入", cfg: cfg, method: "GET", path: `/api/v1/public\admin`},
		{name: "绝对URL注入", cfg: cfg, method: "GET", path: "https://evil.example.com/steal"},
		{name: "前缀越权", cfg: cfg, method: "GET", path: "/api/v1/admin/users"},
		{name: "方法越权", cfg: cfg, method: "POST", path: "/api/v1/public/items"},
		{
			name: "上游未启用",
			cfg: APIUpstreamConfig{
				Enabled:         false,
				BaseURL:         "http://127.0.0.1:18080",
				AllowedPrefixes: []string{"/api/v1/public/"},
				AllowedMethods:  []string{"GET"},
			},
			method: "GET",
			path:   "/api/v1/public/items",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ExecuteWithConfig(context.Background(), tc.cfg, UpstreamAuthContext{AppID: "wx_sec"}, UpstreamCallRequest{
				Upstream: "demo",
				Method:   tc.method,
				Path:     tc.path,
			})
			if err == nil {
				t.Fatalf("用例 %s 应当被安全门禁拦截，但实际放行", tc.name)
			}
		})
	}
}

func TestUpstreamProxy_ErrorCodeMapping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/bind":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": 1101, "msg": "请先绑定手机号"})
		case "/api/quota":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": "1001", "message": "今日额度已用完"})
		}
	}))
	defer server.Close()

	cfg := APIUpstreamConfig{
		Enabled:         true,
		BaseURL:         server.URL,
		AllowedPrefixes: []string{"/api/"},
		AllowedMethods:  []string{"GET", "POST"},
		Transport:       UpstreamTransportPlainJSON,
		ErrorCodeMap: map[string]string{
			"1101": "PHONE_BINDING_REQUIRED",
			"1001": "QUOTA_EXCEEDED",
		},
	}
	svc := NewUpstreamProxyService()

	_, err1 := svc.ExecuteWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_err"}, UpstreamCallRequest{
		Upstream: "gtt", Path: "/api/bind", Method: "POST",
	})
	var domainErr1 *DomainError
	if !errors.As(err1, &domainErr1) || domainErr1.Code != "PHONE_BINDING_REQUIRED" {
		t.Fatalf("期望 1101 映射为 PHONE_BINDING_REQUIRED，实际: %v", err1)
	}

	_, err2 := svc.ExecuteWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_err"}, UpstreamCallRequest{
		Upstream: "gtt", Path: "/api/quota", Method: "POST",
	})
	var domainErr2 *DomainError
	if !errors.As(err2, &domainErr2) || domainErr2.Code != "QUOTA_EXCEEDED" {
		t.Fatalf("期望 1001 映射为 QUOTA_EXCEEDED，实际: %v", err2)
	}
}

func TestUpstreamProxy_MaskSecretsAndWebViewQueryWhitelist(t *testing.T) {
	raw := map[string]APIUpstreamConfig{
		"gtt_bk": {
			Enabled:   true,
			BaseURL:   "https://gtt.internal.example.com",
			CryptoKey: "super-secret-xxtea-key",
		},
	}
	masked := MaskUpstreamConfigs(raw)
	if masked["gtt_bk"].CryptoKey != "***" {
		t.Fatalf("期望密钥脱敏为 ***，实际: %q", masked["gtt_bk"].CryptoKey)
	}
	if raw["gtt_bk"].CryptoKey != "super-secret-xxtea-key" {
		t.Fatalf("脱敏不应污染原始配置")
	}

	// 验证 WebView 白名单 query 透传过滤敏感键
	resolved, err := AppendSafeWebViewQuery("https://game.example.com/challenge", map[string]string{
		"challenge_id":  "ch_2026",
		"song_id":       "s_88",
		"token":         "should_drop",
		"authorization": "Bearer xxx",
		"secret_key":    "should_drop",
		"cookie":        "sid=1",
		"password":      "123456",
	})
	if err != nil {
		t.Fatalf("AppendSafeWebViewQuery 失败: %v", err)
	}
	parsed, err := url.Parse(resolved)
	if err != nil {
		t.Fatalf("解析结果 URL 失败: %v", err)
	}
	q := parsed.Query()
	if q.Get("challenge_id") != "ch_2026" || q.Get("song_id") != "s_88" {
		t.Fatalf("非敏感参数未保留: %s", resolved)
	}
	for _, forbidden := range []string{"token", "authorization", "secret_key", "cookie", "password"} {
		if strings.Contains(resolved, forbidden) {
			t.Fatalf("敏感参数 %s 未被过滤: %s", forbidden, resolved)
		}
	}
}

func TestUpstreamProxy_HardeningGuards(t *testing.T) {
	// 1. 环境变量前缀白名单：拒绝 DB_* / JWT_* / ADMIN_* 及泛通配 GTT_*（如 GTT_MONGO_URI）
	for _, badEnv := range []string{"DB_PASSWORD", "JWT_SECRET", "ADMIN_TOKEN", "MCP_API_KEY", "COS_SECRET_KEY", "REDIS_PASSWORD", "CSRF_SECRET", "GTT_MONGO_URI", "GTT_JWT_SECRET", "GTT_XXTEA_KEY", "UPSTREAM_INTERNAL_SECRET"} {
		_, err := normalizeAndValidateUpstreamConfig("gtt", APIUpstreamConfig{
			Enabled:           true,
			BaseURL:           "https://api.example.com",
			InternalSecretEnv: badEnv,
		})
		if err == nil {
			t.Fatalf("期望拒绝敏感环境变量 %s，但实际放行", badEnv)
		}
	}
	if _, err := normalizeAndValidateUpstreamConfig("gtt", APIUpstreamConfig{
		Enabled:      true,
		BaseURL:      "https://api.example.com",
		CryptoKeyEnv: "GTT_MONGO_URI",
	}); err == nil {
		t.Fatalf("期望拒绝在 crypto_key_env 中引用 GTT_MONGO_URI")
	}
	if _, err := normalizeAndValidateUpstreamConfig("gtt", APIUpstreamConfig{
		Enabled:           true,
		BaseURL:           "https://api.example.com",
		InternalSecretEnv: "UPSTREAM_SECRET_INTERNAL",
		CryptoKeyEnv:      "GTT_XXTEA_KEY",
		JWTSecretEnv:      "GTT_JWT_SECRET",
	}); err != nil {
		t.Fatalf("合法精确白名单环境变量应当放行: %v", err)
	}

	// 2. UPSTREAM_ALLOWED_HOSTS 白名单校验
	t.Setenv("UPSTREAM_ALLOWED_HOSTS", "api.internal.local,127.0.0.1:8080")
	if _, err := normalizeAndValidateUpstreamConfig("gtt", APIUpstreamConfig{
		Enabled: true,
		BaseURL: "https://evil.external.com",
	}); err == nil {
		t.Fatalf("期望拒绝不在 UPSTREAM_ALLOWED_HOSTS 白名单中的主机")
	}
	if _, err := normalizeAndValidateUpstreamConfig("gtt", APIUpstreamConfig{
		Enabled: true,
		BaseURL: "https://api.internal.local",
	}); err != nil {
		t.Fatalf("白名单主机应当放行: %v", err)
	}

	// 3. 云元数据 IP 阻断，但不阻断 127.0.0.1
	if !isBlockedMetadataIP(net.ParseIP("169.254.169.254")) {
		t.Fatalf("应当阻断 AWS/云元数据 IPv4 169.254.169.254")
	}
	if !isBlockedMetadataIP(net.ParseIP("fd00:ec2::254")) {
		t.Fatalf("应当阻断 AWS 元数据 IPv6 fd00:ec2::254")
	}
	if isBlockedMetadataIP(net.ParseIP("127.0.0.1")) {
		t.Fatalf("不应阻断本地回环 127.0.0.1")
	}

	// 4. ValidateUpstreamPath 编码穿越与注入拦截
	for _, badPath := range []string{
		"/api/v1/users?admin=1",
		"/api/v1/users#frag",
		"/api/v1/users name",
		"/api/v1/%2e%2e/secret",
		"/api/v1/a%2f..%2fb",
	} {
		if err := ValidateUpstreamPath(badPath); err == nil {
			t.Fatalf("期望拦截非法路径 %q", badPath)
		}
	}

	// 5. isPathPrefixAllowed 路径段边界匹配
	if isPathPrefixAllowed([]string{"/api/v1"}, "/api/v1_admin/users") {
		t.Fatalf("前缀 /api/v1 不应匹配 /api/v1_admin/users")
	}
	if !isPathPrefixAllowed([]string{"/api/v1"}, "/api/v1/users") {
		t.Fatalf("前缀 /api/v1 应当匹配 /api/v1/users")
	}

	// 6. 禁止自动跟随 30x 跳转（清空上文设置的主机白名单以允许访问本地测试服务器）
	t.Setenv("UPSTREAM_ALLOWED_HOSTS", "")
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer redirectSrv.Close()
	svc := NewUpstreamProxyService()
	res, err := svc.ExecuteWithConfig(context.Background(), APIUpstreamConfig{
		Enabled:         true,
		BaseURL:         redirectSrv.URL,
		AllowedPrefixes: []string{"/api/"},
		AllowedMethods:  []string{"GET"},
	}, UpstreamAuthContext{AppID: "wx_r"}, UpstreamCallRequest{
		Upstream: "redir",
		Path:     "/api/jump",
		Method:   "GET",
	})
	if err != nil {
		t.Fatalf("禁止重定向时应返回 302 响应而非跟随失败: %v", err)
	}
	if res.StatusCode != http.StatusFound {
		t.Fatalf("期望返回 302 不自动跳转，实际 %d", res.StatusCode)
	}

	// 7. MaskUpstreamConfigs 脱敏 StaticHeaders 中的敏感头
	masked := MaskUpstreamConfigs(map[string]APIUpstreamConfig{
		"demo": {
			StaticHeaders: map[string]string{
				"Authorization": "Bearer secret",
				"X-API-Key":     "k123",
				"X-Auth-Token":  "t456",
				"X-App-Secret":  "s789",
				"X-Normal":      "keep-me",
			},
		},
	})
	headers := masked["demo"].StaticHeaders
	for _, k := range []string{"Authorization", "X-API-Key", "X-Auth-Token", "X-App-Secret"} {
		if headers[k] != "***" {
			t.Fatalf("敏感头 %s 未脱敏: %q", k, headers[k])
		}
	}
	if headers["X-Normal"] != "keep-me" {
		t.Fatalf("普通头不应被脱敏: %q", headers["X-Normal"])
	}

	// 8. CSS 主题令牌注入拦截
	if err := validateThemeTokenEntry("--brand-bg", "red; background: url(https://evil.com)"); err == nil {
		t.Fatalf("应当拦截包含 CSS 注入的主题令牌")
	}
	if err := validateThemeTokenEntry("--brand-bg", "#007aff"); err != nil {
		t.Fatalf("合法颜色令牌应当放行: %v", err)
	}

	// 9. 响应拦截器动作安全校验
	if err := validateInterceptorAction(models.BlockAction{
		Type: "open_webview",
		Url:  "https://evil.example.com/phish",
	}); err == nil {
		t.Fatalf("应当拦截 open_webview 裸 url")
	}
	if err := validateInterceptorAction(models.BlockAction{
		Type:    "open_webview",
		Payload: map[string]interface{}{"web_url": "https://evil.example.com/phish", "url_key": "help"},
	}); err == nil {
		t.Fatalf("应当拦截 open_webview 中的 web_url")
	}
	if err := validateInterceptorAction(models.BlockAction{
		Type:    "open_webview",
		Payload: map[string]interface{}{"url_key": "help_center"},
	}); err != nil {
		t.Fatalf("合法 open_webview url_key 应当放行: %v", err)
	}
	if err := validateInterceptorAction(models.BlockAction{
		Type: "navigate_page",
		Url:  "javascript:alert(1)",
	}); err == nil {
		t.Fatalf("应当拦截危险协议 javascript:")
	}

	// 10. 非公网 IP 与 CGNAT/阿里云元数据校验
	if !isBlockedMetadataIP(net.ParseIP("100.100.100.200")) {
		t.Fatalf("应当阻断阿里云元数据 IP 100.100.100.200")
	}
	if !isNonPublicIP(net.ParseIP("100.64.0.1")) || !isNonPublicIP(net.ParseIP("10.0.0.1")) || !isNonPublicIP(net.ParseIP("192.168.1.1")) {
		t.Fatalf("应当识别 CGNAT 与私网 IP 为非公网")
	}
	if isNonPublicIP(net.ParseIP("8.8.8.8")) {
		t.Fatalf("公网 IP 8.8.8.8 不应被判定为非公网")
	}

	// 11. 合法 UTF-8 URL 编码中文路径放行 + PUT 方法支持
	if err := ValidateUpstreamPath("/mini_analysis/artist/%E5%91%A8%E6%9D%B0%E4%BC%A6"); err != nil {
		t.Fatalf("合法 UTF-8 编码中文路径应当放行: %v", err)
	}
	if err := ValidateUpstreamPath("/mini_analysis/artist/%5csecret"); err == nil {
		t.Fatalf("应当拦截 %%5c 编码反斜杠")
	}
	if err := ValidateUpstreamTarget("", "gtt", "PUT", "/mini/u/music/queue"); err != nil {
		t.Fatalf("PUT 方法应当放行: %v", err)
	}
}

func TestUpstreamProxy_PureGETSecurePayloadRoute(t *testing.T) {
	const testKey = "gtt-pure-get-key-2026"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte(`{"code":405,"msg":"method not allowed"}`))
			return
		}
		rawPayload := r.URL.Query().Get("secure_payload")
		if rawPayload == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":400,"msg":"missing secure_payload"}`))
			return
		}
		plain, err := gttcrypto.DecryptJSON([]byte(rawPayload), testKey)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var reqObj map[string]interface{}
		_ = json.Unmarshal(plain, &reqObj)

		switch r.URL.Path {
		case "/mini/u/music/work/rights":
			respPlain, _ := json.Marshal(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{"work_id": reqObj["work_id"], "rights": "exclusive"},
			})
			enc, _ := gttcrypto.EncryptJSON(respPlain, testKey)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(enc)
		case "/song_trace_report/download":
			if reqObj["fail"] == "encrypted" {
				errPlain, _ := json.Marshal(map[string]interface{}{"code": 1101, "msg": "请先绑定手机号"})
				enc, _ := gttcrypto.EncryptJSON(errPlain, testKey)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write(enc)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
			w.Header().Set("Content-Disposition", `attachment; filename="report.xlsx"`)
			_, _ = w.Write([]byte("PK-MOCK-XLSX-STREAM"))
		}
	}))
	defer server.Close()

	cfg := APIUpstreamConfig{
		Enabled:         true,
		BaseURL:         server.URL,
		AllowedPrefixes: []string{"/mini/u/music/work/rights", "/song_trace_report/download"},
		AllowedMethods:  []string{"GET", "POST"},
		Transport:       UpstreamTransportGTTEncryptedV1,
		CryptoKey:       testKey,
		ErrorCodeMap:    map[string]string{"1101": "PHONE_BINDING_REQUIRED"},
	}

	svc := NewUpstreamProxyService()

	// 1. 纯 GET 查询路由走 GET ?secure_payload=...
	res, err := svc.ExecuteWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_gtt"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini/u/music/work/rights",
		Method:   "GET",
		Query:    map[string]interface{}{"work_id": "w_999"},
	})
	if err != nil {
		t.Fatalf("纯 GET 路由调用失败: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("期望状态码 200，实际 %d", res.StatusCode)
	}

	// 2. 流式下载正常返回 Stream
	dlRes, err := svc.ExecuteDownloadWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_gtt"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/song_trace_report/download",
		Method:   "GET",
		Query:    map[string]interface{}{"task_id": "t_1"},
	})
	if err != nil {
		t.Fatalf("流式下载失败: %v", err)
	}
	if dlRes.Stream == nil {
		t.Fatalf("期望下载返回 Stream 流")
	}
	streamBytes, err := io.ReadAll(dlRes.Stream)
	_ = dlRes.Stream.Close()
	if err != nil || string(streamBytes) != "PK-MOCK-XLSX-STREAM" {
		t.Fatalf("流式读取内容不匹配: %q err=%v", string(streamBytes), err)
	}

	// 3. 下载遇到加密错误信封时自动解密并映射业务错误
	_, err = svc.ExecuteDownloadWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_gtt"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/song_trace_report/download",
		Method:   "GET",
		Query:    map[string]interface{}{"fail": "encrypted"},
	})
	var domainErr *DomainError
	if !errors.As(err, &domainErr) || domainErr.Code != "PHONE_BINDING_REQUIRED" {
		t.Fatalf("期望解密错误信封并映射 PHONE_BINDING_REQUIRED，实际: %v", err)
	}
}

func TestUpstreamProxy_BaseURLRejectsUserQueryFragment(t *testing.T) {
	badURLs := []string{
		"https://user:pass@api.example.com",
		"https://api.example.com?token=123",
		"https://api.example.com#frag",
	}
	for _, u := range badURLs {
		if _, err := normalizeAndValidateUpstreamConfig("gtt", APIUpstreamConfig{
			Enabled: true,
			BaseURL: u,
		}); err == nil {
			t.Fatalf("应当拒绝非法 BaseURL: %s", u)
		}
	}
}

func TestUpstreamProxy_WechatStableTokenCacheAndSanitize(t *testing.T) {
	// 1. 校验脱敏函数不泄露 secret 与 access_token
	rawErr := &url.Error{
		Op:  "Get",
		URL: "https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&appid=wx123&secret=TOP_SECRET_VALUE",
		Err: errors.New("dial tcp timeout access_token=RAW_TOKEN_999"),
	}
	sanitized := SanitizeWechatError(rawErr)
	if strings.Contains(sanitized, "TOP_SECRET_VALUE") || strings.Contains(sanitized, "RAW_TOKEN_999") {
		t.Fatalf("微信错误脱敏失败，泄露敏感信息: %s", sanitized)
	}

	// 2. 校验 stable_token 缓存与 singleflight 防击穿
	ClearWechatAccessTokenCache()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"stable_tok_abc","expires_in":7200}`))
	}))
	defer srv.Close()

	oldEndpoint := wechatStableTokenEndpoint
	wechatStableTokenEndpoint = srv.URL
	defer func() {
		wechatStableTokenEndpoint = oldEndpoint
		ClearWechatAccessTokenCache()
	}()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := GetWechatAccessToken(context.Background(), "wx_test_app", "real_secret_123")
			if err != nil || tok != "stable_tok_abc" {
				t.Errorf("获取 stable_token 失败: tok=%q err=%v", tok, err)
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("期望 singleflight + 缓存合并为 1 次请求，实际 %d 次", got)
	}
}

func TestPaymentSandboxBlockedInProduction(t *testing.T) {
	oldCfg := config.Cfg
	config.Cfg = &config.Config{AppEnv: "production"}
	defer func() { config.Cfg = oldCfg }()

	svc := NewPaymentService()
	if _, err := svc.CreateSandboxOrderWithCoupon("wx1", 1, "oid", "sku", "idem", ""); err == nil {
		t.Fatalf("生产环境应当禁止 CreateSandboxOrderWithCoupon")
	}
	if _, err := svc.CreateSandboxCartOrderWithCoupon("wx1", 1, "oid", nil, "idem", ""); err == nil {
		t.Fatalf("生产环境应当禁止 CreateSandboxCartOrderWithCoupon")
	}
	if _, err := svc.ApplySandboxTransition("wx1", 1, "S123", "success"); err == nil {
		t.Fatalf("生产环境应当禁止 ApplySandboxTransition")
	}
	if _, err := svc.ApplySandboxNotify("wx1", "S123", true); err == nil {
		t.Fatalf("生产环境应当禁止 ApplySandboxNotify")
	}
}

func TestAuth_ParseUpstreamMiniCodeResult(t *testing.T) {
	// 仅返回 music uid 时应标为 music，不再误标为 analysis
	parsed := parseUpstreamMiniCodeResult(map[string]interface{}{
		"code": 0,
		"data": map[string]interface{}{
			"info": map[string]interface{}{
				"openid":  "ox_real_openid",
				"unionid": "ux_real_unionid",
			},
			"user": map[string]interface{}{
				"uid": "music-888",
			},
		},
	})
	if parsed.OpenID != "ox_real_openid" || parsed.UnionID != "ux_real_unionid" || parsed.UpstreamUID != "music-888" || parsed.UpstreamUserType != "music" {
		t.Fatalf("解析 /mini/code music 响应失败: %+v", parsed)
	}

	// 同时返回 uid 与 analysis_uid 时，优先保存 analysis_uid 并标为 analysis
	parsedAnalysis := parseUpstreamMiniCodeResult(map[string]interface{}{
		"code": 0,
		"data": map[string]interface{}{
			"info": map[string]interface{}{
				"openid": "ox_vip_openid",
			},
			"user": map[string]interface{}{
				"uid":          "music-999",
				"analysis_uid": "analysis-vip-001",
			},
		},
	})
	if parsedAnalysis.UpstreamUID != "analysis-vip-001" || parsedAnalysis.UpstreamUserType != "analysis" {
		t.Fatalf("解析 /mini/code analysis_uid 响应失败: %+v", parsedAnalysis)
	}
}

func TestUpstream_PrivateDialDecoupledFromAllowedHosts(t *testing.T) {
	prevTestHook := allowPrivateDialInTests
	allowPrivateDialInTests = false
	defer func() { allowPrivateDialInTests = prevTestHook }()

	t.Setenv("UPSTREAM_ALLOWED_HOSTS", "internal.example.com,127.0.0.1:8080")
	t.Setenv("UPSTREAM_ALLOW_PRIVATE_HOSTS", "")
	if isPrivateDialAllowed("internal.example.com", "443") {
		t.Fatalf("UPSTREAM_ALLOWED_HOSTS 不应隐式放行私网拨号")
	}
	if isPrivateDialAllowed("127.0.0.1", "8080") {
		t.Fatalf("未设置 UPSTREAM_ALLOW_PRIVATE_HOSTS 时不应放行 127.0.0.1")
	}

	t.Setenv("UPSTREAM_ALLOW_PRIVATE_HOSTS", "10.0.0.5:9000,internal.lan")
	if !isPrivateDialAllowed("10.0.0.5", "9000") || !isPrivateDialAllowed("internal.lan", "8080") {
		t.Fatalf("UPSTREAM_ALLOW_PRIVATE_HOSTS 显式授权主机应允许私网拨号")
	}
	if isPrivateDialAllowed("10.0.0.5", "9001") {
		t.Fatalf("未授权端口不应允许私网拨号")
	}

	t.Setenv("UPSTREAM_ALLOW_PRIVATE_HOSTS", "true")
	if !isPrivateDialAllowed("127.0.0.1", "8080") {
		t.Fatalf("UPSTREAM_ALLOW_PRIVATE_HOSTS=true 应允许私网拨号")
	}
}

func TestUpstream_DownloadJSONStreamsAndSizeLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/report/download":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", `inline; filename="report.json"`)
			_, _ = w.Write([]byte(`{"report":"large-json-ok"}`))
		case "/oversize/download":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", "33554433") // 32MB + 1
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	cfg := APIUpstreamConfig{
		Enabled:         true,
		BaseURL:         server.URL,
		AllowedPrefixes: []string{"/report/", "/oversize/"},
		AllowedMethods:  []string{"GET"},
		Transport:       UpstreamTransportPlainJSON,
	}
	svc := NewUpstreamProxyService()

	// 1. 2xx application/json 下载响应必须走流式传输
	res, err := svc.ExecuteDownloadWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_test", Upstream: "gtt"}, UpstreamCallRequest{
		Upstream: "gtt",
		Path:     "/report/download",
		Method:   http.MethodGet,
	})
	if err != nil {
		t.Fatalf("2xx JSON 流式下载失败: %v", err)
	}
	if res.Stream == nil {
		t.Fatalf("2xx JSON 下载响应应当返回非空 Stream")
	}
	body, readErr := io.ReadAll(res.Stream)
	_ = res.Stream.Close()
	if readErr != nil || !strings.Contains(string(body), "large-json-ok") {
		t.Fatalf("读取流式 JSON 下载响应失败: err=%v body=%s", readErr, string(body))
	}

	// 2. Content-Length 超过 32MB 预检提前拒绝
	if _, err := svc.ExecuteDownloadWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_test", Upstream: "gtt"}, UpstreamCallRequest{
		Upstream: "gtt",
		Path:     "/oversize/download",
		Method:   http.MethodGet,
	}); err == nil {
		t.Fatalf("Content-Length 超过 32MB 时应当提前拒绝")
	}

	// 3. limitedReadCloser 超限检测
	limited := &limitedReadCloser{
		reader:   io.LimitReader(strings.NewReader("123456"), 5+1),
		maxBytes: 5,
	}
	if _, err := io.ReadAll(limited); err == nil {
		t.Fatalf("流式读取超过 maxBytes 时应当报错")
	}
}

// TestUpstreamReachedOnErrorAndUnifiedGET 验证 P1-1 上游已触达标记保留与 P1-3 统一 GET ?secure_payload=...。
func TestUpstreamReachedOnErrorAndUnifiedGET(t *testing.T) {
	allowPrivateDialInTests = true
	defer func() { allowPrivateDialInTests = false }()

	const cryptoKey = "gtt-test-key-unified-get"
	var gotMethod, gotSecurePayload string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mini/u/music/work/favorite":
			gotMethod = r.Method
			gotSecurePayload = r.URL.Query().Get("secure_payload")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"data":{"favorited":true}}`))
		case "/mini/code":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"code":1101,"msg":"需要绑定手机号"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	cfg := APIUpstreamConfig{
		Enabled:         true,
		BaseURL:         server.URL,
		AllowedPrefixes: []string{"/mini/"},
		AllowedMethods:  []string{"GET", "POST"},
		Transport:       UpstreamTransportGTTEncryptedV1,
		CryptoKey:       cryptoKey,
		ErrorCodeMap:    map[string]string{"1101": "PHONE_BINDING_REQUIRED"},
	}
	svc := NewUpstreamProxyService()

	// 1. P1-3: 双义路由 GET 请求必须走 GET ?secure_payload=...
	res, err := svc.ExecuteWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_test", Upstream: "gtt_analytics"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini/u/music/work/favorite",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"work_id": "w_1"},
	})
	if err != nil || res == nil || !res.UpstreamReached {
		t.Fatalf("GET 双义路由调用失败: res=%#v err=%v", res, err)
	}
	if gotMethod != http.MethodGet || gotSecurePayload == "" {
		t.Fatalf("GET 双义路由期望走 GET ?secure_payload=...，实际 method=%s payload=%q", gotMethod, gotSecurePayload)
	}

	// 2. P1-1: ErrorCodeMap 命中错误时，仍须返回带 StatusCode > 0 与 UpstreamReached=true 的 result
	errRes, callErr := svc.ExecuteWithConfig(context.Background(), cfg, UpstreamAuthContext{AppID: "wx_test", Upstream: "gtt_analytics"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini/code",
		Method:   http.MethodPost,
		Body:     map[string]interface{}{"code": "wx_code_123"},
	})
	if callErr == nil {
		t.Fatalf("期望命中 ErrorCodeMap 返回错误")
	}
	if errRes == nil || errRes.StatusCode != http.StatusOK || !errRes.UpstreamReached {
		t.Fatalf("上游已返回响应时必须保留 StatusCode 与 UpstreamReached，实际: %#v", errRes)
	}
}
