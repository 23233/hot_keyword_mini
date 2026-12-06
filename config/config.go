// Package config config.go
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/23233/ggg/logger"
	"github.com/spf13/viper"
)

// 数据库驱动类型取值
const (
	// DBDriverPostgres PostgreSQL 数据库驱动（系统已全面收口至 PostgreSQL）
	DBDriverPostgres = "pg"
)

// Config 定义了应用的配置结构体
type Config struct {
	// 数据库主机地址
	DBHost string `yaml:"db_host" mapstructure:"db_host"`
	// 数据库端口
	DBPort string `yaml:"db_port" mapstructure:"db_port"`
	// 数据库用户名
	DBUser string `yaml:"db_user" mapstructure:"db_user"`
	// 数据库密码 (支持 DB_PASSWORD 环境变量覆盖)
	DBPassword string `yaml:"db_password" mapstructure:"db_password"`
	// 数据库名称
	DBName string `yaml:"db_name" mapstructure:"db_name"`
	// 数据库驱动类型 (仅支持 pg，默认 pg，支持 DB_DRIVER 环境变量覆盖)
	DBDriver string `yaml:"db_driver" mapstructure:"db_driver"`

	// Redis 主机地址
	RedisHost string `yaml:"redis_host" mapstructure:"redis_host"`
	// Redis 端口
	RedisPort string `yaml:"redis_port" mapstructure:"redis_port"`
	// Redis 访问密码 (支持 REDIS_PASSWORD 环境变量覆盖)
	RedisPassword string `yaml:"redis_password" mapstructure:"redis_password"`
	// Redis 数据库序号
	RedisDB int `yaml:"redis_db" mapstructure:"redis_db"`
	// 是否开启 Redis
	RedisEnable bool `yaml:"redis_enable" mapstructure:"redis_enable"`

	// 应用运行环境 (development / staging / production，默认 development)
	AppEnv string `yaml:"app_env" mapstructure:"app_env"`
	// 服务对外访问的公共根地址；生产环境必须配置 HTTPS 地址
	PublicBaseURL string `yaml:"public_base_url" mapstructure:"public_base_url"`

	// Google 客户端配置 (可选)
	GoogleClientID     string `yaml:"google_client_id" mapstructure:"google_client_id"`
	GoogleClientSecret string `yaml:"google_client_secret" mapstructure:"google_client_secret"`
	GoogleRedirectURL  string `yaml:"google_redirect_url" mapstructure:"google_redirect_url"`

	// 腾讯云 COS SecretId，生产环境建议通过 COS_SECRET_ID 注入
	CosSecretId string `yaml:"cos_secret_id" mapstructure:"cos_secret_id"`
	// 腾讯云 COS SecretKey，生产环境建议通过 COS_SECRET_KEY 注入
	CosSecretKey string `yaml:"cos_secret_key" mapstructure:"cos_secret_key"`
	// 腾讯云 COS 存储桶地址
	CosBucketUrl string `yaml:"cos_bucket_url" mapstructure:"cos_bucket_url"`
	// 默认 CDN 地址；小程序未单独配置时使用
	CosCdnUrl string `yaml:"cos_cdn_url" mapstructure:"cos_cdn_url"`

	// GTT 纯数据引擎 S2S 基础地址（可选，未设时回退租户 api_upstreams["gtt_analytics"].base_url）
	GTTInternalBaseURL string `yaml:"gtt_internal_base_url" mapstructure:"gtt_internal_base_url"`
	// GTT 纯数据引擎 S2S 共享访问令牌（X-Internal-Token，建议通过环境变量 GTT_INTERNAL_TOKEN 注入）
	GTTInternalToken string `yaml:"gtt_internal_token" mapstructure:"gtt_internal_token"`
	// GTT 纯数据引擎 S2S 可选 HMAC-SHA256 签名密钥（GTT_INTERNAL_HMAC_SECRET）
	GTTInternalHMACSecret string `yaml:"gtt_internal_hmac_secret" mapstructure:"gtt_internal_hmac_secret"`
	// GTT 出站 Webhook 验签密钥（GTT_WEBHOOK_SECRET）
	GTTWebhookSecret string `yaml:"gtt_webhook_secret" mapstructure:"gtt_webhook_secret"`
	// GTT 出站 Webhook 内网回调地址覆盖（GTT_WEBHOOK_CALLBACK_URL，可选；留空时由 gtt_bk 使用其内网默认 internal_api.webhook_url，严禁隐式回退公网 PUBLIC_BASE_URL）
	GTTWebhookCallbackURL string `yaml:"gtt_webhook_callback_url" mapstructure:"gtt_webhook_callback_url"`
	// 歌手盾 Cookie AES-256-GCM 加密密钥（GTT_COOKIE_ENC_KEY，支持 32B 原文 / 64 位 Hex / Base64）
	GTTCookieEncKey string `yaml:"gtt_cookie_enc_key" mapstructure:"gtt_cookie_enc_key"`
}

