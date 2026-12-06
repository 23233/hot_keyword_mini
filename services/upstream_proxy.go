// Package services upstream_proxy.go
package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"hot_keyword/pkg/gttcrypto"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v4"
)

const (
	// UpstreamTransportPlainJSON 标准明文 JSON 传输适配器标识。
	UpstreamTransportPlainJSON = "plain_json"
	// UpstreamTransportGTTEncryptedV1 歌推推 XXTEA 加密信封传输适配器标识。
	UpstreamTransportGTTEncryptedV1 = "gtt_encrypted_v1"

	// AuthBridgeModeNone 不透传任何用户身份头。
	AuthBridgeModeNone = "none"
	// AuthBridgeModeIdentityHeaders 注入内网受控身份头（X-Tenant-AppID / X-User-ID / X-User-OpenID）。
	AuthBridgeModeIdentityHeaders = "identity_headers"
	// AuthBridgeModeBearerPassthrough 透传客户端 Authorization Bearer 令牌。
	AuthBridgeModeBearerPassthrough = "bearer_passthrough"
	// AuthBridgeModeGTTJWTMint 按 upstream_user_links 映射实时签发歌推推 gtt_bk 标准 HS256 短期 JWT。
	AuthBridgeModeGTTJWTMint = "gtt_jwt_mint"

	// defaultUpstreamTimeoutMS 默认上游调用超时时间（12 秒）。
	defaultUpstreamTimeoutMS = 12000
	// defaultUpstreamDownloadTimeoutMS 默认上游流式文件下载超时时间（90 秒）。
	defaultUpstreamDownloadTimeoutMS = 90000
	// maxUpstreamTimeoutMS 允许配置的最大上游超时时间（60 秒）。
	maxUpstreamTimeoutMS = 60000
	// maxUpstreamResponseBytes 上游响应体最大字节数限制（4 MB）。
	maxUpstreamResponseBytes = 4 * 1024 * 1024
	// maxUpstreamDownloadBytes 上游文件下载响应体最大字节数限制（32 MB）。
	maxUpstreamDownloadBytes = 32 * 1024 * 1024
	// maskedSecretPlaceholder 脱敏密钥占位符。
	maskedSecretPlaceholder = "***"
)

var (
	// allowPrivateDialInTests 测试专用钩子，避免在非测试生产代码中引入 testing 包。
	allowPrivateDialInTests = false
	// awsMetadataIPv6 AWS IMDSv2 元数据 IPv6 地址。
	awsMetadataIPv6 = net.ParseIP("fd00:ec2::254")
	// sharedUpstreamTransport 全局共享的上游 HTTP 传输层，复用连接池并在拨号层阻断云元数据 IP。
	sharedUpstreamTransport = &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
		DialContext:         safeUpstreamDialContext,
	}
)

// isBlockedMetadataIP 判断目标 IP 是否属于云元数据保留地址（169.254.0.0/16、100.100.100.200 或 fd00:ec2::254）。
func isBlockedMetadataIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		// AWS/GCP/Azure 元数据 169.254.0.0/16
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		// 阿里云元数据 100.100.100.200
		if ip4[0] == 100 && ip4[1] == 100 && ip4[2] == 100 && ip4[3] == 200 {
			return true
		}
		return false
	}
	return awsMetadataIPv6 != nil && ip.Equal(awsMetadataIPv6)
}

// isCGNATIP 判断 IPv4 地址是否属于运营商级 NAT 网段 100.64.0.0/10（含阿里云元数据 100.100.100.200）。
func isCGNATIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
	}
	return false
}

// isNonPublicIP 判断目标 IP 是否为非公网地址（私网、回环、链路本地、CGNAT 及非全局单播）。
func isNonPublicIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return !ip.IsGlobalUnicast() ||
		ip.IsPrivate() ||
		ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		isCGNATIP(ip)
}

// isPrivateDialAllowed 判断当前环境或目标主机是否允许拨号回环/私网地址。
// 仅受独立环境变量 UPSTREAM_ALLOW_PRIVATE_HOSTS 控制（支持 "true" 或逗号分隔的 host/host:port），
// 与 UPSTREAM_ALLOWED_HOSTS 域名白名单彻底解耦，防止公网域名 DNS Rebinding 绕过私网隔离。
func isPrivateDialAllowed(host, port string) bool {
	if allowPrivateDialInTests {
		return true
	}
	rawPrivate := strings.TrimSpace(os.Getenv("UPSTREAM_ALLOW_PRIVATE_HOSTS"))
	if rawPrivate == "" {
		return false
	}
	if strings.EqualFold(rawPrivate, "true") {
		return true
	}
	targetHost := strings.ToLower(strings.TrimSpace(host))
	targetHostPort := strings.ToLower(net.JoinHostPort(strings.TrimSpace(host), strings.TrimSpace(port)))
	for _, entry := range strings.Split(rawPrivate, ",") {
		allowed := strings.ToLower(strings.TrimSpace(entry))
		if allowed == "" {
			continue
		}
		if allowed == targetHost || allowed == targetHostPort {
			return true
		}
	}
	return false
}

// checkUpstreamDialIP 校验目标 IP 是否允许拨号：始终阻断云元数据地址，默认阻断非公网 IP。
func checkUpstreamDialIP(host, port string, ip net.IP) error {
	if isBlockedMetadataIP(ip) {
		return fmt.Errorf("上游拨号拒绝访问云元数据地址: %s", ip.String())
	}
	if isNonPublicIP(ip) && !isPrivateDialAllowed(host, port) {
		return fmt.Errorf("上游拨号拒绝访问非公网地址: %s", ip.String())
	}
	return nil
}

