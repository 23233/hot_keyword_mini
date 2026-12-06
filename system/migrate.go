// Package system migrate.go
package system

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"hot_keyword/services"
	"log"
	"os"
	"strings"
	"time"

	"github.com/23233/ggg/ut"
	"gorm.io/gorm"
)

// compositeUniquePreflight 组合唯一索引迁移预检项
type compositeUniquePreflight struct {
	// 参与组合唯一约束的列 (顺序与模型 uniqueIndex 标签一致)
	columns []string
	// 数据库物理表名
	table string
	// 业务含义说明，用于输出可读的错误信息
	label string
}

// preflightCompositeUniqueConflicts 在 AutoMigrate 之前预检组合唯一索引迁移的脏数据。
// 返回聚合后的明确错误 (指出具体表、列和行数)，避免启动时只暴露晦涩的 MySQL 建索引错误。
// 空库 (表尚不存在) 直接跳过，不影响全新环境首次启动。
func preflightCompositeUniqueConflicts() error {
	if db.DB == nil {
		return nil
	}
	checks := []compositeUniquePreflight{
		{columns: []string{"app_id", "slug"}, table: "articles", label: "文章 slug"},
		{columns: []string{"app_id", "slug"}, table: "article_categories", label: "栏目 slug"},
		{columns: []string{"app_id", "level"}, table: "membership_levels", label: "会员等级"},
		{columns: []string{"app_id", "sku"}, table: "membership_levels", label: "会员 SKU"},
	}

	var problems []string
	for _, check := range checks {
		// 全新环境表尚不存在，无需预检
		if !db.DB.Migrator().HasTable(check.table) {
			continue
		}

		// 1. app_id 为空的遗留行：组合唯一索引 (app_id, ...) 建立时必然冲突
		// 表名均为小写标识符，裸写不加引号以保证 MySQL 与 PostgreSQL 双方言兼容
		var emptyCount int64
		if err := db.DB.Raw(
			"SELECT COUNT(*) FROM " + check.table + " WHERE app_id = '' OR app_id IS NULL",
		).Scan(&emptyCount).Error; err != nil {
			return fmt.Errorf("组合唯一索引预检失败: 表 %s 查询 app_id 空值异常: %w", check.table, err)
		}
		if emptyCount > 0 {
			problems = append(problems, fmt.Sprintf("表 %s 有 %d 行 app_id 为空的数据 (%s)，请先回填真实租户 AppID 或归档删除", check.table, emptyCount, check.label))
		}

		// 2. 同一租户内组合列重复的行
		var dupCount int64
		if err := db.DB.Raw(
			"SELECT COUNT(*) FROM (SELECT " + strings.Join(check.columns, ", ") +
				" FROM " + check.table + " GROUP BY " + strings.Join(check.columns, ", ") +
				" HAVING COUNT(*) > 1) AS dup_probe",
		).Scan(&dupCount).Error; err != nil {
			return fmt.Errorf("组合唯一索引预检失败: 表 %s 查询重复数据异常: %w", check.table, err)
		}
		if dupCount > 0 {
			problems = append(problems, fmt.Sprintf("表 %s 存在 %d 组同租户重复的 %s 数据，请先去重后再执行迁移", check.table, dupCount, check.label))
		}
	}

	if len(problems) > 0 {
		return fmt.Errorf("组合唯一索引预检发现冲突数据，已阻止迁移以保护存量库: %s", strings.Join(problems, "；"))
	}
	return nil
}

// jsonbColumnSpec 定义需要从历史 text/varchar 平滑升级为 PostgreSQL 原生 jsonb 的列规范。
type jsonbColumnSpec struct {
	// 数据库物理表名
	table string
	// 数据库物理列名
	column string
	// 空值或空白串时的默认合法 JSON 字面量（"{}" 或 "[]"）
	defaultJSON string
}

// jsonbGINIndexSpec 定义 PostgreSQL 原生 JSONB GIN 索引规范。
type jsonbGINIndexSpec struct {
	// 索引名称
	name string
	// 物理表名
	table string
	// 物理列名
	column string
}