func (c *Config) GetDefaultLang() string {
	return "zh-CN"
}

// IsProduction 判断当前是否为生产发布环境
func (c *Config) IsProduction() bool {
	if c == nil {
		return false
	}
	env := c.AppEnv
	return env == "production" || env == "prod" || env == "release"
}

// PaymentNotifyURL 根据当前公共域名和小程序 AppID 生成微信支付回调地址。
func (c *Config) PaymentNotifyURL(appID string) (string, error) {
	if c == nil || strings.TrimSpace(appID) == "" {
		return "", errors.New("支付回调地址参数不完整")
	}
	base := strings.TrimRight(strings.TrimSpace(c.PublicBaseURL), "/")
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("公共服务地址必须是 HTTPS 且不能包含查询参数")
	}
	return fmt.Sprintf("%s/api/v1/payment/notify/%s", base, url.PathEscape(appID)), nil
}

// ValidateCOS 检查 COS 上传必需配置及默认 CDN 地址格式。
func (c *Config) ValidateCOS() error {
	if c == nil || strings.TrimSpace(c.CosSecretId) == "" || strings.TrimSpace(c.CosSecretKey) == "" || strings.TrimSpace(c.CosBucketUrl) == "" {
		return errors.New("COS_SECRET_ID、COS_SECRET_KEY 与 COS_BUCKET_URL 必须完整配置")
	}
	if isWeakOrPlaceholderCredential(c.CosSecretId) || isWeakOrPlaceholderCredential(c.CosSecretKey) {
		return errors.New("COS_SECRET_ID 与 COS_SECRET_KEY 禁止使用占位或弱凭据")
	}
	for name, value := range map[string]string{
		"COS_BUCKET_URL": c.CosBucketUrl,
		"COS_CDN_URL":    c.CosCdnUrl,
	} {
		if strings.TrimSpace(value) == "" {
			continue
		}
		parsed, err := url.Parse(strings.TrimSpace(value))
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("%s 必须是无查询参数的 HTTPS 根地址", name)
		}
	}
	return nil
}

var Cfg *Config

// isWeakOrPlaceholderCredential 检查给定的凭据是否为空、弱密码或占位符
func isWeakOrPlaceholderCredential(val string) bool {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return true
	}
	upper := strings.ToUpper(trimmed)
	if strings.HasPrefix(upper, "CHANGEME") || strings.HasPrefix(upper, "YOUR_SECURE") ||
		strings.Contains(upper, "CHANGEME") || strings.Contains(upper, "REPLACE_IN_PRODUCTION") ||
		upper == "ROOT" || upper == "ADMIN" || upper == "123456" || upper == "PASSWORD" {
		return true
	}
	return false
}