// safeUpstreamDialContext 受控上游拨号器，阻断云元数据 IP、非公网 SSRF 与 DNS 重绑定攻击。
func safeUpstreamDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	if ip := net.ParseIP(host); ip != nil {
		if err := checkUpstreamDialIP(host, port, ip); err != nil {
			return nil, err
		}
		return dialer.DialContext(ctx, network, addr)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("无法解析上游主机地址: %s", host)
	}
	for _, ipAddr := range ips {
		if err := checkUpstreamDialIP(host, port, ipAddr.IP); err != nil {
			return nil, fmt.Errorf("上游主机 %s 解析到被禁止的地址: %w", host, err)
		}
	}
	var lastErr error
	for _, ipAddr := range ips {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

// APIUpstreamConfig 定义单个租户级受控上游服务连接器配置。
type APIUpstreamConfig struct {
	// 是否启用该上游连接器。
	Enabled bool `json:"enabled"`
	// 上游服务基础地址（如 http://127.0.0.1:8080 或 https://api.internal.example.com）。
	BaseURL string `json:"base_url"`
	// 允许代理访问的路径前缀白名单（如 ["/api/v1/", "/public/"]）。
	AllowedPrefixes []string `json:"allowed_prefixes"`
	// 允许的 HTTP 方法白名单（仅支持 GET / POST）。
	AllowedMethods []string `json:"allowed_methods"`
	// 单次请求超时时间（毫秒），默认 12000ms。
	TimeoutMS int `json:"timeout_ms,omitempty"`
	// 传输协议适配器名称：plain_json 或 gtt_encrypted_v1。
	Transport string `json:"transport,omitempty"`
	// XXTEA 加密密钥所在的环境变量名（优先于 CryptoKey）。
	CryptoKeyEnv string `json:"crypto_key_env,omitempty"`
	// XXTEA 加密密钥明文（仅用于无法配置环境变量的场景，对外读取时自动脱敏）。
	CryptoKey string `json:"crypto_key,omitempty"`
	// 内网共享密钥请求头名称（如 X-Internal-Secret）。
	InternalSecretHeader string `json:"internal_secret_header,omitempty"`
	// 内网共享密钥所在的环境变量名。
	InternalSecretEnv string `json:"internal_secret_env,omitempty"`
	// 身份桥接模式：none / identity_headers / bearer_passthrough / gtt_jwt_mint。
	AuthBridgeMode string `json:"auth_bridge_mode,omitempty"`
	// gtt_jwt_mint 模式签发上游 JWT 所用密钥的环境变量名（优先于 JWTSecret）。
	JWTSecretEnv string `json:"jwt_secret_env,omitempty"`
	// gtt_jwt_mint 模式签发上游 JWT 所用密钥明文（对外读取自动脱敏，生产建议使用 JWTSecretEnv）。
	JWTSecret string `json:"jwt_secret,omitempty"`
	// 附加静态请求头。
	StaticHeaders map[string]string `json:"static_headers,omitempty"`
	// 上游业务错误码到平台标准 DomainError.Code 的映射表（如 {"1101": "PHONE_BINDING_REQUIRED"}）。
	ErrorCodeMap map[string]string `json:"error_code_map,omitempty"`
}

// UpstreamCallRequest 描述一次受控上游调用请求。
type UpstreamCallRequest struct {
	// 目标上游名称（对应租户 api_upstreams 中的键名）。
	Upstream string `json:"upstream"`
	// 目标相对路径（必须以 / 开头，严禁包含路径穿越或协议头）。
	Path string `json:"path"`
	// HTTP 请求方法（GET 或 POST，默认 GET）。
	Method string `json:"method,omitempty"`
	// 查询参数映射。
	Query map[string]interface{} `json:"query,omitempty"`
	// 请求体参数映射。
	Body map[string]interface{} `json:"body,omitempty"`
}

// UpstreamAuthContext 封装透传给上游的租户与用户身份上下文。
type UpstreamAuthContext struct {
	// 租户小程序 AppID。
	AppID string
	// 当前登录用户 ID（未登录时为 0）。
	UserID int64
	// 当前用户微信 OpenID（未登录时为空或 guest_ 前缀）。
	OpenID string
	// 客户端原始 Authorization 请求头。
	AuthHeader string
	// 目标上游名称（供 gtt_jwt_mint 检索 upstream_user_links 使用）。
	Upstream string
}

// UpstreamCallResult 描述一次受控上游调用的标准化返回结果。
type UpstreamCallResult struct {
	// 上游返回的 HTTP 状态码。
	StatusCode int `json:"status_code"`
	// 解析后的 JSON 响应数据（若非 JSON 则为字符串）。
	Data interface{} `json:"data"`
	// 上游响应耗时（毫秒）。
	LatencyMS int64 `json:"latency_ms"`
	// 上游 HTTP 响应是否已触达（即便后续读体、解密或错误码映射失败也为 true，防止上游已消费幂等凭证后误回退）。
	UpstreamReached bool `json:"upstream_reached,omitempty"`
}

// UpstreamTransport 定义可插拔的上游传输适配器接口。
type UpstreamTransport interface {
	// Name 返回传输适配器唯一名称。
	Name() string
	// Do 执行一次受控上游 HTTP 请求并返回标准化结果。
	Do(ctx context.Context, client *http.Client, cfg APIUpstreamConfig, req UpstreamCallRequest, auth UpstreamAuthContext) (*UpstreamCallResult, error)
}

// UpstreamProxyService 受控内网 BFF 上游代理服务。
type UpstreamProxyService struct {
	transports map[string]UpstreamTransport
}

// NewUpstreamProxyService 创建上游代理服务并注册内置传输适配器。
func NewUpstreamProxyService() *UpstreamProxyService {
	s := &UpstreamProxyService{
		transports: make(map[string]UpstreamTransport),
	}
	s.RegisterTransport(&PlainJSONTransport{})
	s.RegisterTransport(&GTTEncryptedV1Transport{})
	return s
}

// RegisterTransport 注册自定义或内置上游传输适配器。
func (s *UpstreamProxyService) RegisterTransport(t UpstreamTransport) {
	if t == nil || strings.TrimSpace(t.Name()) == "" {
		return
	}
	s.transports[strings.ToLower(strings.TrimSpace(t.Name()))] = t
}

// ValidateUpstreamPath 严格校验上游相对路径，阻断路径穿越、双斜杠、反斜杠、编码穿越与查询/片段注入。
func ValidateUpstreamPath(rawPath string) error {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return errors.New("上游请求路径 path 不能为空")
	}
	if p != rawPath {
		return errors.New("上游请求路径禁止包含首尾空白字符")
	}
	if !strings.HasPrefix(p, "/") {
		return errors.New("上游请求路径 path 必须以 / 开头")
	}
	if strings.ContainsAny(p, "?#\\\r\n\x00") {
		return errors.New("上游请求路径包含非法字符")
	}
	for _, r := range p {
		if unicode.IsSpace(r) {
			return errors.New("上游请求路径禁止包含空白字符")
		}
	}
	if strings.Contains(p, "..") || strings.Contains(p, "//") {
		return errors.New("上游请求路径包含非法穿越字符")
	}
	lower := strings.ToLower(p)
	if strings.Contains(lower, "://") || strings.HasPrefix(lower, "/http:") || strings.HasPrefix(lower, "/https:") {
		return errors.New("上游请求路径禁止包含协议头或绝对 URL")
	}
	if strings.Contains(lower, "%2e") || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%00") {
		return errors.New("上游请求路径包含非法编码穿越字符")
	}
	unescaped, err := url.PathUnescape(p)
	if err != nil {
		return errors.New("上游请求路径包含非法百分号编码")
	}
	if !utf8.ValidString(unescaped) {
		return errors.New("上游请求路径包含非法 UTF-8 编码")
	}
	if strings.ContainsAny(unescaped, "?#\\\r\n\x00") || strings.Contains(unescaped, "..") || strings.Contains(unescaped, "//") {
		return errors.New("上游请求路径解码后包含非法穿越字符")
	}
	for _, r := range unescaped {
		if unicode.IsSpace(r) {
			return errors.New("上游请求路径解码后包含非法空白字符")
		}
	}
	cleaned := path.Clean(unescaped)
	expected := unescaped
	if len(unescaped) > 1 && strings.HasSuffix(unescaped, "/") {
		expected = strings.TrimSuffix(unescaped, "/")
	}
	if cleaned != expected {
		return errors.New("上游请求路径未通过规范化安全校验")
	}
	return nil
}

// ValidateUpstreamTarget 校验上游目标名称、方法与路径合法性；
// 若数据库可用且租户已配置 api_upstreams，则进一步校验启用状态、前缀白名单与方法白名单。
func ValidateUpstreamTarget(appID, upstream, method, path string) error {
	upstreamName := strings.TrimSpace(upstream)
	if upstreamName == "" {
		return errors.New("upstream 名称不能为空")
	}
	normalizedMethod := normalizeUpstreamMethod(method)
	if normalizedMethod != http.MethodGet && normalizedMethod != http.MethodPost && normalizedMethod != http.MethodPut {
		return fmt.Errorf("上游请求方法不支持: %s（仅允许 GET/POST/PUT）", method)
	}
	if err := ValidateUpstreamPath(path); err != nil {
		return err
	}

	if db.DB == nil || strings.TrimSpace(appID) == "" {
		return nil
	}
	configs, err := loadTenantUpstreams(appID)
	if err != nil {
		return err
	}
	if len(configs) == 0 {
		return nil
	}
	cfg, exists := configs[upstreamName]
	if !exists {
		return fmt.Errorf("上游 %s 未在租户配置中登记", upstreamName)
	}
	return validateRequestAgainstConfig(upstreamName, cfg, normalizedMethod, path)
}

// validateRequestAgainstConfig 校验请求是否满足指定上游配置的启用状态与白名单门禁。
func validateRequestAgainstConfig(upstreamName string, cfg APIUpstreamConfig, method, path string) error {
	if !cfg.Enabled {
		return fmt.Errorf("上游 %s 未启用", upstreamName)
	}
	if err := ValidateUpstreamPath(path); err != nil {
		return err
	}
	if !isMethodAllowed(cfg.AllowedMethods, method) {
		return fmt.Errorf("上游 %s 禁止使用 %s 方法", upstreamName, method)
	}
	if !isPathPrefixAllowed(cfg.AllowedPrefixes, path) {
		return fmt.Errorf("上游 %s 拒绝未在白名单前缀内的路径: %s", upstreamName, path)
	}
	return nil
}

// isSensitiveStaticHeader 判断静态请求头名称是否包含敏感凭据关键词。
func isSensitiveStaticHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if lower == "authorization" || lower == "proxy-authorization" || lower == "cookie" {
		return true
	}
	return strings.Contains(lower, "key") || strings.Contains(lower, "token") || strings.Contains(lower, "secret")
}

