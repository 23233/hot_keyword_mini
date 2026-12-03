// Package services gtt_user_migration_test.go
package services

import (
	"context"
	"encoding/json"
	"hot_keyword/db"
	"hot_keyword/models"
	"hot_keyword/pkg/gttcrypto"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

// TestGTTJWTMintAndVerify 验证 BFF 签发的短期歌推推 JWT 可被 gtt_bk 标准 HS256 逻辑正确验签。
func TestGTTJWTMintAndVerify(t *testing.T) {
	secret := "test-gtt-jwt-secret-2026"
	tokenStr, err := MintGTTJWTToken("u_vip_001", "analysis", secret, 5*time.Minute)
	if err != nil {
		t.Fatalf("签发歌推推 JWT 失败: %v", err)
	}
	parsed, err := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("验签歌推推 JWT 失败: err=%v valid=%v", err, parsed != nil && parsed.Valid)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("JWT Claims 类型错误")
	}
	if claims["userId"] != "u_vip_001" || claims["user_type"] != "analysis" {
		t.Fatalf("JWT Claims 不匹配: %+v", claims)
	}
}

// TestLoadGTTLegacyUsersFromFile 验证 JSON 数组与 mongoexport JSONL 两种老用户导出格式均可解析。
func TestLoadGTTLegacyUsersFromFile(t *testing.T) {
	dir := t.TempDir()
	jsonlPath := filepath.Join(dir, "gtt_vip.jsonl")
	content := strings.Join([]string{
		`{"uid":"u_vip_1","open_id":"ox_vip_1","tel_phone":"13800138001","nick_name":"老VIP一号","is_vip":true}`,
		`{"uid":"u_vip_2","tel_phone":"13800138002","nick_name":"老VIP二号","is_vip":true}`,
	}, "\n")
	if err := os.WriteFile(jsonlPath, []byte(content), 0644); err != nil {
		t.Fatalf("写入测试文件失败: %v", err)
	}
	list, err := LoadGTTLegacyUsersFromFile(jsonlPath)
	if err != nil {
		t.Fatalf("读取 JSONL 失败: %v", err)
	}
	if len(list) != 2 || list[0].UID != "u_vip_1" || list[1].TelPhone != "13800138002" {
		t.Fatalf("解析结果不符: %+v", list)
	}
}

// TestFilterAndPreviewGTTLegacyUsers 验证 -phone-only（覆盖全部绑定手机号用户、不局限 VIP）筛选与预演统计。
func TestFilterAndPreviewGTTLegacyUsers(t *testing.T) {
	records := []GTTLegacyUserRecord{
		{UID: "u1", OpenID: "ox_1", TelPhone: "13800000001", IsVIP: true},
		{UID: "u2", OpenID: "ox_2", TelPhone: "13800000002", IsVIP: false},
		{UID: "u3", OpenID: "", TelPhone: "13800000003", IsVIP: false},
		{UID: "u4", OpenID: "ox_4", TelPhone: "", IsVIP: true},
		{UID: "u5", OpenID: "ox_5", TelPhone: "   ", IsVIP: false},
		{UID: "", OpenID: "", TelPhone: "13800000006", IsVIP: false},
	}

	phoneOnly := FilterGTTLegacyUsers(records, GTTLegacyFetchOptions{PhoneOnly: true})
	if len(phoneOnly) != 4 {
		t.Fatalf("PhoneOnly 应保留 4 条绑定手机号记录（含 1 条缺 uid 待预演识别），实际=%d", len(phoneOnly))
	}

	preview := BuildGTTLegacyMigrationPreview("wx65fe7dea9481f691", "gtt_analytics", phoneOnly)
	if preview.Total != 4 || preview.ValidCount != 3 || preview.PhoneBoundCount != 3 ||
		preview.VIPCount != 1 || preview.NonVIPCount != 2 ||
		preview.WithOpenIDCount != 2 || preview.PhonePlaceholderCount != 1 ||
		preview.InvalidSkippedCount != 1 {
		t.Fatalf("预演统计不符合预期: %+v", preview)
	}

	vipAndPhone := FilterGTTLegacyUsers(records, GTTLegacyFetchOptions{PhoneOnly: true, VIPOnly: true})
	if len(vipAndPhone) != 1 || vipAndPhone[0].UID != "u1" {
		t.Fatalf("PhoneOnly+VIPOnly 应只保留 u1，实际=%+v", vipAndPhone)
	}

	specific := FilterGTTLegacyUsers(records, GTTLegacyFetchOptions{Phones: []string{" 13800000002 "}})
	if len(specific) != 1 || specific[0].UID != "u2" {
		t.Fatalf("按指定手机号筛选应只保留 u2，实际=%+v", specific)
	}
}

