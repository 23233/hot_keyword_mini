// Package system migrate_test.go
package system

import (
	"hot_keyword/config"
	"hot_keyword/db"
	"hot_keyword/models"
	"strings"
	"testing"
)

// legacyArticlesDDL 模拟未升级的旧 PostgreSQL 生产表结构（无组合唯一索引，允许写入脏数据）。
func legacyArticlesDDL() string {
	return `CREATE TABLE articles (
	id BIGSERIAL PRIMARY KEY,
	app_id VARCHAR(64) NOT NULL DEFAULT '',
	slug VARCHAR(128) NOT NULL DEFAULT '',
	title VARCHAR(255) NOT NULL DEFAULT '',
	markdown TEXT,
	status VARCHAR(16) DEFAULT 'draft',
	created_at TIMESTAMP,
	updated_at TIMESTAMP
)`
}

// TestPreflightCompositeUniqueConflicts 在真实 PostgreSQL (ACCEPTANCE_DB=pg) 上验证组合唯一索引预检：
// 空库跳过、干净存量表通过、同租户重复与空 app_id 遗留行被拦截且错误信息可读。
// 只使用随机命名的临时库，结束后删除。
func TestPreflightCompositeUniqueConflicts(t *testing.T) {
	dialect, err := db.AcceptanceDialect()
	if err != nil {
		t.Fatal(err)
	}
	if dialect == "" {
		t.Skip("设置 ACCEPTANCE_DB=pg 执行独立 PostgreSQL 数据库验收")
	}
	cfg, err := db.AcceptanceTestConfig("../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	testDB, cleanup, err := db.OpenAcceptanceTestDB(cfg, dialect)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	sqlDB, _ := testDB.DB()
	defer sqlDB.Close()

	// 场景一：空库（表不存在）应直接跳过预检
	original := db.DB
	db.DB = testDB
	defer func() { db.DB = original }()
	if err := preflightCompositeUniqueConflicts(); err != nil {
		t.Fatalf("空库预检应直接跳过: %v", err)
	}

	// 场景二：干净的旧结构存量表应通过预检
	if err := testDB.Exec(legacyArticlesDDL()).Error; err != nil {
		t.Fatalf("初始化旧结构表失败: %v", err)
	}
	if err := testDB.Exec("INSERT INTO articles (app_id, slug, title, status) VALUES ('wx516563cfe994bbc6', 'only-one', '正常行', 'published')").Error; err != nil {
		t.Fatalf("写入正常数据失败: %v", err)
	}
	if err := preflightCompositeUniqueConflicts(); err != nil {
		t.Fatalf("干净存量表预检应通过: %v", err)
	}

	// 场景三：同租户重复 slug 应被拦截且错误信息包含表名
	if err := testDB.Exec("INSERT INTO articles (app_id, slug, title, status) VALUES ('wx516563cfe994bbc6', 'dup', '重复一', 'published')").Error; err != nil {
		t.Fatalf("写入重复脏数据失败: %v", err)
	}
	if err := testDB.Exec("INSERT INTO articles (app_id, slug, title, status) VALUES ('wx516563cfe994bbc6', 'dup', '重复二', 'published')").Error; err != nil {
		t.Fatalf("写入重复脏数据失败: %v", err)
	}
	err = preflightCompositeUniqueConflicts()
	if err == nil {
		t.Fatal("同租户重复数据应被预检拦截")
	}
	if !strings.Contains(err.Error(), "articles") || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("错误信息应指出具体表名与重复问题: %v", err)
	}

	// 场景四：app_id 为空的遗留行应被拦截
	if err := testDB.Exec("DELETE FROM articles").Error; err != nil {
		t.Fatalf("清理重复数据失败: %v", err)
	}
	if err := testDB.Exec("INSERT INTO articles (app_id, slug, title, status) VALUES ('', 'legacy', '遗留行', 'published')").Error; err != nil {
		t.Fatalf("写入空 app_id 遗留行失败: %v", err)
	}
	err = preflightCompositeUniqueConflicts()
	if err == nil {
		t.Fatal("app_id 为空的遗留行应被预检拦截")
	}
	if !strings.Contains(err.Error(), "app_id 为空") {
		t.Fatalf("错误信息应指出 app_id 空值问题: %v", err)
	}
}