// MaskUpstreamConfigs 对上游配置中的敏感密钥字段与敏感静态请求头进行脱敏处理。
func MaskUpstreamConfigs(configs map[string]APIUpstreamConfig) map[string]APIUpstreamConfig {
	masked := make(map[string]APIUpstreamConfig, len(configs))
	for name, cfg := range configs {
		cloned := cfg
		if strings.TrimSpace(cloned.CryptoKey) != "" {
			cloned.CryptoKey = maskedSecretPlaceholder
		}
		if strings.TrimSpace(cloned.JWTSecret) != "" {
			cloned.JWTSecret = maskedSecretPlaceholder
		}
		if len(cfg.AllowedPrefixes) > 0 {
			cloned.AllowedPrefixes = append([]string(nil), cfg.AllowedPrefixes...)
		}
		if len(cfg.AllowedMethods) > 0 {
			cloned.AllowedMethods = append([]string(nil), cfg.AllowedMethods...)
		}
		if len(cfg.StaticHeaders) > 0 {
			cloned.StaticHeaders = make(map[string]string, len(cfg.StaticHeaders))
			for k, v := range cfg.StaticHeaders {
				if isSensitiveStaticHeader(k) && strings.TrimSpace(v) != "" {
					cloned.StaticHeaders[k] = maskedSecretPlaceholder
				} else {
					cloned.StaticHeaders[k] = v
				}
			}
		}
		if len(cfg.ErrorCodeMap) > 0 {
			cloned.ErrorCodeMap = make(map[string]string, len(cfg.ErrorCodeMap))
			for k, v := range cfg.ErrorCodeMap {
				cloned.ErrorCodeMap[k] = v
			}
		}
		masked[name] = cloned
	}
	return masked
}

// ListUpstreamsMasked 查询指定租户的上游配置并自动脱敏敏感密钥。
func ListUpstreamsMasked(appID string) (map[string]APIUpstreamConfig, error) {
	configs, err := loadTenantUpstreams(appID)
	if err != nil {
		return nil, err
	}
	return MaskUpstreamConfigs(configs), nil
}

// SaveUpstreams 校验并保存指定租户的上游配置；若提交的 CryptoKey 为脱敏占位符 "***"，自动保留既有密钥。
func SaveUpstreams(appID string, configs map[string]APIUpstreamConfig, operator string) error {
	if strings.TrimSpace(appID) == "" {
		return errors.New("app_id 不能为空")
	}
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return fmt.Errorf("读取小程序失败: %w", err)
	}

	existing := make(map[string]APIUpstreamConfig)
	if strings.TrimSpace(app.APIUpstreams) != "" && strings.TrimSpace(app.APIUpstreams) != "{}" {
		_ = json.Unmarshal([]byte(app.APIUpstreams), &existing)
	}

	normalized := make(map[string]APIUpstreamConfig, len(configs))
	for rawName, cfg := range configs {
		name := strings.TrimSpace(rawName)
		if name == "" {
			return errors.New("upstream 名称不能为空")
		}
		// 若前端回传脱敏占位符，则保留数据库中已有密钥
		if cfg.CryptoKey == maskedSecretPlaceholder {
			if prev, ok := existing[name]; ok {
				cfg.CryptoKey = prev.CryptoKey
			} else {
				cfg.CryptoKey = ""
			}
		}
		if cfg.JWTSecret == maskedSecretPlaceholder {
			if prev, ok := existing[name]; ok {
				cfg.JWTSecret = prev.JWTSecret
			} else {
				cfg.JWTSecret = ""
			}
		}
		if len(cfg.StaticHeaders) > 0 {
			clonedHeaders := make(map[string]string, len(cfg.StaticHeaders))
			prev, hasPrev := existing[name]
			for hk, hv := range cfg.StaticHeaders {
				if hv == maskedSecretPlaceholder {
					if hasPrev && prev.StaticHeaders != nil {
						clonedHeaders[hk] = prev.StaticHeaders[hk]
					} else {
						clonedHeaders[hk] = ""
					}
				} else {
					clonedHeaders[hk] = hv
				}
			}
			cfg.StaticHeaders = clonedHeaders
		}
		validated, err := normalizeAndValidateUpstreamConfig(name, cfg)
		if err != nil {
			return err
		}
		normalized[name] = validated
	}

	encoded, err := json.Marshal(normalized)
	if err != nil {
		return fmt.Errorf("序列化上游配置失败: %w", err)
	}
	_ = operator
	return db.DB.Model(&models.MiniApp{}).Where("app_id = ?", appID).Updates(map[string]interface{}{
		"api_upstreams": string(encoded),
	}).Error
}

// UpstreamDownloadResult 描述受控上游文件下载代理的标准化返回结果。
type UpstreamDownloadResult struct {
	// 上游返回的 HTTP 状态码。
	StatusCode int
	// 上游响应的 Content-Type。
	ContentType string
	// 上游响应的 Content-Disposition。
	ContentDisposition string
	// 流式文件响应体（调用方负责 Close；优先使用流式拷贝避免一次性占用大内存）。
	Stream io.ReadCloser
	// 允许流式拷贝的最大字节数上限（默认 32 MB）。
	MaxBytes int64
	// 兼容字段：仅在非流式场景或已读取到内存时有值。
	Body []byte
}

// isGTTPureGETRoute 判断路径是否属于 gtt_bk 仅注册 GET 的路由（需走 GET ?secure_payload=... 以避免 405）。
func isGTTPureGETRoute(reqPath string) bool {
	p := strings.TrimSpace(reqPath)
	if p == "" {
		return false
	}
	switch p {
	case "/song_trace_report/download",
		"/playlist_export/download",
		"/mini/u/music/work/rights",
		"/download":
		return true
	}
	return strings.HasSuffix(p, "/download")
}

// buildGTTSecurePayloadGETURL 构造 gtt_bk 纯 GET 加密路由的 ?secure_payload=<urlEncodedEnvelope> 地址。
func buildGTTSecurePayloadGETURL(baseURL, reqPath string, encryptedEnvelope []byte) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "", errors.New("上游 base_url 不能为空")
	}
	parsed, err := url.Parse(base + reqPath)
	if err != nil {
		return "", fmt.Errorf("拼接上游地址失败: %w", err)
	}
	q := parsed.Query()
	q.Set("secure_payload", string(encryptedEnvelope))
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

// validateUpstreamRuntimeBaseURL 运行时复验上游 BaseURL 合法性与 UPSTREAM_ALLOWED_HOSTS 白名单。
func validateUpstreamRuntimeBaseURL(upstreamName, baseURL string) error {
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("上游 %s 的 base_url 非法", upstreamName)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("上游 %s 的 base_url 禁止包含用户信息、查询参数或片段", upstreamName)
	}
	return validateUpstreamAllowedHost(upstreamName, parsed)
}

// limitedReadCloser 在流式拷贝时强制限制最大读取字节数并在超限时报错，同时确保关闭底层连接。
type limitedReadCloser struct {
	reader    io.Reader
	closer    io.Closer
	maxBytes  int64
	readBytes int64
}

func (l *limitedReadCloser) Read(p []byte) (int, error) {
	n, err := l.reader.Read(p)
	if n > 0 && l.maxBytes > 0 {
		l.readBytes += int64(n)
		if l.readBytes > l.maxBytes {
			return 0, domainError("PAYLOAD_TOO_LARGE", "上游下载文件超过 32 MB 安全大小限制")
		}
	}
	return n, err
}

func (l *limitedReadCloser) Close() error {
	if l.closer != nil {
		return l.closer.Close()
	}
	return nil
}

// ExecuteUpstreamDownload 执行受控上游文件下载代理（支持 gtt_encrypted_v1 /download 与 plain_json）。
func ExecuteUpstreamDownload(ctx context.Context, appID string, userID int64, openID, authHeader string, req UpstreamCallRequest) (*UpstreamDownloadResult, error) {
	if strings.TrimSpace(appID) == "" {
		return nil, domainError("INVALID_ARGUMENT", "app_id 不能为空")
	}
	upstreamName := strings.TrimSpace(req.Upstream)
	if upstreamName == "" {
		return nil, domainError("INVALID_ARGUMENT", "upstream 不能为空")
	}
	configs, err := loadTenantUpstreams(appID)
	if err != nil {
		return nil, domainError("UNAVAILABLE", err.Error())
	}
	cfg, exists := configs[upstreamName]
	if !exists {
		return nil, domainError("NOT_FOUND", fmt.Sprintf("上游 %s 未配置", upstreamName))
	}
	auth := UpstreamAuthContext{
		AppID:      appID,
		UserID:     userID,
		OpenID:     openID,
		AuthHeader: authHeader,
		Upstream:   upstreamName,
	}
	return NewUpstreamProxyService().ExecuteDownloadWithConfig(ctx, cfg, auth, req)
}