// legacyJSONBColumns 返回全量需要确保为 jsonb 类型的业务列清单。
func legacyJSONBColumns() []jsonbColumnSpec {
	return []jsonbColumnSpec{
		{table: "mini_apps", column: "capability_matrix", defaultJSON: "{}"},
		{table: "mini_apps", column: "webview_registry", defaultJSON: "[]"},
		{table: "mini_apps", column: "api_upstreams", defaultJSON: "{}"},
		{table: "mini_apps", column: "theme_tokens", defaultJSON: "{}"},
		{table: "mini_apps", column: "response_interceptors", defaultJSON: "[]"},
		{table: "dynamic_pages", column: "share_config", defaultJSON: "{}"},
		{table: "dynamic_pages", column: "layout_config", defaultJSON: "{}"},
		{table: "dynamic_pages", column: "blocks", defaultJSON: "[]"},
		{table: "dynamic_pages", column: "data_sources", defaultJSON: "[]"},
		{table: "dynamic_page_drafts", column: "share_config", defaultJSON: "{}"},
		{table: "dynamic_page_drafts", column: "layout_config", defaultJSON: "{}"},
		{table: "dynamic_page_drafts", column: "blocks", defaultJSON: "[]"},
		{table: "dynamic_page_drafts", column: "data_sources", defaultJSON: "[]"},
		{table: "dynamic_page_revisions", column: "blocks", defaultJSON: "[]"},
		{table: "dynamic_page_revisions", column: "share_config", defaultJSON: "{}"},
		{table: "dynamic_page_revisions", column: "layout_config", defaultJSON: "{}"},
		{table: "dynamic_page_revisions", column: "data_sources", defaultJSON: "[]"},
		{table: "dynamic_page_templates", column: "blocks", defaultJSON: "[]"},
		{table: "dynamic_page_templates", column: "share_config", defaultJSON: "{}"},
		{table: "dynamic_page_templates", column: "layout_config", defaultJSON: "{}"},
		{table: "dynamic_page_templates", column: "data_sources", defaultJSON: "[]"},
		{table: "domain_records", column: "data", defaultJSON: "{}"},
		{table: "payment_orders", column: "items", defaultJSON: "[]"},
		{table: "capability_change_logs", column: "config_snapshot", defaultJSON: "{}"},
		{table: "platform_operations", column: "payload", defaultJSON: "{}"},
		{table: "platform_operations", column: "result", defaultJSON: "{}"},
	}
}

// jsonbGINIndexes 返回需要自动创建的 JSONB GIN (jsonb_path_ops) 索引清单。
func jsonbGINIndexes() []jsonbGINIndexSpec {
	return []jsonbGINIndexSpec{
		{name: "idx_dynamic_pages_blocks_gin", table: "dynamic_pages", column: "blocks"},
		{name: "idx_dynamic_pages_datasources_gin", table: "dynamic_pages", column: "data_sources"},
		{name: "idx_domain_records_data_gin", table: "domain_records", column: "data"},
		{name: "idx_mini_apps_upstreams_gin", table: "mini_apps", column: "api_upstreams"},
	}
}

// buildAlterColumnToJSONBSQL 构造将历史 text/varchar 列安全转换为 PostgreSQL jsonb 并设置默认值的 DDL 语句。
func buildAlterColumnToJSONBSQL(table, column, defaultJSON string) string {
	return fmt.Sprintf(
		"ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT, ALTER COLUMN %s TYPE jsonb USING (CASE WHEN %s IS NULL OR btrim(%s::text) = '' THEN '%s'::jsonb ELSE %s::jsonb END), ALTER COLUMN %s SET DEFAULT '%s'::jsonb",
		table, column, column, column, column, defaultJSON, column, column, defaultJSON,
	)
}

// buildCreateGINIndexSQL 构造幂等的 PostgreSQL JSONB GIN (jsonb_path_ops) 建索引语句。
func buildCreateGINIndexSQL(indexName, table, column string) string {
	return fmt.Sprintf(
		"CREATE INDEX IF NOT EXISTS %s ON %s USING GIN (%s jsonb_path_ops)",
		indexName, table, column,
	)
}

