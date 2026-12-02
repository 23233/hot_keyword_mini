// Package db acceptance.go
package db

import (
	"errors"
	"fmt"
	"hot_keyword/config"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// AcceptanceDialect 返回集成验收测试要求的目标数据库方言（仅支持 pg）；未要求执行验收时返回空串。
func AcceptanceDialect() (string, error) {
	dialect := strings.ToLower(strings.TrimSpace(os.Getenv("ACCEPTANCE_DB")))
	if dialect == "" {
		return "", nil
	}
	if dialect != config.DBDriverPostgres {
		return "", fmt.Errorf("验收环境变量 ACCEPTANCE_DB 仅支持 %s（PostgreSQL），当前值: %s", config.DBDriverPostgres, dialect)
	}
	return dialect, nil
}

// AcceptanceTestConfig 从指定 YAML 配置文件读取数据库连接参数，并应用标准 DB_* 环境变量覆盖，
// 供集成验收测试在不修改配置文件的情况下切换目标数据库实例。非 development 配置拒绝执行验收。
func AcceptanceTestConfig(configFile string) (*config.Config, error) {
	v := viper.New()
	v.SetConfigFile(configFile)
	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}
	if strings.ToLower(strings.TrimSpace(v.GetString("app_env"))) != "development" {
		return nil, errors.New("仅允许开发配置执行数据库验收")
	}
	cfg := &config.Config{
		DBHost:     v.GetString("db_host"),
		DBPort:     v.GetString("db_port"),
		DBUser:     v.GetString("db_user"),
		DBPassword: v.GetString("db_password"),
		DBName:     v.GetString("db_name"),
	}
	for _, item := range []struct {
		name string
		dst  *string
	}{
		{"DB_HOST", &cfg.DBHost},
		{"DB_PORT", &cfg.DBPort},
		{"DB_USER", &cfg.DBUser},
		{"DB_PASSWORD", &cfg.DBPassword},
	} {
		if value := os.Getenv(item.name); value != "" {
			*item.dst = value
		}
	}
	return cfg, nil
}

// OpenAcceptanceTestDB 集成验收测试专用支撑：按方言在真实数据库实例上创建随机命名的临时库，
// 返回临时库的 GORM 连接与清理函数 (删除临时库)，调用方必须 defer 清理。业务代码禁止调用。
func OpenAcceptanceTestDB(cfg *config.Config, dialect string) (*gorm.DB, func(), error) {
	// 与生产连接一致的 TranslateError 保证验收能覆盖 gorm.ErrDuplicatedKey 等统一错误判断
	silentConfig := func() *gorm.Config {
		return &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), TranslateError: true}
	}
	name := fmt.Sprintf("hk_acceptance_%d", time.Now().UnixNano())
	switch dialect {
	case config.DBDriverPostgres:
		credentials := fmt.Sprintf("host=%s port=%s user=%s password=%s", quotePGParam(cfg.DBHost), quotePGParam(cfg.DBPort), quotePGParam(cfg.DBUser), quotePGParam(cfg.DBPassword))
		admin, err := gorm.Open(postgres.Open(credentials+" dbname=postgres sslmode=disable TimeZone=UTC"), silentConfig())
		if err != nil {
			return nil, nil, fmt.Errorf("连接验收 PostgreSQL 实例失败: %w", err)
		}
		// 临时库名为小写字母数字下划线，无需引号即可合法建库
		if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
			return nil, nil, fmt.Errorf("创建 PostgreSQL 临时验收库失败: %w", err)
		}
		testDB, err := gorm.Open(postgres.Open(credentials+" dbname="+quotePGParam(name)+" sslmode=disable TimeZone=UTC"), silentConfig())
		if err != nil {
			_ = admin.Exec("DROP DATABASE " + name)
			return nil, nil, fmt.Errorf("连接 PostgreSQL 临时验收库失败: %w", err)
		}
		return testDB, func() { _ = admin.Exec("DROP DATABASE " + name) }, nil
	default:
		return nil, nil, fmt.Errorf("不支持的验收数据库方言: %s（仅支持 %s）", dialect, config.DBDriverPostgres)
	}
}