// ExecuteDownloadWithConfig 使用给定上游配置执行一次受控文件下载代理，透传文件流与 Content-Disposition。
func (s *UpstreamProxyService) ExecuteDownloadWithConfig(ctx context.Context, cfg APIUpstreamConfig, auth UpstreamAuthContext, req UpstreamCallRequest) (*UpstreamDownloadResult, error) {
	method := normalizeUpstreamMethod(req.Method)
	req.Method = method
	if err := validateRequestAgainstConfig(req.Upstream, cfg, method, req.Path); err != nil {
		return nil, domainError("FORBIDDEN", err.Error())
	}
	if err := validateUpstreamRuntimeBaseURL(req.Upstream, cfg.BaseURL); err != nil {
		return nil, domainError("FORBIDDEN", err.Error())
	}

	// Batch 5 灰度切流拦截：命中开关时透明转发至 gtt_bk /internal/v1/jobs/{job_id}/download 附件流
	if handled, cutoverRes, cutoverErr := TryDispatchGTTCutoverDownload(ctx, cfg, auth, req); handled {
		return cutoverRes, cutoverErr
	}

	// 流式文件下载使用独立的 90s 超时客户端，避免沿用普通接口 12s 短超时导致大文件下载中断
	downloadTimeoutMS := defaultUpstreamDownloadTimeoutMS
	if cfg.TimeoutMS > downloadTimeoutMS {
		downloadTimeoutMS = cfg.TimeoutMS
	}
	client := &http.Client{
		Timeout:   time.Duration(downloadTimeoutMS) * time.Millisecond,
		Transport: sharedUpstreamTransport,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	transportName := strings.ToLower(strings.TrimSpace(cfg.Transport))
	var cryptoKey string
	var httpReq *http.Request
	var err error
	if transportName == UpstreamTransportGTTEncryptedV1 {
		cryptoKey = resolveUpstreamCryptoKey(cfg)
		if cryptoKey == "" {
			return nil, domainError("INVALID_ARGUMENT", "gtt_encrypted_v1 传输模式缺少加密密钥配置")
		}
		mergedPayload := make(map[string]interface{})
		for k, v := range req.Query {
			mergedPayload[k] = v
		}
		for k, v := range req.Body {
			mergedPayload[k] = v
		}
		plainBytes, marshalErr := json.Marshal(mergedPayload)
		if marshalErr != nil {
			return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("序列化下载请求载荷失败: %v", marshalErr))
		}
		encryptedBytes, encErr := gttcrypto.EncryptJSON(plainBytes, cryptoKey)
		if encErr != nil {
			return nil, domainError("INTERNAL_ERROR", fmt.Sprintf("加密下载请求载荷失败: %v", encErr))
		}
		if req.Method == http.MethodGet || isGTTPureGETRoute(req.Path) {
			// 纯 GET 下载路由按 gtt_bk 规范走 GET ?secure_payload=<urlEncodedEnvelope>，消除 405
			targetURL, urlErr := buildGTTSecurePayloadGETURL(cfg.BaseURL, req.Path, encryptedBytes)
			if urlErr != nil {
				return nil, domainError("INVALID_ARGUMENT", urlErr.Error())
			}
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
			if err != nil {
				return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造加密下载请求失败: %v", err))
			}
		} else {
			targetURL, urlErr := buildUpstreamURL(cfg.BaseURL, req.Path, nil)
			if urlErr != nil {
				return nil, domainError("INVALID_ARGUMENT", urlErr.Error())
			}
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(encryptedBytes))
			if err != nil {
				return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造加密下载请求失败: %v", err))
			}
			httpReq.Header.Set("Content-Type", "application/json")
		}
		httpReq.Header.Set("X-GTT-Encrypted", "1")
		httpReq.Header.Set("X-GTT-Method", req.Method)
	} else {
		targetURL, urlErr := buildUpstreamURL(cfg.BaseURL, req.Path, req.Query)
		if urlErr != nil {
			return nil, domainError("INVALID_ARGUMENT", urlErr.Error())
		}
		httpReq, err = http.NewRequestWithContext(ctx, req.Method, targetURL, nil)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造下载请求失败: %v", err))
		}
	}
	applyUpstreamHeaders(httpReq, cfg, auth)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, domainError("UPSTREAM_ERROR", "上游文件下载请求失败，请稍后重试")
	}

	contentType := resp.Header.Get("Content-Type")

	// 仅非 2xx 错误响应按小体积读取、自动解密并映射业务错误；
	// 所有 2xx 下载响应（无论 application/json 报告还是二进制文件）统一走 32MB 流式传输。
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		rawBytes, readErr := readLimitedBody(resp.Body)
		if readErr != nil {
			return nil, domainError("UPSTREAM_ERROR", "读取上游错误响应失败")
		}
		decodedBytes := rawBytes
		if transportName == UpstreamTransportGTTEncryptedV1 && cryptoKey != "" && gttcrypto.IsEncryptedEnvelope(rawBytes) {
			if decrypted, decErr := gttcrypto.DecryptJSON(rawBytes, cryptoKey); decErr == nil {
				decodedBytes = decrypted
			}
		}
		parsed := decodeJSONOrText(decodedBytes)
		if mappedErr := mapUpstreamBusinessError(parsed, cfg.ErrorCodeMap); mappedErr != nil {
			return nil, mappedErr
		}
		if resp.StatusCode == http.StatusUnauthorized {
			return &UpstreamDownloadResult{
				StatusCode:  resp.StatusCode,
				ContentType: contentType,
				Body:        decodedBytes,
			}, nil
		}
		errMsg := fmt.Sprintf("上游文件下载失败（HTTP %d）", resp.StatusCode)
		if obj, ok := parsed.(map[string]interface{}); ok {
			errMsg = extractUpstreamErrorMessage(obj)
		}
		return nil, domainError("UPSTREAM_ERROR", errMsg)
	}

	// 预检 Content-Length，超过 32 MB 提前拒绝
	if resp.ContentLength > maxUpstreamDownloadBytes {
		_ = resp.Body.Close()
		return nil, domainError("PAYLOAD_TOO_LARGE", "上游下载文件超过 32 MB 安全大小限制")
	}

	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return &UpstreamDownloadResult{
		StatusCode:         resp.StatusCode,
		ContentType:        contentType,
		ContentDisposition: resp.Header.Get("Content-Disposition"),
		Stream: &limitedReadCloser{
			reader:   io.LimitReader(resp.Body, maxUpstreamDownloadBytes+1),
			closer:   resp.Body,
			maxBytes: maxUpstreamDownloadBytes,
		},
		MaxBytes: maxUpstreamDownloadBytes,
	}, nil
}

// ExecuteUpstreamCall 根据租户配置执行受控上游调用。
func ExecuteUpstreamCall(ctx context.Context, appID string, userID int64, openID, authHeader string, req UpstreamCallRequest) (*UpstreamCallResult, error) {
	if strings.TrimSpace(appID) == "" {
		return nil, domainError("INVALID_ARGUMENT", "app_id 不能为空")
	}
	upstreamName := strings.TrimSpace(req.Upstream)
	if upstreamName == "" {
		return nil, domainError("INVALID_ARGUMENT", "upstream 不能为空")
	}
	configs, err := loadTenantUpstreams(appID)
	if err != nil {
		return nil, domainError("UNAVAILABLE", err.Error())
	}
	cfg, exists := configs[upstreamName]
	if !exists {
		return nil, domainError("NOT_FOUND", fmt.Sprintf("上游 %s 未配置", upstreamName))
	}
	auth := UpstreamAuthContext{
		AppID:      appID,
		UserID:     userID,
		OpenID:     openID,
		AuthHeader: authHeader,
		Upstream:   upstreamName,
	}
	return NewUpstreamProxyService().ExecuteWithConfig(ctx, cfg, auth, req)
}