// TestPGJSONBMigrationHelpers 验证不依赖数据库的 JSONB 归一化逻辑、受控类型与 DDL 构造。
func TestPGJSONBMigrationHelpers(t *testing.T) {
	if got := models.NormalizeJSONBObject(""); got != "{}" {
		t.Fatalf("空串应归一化为 {}, got=%q", got)
	}
	if got := models.NormalizeJSONBObject("   "); got != "{}" {
		t.Fatalf("空白串应归一化为 {}, got=%q", got)
	}
	if got := models.NormalizeJSONBObject(`{"a":1}`); got != `{"a":1}` {
		t.Fatalf("合法对象不应被破坏, got=%q", got)
	}
	if got := models.NormalizeJSONBArray(""); got != "[]" {
		t.Fatalf("空串应归一化为 [], got=%q", got)
	}
	if got := models.NormalizeJSONBArray(` [1,2] `); got != `[1,2]` {
		t.Fatalf("合法数组应去除首尾空白, got=%q", got)
	}

	var obj models.JSONBObject
	if obj.GormDataType() != "jsonb" {
		t.Fatalf("JSONBObject GormDataType 应为 jsonb, got=%q", obj.GormDataType())
	}
	if v, err := obj.Value(); err != nil || v != "{}" {
		t.Fatalf("JSONBObject 空值 Value 应为 {}, got=%v err=%v", v, err)
	}
	if err := obj.Scan([]byte(`{"k":"v"}`)); err != nil || string(obj) != `{"k":"v"}` {
		t.Fatalf("JSONBObject Scan 失败: got=%q err=%v", obj, err)
	}

	var arr models.JSONBArray
	if arr.GormDataType() != "jsonb" {
		t.Fatalf("JSONBArray GormDataType 应为 jsonb, got=%q", arr.GormDataType())
	}
	if v, err := arr.Value(); err != nil || v != "[]" {
		t.Fatalf("JSONBArray 空值 Value 应为 [], got=%v err=%v", v, err)
	}

	var raw models.JSONBValue
	if raw.GormDataType() != "jsonb" {
		t.Fatalf("JSONBValue GormDataType 应为 jsonb, got=%q", raw.GormDataType())
	}
	if v, err := raw.Value(); err != nil || v != "null" {
		t.Fatalf("JSONBValue 空值 Value 应为 null, got=%v err=%v", v, err)
	}

	// 验证核心模型 BeforeSave 钩子对空串的归一化
	app := &models.MiniApp{AppID: "wx_test"}
	if err := app.BeforeSave(nil); err != nil {
		t.Fatalf("MiniApp.BeforeSave 失败: %v", err)
	}
	if app.CapabilityMatrix != "{}" || app.WebViewRegistry != "[]" || app.APIUpstreams != "{}" || app.ThemeTokens != "{}" || app.ResponseInterceptors != "[]" {
		t.Fatalf("MiniApp.BeforeSave 归一化结果异常: %+v", app)
	}

	page := &models.DynamicPage{AppID: "wx_test", PageID: "home"}
	if err := page.BeforeSave(nil); err != nil {
		t.Fatalf("DynamicPage.BeforeSave 失败: %v", err)
	}
	if page.ShareConfig != "{}" || page.LayoutConfig != "{}" || page.Blocks != "[]" || page.DataSources != "[]" {
		t.Fatalf("DynamicPage.BeforeSave 归一化结果异常: %+v", page)
	}

	// 验证 DDL 构造语句包含安全转换与 jsonb_path_ops
	alterSQL := buildAlterColumnToJSONBSQL("dynamic_pages", "blocks", "[]")
	if !strings.Contains(alterSQL, "TYPE jsonb USING") || !strings.Contains(alterSQL, "'[]'::jsonb") {
		t.Fatalf("ALTER COLUMN DDL 不符合预期: %s", alterSQL)
	}
	ginSQL := buildCreateGINIndexSQL("idx_dynamic_pages_blocks_gin", "dynamic_pages", "blocks")
	if ginSQL != "CREATE INDEX IF NOT EXISTS idx_dynamic_pages_blocks_gin ON dynamic_pages USING GIN (blocks jsonb_path_ops)" {
		t.Fatalf("GIN 索引 DDL 不符合预期: %s", ginSQL)
	}
}

// TestPGJSONBMigration 在真实 PostgreSQL (ACCEPTANCE_DB=pg) 上验证存量 text 列平滑升级为 jsonb 及 GIN 索引创建。
func TestPGJSONBMigration(t *testing.T) {
	dialect, err := db.AcceptanceDialect()
	if err != nil {
		t.Fatal(err)
	}
	if dialect != config.DBDriverPostgres {
		t.Skip("设置 ACCEPTANCE_DB=pg 执行 PostgreSQL JSONB 迁移真库验收")
	}
	cfg, err := db.AcceptanceTestConfig("../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	testDB, cleanup, err := db.OpenAcceptanceTestDB(cfg, dialect)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	sqlDB, _ := testDB.DB()
	defer sqlDB.Close()

	original := db.DB
	db.DB = testDB
	defer func() { db.DB = original }()

	// 模拟存量库中仍为 text 类型的旧表，并写入空串与合法 JSON
	if err := testDB.Exec(`CREATE TABLE domain_records (
		id VARCHAR(64) PRIMARY KEY,
		app_id VARCHAR(64) NOT NULL,
		kind VARCHAR(32) NOT NULL,
		user_id BIGINT NOT NULL,
		peer_id BIGINT DEFAULT 0,
		status VARCHAR(32) NOT NULL,
		rating INT NOT NULL DEFAULT 0,
		data TEXT,
		revision BIGINT NOT NULL DEFAULT 1,
		created_at TIMESTAMP,
		updated_at TIMESTAMP
	)`).Error; err != nil {
		t.Fatalf("创建旧 domain_records 表失败: %v", err)
	}
	if err := testDB.Exec(`INSERT INTO domain_records (id, app_id, kind, user_id, status, data, revision) VALUES ('rec_empty', 'wx_test', 'order', 1, 'created', '', 1)`).Error; err != nil {
		t.Fatalf("写入空串测试数据失败: %v", err)
	}

	if err := Migrate(); err != nil {
		t.Fatalf("执行 Migrate() 失败: %v", err)
	}

	// 验证 domain_records.data 已升级为 jsonb
	var dataType string
	if err := testDB.Raw("SELECT data_type FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'domain_records' AND column_name = 'data'").Scan(&dataType).Error; err != nil {
		t.Fatalf("查询 domain_records.data 列类型失败: %v", err)
	}
	if dataType != "jsonb" {
		t.Fatalf("domain_records.data 应升级为 jsonb，实际: %s", dataType)
	}

	// 验证 4 个 GIN 索引均已创建
	for _, spec := range jsonbGINIndexes() {
		var exists int64
		if err := testDB.Raw("SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = ?", spec.name).Scan(&exists).Error; err != nil {
			t.Fatalf("查询 GIN 索引 %s 失败: %v", spec.name, err)
		}
		if exists == 0 {
			t.Fatalf("缺少预期的 GIN 索引: %s", spec.name)
		}
	}
}