// upgradeLegacyTextColumnsToJSONB 在 AutoMigrate 前检查存量 PostgreSQL 库，
// 将仍为 text / character varying 的 JSON 列平滑升级为原生 jsonb 类型。
func upgradeLegacyTextColumnsToJSONB() error {
	if db.DB == nil {
		return nil
	}
	for _, spec := range legacyJSONBColumns() {
		var dataType string
		err := db.DB.Raw(
			"SELECT data_type FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?",
			spec.table, spec.column,
		).Scan(&dataType).Error
		if err != nil {
			return fmt.Errorf("查询列类型失败 (%s.%s): %w", spec.table, spec.column, err)
		}
		normalizedType := strings.ToLower(strings.TrimSpace(dataType))
		if normalizedType != "text" && normalizedType != "character varying" {
			continue
		}
		ddl := buildAlterColumnToJSONBSQL(spec.table, spec.column, spec.defaultJSON)
		if err := db.DB.Exec(ddl).Error; err != nil {
			return fmt.Errorf("升级列 %s.%s 为 jsonb 失败: %w", spec.table, spec.column, err)
		}
	}
	return nil
}

// ensureGTTPartialUniqueIndexes 幂等创建 GTT 切流业务所需的部分唯一索引（例如非空 delivery_key 并发防重发）。
func ensureGTTPartialUniqueIndexes() error {
	if db.DB == nil {
		return nil
	}
	if db.DB.Migrator().HasTable(&models.GTTSubscriptionAuth{}) {
		ddl := `CREATE UNIQUE INDEX IF NOT EXISTS ux_gtt_sub_auth_delivery ON gtt_subscription_auths (app_id, user_id, template_id, delivery_key) WHERE delivery_key <> ''`
		if err := db.DB.Exec(ddl).Error; err != nil {
			return fmt.Errorf("创建订阅消息幂等唯一索引 ux_gtt_sub_auth_delivery 失败: %w", err)
		}
	}
	return nil
}

// ensureJSONBGINIndexes 在 AutoMigrate 后幂等创建高频 JSONB 列的 GIN (jsonb_path_ops) 索引。
func ensureJSONBGINIndexes() error {
	if db.DB == nil {
		return nil
	}
	for _, spec := range jsonbGINIndexes() {
		if !db.DB.Migrator().HasTable(spec.table) {
			continue
		}
		ddl := buildCreateGINIndexSQL(spec.name, spec.table, spec.column)
		if err := db.DB.Exec(ddl).Error; err != nil {
			return fmt.Errorf("创建 JSONB GIN 索引 %s 失败: %w", spec.name, err)
		}
	}
	return nil
}

// Migrate 数据库迁移
func Migrate() error {
	// 迁移前置预检：带冲突数据建组合唯一索引必然失败，提前给出可操作的修复指引
	if err := preflightCompositeUniqueConflicts(); err != nil {
		return err
	}

	// 存量 PostgreSQL 库平滑升级：将历史 text/varchar JSON 列转换为原生 jsonb
	if err := upgradeLegacyTextColumnsToJSONB(); err != nil {
		return err
	}

	migrateList := []any{
		&models.User{},
		&models.Drama{},
		&models.DramaEpisode{},
		&models.PageConfig{},
		&models.MiniApp{},
		&models.DynamicPage{},
		&models.DynamicPageDraft{},
		&models.DynamicPageRevision{},
		&models.DynamicPageTemplate{},
		&models.CapabilityChangeLog{},
		&models.UserSession{},
		&models.GameRedeemPackage{},
		&models.GameRedeemRecord{},
		&models.AdminUser{},
		&models.MCPAccessToken{},
		&models.WebViewTicket{},
		&models.Product{},
		&models.PaymentOrder{},
		&models.PlatformOperation{},
		&models.DomainRecord{},
		&models.ChatMessage{},
		&models.WalletEntry{},
		&models.WalletAccount{},
		&models.ArticleCategory{},
		&models.Article{},
		&models.ArticlePurchase{},
		&models.MembershipLevel{},
		&models.UserMembership{},
		&models.MembershipGrant{},
		&models.ArticleComment{},
		&models.ContentAuditRecord{},
		&models.UpstreamUserLink{},
		&models.GTTWebhookEvent{},
		&models.GTTUserVIP{},
		&models.GTTUserAccessGrant{},
		&models.GTTDailyLimitCounter{},
		&models.GTTKFConfig{},
		&models.GTTPromotionConfig{},
		&models.GTTPlaylistContactTicket{},
		&models.GTTFavorite{},
		&models.GTTSubscriptionConfig{},
		&models.GTTSubscriptionAuth{},
		&models.GTTSubscriptionSendLog{},
		&models.GTTCustomPlaylistRank{},
		&models.GTTQuotaAccount{},
		&models.GTTQuotaLedger{},
		&models.GTTAsyncJob{},
		&models.GTTArtistShieldTarget{},
	}

	err := db.DB.AutoMigrate(migrateList...)
	if err != nil {
		log.Fatalf("无法自动迁移数据库: %v", err)
		return err
	}
	// 联合索引建立成功后移除旧的全局唯一索引，允许不同租户复用等级和 SKU。
	for _, item := range []struct {
		model any
		name  string
	}{
		{&models.MembershipLevel{}, "idx_membership_app_level"},
		{&models.MembershipLevel{}, "idx_membership_app_sku"},
		{&models.ArticleCategory{}, "idx_article_category_app_slug"},
		{&models.Article{}, "idx_article_app_slug"},
	} {
		if db.DB.Migrator().HasIndex(item.model, item.name) {
			if err := db.DB.Migrator().DropIndex(item.model, item.name); err != nil {
				return err
			}
		}
	}

	// 自动创建 PostgreSQL JSONB 高频查询列 GIN (jsonb_path_ops) 索引
	if err := ensureJSONBGINIndexes(); err != nil {
		return err
	}

	// 自动创建 GTT 切流业务所需部分唯一索引（如订阅消息 delivery_key 并发防重发）
	if err := ensureGTTPartialUniqueIndexes(); err != nil {
		return err
	}

	return nil
}