// ExecuteWithConfig 使用给定上游配置执行一次受控上游调用（供运行时与单元测试共用）。
func (s *UpstreamProxyService) ExecuteWithConfig(ctx context.Context, cfg APIUpstreamConfig, auth UpstreamAuthContext, req UpstreamCallRequest) (*UpstreamCallResult, error) {
	method := normalizeUpstreamMethod(req.Method)
	req.Method = method
	if err := validateRequestAgainstConfig(req.Upstream, cfg, method, req.Path); err != nil {
		return nil, domainError("FORBIDDEN", err.Error())
	}
	if err := validateUpstreamRuntimeBaseURL(req.Upstream, cfg.BaseURL); err != nil {
		return nil, domainError("FORBIDDEN", err.Error())
	}

	// GTT 分批灰度切流透明拦截网关：命中对应 Batch Feature Flag 时切入本地业务层 + /internal/v1/* S2S 引擎；
	// 未命中时原样走下方旧通道（XXTEA + gtt_jwt_mint），保证秒级回滚能力。
	if handled, cutoverRes, cutoverErr := TryDispatchGTTCutoverCall(ctx, cfg, auth, req); handled {
		return cutoverRes, cutoverErr
	}

	transportName := strings.ToLower(strings.TrimSpace(cfg.Transport))
	if transportName == "" {
		transportName = UpstreamTransportPlainJSON
	}
	transport, ok := s.transports[transportName]
	if !ok {
		return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("不支持的上游传输适配器: %s", transportName))
	}

	timeoutMS := cfg.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = defaultUpstreamTimeoutMS
	}
	if timeoutMS > maxUpstreamTimeoutMS {
		timeoutMS = maxUpstreamTimeoutMS
	}
	client := &http.Client{
		Timeout:   time.Duration(timeoutMS) * time.Millisecond,
		Transport: sharedUpstreamTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 歌推推排行榜默认日期兜底：未显式传 date 时按北京时间 10 点规则补齐默认日期，确保与原版口径 1:1 一致
	if strings.EqualFold(strings.TrimSpace(req.Upstream), "gtt_analytics") &&
		strings.TrimRight(strings.TrimSpace(req.Path), "/") == "/mini_analysis/rank_list" {
		if req.Query == nil {
			req.Query = map[string]interface{}{}
		}
		if strings.TrimSpace(fmt.Sprintf("%v", req.Query["date"])) == "" || req.Query["date"] == nil {
			req.Query["date"] = defaultGTTRankDate()
		}
	}

	start := time.Now()
	result, err := transport.Do(ctx, client, cfg, req, auth)
	if err != nil {
		if result != nil {
			result.LatencyMS = time.Since(start).Milliseconds()
		}
		return result, err
	}
	result.LatencyMS = time.Since(start).Milliseconds()

	// 错误码标准化：若上游返回 JSON 包含 code 且命中 ErrorCodeMap，映射为平台 DomainError（同时保留 result 以便调用方识别上游已触达）
	if mappedErr := mapUpstreamBusinessError(result.Data, cfg.ErrorCodeMap); mappedErr != nil {
		return result, mappedErr
	}

	// 歌推推 BFF 无损适配：当上游为 gtt_analytics 时补充规整视图字段
	if strings.EqualFold(strings.TrimSpace(req.Upstream), "gtt_analytics") {
		trimmedReqPath := strings.TrimRight(strings.TrimSpace(req.Path), "/")
		// /mini/u/info 保持透传 gtt_bk 音乐基础信息，并以本库权威 VIP 与 5 大权限点覆盖合并
		if trimmedReqPath == "/mini/u/info" && !IsGTTCutoverForceOff() {
			result.Data = OverlayGTTUserInfoWithLocalEntitlements(auth.AppID, auth.UserID, result.Data)
		}
		if trimmedReqPath == "/mini_analysis/rank_list" && req.Query != nil {
			if rawDate, ok := req.Query["date"]; ok && rawDate != nil {
				if reqDate := strings.TrimSpace(fmt.Sprintf("%v", rawDate)); reqDate != "" {
					if rootMap, ok := result.Data.(map[string]interface{}); ok && rootMap != nil {
						if _, hasDate := rootMap["date"]; !hasDate {
							rootMap["date"] = reqDate
						}
					}
				}
			}
		}
		result.Data = AdaptGTTAnalyticsResponse(req.Path, result.Data)
	}
	return result, nil
}

// PlainJSONTransport 标准 HTTP GET/POST JSON 上游传输适配器。
type PlainJSONTransport struct{}

// Name 返回适配器名称。
func (t *PlainJSONTransport) Name() string { return UpstreamTransportPlainJSON }

// Do 执行标准明文 JSON 上游请求。
func (t *PlainJSONTransport) Do(ctx context.Context, client *http.Client, cfg APIUpstreamConfig, req UpstreamCallRequest, auth UpstreamAuthContext) (*UpstreamCallResult, error) {
	targetURL, err := buildUpstreamURL(cfg.BaseURL, req.Path, req.Query)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", err.Error())
	}

	var bodyReader io.Reader
	if req.Method == http.MethodPost || req.Method == http.MethodPut {
		payload := req.Body
		if payload == nil {
			payload = map[string]interface{}{}
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("序列化上游请求体失败: %v", err))
		}
		bodyReader = bytes.NewReader(raw)
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.Method, targetURL, bodyReader)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造上游请求失败: %v", err))
	}
	httpReq.Header.Set("Accept", "application/json")
	if req.Method == http.MethodPost || req.Method == http.MethodPut {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	applyUpstreamHeaders(httpReq, cfg, auth)

	resp, err := client.Do(httpReq)
	if err != nil {
		log.Printf("[UpstreamProxy] plain_json 请求失败 upstream=%s path=%s err=%v", req.Upstream, req.Path, err)
		return nil, domainError("UPSTREAM_ERROR", "上游服务请求失败，请稍后重试")
	}
	defer resp.Body.Close()

	rawBytes, err := readLimitedBody(resp.Body)
	if err != nil {
		return &UpstreamCallResult{
			StatusCode:      resp.StatusCode,
			UpstreamReached: true,
		}, domainError("UPSTREAM_ERROR", err.Error())
	}
	data := decodeJSONOrText(rawBytes)
	return &UpstreamCallResult{
		StatusCode:      resp.StatusCode,
		Data:            data,
		UpstreamReached: true,
	}, nil
}

// GTTEncryptedV1Transport 歌推推 XXTEA 加密信封传输适配器（100% 兼容 gtt_bk）。
type GTTEncryptedV1Transport struct{}

// Name 返回适配器名称。
func (t *GTTEncryptedV1Transport) Name() string { return UpstreamTransportGTTEncryptedV1 }

// Do 执行 gtt_encrypted_v1 加密传输：
// 将 GET 自动转为 POST + X-GTT-Method: GET + X-GTT-Encrypted: 1，合并 query 与 body 加密发送，
// 并在响应包含加密信封时自动解密还原 JSON。
func (t *GTTEncryptedV1Transport) Do(ctx context.Context, client *http.Client, cfg APIUpstreamConfig, req UpstreamCallRequest, auth UpstreamAuthContext) (*UpstreamCallResult, error) {
	cryptoKey := resolveUpstreamCryptoKey(cfg)
	if cryptoKey == "" {
		return nil, domainError("INVALID_ARGUMENT", "gtt_encrypted_v1 传输模式缺少加密密钥配置")
	}

	// 加密模式下不把 query 暴露在 URL 明文中，而是合并进加密载荷
	targetURL, err := buildUpstreamURL(cfg.BaseURL, req.Path, nil)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", err.Error())
	}

	mergedPayload := make(map[string]interface{})
	for k, v := range req.Query {
		mergedPayload[k] = v
	}
	for k, v := range req.Body {
		mergedPayload[k] = v
	}
	// 对齐原版歌推推 pages/index/index.js:143-159：/mini_analysis/rank_list 缺省 date 时自动补北京时间默认榜单日期。
	trimmedPath := strings.TrimRight(strings.TrimSpace(req.Path), "/")
	if trimmedPath == "/mini_analysis/rank_list" {
		if dateStr, ok := mergedPayload["date"].(string); !ok || strings.TrimSpace(dateStr) == "" {
			mergedPayload["date"] = defaultGTTRankDate()
		}
	}
	// 对齐原版 pages/searchChartPage/index.js:51-60 & playlistAdvancedAnalysis/index.js:51-66：
	// 高级分析/歌手/用户歌单接口缺省 start_date/end_date 时，按北京时间动态补「截止昨天的近 7 天」。
	switch trimmedPath {
	case "/mini_analysis/u/song_detail",
		"/mini_analysis/u/playlist/analyze_advanced",
		"/mini_analysis/u/artist/songs_data",
		"/mini_analysis/u/user/playlists_data":
		cst := time.FixedZone("CST", 8*3600)
		yesterday := time.Now().In(cst).AddDate(0, 0, -1)
		sevenDaysAgo := yesterday.AddDate(0, 0, -6)
		if endStr, ok := mergedPayload["end_date"].(string); !ok || strings.TrimSpace(endStr) == "" {
			mergedPayload["end_date"] = yesterday.Format("2006-01-02")
		}
		if startStr, ok := mergedPayload["start_date"].(string); !ok || strings.TrimSpace(startStr) == "" {
			mergedPayload["start_date"] = sevenDaysAgo.Format("2006-01-02")
		}
	}
	plainBytes, err := json.Marshal(mergedPayload)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("序列化加密请求载荷失败: %v", err))
	}
	encryptedBytes, err := gttcrypto.EncryptJSON(plainBytes, cryptoKey)
	if err != nil {
		return nil, domainError("INTERNAL_ERROR", fmt.Sprintf("加密上游请求载荷失败: %v", err))
	}

	// gtt_bk 约定：所有 GET 请求统一优先走 GET ?secure_payload=<urlEncodedEnvelope>，避免双义路由误转 POST 写操作与 405
	var httpReq *http.Request
	if req.Method == http.MethodGet {
		getURL, urlErr := buildGTTSecurePayloadGETURL(cfg.BaseURL, req.Path, encryptedBytes)
		if urlErr != nil {
			return nil, domainError("INVALID_ARGUMENT", urlErr.Error())
		}
		httpReq, err = http.NewRequestWithContext(ctx, http.MethodGet, getURL, nil)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造加密上游 GET 请求失败: %v", err))
		}
	} else {
		httpReq, err = http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(encryptedBytes))
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", fmt.Sprintf("构造加密上游请求失败: %v", err))
		}
		httpReq.Header.Set("Content-Type", "application/json")
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-GTT-Encrypted", "1")
	httpReq.Header.Set("X-GTT-Method", req.Method)
	applyUpstreamHeaders(httpReq, cfg, auth)

	resp, err := client.Do(httpReq)
	if err != nil {
		log.Printf("[UpstreamProxy] gtt_encrypted_v1 请求失败 upstream=%s path=%s err=%v", req.Upstream, req.Path, err)
		return nil, domainError("UPSTREAM_ERROR", "上游加密服务请求失败，请稍后重试")
	}
	defer resp.Body.Close()

	rawBytes, err := readLimitedBody(resp.Body)
	if err != nil {
		return &UpstreamCallResult{
			StatusCode:      resp.StatusCode,
			UpstreamReached: true,
		}, domainError("UPSTREAM_ERROR", err.Error())
	}

	// 响应若包含加密信封，自动解密还原明文 JSON；若为明文 JSON 则兼容直通
	decodedBytes := rawBytes
	if gttcrypto.IsEncryptedEnvelope(rawBytes) {
		decrypted, err := gttcrypto.DecryptJSON(rawBytes, cryptoKey)
		if err != nil {
			return &UpstreamCallResult{
				StatusCode:      resp.StatusCode,
				UpstreamReached: true,
			}, domainError("UPSTREAM_ERROR", fmt.Sprintf("解密上游响应信封失败: %v", err))
		}
		decodedBytes = decrypted
	}

	return &UpstreamCallResult{
		StatusCode:      resp.StatusCode,
		Data:            decodeJSONOrText(decodedBytes),
		UpstreamReached: true,
	}, nil
}