// CheckSecurityCredentials 检查关键凭据安全性，生产环境缺失或使用弱凭据则强制阻断启动
func CheckSecurityCredentials() error {
	if Cfg == nil {
		return nil
	}
	if Cfg.IsProduction() {
		if _, err := Cfg.PaymentNotifyURL("wx2e8feeb13a20fb1b"); err != nil {
			return fmt.Errorf("【生产环境致命配置错误】PUBLIC_BASE_URL 必须配置当前线上 HTTPS 域名: %w", err)
		}
		jwtSecret := os.Getenv("JWT_SECRET")
		if isWeakOrPlaceholderCredential(jwtSecret) || len(jwtSecret) < 16 {
			return errors.New("【生产环境致命安全错误】环境变量 JWT_SECRET 必须配置且长度不少于16位，禁止使用 CHANGEME 或默认弱密钥")
		}

		adminJwtSecret := os.Getenv("ADMIN_JWT_SECRET")
		if isWeakOrPlaceholderCredential(adminJwtSecret) || len(adminJwtSecret) < 16 {
			return errors.New("【生产环境致命安全错误】环境变量 ADMIN_JWT_SECRET 必须配置且长度不少于16位，禁止使用 CHANGEME 或默认弱密钥")
		}

		mcpAuthKey := os.Getenv("MCP_AUTH_KEY")
		if isWeakOrPlaceholderCredential(mcpAuthKey) || len(mcpAuthKey) < 16 {
			return errors.New("【生产环境致命安全错误】环境变量 MCP_AUTH_KEY 必须配置且长度不少于16位，禁止使用 CHANGEME 或默认弱密钥")
		}

		// CSRF 密钥必须跨重启与多副本一致，否则后台表单校验会随机失败。
		csrfSecret := os.Getenv("CSRF_SECRET")
		if isWeakOrPlaceholderCredential(csrfSecret) || len(csrfSecret) < 16 {
			return errors.New("【生产环境致命安全错误】环境变量 CSRF_SECRET 必须配置且长度不少于16位，禁止使用 CHANGEME 或默认弱密钥")
		}

		// 生产环境强制校验数据库密码
		if isWeakOrPlaceholderCredential(Cfg.DBPassword) {
			return errors.New("【生产环境致命安全错误】数据库密码 DB_PASSWORD 必须配置真实生产密码，禁止使用 CHANGEME 或占位默认值")
		}

		// 生产环境若开启 Redis，强制校验 Redis 密码
		if Cfg.RedisEnable && isWeakOrPlaceholderCredential(Cfg.RedisPassword) {
			return errors.New("【生产环境致命安全错误】Redis 密码 REDIS_PASSWORD 必须配置真实生产密码，禁止使用 CHANGEME 或占位默认值")
		}
		if err := Cfg.ValidateCOS(); err != nil {
			return fmt.Errorf("【生产环境致命配置错误】COS 图片存储配置无效: %w", err)
		}
	}
	return nil
}