// TestGTTUserMigrationPG 在真实 PostgreSQL 临时库上验证：
// 1) 导入 3 个线上老 VIP 用户（含仅手机号记录）幂等写入 PG；
// 2) 重复导入幂等更新不重号；
// 3) 经过 BFF gtt_jwt_mint + XXTEA 加密转发，模拟 gtt_bk 验签通过并返回老 VIP 专属数据。
func TestGTTUserMigrationPG(t *testing.T) {
	dialect, err := db.AcceptanceDialect()
	if err != nil {
		t.Fatal(err)
	}
	if dialect == "" {
		t.Skip("设置 ACCEPTANCE_DB=pg 执行真实 PostgreSQL 老 VIP 迁移闭环验收")
	}
	cfg, err := db.AcceptanceTestConfig(filepath.Join("..", "config.yaml"))
	if err != nil {
		t.Fatalf("读取验收配置失败: %v", err)
	}
	testDB, cleanup, err := db.OpenAcceptanceTestDB(cfg, dialect)
	if err != nil {
		t.Fatalf("创建临时 PostgreSQL 验收库失败: %v", err)
	}
	defer cleanup()

	prevDB := db.DB
	db.DB = testDB
	defer func() { db.DB = prevDB }()

	if err := testDB.AutoMigrate(&models.MiniApp{}, &models.User{}, &models.UpstreamUserLink{}); err != nil {
		t.Fatalf("迁移验收表失败: %v", err)
	}

	const (
		appID      = "wx65fe7dea9481f691"
		xxteaKey   = "gtt-pg-test-xxtea-key"
		jwtSecret  = "gtt-pg-test-jwt-secret"
		vipOpenID  = "ox_legacy_vip_001"
		vipUID     = "mongo_uid_vip_001"
	)

	// 1. 起一个带真实 HS256 JWT 验签 + XXTEA 加解密的模拟 gtt_bk 上游
	mockGTT := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		parsed, parseErr := jwt.Parse(authHeader, func(token *jwt.Token) (interface{}, error) {
			return []byte(jwtSecret), nil
		})
		if parseErr != nil || parsed == nil || !parsed.Valid {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"detail":"invalid jwt"}`))
			return
		}
		claims := parsed.Claims.(jwt.MapClaims)
		if claims["userId"] != vipUID {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"detail":"wrong userId"}`))
			return
		}
		rawBody, _ := io.ReadAll(r.Body)
		if _, decErr := gttcrypto.DecryptJSON(rawBody, xxteaKey); decErr != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"detail":"decrypt failed"}`))
			return
		}
		respPlain, _ := json.Marshal(map[string]interface{}{
			"is_vip":      true,
			"uid":         claims["userId"],
			"total_plays": 1285000,
			"shield":      "active",
		})
		encResp, _ := gttcrypto.EncryptJSON(respPlain, xxteaKey)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-GTT-Encrypted", "1")
		_, _ = w.Write(encResp)
	}))
	defer mockGTT.Close()

	// 2. 初始化歌推推租户与上游配置（gtt_jwt_mint + gtt_encrypted_v1）
	preset := BuildGTTTenantPreset(appID, mockGTT.URL)
	upstreamCfg := preset.APIUpstreams["gtt_analytics"]
	upstreamCfg.CryptoKey = xxteaKey
	upstreamCfg.CryptoKeyEnv = ""
	upstreamCfg.JWTSecret = jwtSecret
	upstreamCfg.JWTSecretEnv = ""
	upstreamCfg.AuthBridgeMode = AuthBridgeModeGTTJWTMint
	upJSON, _ := json.Marshal(map[string]APIUpstreamConfig{"gtt_analytics": upstreamCfg})
	if err := testDB.Create(&models.MiniApp{
		AppID:        appID,
		AppName:      "歌推推验收",
		APIUpstreams: string(upJSON),
	}).Error; err != nil {
		t.Fatalf("创建测试租户失败: %v", err)
	}

	// 3. 批量幂等导入 3 个老 VIP 用户
	expire := time.Now().Add(90 * 24 * time.Hour)
	records := []GTTLegacyUserRecord{
		{
			UID:           vipUID,
			OpenID:        vipOpenID,
			TelPhone:      "13800138001",
			NickName:      "老VIP测试一号",
			IsVIP:         true,
			VIPExpireTime: &expire,
			AccessList:    []GTTLegacyAccessItem{{Name: "artist_data_analysis"}, {Name: "artist_shield"}},
		},
		{
			UID:           "mongo_uid_vip_002",
			TelPhone:      "13800138002",
			NickName:      "仅手机号老VIP",
			IsVIP:         true,
			VIPExpireTime: &expire,
		},
		{
			UID:           "mongo_uid_vip_003",
			OpenID:        "ox_legacy_vip_003",
			TelPhone:      "13800138003",
			NickName:      "老VIP测试三号",
			IsVIP:         true,
			VIPExpireTime: &expire,
		},
	}
	report, err := ImportGTTLegacyUsers(appID, "gtt_analytics", records)
	if err != nil {
		t.Fatalf("首次导入老 VIP 失败: %v", err)
	}
	if report.Imported != 3 || report.VIPCount != 3 || report.Skipped != 0 {
		t.Fatalf("首次导入统计异常: %+v", report)
	}

	// 重复导入验证幂等性
	report2, err := ImportGTTLegacyUsers(appID, "gtt_analytics", records)
	if err != nil {
		t.Fatalf("重复导入失败: %v", err)
	}
	if report2.Imported != 0 || report2.Updated != 3 {
		t.Fatalf("重复导入应全部为更新: %+v", report2)
	}

	// 4. 老 VIP 用户通过 BFF 发起数据分析请求，验证自动签发 gtt_bk JWT + XXTEA 加密透传并拿到 VIP 数据
	res, err := ExecuteUpstreamCall(context.Background(), appID, 0, vipOpenID, "", UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/overview",
		Method:   "POST",
		Body:     map[string]interface{}{"date": "2026-11-30"},
	})
	if err != nil {
		t.Fatalf("老 VIP 经 BFF 请求分析数据失败: %v", err)
	}
	dataMap, ok := res.Data.(map[string]interface{})
	if !ok || dataMap["is_vip"] != true || dataMap["uid"] != vipUID {
		t.Fatalf("返回的老 VIP 数据异常: %+v", res.Data)
	}
}