// LoadTenantUpstreams 从数据库读取指定租户的上游连接器配置映射（供批量代理查询预加载复用）。
func LoadTenantUpstreams(appID string) (map[string]APIUpstreamConfig, error) {
	return loadTenantUpstreams(appID)
}

// loadTenantUpstreams 从数据库读取指定租户的上游连接器配置映射。
func loadTenantUpstreams(appID string) (map[string]APIUpstreamConfig, error) {
	if db.DB == nil {
		return map[string]APIUpstreamConfig{}, nil
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, fmt.Errorf("读取小程序上游配置失败: %w", err)
	}
	raw := strings.TrimSpace(app.APIUpstreams)
	if raw == "" || raw == "{}" {
		return map[string]APIUpstreamConfig{}, nil
	}
	configs := make(map[string]APIUpstreamConfig)
	if err := json.Unmarshal([]byte(raw), &configs); err != nil {
		return nil, fmt.Errorf("解析租户上游配置 JSON 失败: %w", err)
	}
	return configs, nil
}

// validateUpstreamEnvVarName 严格按字段限制上游配置可引用的环境变量名，禁止泛通配 GTT_* 防泄露敏感凭据。
func validateUpstreamEnvVarName(upstreamName, fieldName, envName string) error {
	trimmed := strings.TrimSpace(envName)
	if trimmed == "" {
		return nil
	}
	switch fieldName {
	case "internal_secret_env":
		if !strings.HasPrefix(trimmed, "UPSTREAM_SECRET_") {
			return fmt.Errorf("上游 %s 的 %s 仅允许引用 UPSTREAM_SECRET_ 前缀的环境变量: %s", upstreamName, fieldName, trimmed)
		}
		return nil
	case "crypto_key_env":
		if strings.HasPrefix(trimmed, "UPSTREAM_CRYPTO_") || trimmed == "GTT_XXTEA_KEY" {
			return nil
		}
		return fmt.Errorf("上游 %s 的 %s 仅允许引用 UPSTREAM_CRYPTO_ 前缀或 GTT_XXTEA_KEY: %s", upstreamName, fieldName, trimmed)
	case "jwt_secret_env":
		if strings.HasPrefix(trimmed, "UPSTREAM_JWT_") || trimmed == "GTT_JWT_SECRET" {
			return nil
		}
		return fmt.Errorf("上游 %s 的 %s 仅允许引用 UPSTREAM_JWT_ 前缀或 GTT_JWT_SECRET: %s", upstreamName, fieldName, trimmed)
	default:
		return fmt.Errorf("上游 %s 的未知环境变量字段: %s", upstreamName, fieldName)
	}
}

// validateUpstreamAllowedHost 若运维配置了 UPSTREAM_ALLOWED_HOSTS 白名单，校验目标主机是否在允许列表中。
func validateUpstreamAllowedHost(upstreamName string, parsed *url.URL) error {
	rawAllowlist := strings.TrimSpace(os.Getenv("UPSTREAM_ALLOWED_HOSTS"))
	if rawAllowlist == "" {
		return nil
	}
	targetHost := strings.ToLower(strings.TrimSpace(parsed.Host))
	targetHostname := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	for _, entry := range strings.Split(rawAllowlist, ",") {
		allowed := strings.ToLower(strings.TrimSpace(entry))
		if allowed == "" {
			continue
		}
		if allowed == targetHost || allowed == targetHostname {
			return nil
		}
	}
	return fmt.Errorf("上游 %s 的主机 %s 不在 UPSTREAM_ALLOWED_HOSTS 白名单中", upstreamName, parsed.Host)
}

// normalizeAndValidateUpstreamConfig 归一化并校验单个上游连接器配置。
func normalizeAndValidateUpstreamConfig(name string, cfg APIUpstreamConfig) (APIUpstreamConfig, error) {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	parsed, err := url.Parse(cfg.BaseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return cfg, fmt.Errorf("上游 %s 的 base_url 必须是合法的 HTTP(S) 地址", name)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return cfg, fmt.Errorf("上游 %s 的 base_url 禁止包含用户信息、查询参数或片段", name)
	}
	if err := validateUpstreamAllowedHost(name, parsed); err != nil {
		return cfg, err
	}
	if err := validateUpstreamEnvVarName(name, "internal_secret_env", cfg.InternalSecretEnv); err != nil {
		return cfg, err
	}
	if err := validateUpstreamEnvVarName(name, "crypto_key_env", cfg.CryptoKeyEnv); err != nil {
		return cfg, err
	}
	if err := validateUpstreamEnvVarName(name, "jwt_secret_env", cfg.JWTSecretEnv); err != nil {
		return cfg, err
	}

	transport := strings.ToLower(strings.TrimSpace(cfg.Transport))
	if transport == "" {
		transport = UpstreamTransportPlainJSON
	}
	if transport != UpstreamTransportPlainJSON && transport != UpstreamTransportGTTEncryptedV1 {
		return cfg, fmt.Errorf("上游 %s 的 transport 仅支持 plain_json 或 gtt_encrypted_v1", name)
	}
	cfg.Transport = transport

	authMode := strings.ToLower(strings.TrimSpace(cfg.AuthBridgeMode))
	if authMode == "" {
		authMode = AuthBridgeModeNone
	}
	if authMode != AuthBridgeModeNone && authMode != AuthBridgeModeIdentityHeaders && authMode != AuthBridgeModeBearerPassthrough && authMode != AuthBridgeModeGTTJWTMint {
		return cfg, fmt.Errorf("上游 %s 的 auth_bridge_mode 无效: %s", name, cfg.AuthBridgeMode)
	}
	cfg.AuthBridgeMode = authMode

	if cfg.TimeoutMS <= 0 {
		cfg.TimeoutMS = defaultUpstreamTimeoutMS
	}
	if cfg.TimeoutMS > maxUpstreamTimeoutMS {
		cfg.TimeoutMS = maxUpstreamTimeoutMS
	}

	if len(cfg.AllowedMethods) == 0 {
		cfg.AllowedMethods = []string{http.MethodGet, http.MethodPost}
	} else {
		methods := make([]string, 0, len(cfg.AllowedMethods))
		for _, m := range cfg.AllowedMethods {
			upper := strings.ToUpper(strings.TrimSpace(m))
			if upper != http.MethodGet && upper != http.MethodPost && upper != http.MethodPut {
				return cfg, fmt.Errorf("上游 %s 的 allowed_methods 仅支持 GET/POST/PUT", name)
			}
			methods = append(methods, upper)
		}
		cfg.AllowedMethods = methods
	}

	prefixes := make([]string, 0, len(cfg.AllowedPrefixes))
	for _, p := range cfg.AllowedPrefixes {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		if err := ValidateUpstreamPath(trimmed); err != nil {
			return cfg, fmt.Errorf("上游 %s 的 allowed_prefixes 包含非法前缀 %s: %w", name, trimmed, err)
		}
		prefixes = append(prefixes, trimmed)
	}
	cfg.AllowedPrefixes = prefixes
	return cfg, nil
}

