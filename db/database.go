// Package db database.go
package db

import (
	"fmt"
	"hot_keyword/config"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/23233/ggg/logger"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// DB 全局数据库句柄（PostgreSQL）
var DB *gorm.DB

// InitDB 初始化 PostgreSQL 数据库连接
func InitDB(cfg *config.Config) error {
	var err error
	if cfg.DBDriver != "" && cfg.DBDriver != config.DBDriverPostgres {
		return fmt.Errorf("不支持的数据库驱动类型: %s（系统仅支持 PostgreSQL: %s）", cfg.DBDriver, config.DBDriverPostgres)
	}
	dialector := openPostgres(cfg)

	// TranslateError 开启后，将 PostgreSQL 方言错误翻译为统一 GORM 错误（如 23505 -> gorm.ErrDuplicatedKey）
	DB, err = gorm.Open(dialector, &gorm.Config{TranslateError: true})
	if err != nil {
		log.Fatalf("无法连接到数据库 (driver=%s): %v", cfg.DBDriver, err)
		return err
	}

	// 统一配置连接池，避免默认无上限连接拖垮数据库。
	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接池失败: %w", err)
	}
	sqlDB.SetMaxOpenConns(envInt("DB_MAX_OPEN_CONNS", 30))
	sqlDB.SetMaxIdleConns(envInt("DB_MAX_IDLE_CONNS", 10))
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)

	logger.JM.Infof("%s 连接成功", cfg.DBDriver)
	return nil
}

// envInt 读取正整数环境变量，非法或未配置时返回默认值。
func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// openPostgres 构建 PostgreSQL 方言连接配置，统一使用 UTC 时区并支持 DB_SSLMODE 环境变量
func openPostgres(cfg *config.Config) gorm.Dialector {
	sslMode := strings.TrimSpace(os.Getenv("DB_SSLMODE"))
	if sslMode == "" {
		sslMode = "disable"
	}
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
		quotePGParam(cfg.DBHost),
		quotePGParam(cfg.DBPort),
		quotePGParam(cfg.DBUser),
		quotePGParam(cfg.DBPassword),
		quotePGParam(cfg.DBName),
		quotePGParam(sslMode),
	)
	return postgres.New(postgres.Config{DSN: dsn})
}

// quotePGParam 对 PG 关键字值连接串中的参数做单引号转义，兼容密码中的空格、引号与反斜杠
func quotePGParam(value string) string {
	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `'`, `\'`)
	return "'" + escaped + "'"
}