// LoadConfig 从指定路径的 YAML 文件加载配置，优先采用系统环境变量
func LoadConfig() error {
	Cfg = new(Config)

	viper.AutomaticEnv()
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	if err := viper.ReadInConfig(); err != nil {
		logger.JM.Infof("无法读取配置文件: %v\n", err)
	}

	_ = viper.Unmarshal(Cfg)

	// 环境变量优先级覆盖环境与敏感凭据
	if envAppEnv := os.Getenv("APP_ENV"); envAppEnv != "" {
		Cfg.AppEnv = envAppEnv
	} else if env := os.Getenv("ENV"); env != "" {
		Cfg.AppEnv = env
	}
	if Cfg.AppEnv == "" {
		Cfg.AppEnv = "development"
	}

	if envDBHost := os.Getenv("DB_HOST"); envDBHost != "" {
		Cfg.DBHost = envDBHost
	}
	if envDBPort := os.Getenv("DB_PORT"); envDBPort != "" {
		Cfg.DBPort = envDBPort
	}
	if envDBUser := os.Getenv("DB_USER"); envDBUser != "" {
		Cfg.DBUser = envDBUser
	}
	if envDBPass := os.Getenv("DB_PASSWORD"); envDBPass != "" {
		Cfg.DBPassword = envDBPass
	}
	if envDBName := os.Getenv("DB_NAME"); envDBName != "" {
		Cfg.DBName = envDBName
	}
	if envDBDriver := os.Getenv("DB_DRIVER"); envDBDriver != "" {
		Cfg.DBDriver = envDBDriver
	}
	// 数据库驱动归一化：默认且仅允许 pg，已全面迁移至 PostgreSQL
	Cfg.DBDriver = strings.ToLower(strings.TrimSpace(Cfg.DBDriver))
	if Cfg.DBDriver == "" {
		Cfg.DBDriver = DBDriverPostgres
	}
	if Cfg.DBDriver == "mysql" {
		return errors.New("系统已全面迁移至 PostgreSQL，不再支持 mysql 驱动，请将 db_driver / DB_DRIVER 配置为 pg 并配置 PostgreSQL 连接参数")
	}
	if Cfg.DBDriver != DBDriverPostgres {
		return fmt.Errorf("数据库驱动 db_driver 仅支持 %s（PostgreSQL），当前值: %s", DBDriverPostgres, Cfg.DBDriver)
	}
	if envPublicBaseURL := os.Getenv("PUBLIC_BASE_URL"); envPublicBaseURL != "" {
		Cfg.PublicBaseURL = envPublicBaseURL
	}
	if envRedisHost := os.Getenv("REDIS_HOST"); envRedisHost != "" {
		Cfg.RedisHost = envRedisHost
	}
	if envRedisPort := os.Getenv("REDIS_PORT"); envRedisPort != "" {
		Cfg.RedisPort = envRedisPort
	}
	if envRedisPass := os.Getenv("REDIS_PASSWORD"); envRedisPass != "" {
		Cfg.RedisPassword = envRedisPass
	}
	if envCosSecretID := os.Getenv("COS_SECRET_ID"); envCosSecretID != "" {
		Cfg.CosSecretId = envCosSecretID
	}
	if envCosSecretKey := os.Getenv("COS_SECRET_KEY"); envCosSecretKey != "" {
		Cfg.CosSecretKey = envCosSecretKey
	}
	if envCosBucketURL := os.Getenv("COS_BUCKET_URL"); envCosBucketURL != "" {
		Cfg.CosBucketUrl = envCosBucketURL
	}
	if envCosCDNURL := os.Getenv("COS_CDN_URL"); envCosCDNURL != "" {
		Cfg.CosCdnUrl = envCosCDNURL
	}
	if envGTTBaseURL := os.Getenv("GTT_INTERNAL_BASE_URL"); envGTTBaseURL != "" {
		Cfg.GTTInternalBaseURL = envGTTBaseURL
	}
	if envGTTToken := os.Getenv("GTT_INTERNAL_TOKEN"); envGTTToken != "" {
		Cfg.GTTInternalToken = envGTTToken
	}
	if envGTTHMAC := os.Getenv("GTT_INTERNAL_HMAC_SECRET"); envGTTHMAC != "" {
		Cfg.GTTInternalHMACSecret = envGTTHMAC
	}
	if envGTTWebhookSecret := os.Getenv("GTT_WEBHOOK_SECRET"); envGTTWebhookSecret != "" {
		Cfg.GTTWebhookSecret = envGTTWebhookSecret
	}
	if envGTTWebhookCallbackURL := os.Getenv("GTT_WEBHOOK_CALLBACK_URL"); envGTTWebhookCallbackURL != "" {
		Cfg.GTTWebhookCallbackURL = envGTTWebhookCallbackURL
	}
	if envGTTCookieKey := os.Getenv("GTT_COOKIE_ENC_KEY"); envGTTCookieKey != "" {
		Cfg.GTTCookieEncKey = envGTTCookieKey
	}

	// 生产环境凭据合规门禁检查
	if err := CheckSecurityCredentials(); err != nil {
		logger.JM.Errorf("%s", err.Error())
		return err
	}

	return nil
}
