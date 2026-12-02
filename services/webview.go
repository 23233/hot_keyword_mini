// Package services webview.go
package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"gorm.io/gorm/clause"
	"hot_keyword/db"
	"hot_keyword/models"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const webViewTicketTTL = 2 * time.Minute

var webViewQueryKeyPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,31}$`)

// webViewForbiddenQuerySubstrings 禁止透传到 WebView URL 的敏感参数关键字。
var webViewForbiddenQuerySubstrings = []string{
	"token", "secret", "authorization", "cookie", "password", "passwd", "pwd",
	"session", "ticket", "credential", "apikey", "api_key", "private", "signature",
}

// IsSafeWebViewQueryKey 校验 WebView 透传查询参数键名是否合法且非敏感。
func IsSafeWebViewQueryKey(key string) bool {
	trimmed := strings.TrimSpace(key)
	if !webViewQueryKeyPattern.MatchString(trimmed) {
		return false
	}
	lower := strings.ToLower(trimmed)
	if lower == "url_key" || lower == "app_id" || lower == "url" || lower == "sign" || lower == "key" {
		return false
	}
	for _, forbidden := range webViewForbiddenQuerySubstrings {
		if strings.Contains(lower, forbidden) {
			return false
		}
	}
	return true
}

// AppendSafeWebViewQuery 在已登记的 WebView 基础地址上安全附加经白名单过滤的非敏感透传参数。
func AppendSafeWebViewQuery(baseURL string, params map[string]string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("WebView 地址必须是有效的 HTTP(S) 地址")
	}
	if len(params) == 0 {
		return parsed.String(), nil
	}
	q := parsed.Query()
	for rawKey, rawVal := range params {
		if !IsSafeWebViewQueryKey(rawKey) {
			continue
		}
		val := strings.TrimSpace(rawVal)
		if val == "" || len(val) > 256 || strings.ContainsAny(val, "\r\n\x00") {
			continue
		}
		q.Set(strings.TrimSpace(rawKey), val)
	}
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

// WebViewTicketService 为登录用户创建和消费一次性 WebView 票据。
type WebViewTicketService struct{}

// NewWebViewTicketService 创建 WebView 票据服务。
func NewWebViewTicketService() *WebViewTicketService { return &WebViewTicketService{} }

// CreateTicket 创建短期一次性票据并返回附带 ticket 参数的目标地址。
func (s *WebViewTicketService) CreateTicket(appID string, userID int64, targetURL string) (string, error) {
	if appID == "" || userID <= 0 {
		return "", errors.New("小程序租户和登录用户不能为空")
	}
	parsed, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("WebView 地址必须是有效的 HTTP(S) 地址")
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("生成 WebView 票据失败: %w", err)
	}
	token := hex.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	ticket := &models.WebViewTicket{
		TokenHash: hex.EncodeToString(hash[:]),
		AppID:     appID,
		UserID:    userID,
		TargetURL: targetURL,
		ExpiresAt: time.Now().Add(webViewTicketTTL),
		CreatedAt: time.Now(),
	}
	if db.DB == nil {
		return "", errors.New("数据库未连接，无法创建 WebView 票据")
	}
	if err := db.DB.Create(ticket).Error; err != nil {
		return "", fmt.Errorf("保存 WebView 票据失败: %w", err)
	}
	q := parsed.Query()
	q.Set("webview_ticket", token)
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

// ConsumeTicket 原子消费票据并返回关联用户和目标地址。
func (s *WebViewTicketService) ConsumeTicket(token string) (*models.WebViewTicket, error) {
	if strings.TrimSpace(token) == "" || db.DB == nil {
		return nil, errors.New("WebView 票据无效")
	}
	hash := sha256.Sum256([]byte(token))
	hashText := hex.EncodeToString(hash[:])
	now := time.Now()
	var ticket models.WebViewTicket
	tx := db.DB.Begin()
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ? AND used_at IS NULL AND expires_at > ?", hashText, now).First(&ticket).Error; err != nil {
		tx.Rollback()
		return nil, errors.New("WebView 票据不存在、已使用或已过期")
	}
	if err := tx.Model(&ticket).Updates(map[string]interface{}{"used_at": now}).Error; err != nil {
		tx.Rollback()
		return nil, errors.New("WebView 票据消费失败")
	}
	if err := tx.Commit().Error; err != nil {
		return nil, errors.New("WebView 票据提交失败")
	}
	return &ticket, nil
}