// normalizeUpstreamMethod 归一化 HTTP 方法，空值默认为 GET。
func normalizeUpstreamMethod(method string) string {
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "" {
		return http.MethodGet
	}
	return m
}

// isMethodAllowed 检查请求方法是否命中白名单。
func isMethodAllowed(allowed []string, method string) bool {
	if len(allowed) == 0 {
		return method == http.MethodGet || method == http.MethodPost || method == http.MethodPut
	}
	for _, item := range allowed {
		if strings.EqualFold(strings.TrimSpace(item), method) {
			return true
		}
	}
	return false
}

// isPathPrefixAllowed 检查请求路径是否命中白名单前缀，强制 / 路径段边界匹配。
func isPathPrefixAllowed(prefixes []string, reqPath string) bool {
	if len(prefixes) == 0 {
		return false
	}
	for _, prefix := range prefixes {
		p := strings.TrimSpace(prefix)
		if p == "" {
			continue
		}
		if strings.HasSuffix(p, "/") {
			if strings.HasPrefix(reqPath, p) {
				return true
			}
			continue
		}
		if reqPath == p || strings.HasPrefix(reqPath, p+"/") {
			return true
		}
	}
	return false
}

// buildUpstreamURL 拼接上游完整目标地址并编码查询参数。
func buildUpstreamURL(baseURL, path string, query map[string]interface{}) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "", errors.New("上游 base_url 不能为空")
	}
	parsed, err := url.Parse(base + path)
	if err != nil {
		return "", fmt.Errorf("拼接上游地址失败: %w", err)
	}
	if len(query) > 0 {
		q := parsed.Query()
		for k, v := range query {
			if v == nil {
				continue
			}
			q.Set(k, fmt.Sprint(v))
		}
		parsed.RawQuery = q.Encode()
	}
	return parsed.String(), nil
}

// applyUpstreamHeaders 注入静态请求头、内网共享密钥头与身份桥接请求头。
func applyUpstreamHeaders(httpReq *http.Request, cfg APIUpstreamConfig, auth UpstreamAuthContext) {
	for k, v := range cfg.StaticHeaders {
		key := strings.TrimSpace(k)
		if key != "" {
			httpReq.Header.Set(key, v)
		}
	}
	if headerName := strings.TrimSpace(cfg.InternalSecretHeader); headerName != "" {
		if envName := strings.TrimSpace(cfg.InternalSecretEnv); envName != "" {
			if err := validateUpstreamEnvVarName(auth.Upstream, "internal_secret_env", envName); err == nil {
				if secretVal := os.Getenv(envName); secretVal != "" {
					httpReq.Header.Set(headerName, secretVal)
				}
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(cfg.AuthBridgeMode)) {
	case AuthBridgeModeIdentityHeaders:
		if auth.AppID != "" {
			httpReq.Header.Set("X-Tenant-AppID", auth.AppID)
		}
		if auth.UserID > 0 {
			httpReq.Header.Set("X-User-ID", strconv.FormatInt(auth.UserID, 10))
		}
		if auth.OpenID != "" && !strings.HasPrefix(auth.OpenID, "guest_") {
			httpReq.Header.Set("X-User-OpenID", auth.OpenID)
		}
	case AuthBridgeModeBearerPassthrough:
		if strings.HasPrefix(auth.AuthHeader, "Bearer ") {
			httpReq.Header.Set("Authorization", auth.AuthHeader)
		}
	case AuthBridgeModeGTTJWTMint:
		if minted := resolveAndMintGTTJWT(cfg, auth); minted != "" {
			httpReq.Header.Set("Authorization", "Bearer "+minted)
		}
	}
}

// resolveUpstreamJWTSecret 按环境变量优先策略读取签发上游 JWT 所用的密钥（运行时二次校验环境变量白名单）。
func resolveUpstreamJWTSecret(cfg APIUpstreamConfig) string {
	if envName := strings.TrimSpace(cfg.JWTSecretEnv); envName != "" {
		if err := validateUpstreamEnvVarName("runtime", "jwt_secret_env", envName); err == nil {
			if val := os.Getenv(envName); val != "" {
				return val
			}
		}
	}
	return cfg.JWTSecret
}

// MintGTTJWTToken 按歌推推 gtt_bk 标准 HS256 契约签发短期上游 JWT 令牌。
func MintGTTJWTToken(userID, userType, secret string, ttl time.Duration) (string, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return "", errors.New("上游 userId 不能为空")
	}
	if strings.TrimSpace(secret) == "" {
		return "", errors.New("上游 JWT 签发密钥不能为空")
	}
	if strings.TrimSpace(userType) == "" {
		userType = "analysis"
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userId":    uid,
		"user_type": userType,
		"version":   1,
		"loginTime": time.Now().Format("2006-01-02"),
		"exp":       time.Now().Add(ttl).Unix(),
	})
	return token.SignedString([]byte(secret))
}

// resolveAndMintGTTJWT 查找当前用户对应的上游映射并实时签发短期 gtt_bk JWT；未命中或未配置密钥时返回空串。
func resolveAndMintGTTJWT(cfg APIUpstreamConfig, auth UpstreamAuthContext) string {
	secret := resolveUpstreamJWTSecret(cfg)
	if secret == "" || db.DB == nil || strings.TrimSpace(auth.AppID) == "" {
		return ""
	}
	upstreamName := strings.TrimSpace(auth.Upstream)
	if upstreamName == "" {
		upstreamName = "gtt_analytics"
	}
	link, err := ResolveOrClaimUpstreamUserLink(auth.AppID, upstreamName, auth.UserID, auth.OpenID)
	if (err != nil || link == nil || strings.TrimSpace(link.UpstreamUID) == "") && !IsGTTCutoverForceOff() {
		// 新用户首次访问 /mini/u/info 或听歌模块时，通过 S2S /internal/v1/music-users/ensure 自动建档并写入映射
		if strings.TrimSpace(auth.OpenID) != "" && !strings.HasPrefix(strings.TrimSpace(auth.OpenID), "guest_") {
			ensureCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			var u models.User
			_ = db.DB.Select("wechat_unionid, phone_number").Where("app_id = ? AND id = ?", auth.AppID, auth.UserID).First(&u).Error
			ensured, ensureErr := EnsureGTTMusicUserLink(ensureCtx, auth.AppID, upstreamName, auth.UserID, auth.OpenID, u.WechatUnionID, u.PhoneNumber)
			cancel()
			if ensureErr == nil && ensured != nil && strings.TrimSpace(ensured.UpstreamUID) != "" {
				link = ensured
				err = nil
			}
		}
	}
	if err != nil || link == nil || strings.TrimSpace(link.UpstreamUID) == "" {
		return ""
	}
	token, err := MintGTTJWTToken(link.UpstreamUID, link.UpstreamUserType, secret, 5*time.Minute)
	if err != nil {
		return ""
	}
	return token
}

// resolveUpstreamCryptoKey 按环境变量优先策略读取上游加密密钥（运行时二次校验环境变量白名单）。
func resolveUpstreamCryptoKey(cfg APIUpstreamConfig) string {
	if envName := strings.TrimSpace(cfg.CryptoKeyEnv); envName != "" {
		if err := validateUpstreamEnvVarName("runtime", "crypto_key_env", envName); err == nil {
			if val := os.Getenv(envName); val != "" {
				return val
			}
		}
	}
	return cfg.CryptoKey
}

// readLimitedBody 限制上游响应体不超过 4 MB，防止内存放大攻击。
func readLimitedBody(r io.Reader) ([]byte, error) {
	limited := io.LimitReader(r, maxUpstreamResponseBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("读取上游响应失败: %w", err)
	}
	if len(raw) > maxUpstreamResponseBytes {
		return nil, errors.New("上游响应体超过 4 MB 安全限制")
	}
	return raw, nil
}

// decodeJSONOrText 尝试将字节流解析为 JSON 对象/数组，失败时降级返回文本。
func decodeJSONOrText(raw []byte) interface{} {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return map[string]interface{}{}
	}
	var parsed interface{}
	if err := json.Unmarshal(trimmed, &parsed); err == nil {
		return parsed
	}
	return string(trimmed)
}