// EnsureInitialAdmin 仅负责确保管理员账户存在，不初始化任何业务种子数据。
func EnsureInitialAdmin() error {
	if db.DB == nil {
		return nil
	}

	var adminUser models.AdminUser
	errAdmin := db.DB.Where("username = ?", "admin").First(&adminUser).Error
	if errAdmin == nil && adminUser.ID != 0 {
		oldHasher := sha256.New()
		oldHasher.Write([]byte("admin123456" + adminUser.Salt))
		isWeakDefault := hex.EncodeToString(oldHasher.Sum(nil)) == adminUser.PasswordHash
		if !isWeakDefault && os.Getenv("RESET_ADMIN_PASSWORD") != "true" {
			return nil
		}

		newPwd := os.Getenv("ADMIN_INITIAL_PASSWORD")
		if newPwd == "" {
			newPwd = ut.RandomStr(16)
		}
		// 重置密码统一使用 bcrypt，旧 SHA-256 记录只用于上面的弱默认密码识别。
		newHash, err := services.NewAdminAuthService().HashPasswordSecure(newPwd)
		if err != nil {
			return err
		}
		if err := db.DB.Model(&adminUser).Updates(map[string]interface{}{
			"password_hash": newHash,
			"salt":          "bcrypt",
			"status":        "active",
			"updated_at":    time.Now(),
		}).Error; err != nil {
			return err
		}
		log.Printf("管理员 admin 密码已重置，请妥善保存新密码: %s", newPwd)
		return nil
	}
	if errAdmin != nil && !errors.Is(errAdmin, gorm.ErrRecordNotFound) {
		return errAdmin
	}

	initialPwd := os.Getenv("ADMIN_INITIAL_PASSWORD")
	if initialPwd == "" {
		initialPwd = ut.RandomStr(16)
		log.Printf("==================================================================")
		log.Printf("【安全提醒】已自动生成初始管理员随机密码:")
		log.Printf("用户名: admin")
		log.Printf("密码:   %s", initialPwd)
		log.Printf("请务必保存并在首次登录后立即修改！")
		log.Printf("==================================================================")
	}

	// 新账户密码统一使用 bcrypt 存储。
	initialHash, err := services.NewAdminAuthService().HashPasswordSecure(initialPwd)
	if err != nil {
		return err
	}
	superAdmin := models.AdminUser{
		Username:     "admin",
		PasswordHash: initialHash,
		Salt:         "bcrypt",
		RealName:     "系统超级管理员",
		Role:         "super_admin",
		Status:       "active",
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	return db.DB.Create(&superAdmin).Error
}