// mapUpstreamBusinessError 检查上游 JSON 响应中的 code 字段并按 ErrorCodeMap 映射为 DomainError。
func mapUpstreamBusinessError(data interface{}, codeMap map[string]string) error {
	if len(codeMap) == 0 {
		return nil
	}
	obj, ok := data.(map[string]interface{})
	if !ok {
		return nil
	}
	rawCode, exists := obj["code"]
	if !exists || rawCode == nil {
		return nil
	}
	codeStr := normalizeCodeString(rawCode)
	mapped, hit := codeMap[codeStr]
	if !hit || strings.TrimSpace(mapped) == "" {
		return nil
	}
	msg := extractUpstreamErrorMessage(obj)
	return &DomainError{
		Code:    strings.TrimSpace(mapped),
		Message: msg,
	}
}

// normalizeCodeString 将上游数字或字符串错误码统一转换为字符串键。
func normalizeCodeString(v interface{}) string {
	switch val := v.(type) {
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case string:
		return strings.TrimSpace(val)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

// extractUpstreamErrorMessage 从上游响应对象中提取可读错误信息。
func extractUpstreamErrorMessage(obj map[string]interface{}) string {
	for _, key := range []string{"msg", "message", "error"} {
		if text, ok := obj[key].(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return "上游业务请求未通过"
}

// GetTenantThemeTokens 读取指定租户的主题设计令牌配置。
func GetTenantThemeTokens(appID string) (map[string]string, error) {
	if strings.TrimSpace(appID) == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, fmt.Errorf("读取小程序失败: %w", err)
	}
	tokens := map[string]string{}
	if strings.TrimSpace(app.ThemeTokens) != "" {
		_ = json.Unmarshal([]byte(app.ThemeTokens), &tokens)
	}
	return tokens, nil
}

// validateThemeTokenEntry 校验 CSS 主题令牌键值，阻断 CSS 注入字符与危险函数。
func validateThemeTokenEntry(key, val string) error {
	k := strings.TrimSpace(key)
	v := strings.TrimSpace(val)
	if k == "" {
		return errors.New("主题令牌键名不能为空")
	}
	check := func(field, s string) error {
		if strings.ContainsAny(s, ";{}\\\r\n\x00") {
			return fmt.Errorf("主题令牌 %s 包含非法 CSS 注入字符", field)
		}
		lower := strings.ToLower(s)
		if strings.Contains(lower, "url(") || strings.Contains(lower, "expression(") || strings.Contains(lower, "@import") {
			return fmt.Errorf("主题令牌 %s 禁止包含危险 CSS 函数或指令", field)
		}
		return nil
	}
	if err := check("键名 "+k, k); err != nil {
		return err
	}
	return check("值 "+k, v)
}

// SaveTenantThemeTokens 保存指定租户的主题设计令牌配置。
func SaveTenantThemeTokens(appID string, tokens map[string]string) error {
	if strings.TrimSpace(appID) == "" {
		return errors.New("app_id 不能为空")
	}
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	if tokens == nil {
		tokens = map[string]string{}
	}
	for k, v := range tokens {
		if err := validateThemeTokenEntry(k, v); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(tokens)
	if err != nil {
		return fmt.Errorf("序列化主题令牌失败: %w", err)
	}
	return db.DB.Model(&models.MiniApp{}).Where("app_id = ?", appID).Updates(map[string]interface{}{
		"theme_tokens": string(encoded),
	}).Error
}

// GetTenantResponseInterceptors 读取指定租户的全局响应拦截器配置。
func GetTenantResponseInterceptors(appID string) ([]models.ResponseInterceptor, error) {
	if strings.TrimSpace(appID) == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, fmt.Errorf("读取小程序失败: %w", err)
	}
	interceptors := []models.ResponseInterceptor{}
	if strings.TrimSpace(app.ResponseInterceptors) != "" {
		_ = json.Unmarshal([]byte(app.ResponseInterceptors), &interceptors)
	}
	return interceptors, nil
}

// hasDangerousURLScheme 判断字符串是否包含危险协议头（javascript/data/vbscript/file）。
func hasDangerousURLScheme(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return false
	}
	for _, prefix := range []string{"javascript:", "data:", "vbscript:", "file:"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// validateInterceptorAction 递归校验响应拦截器动作安全性，阻断危险协议、未注册动作、裸绝对 URL 与超深递归。
func validateInterceptorAction(act models.BlockAction) error {
	return validateInterceptorActionDepth(act, 0)
}

func validateInterceptorActionDepth(act models.BlockAction, depth int) error {
	if depth > maxActionChainDepth {
		return fmt.Errorf("响应拦截器动作级联链嵌套超过上限 %d", maxActionChainDepth)
	}
	actionType := strings.ToLower(strings.TrimSpace(act.Type))
	if actionType == "" {
		return errors.New("响应拦截器 action.type 不能为空")
	}
	if !IsAllowedActionType(actionType) {
		return fmt.Errorf("响应拦截器动作类型 %q 不在白名单内", actionType)
	}
	if hasDangerousURLScheme(act.Url) {
		return fmt.Errorf("响应拦截器动作包含危险协议 URL: %s", act.Url)
	}
	if trimmedURL := strings.TrimSpace(act.Url); trimmedURL != "" && !isSafeSameOriginRelativeURL(trimmedURL) {
		return fmt.Errorf("响应拦截器动作禁止绝对或非法 URL: %s", act.Url)
	}
	for _, key := range []string{"url", "target_url", "href"} {
		if rawVal, ok := act.Payload[key].(string); ok {
			if hasDangerousURLScheme(rawVal) {
				return fmt.Errorf("响应拦截器动作载荷 %s 包含危险协议", key)
			}
			lowerVal := strings.ToLower(strings.TrimSpace(rawVal))
			if strings.HasPrefix(lowerVal, "http://") || strings.HasPrefix(lowerVal, "https://") || strings.HasPrefix(lowerVal, "//") {
				return fmt.Errorf("响应拦截器动作载荷 %s 禁止使用绝对 URL", key)
			}
		}
	}
	if actionType == "open_webview" {
		if strings.TrimSpace(act.Url) != "" {
			return errors.New("响应拦截器 open_webview 禁止直接使用裸 url，请使用白名单 url_key")
		}
		if rawURL, ok := act.Payload["url"].(string); ok && strings.TrimSpace(rawURL) != "" {
			return errors.New("响应拦截器 open_webview 禁止在 payload 中传入裸 url，请使用白名单 url_key")
		}
		if rawWebURL, ok := act.Payload["web_url"].(string); ok && strings.TrimSpace(rawWebURL) != "" {
			return errors.New("响应拦截器 open_webview 禁止在 payload 中传入裸 web_url，请使用白名单 url_key")
		}
		urlKey, _ := act.Payload["url_key"].(string)
		if strings.TrimSpace(urlKey) == "" {
			return errors.New("响应拦截器 open_webview 必须指定白名单 url_key")
		}
	}
	if act.FallbackAction != nil {
		if err := validateInterceptorActionDepth(*act.FallbackAction, depth+1); err != nil {
			return err
		}
	}
	for _, sub := range act.OnSuccess {
		if err := validateInterceptorActionDepth(sub, depth+1); err != nil {
			return err
		}
	}
	for _, sub := range act.OnError {
		if err := validateInterceptorActionDepth(sub, depth+1); err != nil {
			return err
		}
	}
	for _, sub := range act.OnAccept {
		if err := validateInterceptorActionDepth(sub, depth+1); err != nil {
			return err
		}
	}
	for _, sub := range act.OnReject {
		if err := validateInterceptorActionDepth(sub, depth+1); err != nil {
			return err
		}
	}
	for _, sub := range act.OnComplete {
		if err := validateInterceptorActionDepth(sub, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// SaveTenantResponseInterceptors 保存指定租户的全局响应拦截器配置。
func SaveTenantResponseInterceptors(appID string, interceptors []models.ResponseInterceptor) error {
	if strings.TrimSpace(appID) == "" {
		return errors.New("app_id 不能为空")
	}
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	if interceptors == nil {
		interceptors = []models.ResponseInterceptor{}
	}
	for _, item := range interceptors {
		if strings.TrimSpace(item.ErrorCode) == "" {
			return errors.New("响应拦截器 error_code 不能为空")
		}
		if err := validateInterceptorAction(item.Action); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(interceptors)
	if err != nil {
		return fmt.Errorf("序列化响应拦截器失败: %w", err)
	}
	return db.DB.Model(&models.MiniApp{}).Where("app_id = ?", appID).Updates(map[string]interface{}{
		"response_interceptors": string(encoded),
	}).Error
}
