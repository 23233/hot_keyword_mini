// Package services gtt_cutover_test.go
package services

import (
	"context"
	"encoding/json"
	"errors"
	"hot_keyword/config"
	"hot_keyword/db"
	"hot_keyword/models"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestGTTInternalClientSignsAndMapsSemanticErrors(t *testing.T) {
	prevAllow := allowPrivateDialInTests
	allowPrivateDialInTests = true
	defer func() { allowPrivateDialInTests = prevAllow }()

	const (
		token      = "internal-strong-token-1234567890"
		hmacSecret = "internal-hmac-secret-abcdef"
	)
	fixedNow := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	var gotPath, gotQuery, gotToken, gotActor, gotReqID, gotTS, gotSig string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotToken = r.Header.Get("X-Internal-Token")
		gotActor = r.Header.Get("X-Actor-Id")
		gotReqID = r.Header.Get("X-Request-Id")
		gotTS = r.Header.Get("X-Timestamp")
		gotSig = r.Header.Get("X-Signature")
		gotBody, _ = io.ReadAll(r.Body)

		if r.URL.Path == "/internal/v1/auth-fail" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code":       40101,
				"message":    "内部访问令牌无效",
				"request_id": gotReqID,
			})
			return
		}
		if r.URL.Path == "/internal/v1/lock-busy" {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code":       40901,
				"message":    "正在采集中",
				"request_id": gotReqID,
			})
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code":       0,
			"message":    "ok",
			"request_id": gotReqID,
			"data": map[string]interface{}{
				"song_id":   "12345",
				"song_name": "测试曲目",
			},
		})
	}))
	defer srv.Close()

	cli := &GTTInternalClient{
		BaseURL:    srv.URL,
		Token:      token,
		HMACSecret: hmacSecret,
		Transport:  srv.Client().Transport,
		Now:        func() time.Time { return fixedNow },
	}

	// 1. 验证 GET + query string 时签名使用不含 query 的纯 URL_PATH
	res, err := cli.DoJSON(context.Background(), http.MethodGet, "/internal/v1/songs/12345/metrics", nil, &GTTInternalClientOptions{
		RequestID: "req_test_001",
		ActorID:   "legacy_uid_99",
		Query: map[string]string{
			"start_date":           "2026-11-26",
			"include_trend_detail": "false",
		},
	})
	if err != nil {
		t.Fatalf("S2S GET 请求不应失败: %v", err)
	}
	if gotToken != token || gotActor != "legacy_uid_99" || gotReqID != "req_test_001" {
		t.Fatalf("请求头传递不正确: token=%s actor=%s reqID=%s", gotToken, gotActor, gotReqID)
	}
	if gotPath != "/internal/v1/songs/12345/metrics" || gotQuery == "" {
		t.Fatalf("路径或查询参数异常: path=%s query=%s", gotPath, gotQuery)
	}
	expectedSig := ComputeGTTInternalSignature(hmacSecret, http.MethodGet, "/internal/v1/songs/12345/metrics", gotTS, gotBody)
	if gotSig != expectedSig {
		t.Fatalf("HMAC 签名不匹配: got=%s want=%s", gotSig, expectedSig)
	}
	if obj, ok := res.Data.(map[string]interface{}); !ok || obj["song_name"] != "测试曲目" {
		t.Fatalf("解包 data 异常: %#v", res.Data)
	}

	// 2. 验证 40101 不被映射为前端 UNAUTHORIZED（防误踢用户登出）
	_, err = cli.DoJSON(context.Background(), http.MethodGet, "/internal/v1/auth-fail", nil, nil)
	var dErr *DomainError
	if !errors.As(err, &dErr) || dErr.Code != "UPSTREAM_ERROR" {
		t.Fatalf("40101 应映射为 UPSTREAM_ERROR，实际: %v", err)
	}

	// 3. 验证 40901 映射为 CONFLICT
	_, err = cli.DoJSON(context.Background(), http.MethodGet, "/internal/v1/lock-busy", nil, nil)
	if !errors.As(err, &dErr) || dErr.Code != "CONFLICT" {
		t.Fatalf("40901 应映射为 CONFLICT，实际: %v", err)
	}
}

func TestGTTWebhookVerifySignatureAndReplayWindow(t *testing.T) {
	const secret = "wh_secret_123456"
	body := []byte(`{"event_id":"evt_1","event_type":"job.completed","timestamp":1700000000,"payload":{}}`)
	now := time.Unix(1700000100, 0)

	validSig := ComputeGTTWebhookSignature(secret, 1700000000, body)
	if _, err := VerifyGTTWebhookRequest("1700000000", validSig, body, secret, now); err != nil {
		t.Fatalf("合法 Webhook 签名应验签通过: %v", err)
	}
	if _, err := VerifyGTTWebhookRequest("1700000000", "bad_sig", body, secret, now); err == nil {
		t.Fatalf("篡改签名必须被拒绝")
	}
	// 超过 ±300s 窗口必须被拒绝
	expiredTS := time.Unix(1700000100-301, 0)
	expiredSig := ComputeGTTWebhookSignature(secret, expiredTS.Unix(), body)
	if _, err := VerifyGTTWebhookRequest("1699999799", expiredSig, body, secret, now); err == nil {
		t.Fatalf("超过 ±300s 的旧时间戳必须被防重放拦截")
	}
}

func TestGTTCutoverFullRoutingAndForceOff(t *testing.T) {
	if IsGTTCutoverForceOff() {
		t.Fatalf("默认未配置 GTT_CUTOVER_FORCE_OFF 时应为 false（全量直切）")
	}
	t.Setenv("GTT_CUTOVER_FORCE_OFF", "true")
	if !IsGTTCutoverForceOff() {
		t.Fatalf("设置 GTT_CUTOVER_FORCE_OFF=true 时应返回 true")
	}
	t.Setenv("GTT_CUTOVER_FORCE_OFF", "")

	// 验证全部数据分析路径均归入本地 + /internal/v1/* 路由，音乐平台域与 /mini/u/info 保持透传
	cases := map[string]string{
		"/mini/kf_info":                                 models.GTTCutoverBatch1,
		"/mini_analysis/rank_list":                      models.GTTCutoverBatch1,
		"/mini_analysis/u/analyze_song":                 models.GTTCutoverBatch2,
		"/mini_analysis/u/playlist/contact":             models.GTTCutoverBatch2,
		"/mini_analysis/u/favorite/list":                models.GTTCutoverBatch3,
		"/mini_analysis/u/daily_report/data":            models.GTTCutoverBatch3,
		"/mini_analysis/u/custom_playlist_ranks/data":   models.GTTCutoverBatch4,
		"/mini_analysis/u/song_trace_report/create":     models.GTTCutoverBatch5,
		"/mini_analysis/u/task_complete/add_auth":       models.GTTCutoverBatch5,
		"/mini_analysis/u/artist_shield/summary_report": models.GTTCutoverBatch6,
		"/mini/music/home":                              "",
		"/mini/u/music/works/list":                      "",
		"/mini/u/info":                                  "",
	}
	for p, want := range cases {
		if got := ResolveGTTCutoverBatch(p); got != want {
			t.Fatalf("路径 %s 域归属错误: got=%q want=%q", p, got, want)
		}
	}
}

func TestGTTCookieAESGCMRoundTrip(t *testing.T) {
	t.Setenv("GTT_COOKIE_ENC_KEY", "0123456789abcdef0123456789abcdef")
	plain := "MUSIC_U=secret_netease_session_token_xyz; __csrf=abc"
	c1, err := EncryptGTTCookie(plain)
	if err != nil {
		t.Fatalf("加密 Cookie 失败: %v", err)
	}
	c2, err := EncryptGTTCookie(plain)
	if err != nil {
		t.Fatalf("二次加密 Cookie 失败: %v", err)
	}
	if c1 == c2 {
		t.Fatalf("AES-GCM 每次加密应使用随机 Nonce，密文不应相同")
	}
	dec, err := DecryptGTTCookie(c1)
	if err != nil || dec != plain {
		t.Fatalf("解密 Cookie 不匹配: got=%q err=%v", dec, err)
	}
	if _, err := DecryptGTTCookie(c1 + "tampered"); err == nil {
		t.Fatalf("篡改后的密文必须解密失败")
	}
}

func TestTryDispatchGTTCutoverBatch1EndToEnd(t *testing.T) {
	prevAllow := allowPrivateDialInTests
	allowPrivateDialInTests = true
	defer func() { allowPrivateDialInTests = prevAllow }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/ranks/daily" {
			t.Errorf("预期调用 /internal/v1/ranks/daily，实际: %s", r.URL.Path)
		}
		if r.Header.Get("X-Internal-Token") != "test-s2s-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code":       0,
			"message":    "ok",
			"request_id": "req_rank_1",
			"data": map[string]interface{}{
				"rank_date": "2026-12-03",
				"rank_list": map[string]interface{}{
					"飙升榜": []interface{}{
						map[string]interface{}{
							"rank":         1,
							"song_id":      "10086",
							"song_name":    "热歌一",
							"artist_names": []interface{}{map[string]interface{}{"name": "歌手A"}},
							"data":         map[string]interface{}{"total": 123456},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("GTT_INTERNAL_TOKEN", "test-s2s-token")
	t.Setenv("GTT_INTERNAL_BASE_URL", srv.URL)

	// 1. /mini/kf_info 本地返回不打上游（无需配置分批开关，默认全量直走）
	handled, resKF, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: srv.URL}, UpstreamAuthContext{AppID: "wx_test"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini/kf_info",
		Method:   http.MethodPost,
	})
	if err != nil || !handled {
		t.Fatalf("/mini/kf_info 应命中 Batch 1 本地返回: handled=%v err=%v", handled, err)
	}
	kfObj, _ := resKF.Data.(map[string]interface{})
	if kfObj["wechat_id"] != "l1ll03" {
		t.Fatalf("/mini/kf_info 默认微信号应为 l1ll03，实际: %#v", kfObj)
	}

	// 2. /mini_analysis/rank_list 切流至 /internal/v1/ranks/daily 并经 AdaptGTTAnalyticsResponse 规整
	handled, resRank, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: srv.URL}, UpstreamAuthContext{AppID: "wx_test"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/rank_list",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"date": "2026-12-03"},
	})
	if err != nil || !handled {
		t.Fatalf("/mini_analysis/rank_list 切流失败: handled=%v err=%v", handled, err)
	}
	rankObj, _ := resRank.Data.(map[string]interface{})
	if rankObj["default_board"] != "飙升榜" {
		t.Fatalf("切流后排行榜应经过无损规整生成 default_board=飙升榜，实际: %#v", rankObj["default_board"])
	}

	// 3. 紧急全局关闭开关应立刻回切（handled=false）
	t.Setenv("GTT_CUTOVER_FORCE_OFF", "true")
	handled, _, err = TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: srv.URL}, UpstreamAuthContext{AppID: "wx_test"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/rank_list",
		Method:   http.MethodGet,
	})
	if err != nil || handled {
		t.Fatalf("GTT_CUTOVER_FORCE_OFF=true 时必须秒级回退旧通道，handled=%v err=%v", handled, err)
	}
}

func TestNormalizeGTTJobDates(t *testing.T) {
	dates, err := normalizeGTTJobDates(map[string]interface{}{
		"dates": []interface{}{"2026-12-02", "2026-12-01", "2026-12-02"},
	})
	if err != nil || len(dates) != 2 || dates[0] != "2026-12-01" || dates[1] != "2026-12-02" {
		t.Fatalf("dates 去重排序异常: %v err=%v", dates, err)
	}
	if _, err := normalizeGTTJobDates(map[string]interface{}{
		"start_date": "2026-10-01",
		"end_date":   "2026-12-01",
	}); err == nil {
		t.Fatalf("超过 31 天的日期区间必须被拒绝")
	}
}

// TestGTTSubscribeTemplatesAndDynamicPages 验证微信订阅消息模板字段与小程序真实 SDUI 动态页路径完全对齐。
func TestGTTSubscribeTemplatesAndDynamicPages(t *testing.T) {
	fixedTime := time.Date(2026, 12, 3, 14, 30, 0, 0, time.FixedZone("CST", 8*3600))
	alertData := BuildGTTShieldAlertMsgData("歌曲流量异常", "风险", "测试曲目A、测试曲目B", "请及时查看详情并联系客服", fixedTime)

	for _, requiredKey := range []string{"thing5", "phrase9", "thing2", "thing4", "time3"} {
		valMap, ok := alertData[requiredKey].(map[string]interface{})
		if !ok || strings.TrimSpace(valMap["value"].(string)) == "" {
			t.Fatalf("歌手盾告警模板缺少必要字段 %s: %#v", requiredKey, alertData)
		}
	}
	if _, bad := alertData["thing1"]; bad {
		t.Fatalf("歌手盾告警模板不应包含旧错误字段 thing1: %#v", alertData)
	}
	if alertData["time3"].(map[string]interface{})["value"] != "2026年12月03日 14:30" {
		t.Fatalf("歌手盾告警时间格式不匹配: %#v", alertData["time3"])
	}

	// 验证所有业务通知跳转路径均指向 minifront/src/app.config.ts 真实注册的 pages/dynamic/index
	for name, page := range map[string]string{
		"daily_report":   gttPageDailyReport,
		"artist_shield":  gttPageArtistShield,
		"song_trace":     gttPageSongTraceDetailPrefix + "job_1",
		"playlist_export": gttPagePlaylistExportDetailPrefix + "job_2",
	} {
		if !strings.HasPrefix(page, "pages/dynamic/index?page_id=") {
			t.Fatalf("%s 跳转路径必须是 pages/dynamic/index?page_id=...，实际为: %s", name, page)
		}
	}
}

// TestGTTBatch2ValidationAndUpstreamErrorRefund 验证 Batch 2 入参校验先于限流且上游失败正常返回语义错误。
func TestGTTBatch2ValidationAndUpstreamErrorRefund(t *testing.T) {
	prevAllow := allowPrivateDialInTests
	allowPrivateDialInTests = true
	defer func() { allowPrivateDialInTests = prevAllow }()

	upstreamCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code":    50001,
			"message": "模拟上游采集异常",
		})
	}))
	defer srv.Close()

	t.Setenv("GTT_INTERNAL_TOKEN", "test-s2s-token")
	t.Setenv("GTT_INTERNAL_BASE_URL", srv.URL)
	t.Setenv("GTT_CUTOVER_BATCH2_MODE", "on")

	auth := UpstreamAuthContext{AppID: "wx_test", UserID: 42, OpenID: "ox_42"}

	// 1. 缺少 query 时应直接报 INVALID_ARGUMENT，不触发上游调用
	handled, _, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: srv.URL}, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/u/analyze_song",
		Method:   http.MethodPost,
		Body:     map[string]interface{}{},
	})
	if !handled || err == nil {
		t.Fatalf("缺少 query 应命中 Batch 2 并返回参数错误: handled=%v err=%v", handled, err)
	}
	if upstreamCalls != 0 {
		t.Fatalf("参数校验失败不应触发上游请求，实际调用次数: %d", upstreamCalls)
	}

	// 2. 有效 query 但上游 500 失败时，应返回错误并触发退次逻辑（无 panic）
	handled, _, err = TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: srv.URL}, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/u/analyze_song",
		Method:   http.MethodPost,
		Body:     map[string]interface{}{"query": "10086"},
	})
	if !handled || err == nil {
		t.Fatalf("上游 500 应返回错误: handled=%v err=%v", handled, err)
	}
	if upstreamCalls != 1 {
		t.Fatalf("期望调用上游 1 次，实际: %d", upstreamCalls)
	}
}

// TestGTTCutoverDatabaseAcceptance 在配置 ACCEPTANCE_DB=pg 时执行持久化验收：
// 验证 phone: 占位迁移账号认领合并（VIP/权限/收藏/配额零差额）与每日限流扣减/退次闭环。
func TestGTTCutoverDatabaseAcceptance(t *testing.T) {
	dialect, err := db.AcceptanceDialect()
	if err != nil {
		t.Fatal(err)
	}
	if dialect == "" {
		t.Skip("设置 ACCEPTANCE_DB=pg 执行切流数据持久化验收")
	}
	cfg, err := db.AcceptanceTestConfig(filepath.Join("..", "config.yaml"))
	if err != nil {
		t.Fatalf("读取验收配置失败: %v", err)
	}
	testDB, cleanup, err := db.OpenAcceptanceTestDB(cfg, dialect)
	if err != nil {
		t.Fatalf("创建临时验收库失败: %v", err)
	}
	defer cleanup()

	prevDB := db.DB
	db.DB = testDB
	defer func() { db.DB = prevDB }()

	if err := testDB.AutoMigrate(
		&models.User{},
		&models.UpstreamUserLink{},
		&models.GTTUserVIP{},
		&models.GTTUserAccessGrant{},
		&models.GTTDailyLimitCounter{},
		&models.GTTFavorite{},
		&models.GTTSubscriptionConfig{},
		&models.GTTSubscriptionAuth{},
		&models.GTTSubscriptionSendLog{},
		&models.GTTCustomPlaylistRank{},
		&models.GTTQuotaAccount{},
		&models.GTTQuotaLedger{},
		&models.GTTAsyncJob{},
		&models.GTTArtistShieldTarget{},
		&models.GTTPlaylistContactTicket{},
	); err != nil {
		t.Fatalf("迁移验收表失败: %v", err)
	}

	const appID = "wx_cutover_acc"
	const phone = "13800138000"
	now := time.Now()
	expLong := now.AddDate(0, 6, 0)
	expShort := now.AddDate(0, 1, 0)

	// 创建占位仅手机号用户（模拟 migrate-gtt-all 导入）与真实微信登录用户
	phUser := models.User{AppID: appID, WechatOpenID: "phone:" + phone, PhoneNumber: phone}
	realUser := models.User{AppID: appID, WechatOpenID: "ox_real_user_001", PhoneNumber: phone}
	if err := testDB.Create(&phUser).Error; err != nil {
		t.Fatalf("创建占位用户失败: %v", err)
	}
	if err := testDB.Create(&realUser).Error; err != nil {
		t.Fatalf("创建真实用户失败: %v", err)
	}

	// 为占位用户写入 VIP、权限点、收藏、配额（balance=3）、上游映射
	_ = testDB.Create(&models.UpstreamUserLink{AppID: appID, Upstream: "gtt_analytics", UserID: phUser.ID, WechatOpenID: "phone:" + phone, PhoneNumber: phone, UpstreamUID: "legacy_mongo_uid_888"}).Error
	_ = testDB.Create(&models.GTTUserVIP{AppID: appID, UserID: phUser.ID, LegacyUID: "legacy_mongo_uid_888", PhoneNumber: phone, IsVIP: true, VIPExpireTime: &expLong}).Error
	_ = testDB.Create(&models.GTTUserVIP{AppID: appID, UserID: realUser.ID, IsVIP: true, VIPExpireTime: &expShort}).Error
	_ = testDB.Create(&models.GTTUserAccessGrant{AppID: appID, UserID: phUser.ID, AccessName: models.GTTAccessArtistShield, ExpireTime: &expLong}).Error
	_ = testDB.Create(&models.GTTFavorite{AppID: appID, UserID: phUser.ID, FavType: models.GTTFavoriteTypeSong, TargetID: "song_1"}).Error
	_ = testDB.Create(&models.GTTQuotaAccount{AppID: appID, UserID: phUser.ID, Ability: models.GTTAbilitySongTraceReport, Balance: 3, TotalGranted: 3}).Error
	_ = testDB.Create(&models.GTTQuotaAccount{AppID: appID, UserID: realUser.ID, Ability: models.GTTAbilitySongTraceReport, Balance: 2, TotalGranted: 2}).Error

	// 触发认领合并
	link, err := ResolveOrClaimUpstreamUserLink(appID, "gtt_analytics", realUser.ID, realUser.WechatOpenID)
	if err != nil || link == nil || link.UpstreamUID != "legacy_mongo_uid_888" {
		t.Fatalf("认领老手机号映射失败: link=%#v err=%v", link, err)
	}
	// 校验 VIP 取最晚到期时间、权限点继承、收藏迁移、配额余额严格相加（3+2=5）
	snap, err := GetGTTUserEntitlementSnapshot(appID, realUser.ID)
	if err != nil || !snap.IsVIP || !snap.ActiveAccess[models.GTTAccessArtistShield] {
		t.Fatalf("合并后 VIP 与歌手盾权限缺失: snap=%#v err=%v", snap, err)
	}
	if snap.VIPExpireTime == nil || snap.VIPExpireTime.Before(expLong.Add(-time.Minute)) {
		t.Fatalf("合并后 VIP 应保留最晚到期时间，实际: %v", snap.VIPExpireTime)
	}
	bal, _ := NewGTTQuotaService().GetBalance(appID, realUser.ID, models.GTTAbilitySongTraceReport)
	if bal != 5 {
		t.Fatalf("配额合并后余额应为 5（零差额），实际: %d", bal)
	}
	var favCnt int64
	_ = testDB.Model(&models.GTTFavorite{}).Where("app_id = ? AND user_id = ?", appID, realUser.ID).Count(&favCnt).Error
	if favCnt != 1 {
		t.Fatalf("收藏应迁移至真实用户，实际数量: %d", favCnt)
	}

	// 校验每日限流扣减与上游失败退次
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, appID, realUser.ID, "analysis", false); err != nil {
			t.Fatalf("第 %d 次免费分析不应被限流: %v", i+1, err)
		}
	}
	if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, appID, realUser.ID, "analysis", false); err == nil {
		t.Fatalf("第 6 次免费分析应被限流")
	}
	RefundGTTDailyAnalysisLimit(ctx, appID, realUser.ID, "analysis")
	if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, appID, realUser.ID, "analysis", false); err != nil {
		t.Fatalf("退还 1 次后应可再次分析: %v", err)
	}
}

// TestGTTMigrationBSONNormalizationAndEntitlementGuard 验证迁移 BSON 归一化、历史时间戳修复与零值到期时间防提权守卫。
func TestGTTMigrationBSONNormalizationAndEntitlementGuard(t *testing.T) {
	// 1. 验证 primitive.D / primitive.A 递归归一化不会产生 {"Key":...,"Value":...} 畸形 JSON
	rawBSON := primitive.D{
		{Key: "notify_start_hour", Value: 9},
		{Key: "nested", Value: primitive.D{{Key: "enabled", Value: true}}},
		{Key: "tags", Value: primitive.A{"流行", "摇滚"}},
	}
	safe := normalizeBSONValue(rawBSON)
	encoded, err := json.Marshal(safe)
	if err != nil {
		t.Fatalf("序列化归一化后的 BSON 失败: %v", err)
	}
	jsonStr := string(encoded)
	if strings.Contains(jsonStr, `"Key"`) || !strings.Contains(jsonStr, `"notify_start_hour":9`) || !strings.Contains(jsonStr, `"enabled":true`) {
		t.Fatalf("BSON 归一化 JSON 结构异常: %s", jsonStr)
	}

	// 2. 验证历史 Unix 秒级 last_sent_time 还原（模拟 BSON 把 1733184000 秒当毫秒解码成 1970 年）
	legacyCorrupted := time.UnixMilli(1733184000).UTC()
	fixed := normalizeLegacySubscriptionLastSentTime(legacyCorrupted)
	if fixed == nil || fixed.Unix() != 1733184000 {
		t.Fatalf("历史 Unix 秒级时间戳还原失败: got=%v", fixed)
	}
	if normalizeLegacySubscriptionLastSentTime(time.Time{}) != nil {
		t.Fatalf("零值时间戳应返回 nil")
	}

	// 3. 验证零值 ExpireTime 绝不会误判为永久 VIP 或永久权限点（严格对齐 gtt_bk）
	now := time.Now()
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	vipNoExpire := &models.GTTUserVIP{IsVIP: true, VIPExpireTime: nil}
	if vipNoExpire.IsActiveAt(now) {
		t.Fatalf("缺少 VIPExpireTime 时不得视为有效 VIP")
	}
	vipValid := &models.GTTUserVIP{IsVIP: true, VIPExpireTime: &future}
	if !vipValid.IsActiveAt(now) {
		t.Fatalf("未过期 VIP 应视为有效")
	}
	grantNoExpire := &models.GTTUserAccessGrant{AccessName: models.GTTAccessArtistShield, StartTime: &past, ExpireTime: nil, Status: "active"}
	if grantNoExpire.IsActiveAt(now) {
		t.Fatalf("缺少 ExpireTime 的权限点不得视为永不过期")
	}
	grantValid := &models.GTTUserAccessGrant{AccessName: models.GTTAccessArtistShield, StartTime: &past, ExpireTime: &future, Status: "active"}
	if !grantValid.IsActiveAt(now) {
		t.Fatalf("在有效期内的权限点应视为有效")
	}
}

// TestGTTResolveNetEaseIDAndPathSanitizer 验证 P0-2：纯数字/完整链接/短链解析与路径段防注入校验。
func TestGTTResolveNetEaseIDAndPathSanitizer(t *testing.T) {
	resolveCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/v1/utils/resolve-id" {
			resolveCalls++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{"id": "2078700726"},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := &GTTInternalClient{
		BaseURL:   srv.URL,
		Token:     "tok",
		Transport: srv.Client().Transport,
	}

	// 1. 纯数字直通不走远端
	id, err := resolveGTTNetEaseNumericID(context.Background(), client, "1851244378", "歌曲 ID")
	if err != nil || id != "1851244378" || resolveCalls != 0 {
		t.Fatalf("纯数字应直通不走远端: id=%s err=%v calls=%d", id, err, resolveCalls)
	}

	// 2. 常规完整网易云链接本地提取 id= 参数，不走远端
	id, err = resolveGTTNetEaseNumericID(context.Background(), client, "分享单曲 https://music.163.com/#/song?id=1901371647&userid=1", "歌曲 ID")
	if err != nil || id != "1901371647" || resolveCalls != 0 {
		t.Fatalf("常规链接应本地提取数字 ID: id=%s err=%v calls=%d", id, err, resolveCalls)
	}

	// 3. 163cn.tv 短链必须调用 /internal/v1/utils/resolve-id 解析
	id, err = resolveGTTNetEaseNumericID(context.Background(), client, "https://163cn.tv/abcXYZ", "歌曲 ID")
	if err != nil || id != "2078700726" || resolveCalls != 1 {
		t.Fatalf("短链应走 /internal/v1/utils/resolve-id 解析: id=%s err=%v calls=%d", id, err, resolveCalls)
	}

	// 4. 路径段安全校验：拦截斜杠、.. 与空白字符
	for _, bad := range []string{"", "../secret", "a/b", "job id", `a\b`} {
		if _, err := sanitizeGTTPathSegment(bad, "job_id"); err == nil {
			t.Fatalf("非法路径段 %q 应被拦截", bad)
		}
	}
	if okID, err := sanitizeGTTPathSegment("job_2026-12-03.ok", "job_id"); err != nil || okID != "job_2026-12-03.ok" {
		t.Fatalf("合法路径段应放行: id=%s err=%v", okID, err)
	}
}

// TestGTTBatch2SongDetailResolvesURLInput 验证 Batch 2 歌曲详情传入完整分享链接时自动解析数字 ID 并请求正确路径。
func TestGTTBatch2SongDetailResolvesURLInput(t *testing.T) {
	gotPath := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code": 0,
			"data": map[string]interface{}{"song_id": "1901371647", "song_name": "测试歌曲"},
		})
	}))
	defer srv.Close()

	t.Setenv("GTT_INTERNAL_TOKEN", "test-s2s-token")
	t.Setenv("GTT_INTERNAL_BASE_URL", srv.URL)
	t.Setenv("GTT_CUTOVER_BATCH2_MODE", "on")

	handled, resp, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: srv.URL}, UpstreamAuthContext{
		AppID:  "wx_test",
		UserID: 7,
		OpenID: "ox_7",
	}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/u/song_detail",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"song_id": "https://music.163.com/song?id=1901371647"},
	})
	if !handled || err != nil || resp == nil {
		t.Fatalf("Batch 2 song_detail 链接入参应成功转发: handled=%v err=%v", handled, err)
	}
	if gotPath != "/internal/v1/songs/1901371647/metrics" {
		t.Fatalf("转发路径应解析为纯数字 ID，实际=%s", gotPath)
	}
}

// TestGTTAdapterFieldAlignmentRegressions 验证 P1-2 / P2-3 / P2-5 字段适配与定制榜摘要生成回归。
func TestGTTAdapterFieldAlignmentRegressions(t *testing.T) {
	// 1. 歌手盾汇总报告：total_hourly_play / total_song_count 映射到 last_hour_play / total_songs
	summary := map[string]interface{}{
		"code": 0,
		"data": map[string]interface{}{
			"is_abnormal":       true,
			"total_daily_play":  12345,
			"total_hourly_play": 678,
			"total_song_count":  15,
			"abnormal_count":    2,
		},
	}
	adaptGTTArtistShieldSummaryReport(summary)
	if summary["last_hour_play"] != float64(678) || summary["total_songs"] != 15 || summary["today_total_play"] != float64(12345) {
		t.Fatalf("歌手盾汇总报告字段映射缺失: %#v", summary)
	}

	// 2. 歌手盾单歌手报告：total_daily_play / total_hourly_play / artist_fans_diff / user_fans_diff
	artistRep := map[string]interface{}{
		"code": 0,
		"data": map[string]interface{}{
			"artist_name":       "测试歌手",
			"total_daily_play":  5000,
			"total_hourly_play": 320,
			"artist_fans_diff":  88,
			"user_fans_diff":    12,
		},
	}
	adaptGTTArtistShieldArtistReport(artistRep)
	if v1, _ := gttToInt(artistRep["today_total_play"]); v1 != 5000 {
		t.Fatalf("单歌手报告 today_total_play 映射缺失: %#v", artistRep)
	}
	if v2, _ := gttToInt(artistRep["hourly_play"]); v2 != 320 {
		t.Fatalf("单歌手报告 hourly_play 映射缺失: %#v", artistRep)
	}
	if v3, _ := gttToInt(artistRep["artist_fans_incr"]); v3 != 88 {
		t.Fatalf("单歌手报告 artist_fans_incr 映射缺失: %#v", artistRep)
	}
	if v4, _ := gttToInt(artistRep["user_fans_incr"]); v4 != 12 {
		t.Fatalf("单歌手报告 user_fans_incr 映射缺失: %#v", artistRep)
	}

	// 3. 收藏日报：user_playlists 的 user_name / user_avatar / yesterday_playlist_increment 映射
	dailyRep := map[string]interface{}{
		"code": 0,
		"data": map[string]interface{}{
			"artists": []interface{}{
				map[string]interface{}{"artist_id": "1", "artist_name": "歌手甲", "artist_avatar": "https://img/a.jpg", "yesterday_play": 999},
			},
			"user_playlists": []interface{}{
				map[string]interface{}{"user_id": "2", "user_name": "达人乙", "user_avatar": "https://img/u.jpg", "yesterday_playlist_increment": 456},
			},
		},
	}
	adaptGTTDailyReportData(dailyRep)
	dObj := dailyRep["data"].(map[string]interface{})
	artistItem := dObj["artists"].([]interface{})[0].(map[string]interface{})
	userPlItem := dObj["user_playlists"].([]interface{})[0].(map[string]interface{})
	if artistItem["cover_img_url"] != "https://img/a.jpg" {
		t.Fatalf("日报 artists 缺少 cover_img_url 映射: %#v", artistItem)
	}
	if incVal, _ := gttToInt(userPlItem["increment"]); userPlItem["name"] != "达人乙" || userPlItem["cover_img_url"] != "https://img/u.jpg" || incVal != 456 {
		t.Fatalf("日报 user_playlists 字段映射缺失: %#v", userPlItem)
	}

	// 4. 定制歌单榜摘要自动生成（P2-3）
	rankRow := models.GTTCustomPlaylistRank{
		RankID:    "rk_1",
		Name:      "达人飙升榜",
		Condition: `{"sort_by":"subscribed_increment","sort_order":"desc","creator_type":"unofficial","tags":["流行","说唱"],"min_play_incr":10000,"limit":500}`,
		Enabled:   true,
	}
	formatted := formatCustomPlaylistRankItem(rankRow, time.Now())
	if formatted["metric_label"] != "昨日收藏增量" || formatted["max_limit"] != 500 {
		t.Fatalf("定制榜 metric_label/max_limit 不符合预期: %#v", formatted)
	}
	condSum, _ := formatted["condition_summary"].(string)
	if !strings.Contains(condSum, "昨日收藏增量") || !strings.Contains(condSum, "达人歌单") || !strings.Contains(condSum, "流行") {
		t.Fatalf("定制榜 condition_summary 生成不完整: %q", condSum)
	}
}

// TestGTTBatch5DatesAndTraceSourcePermission 验证 P2-2 单传 end_date 归一化与今日/未来日期前置拦截。
func TestGTTBatch5DatesAndTraceSourcePermission(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	fixedNow := time.Date(2026, 12, 4, 10, 0, 0, 0, cst)

	dates1, err := normalizeGTTJobDatesAt(map[string]interface{}{"end_date": "2026-12-01"}, fixedNow)
	if err != nil || len(dates1) != 1 || dates1[0] != "2026-12-01" {
		t.Fatalf("仅传 end_date 时应展开为单日列表: got=(%v, %v)", dates1, err)
	}
	dates2, err := normalizeGTTJobDatesAt(map[string]interface{}{"start_date": "2026-11-29", "end_date": "2026-12-01"}, fixedNow)
	if err != nil || len(dates2) != 3 || dates2[0] != "2026-11-29" || dates2[2] != "2026-12-01" {
		t.Fatalf("起止日期区间展开异常: got=(%v, %v)", dates2, err)
	}
	if _, err := normalizeGTTJobDatesAt(map[string]interface{}{"date": "2026-12-04"}, fixedNow); err == nil {
		t.Fatalf("当天日期应被前置拦截，避免产生先扣后退流水")
	}
	if _, err := normalizeGTTJobDatesAt(map[string]interface{}{"date": "2026-12-05"}, fixedNow); err == nil {
		t.Fatalf("未来日期应被前置拦截")
	}
}

// TestGTTAuditRemediationsRegression 覆盖审计修复的全部核心回归点（P0-1/P0-2/P1-2/P1-4/P2-1/P2-2/P2-4）。
func TestGTTAuditRemediationsRegression(t *testing.T) {
	// 1. P0-1：/internal/v1/jobs 通用字段投影到前端 SDUI 历史列表消费字段
	traceResp := map[string]interface{}{
		"code":                   0,
		"available_report_count": 3,
		"reports": extractJobListItems(map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{
					"report_id":   "rpt_trace_1",
					"ability":     models.GTTAbilitySongTraceReport,
					"target_id":   "123456",
					"target_name": "夜曲",
					"item_count":  18,
					"start_date":  "2026-12-01",
					"status":      "ready",
				},
			},
		}),
	}
	adaptGTTSongTraceReportStatus(traceResp)
	traceItems := traceResp["reports"].([]interface{})
	firstTrace := traceItems[0].(map[string]interface{})
	if firstTrace["song_name"] != "夜曲" || firstTrace["song_id"] != "123456" {
		t.Fatalf("P0-1 溯源历史列表未补齐 song_name/song_id: %#v", firstTrace)
	}
	if cnt, _ := gttToInt(firstTrace["playlist_source_count"]); cnt != 18 {
		t.Fatalf("P0-1 溯源历史列表未补齐 playlist_source_count: %#v", firstTrace)
	}
	if firstTrace["date"] != "2026-12-01" {
		t.Fatalf("P0-1 溯源历史列表未补齐 date: %#v", firstTrace)
	}

	exportResp := map[string]interface{}{
		"code":                   0,
		"available_export_count": 2,
		"reports": extractJobListItems(map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{
					"report_id":   "rpt_exp_1",
					"ability":     models.GTTAbilityPlaylistExport,
					"target_id":   "888999",
					"target_name": "华语经典歌单",
					"item_count":  50,
					"dates":       []interface{}{"2026-12-02"},
					"status":      "ready",
				},
			},
		}),
	}
	adaptGTTPlaylistExportStatus(exportResp)
	exportTasks := exportResp["tasks"].([]interface{})
	firstExport := exportTasks[0].(map[string]interface{})
	if firstExport["playlist_name"] != "华语经典歌单" || firstExport["name"] != "华语经典歌单" || firstExport["playlist_id"] != "888999" {
		t.Fatalf("P0-1 歌单导出历史列表未补齐 playlist_name/name/playlist_id: %#v", firstExport)
	}

	// 2. P0-2：定制榜 allow_date_switch 提升至顶层 + 07:00 CST 切日
	customData := map[string]interface{}{
		"code": 0,
		"rank": map[string]interface{}{
			"rank_id":           "rk_99",
			"name":              "VIP 定制榜",
			"allow_date_switch": true,
		},
		"items": []interface{}{},
	}
	adaptGTTCustomPlaylistRanksData(customData)
	if allow, ok := customData["allow_date_switch"].(bool); !ok || !allow {
		t.Fatalf("P0-2 allow_date_switch 未提升至顶层: %#v", customData)
	}
	cst := time.FixedZone("CST", 8*3600)
	if d := latestGTTCustomRankDate(time.Date(2026, 12, 4, 6, 30, 0, 0, cst)); d != "2026-12-02" {
		t.Fatalf("P0-2 07:00 前 latest_date 应为前天 2026-12-02，实际 %s", d)
	}
	if d := latestGTTCustomRankDate(time.Date(2026, 12, 4, 8, 0, 0, 0, cst)); d != "2026-12-03" {
		t.Fatalf("P0-2 07:00 后 latest_date 应为昨天 2026-12-03，实际 %s", d)
	}

	// 3. P1-2：孤儿 job.failed 5 分钟宽限窗口判定
	now := time.Now()
	if shouldIgnoreOrphanJobFailed(now.Add(-2*time.Minute), now.Add(-2*time.Minute).Unix(), now) {
		t.Fatalf("P1-2 宽限窗口内不应忽略 job.failed")
	}
	if !shouldIgnoreOrphanJobFailed(now.Add(-6*time.Minute), now.Unix(), now) {
		t.Fatalf("P1-2 超过 5 分钟宽限窗口应按孤儿事件幂等忽略")
	}

	// 4. P1-4：歌手盾 both 订阅仅勾选单个模板时只开启对应事件
	enDaily, enAlert, resolved := resolveArtistShieldSubscribeTargets("both", []string{gttAlertTmplID})
	if enDaily || !enAlert || len(resolved) != 1 || resolved[0] != gttAlertTmplID {
		t.Fatalf("P1-4 仅勾选告警模板时不应误开日报开关: daily=%v alert=%v tmpls=%v", enDaily, enAlert, resolved)
	}
	enDaily2, enAlert2, resolved2 := resolveArtistShieldSubscribeTargets("both", nil)
	if !enDaily2 || !enAlert2 || len(resolved2) != 2 {
		t.Fatalf("P1-4 未传 template_ids 且 type=both 时应回退双开: daily=%v alert=%v tmpls=%v", enDaily2, enAlert2, resolved2)
	}

	// 5. P2-1：跨类型报告 ability 校验
	if err := verifyGTTJobResponseAbility(map[string]interface{}{"ability": models.GTTAbilityPlaylistExport}, models.GTTAbilitySongTraceReport); err == nil {
		t.Fatalf("P2-1 溯源详情路由命中导出报告时应拒绝")
	}
	if err := verifyGTTJobResponseAbility(map[string]interface{}{"ability": models.GTTAbilitySongTraceReport}, models.GTTAbilitySongTraceReport); err != nil {
		t.Fatalf("P2-1 同类型报告应通过校验: %v", err)
	}

	// 6. P2-2：未来生效 VIP 拦截 + song_trend_detail 中文名 + 无 expire_time 权限判无效
	futureStart := now.Add(2 * time.Hour)
	futureExp := now.Add(48 * time.Hour)
	futureVIP := models.GTTUserVIP{IsVIP: true, VIPStartTime: &futureStart, VIPExpireTime: &futureExp}
	if futureVIP.IsActiveAt(now) {
		t.Fatalf("P2-2 未到 VIPStartTime 的 VIP 不应提前生效")
	}
	if gttAccessDisplayName(models.GTTAccessSongTrendDetail) != "歌曲趋势详情" {
		t.Fatalf("P2-2 song_trend_detail 缺少中文显示名映射")
	}
	userInfo := map[string]interface{}{
		"code": 0,
		"access_list": []interface{}{
			map[string]interface{}{
				"name":       models.GTTAccessSongTrendDetail,
				"start_time": now.Add(-time.Hour).Format(time.RFC3339),
			},
		},
	}
	adaptGTTUserInfo(userInfo)
	accArr := userInfo["access_list"].([]interface{})
	acc0 := accArr[0].(map[string]interface{})
	if acc0["display_name"] != "歌曲趋势详情" {
		t.Fatalf("P2-2 access_list 未映射中文名: %#v", acc0)
	}
	if valid, _ := acc0["is_valid"].(bool); valid {
		t.Fatalf("P2-2 缺少 expire_time 的权限点应判无效以对齐后端: %#v", acc0)
	}

	// 7. P2-4：/internal/v1/metrics/batch 30s 短缓存命中与防污染隔离
	hits := 0
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"songs":[{"song_id":"s1","yesterday_play":100}]}}`))
	}))
	defer mockSrv.Close()
	c := NewGTTInternalClient(mockSrv.URL)
	c.Token = "test-tok"
	reqBody := map[string]interface{}{"song_ids": []string{"s1"}}
	m1, err := fetchGTTMetricsBatchCached(context.Background(), c, models.GTTFavoriteTypeSong, "songs", "2026-12-03", []string{"s1"}, reqBody)
	if err != nil || hits != 1 {
		t.Fatalf("P2-4 首次查 metrics/batch 应命中下游 1 次: hits=%d err=%v", hits, err)
	}
	// 故意修改返回 map，验证不会污染缓存
	m1["s1"]["yesterday_play"] = 999999
	m2, err := fetchGTTMetricsBatchCached(context.Background(), c, models.GTTFavoriteTypeSong, "songs", "2026-12-03", []string{"s1"}, reqBody)
	if err != nil || hits != 1 {
		t.Fatalf("P2-4 二次查询应命中 30s 短缓存不穿透下游: hits=%d err=%v", hits, err)
	}
	if v, _ := gttToInt(m2["s1"]["yesterday_play"]); v != 100 {
		t.Fatalf("P2-4 缓存返回未深拷贝隔离导致状态污染: got=%v", m2["s1"]["yesterday_play"])
	}
}

// TestGTTAuditFixRegressionsUnit 无外置 DB 依赖的审计修复回归测试（每次 go test ./... 均必执行）。
func TestGTTAuditFixRegressionsUnit(t *testing.T) {
	appID := "wx_audit_unit"

	// 1. 全量直切模式与 GTT_CUTOVER_FORCE_OFF 应急熔断
	if IsGTTCutoverForceOff() {
		t.Fatalf("默认未设置 GTT_CUTOVER_FORCE_OFF 时应为 false")
	}
	t.Setenv("GTT_CUTOVER_FORCE_OFF", "true")
	if !IsGTTCutoverForceOff() {
		t.Fatalf("设置 GTT_CUTOVER_FORCE_OFF=true 必须熔断")
	}
	t.Setenv("GTT_CUTOVER_FORCE_OFF", "")

	// 2. P1-3：通过 GTT_INTERNAL_BASE_URL 配置内网/loopback 地址时自动允许内网直连（不受公网 SSRF 拦截）
	mockGTT := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
	}))
	defer mockGTT.Close()

	prevAllow := allowPrivateDialInTests
	allowPrivateDialInTests = false
	defer func() { allowPrivateDialInTests = prevAllow }()
	t.Setenv("GTT_INTERNAL_BASE_URL", mockGTT.URL)
	t.Setenv("GTT_INTERNAL_TOKEN", "audit-tok")
	cli := NewGTTInternalClient("")
	if !cli.AllowPrivateHost {
		t.Fatalf("P1-3 环境变量 GTT_INTERNAL_BASE_URL 应自动允许内网拨号")
	}
	if _, err := cli.DoJSON(context.Background(), http.MethodGet, "/internal/v1/healthz", nil, nil); err != nil {
		t.Fatalf("P1-3 内网直连调用不应被 SSRF 拦截: %v", err)
	}

	// 3. P0-3：收藏日报适配层双向兼容 user_playlist_total_increment / artist_total_play
	dr := map[string]interface{}{
		"summary": map[string]interface{}{
			"song_total_play":          int64(100),
			"playlist_total_increment": int64(200),
			"artist_total_increment":   int64(300),
			"user_playlist_total_incr": int64(400),
			"total_yesterday_play":     int64(1000),
		},
	}
	adaptGTTDailyReportData(dr)
	if v, _ := gttToInt(dr["user_playlist_total_increment"]); v != 400 {
		t.Fatalf("P0-3 adaptGTTDailyReportData 未补齐 user_playlist_total_increment: %#v", dr)
	}
	if v, _ := gttToInt(dr["artist_total_play"]); v != 300 {
		t.Fatalf("P0-3 adaptGTTDailyReportData 未补齐 artist_total_play: %#v", dr)
	}

	// 4. P1-1：adaptGTTUserInfo 对缺少 vip_expire_time 或未到 vip_start_time 的 VIP 均判为无效
	noExpInfo := map[string]interface{}{"code": 0, "is_vip": true}
	adaptGTTUserInfo(noExpInfo)
	if v, _ := noExpInfo["is_vip"].(bool); v {
		t.Fatalf("P1-1 缺少 vip_expire_time 的响应在适配层应判为无效 VIP")
	}
	futureVIPInfo := map[string]interface{}{
		"code":            0,
		"is_vip":          true,
		"vip_start_time":  time.Now().Add(2 * time.Hour).Format(time.RFC3339),
		"vip_expire_time": time.Now().Add(48 * time.Hour).Format(time.RFC3339),
	}
	adaptGTTUserInfo(futureVIPInfo)
	if v, _ := futureVIPInfo["is_vip"].(bool); v {
		t.Fatalf("P1-1 未到 vip_start_time 的 VIP 在适配层应判为无效")
	}

	// 5. P1-6：推广 Tab 过滤未激活项、按 order 排序及无配置 6 Tab 兜底
	filteredTabs := filterAndSortGTTPromotionTabs([]interface{}{
		map[string]interface{}{"tab_name": "B", "order": 2, "is_active": true},
		map[string]interface{}{"tab_name": "OFF", "order": 1, "is_active": false},
		map[string]interface{}{"tab_name": "A", "order": 1, "is_active": true},
	})
	if len(filteredTabs) != 2 || filteredTabs[0].(map[string]interface{})["tab_name"] != "A" {
		t.Fatalf("P1-6 推广 Tab 过滤排序不符合预期: %#v", filteredTabs)
	}
	promoCfg, err := GetGTTPromotionConfigLocal(appID, "")
	if err != nil {
		t.Fatalf("P1-6 读取默认推广配置失败: %v", err)
	}
	if dataObj, _ := promoCfg["data"].(map[string]interface{}); len(dataObj["tabs"].([]interface{})) != 6 {
		t.Fatalf("P1-6 无库配置时应返回原版 6 个默认推广 Tab: %#v", promoCfg)
	}

	// 6. P1-7：历史异构 last_sent_time 兼容解码（int32 秒 / int64 秒 / int64 毫秒 / primitive.DateTime / 字符串）
	if ts := parseLegacySubscriptionLastSentTime(int32(1700000000)); ts == nil || ts.Unix() != 1700000000 {
		t.Fatalf("P1-7 int32 秒时间戳解码失败: %v", ts)
	}
	if ts := parseLegacySubscriptionLastSentTime(int64(1700000000000)); ts == nil || ts.Unix() != 1700000000 {
		t.Fatalf("P1-7 int64 毫秒时间戳解码失败: %v", ts)
	}
	if ts := parseLegacySubscriptionLastSentTime(primitive.NewDateTimeFromTime(time.Unix(1700000000, 0).UTC())); ts == nil || ts.Unix() != 1700000000 {
		t.Fatalf("P1-7 primitive.DateTime 解码失败: %v", ts)
	}
	if ts := parseLegacySubscriptionLastSentTime("2026-12-03T11:00:00Z"); ts == nil || ts.Year() != 2026 {
		t.Fatalf("P1-7 RFC3339 字符串时间戳解码失败: %v", ts)
	}

	// 7. P2-1：模板 ID 白名单校验
	if !IsAllowedGTTTemplateID(gttDailyReportTmplID) || !IsAllowedGTTTemplateID(gttAlertTmplID) || !IsAllowedGTTTemplateID(gttTmplTaskComplete) || IsAllowedGTTTemplateID("evil_fake_template_id") {
		t.Fatalf("P2-1 模板 ID 白名单校验异常")
	}

	// 8. P1-5：按歌曲维度 1 小时冷却隔离（歌曲 A 冷却不影响歌曲 B）
	markGTTShieldSongCooldown(context.Background(), 987654, "song_A")
	if !isGTTShieldSongInCooldown(context.Background(), 987654, "song_A") {
		t.Fatalf("P1-5 歌曲 A 应进入 1 小时冷却")
	}
	if isGTTShieldSongInCooldown(context.Background(), 987654, "song_B") {
		t.Fatalf("P1-5 歌曲 A 冷却不应影响歌曲 B")
	}
}

// TestGTTAuditFixRegressionsWithDB 依赖 PG 验收库的端到端回归测试（覆盖定时零穿透、日报四类求和与全量权益覆盖）。
func TestGTTAuditFixRegressionsWithDB(t *testing.T) {
	dialect, err := db.AcceptanceDialect()
	if err != nil {
		t.Fatal(err)
	}
	if dialect == "" {
		t.Skip("设置 ACCEPTANCE_DB=pg 执行切流审计修复持久化验收")
	}
	cfg, err := db.AcceptanceTestConfig(filepath.Join("..", "config.yaml"))
	if err != nil {
		t.Fatalf("读取验收配置失败: %v", err)
	}
	testDB, cleanup, err := db.OpenAcceptanceTestDB(cfg, dialect)
	if err != nil {
		t.Fatalf("创建临时验收库失败: %v", err)
	}
	defer cleanup()

	prevDB := db.DB
	db.DB = testDB
	defer func() { db.DB = prevDB }()

	if err := testDB.AutoMigrate(
		&models.User{},
		&models.GTTUserVIP{},
		&models.GTTUserAccessGrant{},
		&models.GTTFavorite{},
		&models.GTTCustomPlaylistRank{},
		&models.GTTArtistShieldTarget{},
	); err != nil {
		t.Fatalf("迁移验收表失败: %v", err)
	}

	appID := "wx_audit_db_test"
	u := models.User{AppID: appID, WechatOpenID: "openid_audit_db_1", PhoneNumber: "13800008889", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := testDB.Create(&u).Error; err != nil {
		t.Fatalf("创建测试用户失败: %v", err)
	}

	// 1. 全局 GTT_CUTOVER_FORCE_OFF=true 熔断态下，后台定时预热与歌手盾过期巡检绝不得触碰下游 gtt_bk
	downstreamHits := 0
	mockGTT := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downstreamHits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
	}))
	defer mockGTT.Close()

	t.Setenv("GTT_INTERNAL_BASE_URL", mockGTT.URL)
	t.Setenv("GTT_INTERNAL_TOKEN", "audit-tok")
	t.Setenv("GTT_COOKIE_ENC_KEY", "0123456789abcdef0123456789abcdef")

	futureExp := time.Now().Add(24 * time.Hour)
	_ = testDB.Create(&models.GTTCustomPlaylistRank{
		AppID: appID, RankID: "cr_audit_off_1", UserID: u.ID, Name: "定制榜",
		Condition: `{"sort_by":"play_count_increment","max_limit":50}`, Enabled: true, ExpireTime: &futureExp,
	}).Error
	cipher, _ := EncryptGTTCookie("MUSIC_U=test_cookie_val")
	_ = testDB.Create(&models.GTTArtistShieldTarget{
		AppID: appID, UserID: u.ID, ArtistID: "artist_999", ArtistName: "测试歌手",
		CookieCiphertext: cipher, CookieStatus: "active", Enabled: true,
	}).Error

	t.Setenv("GTT_CUTOVER_FORCE_OFF", "true")
	if warmed, err := WarmGTTActiveCustomRanks(context.Background(), appID); err != nil || warmed != 0 || downstreamHits != 0 {
		t.Fatalf("FORCE_OFF 时不应向 gtt_bk 发起预热: warmed=%d hits=%d err=%v", warmed, downstreamHits, err)
	}
	ReconcileExpiredArtistShieldTargets(context.Background())
	if downstreamHits != 0 {
		t.Fatalf("FORCE_OFF 时不应向 gtt_bk 同步停用歌手盾目标: hits=%d", downstreamHits)
	}
	t.Setenv("GTT_CUTOVER_FORCE_OFF", "")

	// 2. P0-3：收藏日报四类总增量求和 + user_playlist_total_increment 字段对齐
	metricsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"songs":[{"song_id":"s1","yesterday_play":100}],"playlists":[{"playlist_id":"p1","increment":200}],"artists":[{"artist_id":"a1","yesterday_play":300}],"user_playlists":[{"user_id":"up1","increment":400}]}}`))
	}))
	defer metricsSrv.Close()
	_ = testDB.Create(&models.GTTFavorite{AppID: appID, UserID: u.ID, FavType: models.GTTFavoriteTypeSong, TargetID: "s1"}).Error
	_ = testDB.Create(&models.GTTFavorite{AppID: appID, UserID: u.ID, FavType: models.GTTFavoriteTypePlaylist, TargetID: "p1"}).Error
	_ = testDB.Create(&models.GTTFavorite{AppID: appID, UserID: u.ID, FavType: models.GTTFavoriteTypeArtist, TargetID: "a1"}).Error
	_ = testDB.Create(&models.GTTFavorite{AppID: appID, UserID: u.ID, FavType: models.GTTFavoriteTypeUserPlaylist, TargetID: "up1"}).Error
	mCli := &GTTInternalClient{BaseURL: metricsSrv.URL, Token: "t", AllowPrivateHost: true}
	dr, err := BuildGTTDailyReportData(context.Background(), mCli, appID, u.ID, "2026-12-03")
	if err != nil {
		t.Fatalf("P0-3 组装收藏日报失败: %v", err)
	}
	adaptGTTDailyReportData(dr)
	if totalPlay, _ := gttToInt(dr["total_yesterday_play"]); totalPlay != 1000 {
		t.Fatalf("P0-3 total_yesterday_play 应为四类之和 1000，实际 %v", dr["total_yesterday_play"])
	}
	if uplIncr, _ := gttToInt(dr["user_playlist_total_increment"]); uplIncr != 400 {
		t.Fatalf("P0-3 user_playlist_total_increment 字段缺失或错误: %v", dr["user_playlist_total_increment"])
	}

	// 3. P1-1：/mini/u/info 在本库无 VIP/权限记录时必须全量覆盖清除 gtt_bk 残留旧权限
	legacyResp := map[string]interface{}{
		"code":            0,
		"is_vip":          true,
		"vip_expire_time": time.Now().Add(48 * time.Hour).Format(time.RFC3339),
		"access_list":     []interface{}{map[string]interface{}{"name": models.GTTAccessArtistShield}},
	}
	overlaid := OverlayGTTUserInfoWithLocalEntitlements(appID, u.ID, legacyResp).(map[string]interface{})
	if v, _ := overlaid["is_vip"].(bool); v {
		t.Fatalf("P1-1 本地无 VIP 记录时不应残留 gtt_bk 旧 is_vip=true")
	}
	if _, hasExp := overlaid["vip_expire_time"]; hasExp {
		t.Fatalf("P1-1 本地无 VIP 记录时应清除旧 vip_expire_time")
	}
	if acc, _ := overlaid["access_list"].([]interface{}); len(acc) != 0 {
		t.Fatalf("P1-1 本地无权限点记录时应清空旧 access_list，实际 %#v", acc)
	}

	// 4. P1-3：显式手动/迁移预热（respectCutoverFlag=false）在 Batch 4 关闭态仍应向 gtt_bk 发起预热
	prevAllow := allowPrivateDialInTests
	allowPrivateDialInTests = true
	defer func() { allowPrivateDialInTests = prevAllow }()
	warmedManual, err := WarmGTTActiveCustomRanksWithOptions(context.Background(), appID, false)
	if err != nil || warmedManual != 1 || downstreamHits != 1 {
		t.Fatalf("P1-3 显式预热应忽略 Batch 4 开关并预热 1 条，实际 warmed=%d hits=%d err=%v", warmedManual, downstreamHits, err)
	}

	// 5. P1-2：bindGTTPreConsumeLedgerRefID 必须回写 gtt_quota_ledgers.ref_id 列（非不存在的 biz_id）
	if err := testDB.AutoMigrate(&models.GTTQuotaAccount{}, &models.GTTQuotaLedger{}); err != nil {
		t.Fatalf("迁移配额表失败: %v", err)
	}
	quotaSvc := NewGTTQuotaService()
	if _, _, err := quotaSvc.GrantQuota(appID, u.ID, models.GTTAbilitySongTraceReport, 2, "grant", "init", "grant:audit:refid", "admin", "测试发放"); err != nil {
		t.Fatalf("发放测试配额失败: %v", err)
	}
	if _, err := quotaSvc.ConsumeQuota(appID, u.ID, models.GTTAbilitySongTraceReport, 1, "req-pre-1", "consume:pre:req-pre-1", "测试预扣"); err != nil {
		t.Fatalf("预扣测试配额失败: %v", err)
	}
	bindGTTPreConsumeLedgerRefID(appID, "req-pre-1", "job-real-999")
	var ledger models.GTTQuotaLedger
	if err := testDB.Where("app_id = ? AND idempotency_key = ?", appID, "consume:pre:req-pre-1").First(&ledger).Error; err != nil {
		t.Fatalf("查询预扣流水失败: %v", err)
	}
	if ledger.RefID != "job-real-999" {
		t.Fatalf("P1-2 预扣流水 ref_id 未回写为真实 jobID: got=%q", ledger.RefID)
	}
}

// TestGTTAuditRemediationRound2Unit 针对红队审计修复项的无 DB 单元测试（P0-1 Webhook 地址隔离、P2-4 老报告特征区分）。
func TestGTTAuditRemediationRound2Unit(t *testing.T) {
	// 1. P0-1：仅配置公网 PUBLIC_BASE_URL 时，gttWebhookCallbackURL 必须返回空串，绝不覆盖下游内网 webhook_url
	prevCfg := config.Cfg
	defer func() { config.Cfg = prevCfg }()

	config.Cfg = &config.Config{
		PublicBaseURL:         "https://public.example.com",
		GTTWebhookCallbackURL: "",
	}
	if got := gttWebhookCallbackURL(); got != "" {
		t.Fatalf("P0-1 未显式配置 GTT_WEBHOOK_CALLBACK_URL 时不得回退公网 PublicBaseURL，实际返回 %q", got)
	}

	config.Cfg = &config.Config{
		PublicBaseURL:         "https://public.example.com",
		GTTWebhookCallbackURL: "http://127.0.0.1:8080/internal/webhooks/gtt",
	}
	if got := gttWebhookCallbackURL(); got != "http://127.0.0.1:8080/internal/webhooks/gtt" {
		t.Fatalf("P0-1 显式配置内网 GTT_WEBHOOK_CALLBACK_URL 时应原样返回，实际 %q", got)
	}

	// 2. P0-1 真实跨仓契约回归：使用与 gtt_bk 1:1 一致的 SongTraceReport / PlaylistExportReport 结构校验
	realExportResp := map[string]interface{}{
		"report_id":     "exp_001",
		"playlist_id":   "2829883282",
		"playlist_name": "测试歌单",
		"dates":         []interface{}{"2026-12-03"},
		"summary":       map[string]interface{}{"date_count": 1, "track_item_count": 50},
		"days":          []interface{}{map[string]interface{}{"date": "2026-12-03"}},
	}
	if err := verifyGTTJobResponseAbility(realExportResp, models.GTTAbilitySongTraceReport); err == nil {
		t.Fatalf("P0-1 用歌曲溯源详情接口查真实歌单导出报告应返回 FORBIDDEN")
	}
	if err := verifyGTTJobResponseAbility(realExportResp, models.GTTAbilityPlaylistExport); err != nil {
		t.Fatalf("P0-1 正常查真实歌单导出报告不应被拦: %v", err)
	}

	// 真实 gtt_bk SongTraceReport 顶层无 ability、无顶层 song_id（在 song_info.song_id 中），且始终包含顶层 days 字段
	realTraceResp := map[string]interface{}{
		"report_id": "trace_001",
		"date":      "2026-12-03",
		"dates":     []interface{}{"2026-12-03"},
		"song_info": map[string]interface{}{
			"song_id":   "186016",
			"song_name": "晴天",
		},
		"summary":          map[string]interface{}{"playlist_source_count": 12},
		"playlist_sources": []interface{}{},
		"days":             []interface{}{map[string]interface{}{"date": "2026-12-03"}},
	}
	if err := verifyGTTJobResponseAbility(realTraceResp, models.GTTAbilityPlaylistExport); err == nil {
		t.Fatalf("P0-1 用歌单导出详情接口查真实歌曲溯源报告应返回 FORBIDDEN")
	}
	if err := verifyGTTJobResponseAbility(realTraceResp, models.GTTAbilitySongTraceReport); err != nil {
		t.Fatalf("P0-1 正常查真实歌曲溯源报告（含 days 且无顶层 song_id）绝不应被误拦: %v", err)
	}
}

// TestGTTAuditRound3FullRemediationUnit 覆盖端到端详单归属/类型隔离、唯一键识别、JSONB 归一、前缀签名与非法输入前置校验。
func TestGTTAuditRound3FullRemediationUnit(t *testing.T) {
	prevAllow := allowPrivateDialInTests
	allowPrivateDialInTests = true
	defer func() { allowPrivateDialInTests = prevAllow }()

	// 1. P0-1 & P1-1：登录态与公开态详情路由对真实 gtt_bk SongTraceReport / PlaylistExportReport 双向隔离与 Fail-Closed IDOR 校验
	detailSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/jobs/job_trace_real":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"job_id":    "job_trace_real",
					"report_id": "job_trace_real",
					"actor_id":  "hkm:wx_r3:101",
					"ability":   models.GTTAbilitySongTraceReport,
					"status":    "ready",
				},
			})
		case "/internal/v1/jobs/job_trace_other":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"job_id":    "job_trace_other",
					"report_id": "job_trace_other",
					"actor_id":  "hkm:wx_r3:999",
					"ability":   models.GTTAbilitySongTraceReport,
					"status":    "ready",
				},
			})
		case "/internal/v1/jobs/job_trace_no_owner":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"job_id":    "job_trace_no_owner",
					"report_id": "job_trace_no_owner",
					"ability":   models.GTTAbilitySongTraceReport,
					"status":    "ready",
				},
			})
		case "/internal/v1/jobs/job_trace_real/result":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"report_id":        "job_trace_real",
					"date":             "2026-12-03",
					"dates":            []string{"2026-12-03"},
					"song_info":        map[string]interface{}{"song_id": "186016", "song_name": "晴天"},
					"summary":          map[string]interface{}{"playlist_source_count": 3},
					"playlist_sources": []interface{}{},
					"days":             []interface{}{map[string]interface{}{"date": "2026-12-03"}},
				},
			})
		case "/internal/v1/jobs/job_export_real/result":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"report_id":     "job_export_real",
					"playlist_id":   "2829883282",
					"playlist_name": "测试歌单",
					"dates":         []string{"2026-12-03"},
					"summary":       map[string]interface{}{"date_count": 1},
					"days":          []interface{}{map[string]interface{}{"date": "2026-12-03"}},
				},
			})
		case "/internal/v1/utils/resolve-id":
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code":    40002,
				"message": "无法从输入中提取有效的ID",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer detailSrv.Close()

	t.Setenv("GTT_INTERNAL_TOKEN", "r3-token")
	t.Setenv("GTT_INTERNAL_BASE_URL", detailSrv.URL)

	auth := UpstreamAuthContext{AppID: "wx_r3", UserID: 101, OpenID: "ox_r3"}
	// 登录态溯源详情命中本人真实溯源报告应放行
	if handled, res, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: detailSrv.URL}, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/u/song_trace_report/detail",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"report_id": "job_trace_real"},
	}); !handled || err != nil || res == nil {
		t.Fatalf("登录态查本人真实溯源报告应放行，实际 handled=%v err=%v", handled, err)
	}
	// 登录态溯源详情越权查他人历史报告必须返回 FORBIDDEN
	if handled, _, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: detailSrv.URL}, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/u/song_trace_report/detail",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"report_id": "job_trace_other"},
	}); !handled || !isGTTDomainErrorCode(err, "FORBIDDEN") {
		t.Fatalf("P1-1 登录态越权查他人历史报告应返回 FORBIDDEN，实际 handled=%v err=%v", handled, err)
	}
	// 登录态溯源详情查无归属人（空 actor_id）历史报告必须 Fail-Closed 返回 FORBIDDEN
	if handled, _, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: detailSrv.URL}, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/u/song_trace_report/detail",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"report_id": "job_trace_no_owner"},
	}); !handled || !isGTTDomainErrorCode(err, "FORBIDDEN") {
		t.Fatalf("P1-1 缺少 actor_id 的历史报告在 /u/ 接口应 Fail-Closed 返回 FORBIDDEN，实际 handled=%v err=%v", handled, err)
	}
	// 公开态溯源详情查歌单导出报告应被拒绝
	if handled, _, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: detailSrv.URL}, UpstreamAuthContext{AppID: "wx_r3"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/song_trace_report/detail",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"report_id": "job_export_real"},
	}); !handled || !isGTTDomainErrorCode(err, "FORBIDDEN") {
		t.Fatalf("P0-1 公开态溯源详情混查导出报告应返回 FORBIDDEN，实际 handled=%v err=%v", handled, err)
	}
	// 公开态歌单导出详情查真实导出报告应放行，混查溯源报告应拒绝
	if handled, res, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: detailSrv.URL}, UpstreamAuthContext{AppID: "wx_r3"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/playlist_export/detail",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"report_id": "job_export_real"},
	}); !handled || err != nil || res == nil {
		t.Fatalf("P0-1 公开态查真实歌单导出报告应放行，实际 handled=%v err=%v", handled, err)
	}
	if handled, _, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: detailSrv.URL}, UpstreamAuthContext{AppID: "wx_r3"}, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/playlist_export/detail",
		Method:   http.MethodGet,
		Query:    map[string]interface{}{"report_id": "job_trace_real"},
	}); !handled || !isGTTDomainErrorCode(err, "FORBIDDEN") {
		t.Fatalf("P0-1 公开态导出详情混查溯源报告应返回 FORBIDDEN，实际 handled=%v err=%v", handled, err)
	}

	// 2. P1-5：NormalizeJSONBObject / NormalizeJSONBArray 必须将 "null" 归一化为空对象/空数组
	if got := models.NormalizeJSONBObject("null"); got != "{}" {
		t.Fatalf("P1-5 NormalizeJSONBObject(\"null\") 应返回 {}，实际=%q", got)
	}
	if got := models.NormalizeJSONBArray(" null "); got != "[]" {
		t.Fatalf("P1-5 NormalizeJSONBArray(\" null \") 应返回 []，实际=%q", got)
	}

	// 3. P1-2：唯一键冲突识别（兼容 PostgreSQL SQLSTATE 23505）
	if !isGTTUniqueViolationErr(errors.New("ERROR: duplicate key value violates unique constraint \"ux_gtt_sub_auth_delivery\" (SQLSTATE 23505)")) {
		t.Fatalf("P1-2 应正确识别 PostgreSQL 23505 唯一约束冲突")
	}
	if isGTTUniqueViolationErr(errors.New("connection refused")) {
		t.Fatalf("P1-2 不应将普通连接错误误判为唯一约束冲突")
	}

	// 4. P2-1：GTT_INTERNAL_BASE_URL 带路径前缀时，HMAC 签名路径必须包含完整路径前缀
	const hmacSec = "prefix-hmac-secret"
	var gotPrefixedPath, gotPrefixedTS, gotPrefixedSig string
	prefixSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPrefixedPath = r.URL.Path
		gotPrefixedTS = r.Header.Get("X-Timestamp")
		gotPrefixedSig = r.Header.Get("X-Signature")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
	}))
	defer prefixSrv.Close()

	prefixCli := &GTTInternalClient{
		BaseURL:          prefixSrv.URL + "/gtt",
		Token:            "tok",
		HMACSecret:       hmacSec,
		AllowPrivateHost: true,
		Transport:        prefixSrv.Client().Transport,
	}
	if _, err := prefixCli.DoJSON(context.Background(), http.MethodGet, "/internal/v1/healthz", nil, nil); err != nil {
		t.Fatalf("P2-1 带前缀 S2S 调用失败: %v", err)
	}
	wantSig := ComputeGTTInternalSignature(hmacSec, http.MethodGet, "/gtt/internal/v1/healthz", gotPrefixedTS, nil)
	if gotPrefixedPath != "/gtt/internal/v1/healthz" || gotPrefixedSig != wantSig {
		t.Fatalf("P2-1 带前缀签名路径不一致: path=%s gotSig=%s wantSig=%s", gotPrefixedPath, gotPrefixedSig, wantSig)
	}

	// 5. P2-4：歌单导出传入非法非数字文本应前置返回 400 INVALID_ARGUMENT，不触发配额扣减与下游调用
	if handled, _, err := TryDispatchGTTCutoverCall(context.Background(), APIUpstreamConfig{BaseURL: detailSrv.URL}, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/u/playlist_export/create",
		Method:   http.MethodPost,
		Body:     map[string]interface{}{"playlist_id": "invalid_text_without_id", "date": "2026-12-03"},
	}); !handled || !isGTTDomainErrorCode(err, "INVALID_ARGUMENT") {
		t.Fatalf("P2-4 歌单导出非法分享文本应前置拦截返回 INVALID_ARGUMENT，实际 handled=%v err=%v", handled, err)
	}
}

func TestGTTAuditRound4RemediationsUnit(t *testing.T) {
	// 1. P1-2：缓存命中判定 helper 必须精确识别 from_cache 布尔标志
	if !isGTTResponseFromCache(map[string]interface{}{"from_cache": true}) {
		t.Fatalf("P1-2 from_cache=true 应判定为缓存命中")
	}
	if isGTTResponseFromCache(map[string]interface{}{"from_cache": false}) || isGTTResponseFromCache(map[string]interface{}{}) || isGTTResponseFromCache(nil) {
		t.Fatalf("P1-2 非 true 场景不应误判为缓存命中")
	}

	// 2. P1-1：切流前历史旧报告登录态 /u/ 归属校验采用 Fail-Closed，拦截他人与空归属报告，仅放行本人
	if err := verifyGTTLegacyReportActorOwnership(map[string]interface{}{"user_uid": "legacy_other"}, "legacy_me"); !isGTTDomainErrorCode(err, "FORBIDDEN") {
		t.Fatalf("P1-1 他人历史报告应返回 FORBIDDEN，实际: %v", err)
	}
	if err := verifyGTTLegacyReportActorOwnership(map[string]interface{}{"meta": map[string]interface{}{"actor_id": "legacy_other"}}, "legacy_me"); !isGTTDomainErrorCode(err, "FORBIDDEN") {
		t.Fatalf("P1-1 meta.actor_id 归属不匹配应返回 FORBIDDEN，实际: %v", err)
	}
	if err := verifyGTTLegacyReportActorOwnership(map[string]interface{}{"report_id": "no_owner"}, "legacy_me"); !isGTTDomainErrorCode(err, "FORBIDDEN") {
		t.Fatalf("P1-1 缺少归属人信息的报告应 Fail-Closed 返回 FORBIDDEN，实际: %v", err)
	}
	if err := verifyGTTLegacyReportActorOwnership(map[string]interface{}{"user_uid": "legacy_me"}, "legacy_me"); err != nil {
		t.Fatalf("P1-1 本人历史报告应正常放行，实际: %v", err)
	}

	// 3. P0-2：网关 502/504 非 JSON 与服务端 50001 异常均须判定为不确定态触发二次查单，仅明确 4xx 业务拒单直接退额
	if !isGTTUncertainTransportErr(domainError("UPSTREAM_ERROR", "gtt_bk 内部接口返回非 JSON 异常（HTTP 504）")) {
		t.Fatalf("P0-2 HTTP 504 非 JSON 必须判为不确定传输异常以防误退额白嫖")
	}
	if !isGTTUncertainTransportErr(domainError("UPSTREAM_ERROR", "gtt_bk 内部接口返回非 JSON 异常（HTTP 502）")) {
		t.Fatalf("P0-2 HTTP 502 非 JSON 必须判为不确定传输异常")
	}
	if !isGTTUncertainTransportErr(domainError("UNAVAILABLE", "上游暂不可用")) {
		t.Fatalf("P0-2 UNAVAILABLE 必须判为不确定传输异常")
	}
	if isGTTUncertainTransportErr(domainError("INVALID_ARGUMENT", "日期非法")) {
		t.Fatalf("P0-2 明确的 400 INVALID_ARGUMENT 业务拒单应返回 false 允许立刻退额")
	}
	if isGTTUncertainTransportErr(domainError("FORBIDDEN", "无权限")) {
		t.Fatalf("P0-2 明确的 403 FORBIDDEN 业务拒单应返回 false 允许立刻退额")
	}

	// 4. P0-1：音乐用户 S2S ensure 建档回归（确保新用户能拿到 music_uid 且不污染新用户 X-Actor-Id 规范）
	prevAllow := allowPrivateDialInTests
	allowPrivateDialInTests = true
	defer func() { allowPrivateDialInTests = prevAllow }()

	var ensureCalled int
	ensureSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/v1/music-users/ensure" && r.Method == http.MethodPost {
			ensureCalled++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"uid":       "music-new-uid-001",
					"open_id":   "oid_brand_new",
					"user_type": "music",
				},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ensureSrv.Close()
	t.Setenv("GTT_INTERNAL_BASE_URL", ensureSrv.URL)
	t.Setenv("GTT_INTERNAL_TOKEN", "ensure-tok")

	link, err := EnsureGTTMusicUserLink(context.Background(), "wx_music_new", "gtt_analytics", 777, "oid_brand_new", "union_777", "")
	if err != nil || link == nil || link.UpstreamUID != "music-new-uid-001" || link.UpstreamUserType != "music" {
		t.Fatalf("P0-1 EnsureGTTMusicUserLink 应返回新音乐用户 UID: link=%#v err=%v", link, err)
	}
	if ensureCalled != 1 {
		t.Fatalf("P0-1 预期调用 1 次 /internal/v1/music-users/ensure，实际=%d", ensureCalled)
	}
}

func TestGTTAuditRound5FinalRemediationsUnit(t *testing.T) {
	// 1. P1-1 回归：同手机号多老号合并同一歌手盾目标时，已启用的有效目标绝不能被后遍历到的过期老号旧 Cookie 覆写
	overwriteCookie, nextEnabled := decideMigratedShieldTargetMerge(true, false, true)
	if overwriteCookie || !nextEnabled {
		t.Fatalf("已有启用目标遇到过期老号不应覆写 Cookie 且须保持启用: overwrite=%v enabled=%v", overwriteCookie, nextEnabled)
	}
	// 先遍历到过期未启用目标，后遍历到有效老号：应允许覆写新 Cookie 并提升为启用
	overwriteCookie, nextEnabled = decideMigratedShieldTargetMerge(false, true, true)
	if !overwriteCookie || !nextEnabled {
		t.Fatalf("未启用目标遇到有效老号应覆写新 Cookie 并启用: overwrite=%v enabled=%v", overwriteCookie, nextEnabled)
	}
	// 两个均为有效老号：允许更新并保持启用
	overwriteCookie, nextEnabled = decideMigratedShieldTargetMerge(true, true, true)
	if !overwriteCookie || !nextEnabled {
		t.Fatalf("已有启用目标遇到有效老号应允许刷新 Cookie 并保持启用: overwrite=%v enabled=%v", overwriteCookie, nextEnabled)
	}

	// 2. P1-3 回归：5 大权限点与单次配额能力白名单校验
	for _, validAcc := range []string{
		models.GTTAccessArtistDataAnalysis,
		models.GTTAccessUserPlaylistDataAnalysis,
		models.GTTAccessSongSourceAnalysis,
		models.GTTAccessSongTrendDetail,
		models.GTTAccessArtistShield,
	} {
		if !models.IsValidGTTAccessName(validAcc) {
			t.Fatalf("合法权限点被误拒: %s", validAcc)
		}
	}
	if models.IsValidGTTAccessName("invalid_access_typo") || models.IsValidGTTAccessName("") {
		t.Fatalf("非法权限点必须被白名单拦截")
	}
	if !models.IsValidGTTQuotaAbility(models.GTTAbilitySongTraceReport) || !models.IsValidGTTQuotaAbility(models.GTTAbilityPlaylistExport) {
		t.Fatalf("合法配额能力被误拒")
	}
	if models.IsValidGTTQuotaAbility("song_trace_typo") || models.IsValidGTTQuotaAbility(models.GTTAbilityPlaylistMonitor) {
		t.Fatalf("非法或非配额能力必须被拦截")
	}

	// 3. P1-6 回归：无 DB 时 CleanupExpiredGTTCronLocks 安全降级返回 0
	if got := CleanupExpiredGTTCronLocks(context.Background(), 7*24*time.Hour); got != 0 {
		t.Fatalf("无 DB 环境下预期返回 0，实际=%d", got)
	}
}

func TestGTTAdminOpsHelpersUnit(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, cst)

	// 1. 尚在有效期内的 VIP/权限顺延：保留原开始时间，在原到期日基础上顺延 30 天
	oldStart := time.Date(2026, 11, 1, 0, 0, 0, 0, cst)
	oldExp := time.Date(2026, 12, 20, 23, 59, 59, 0, cst)
	gotStart, gotExp := ComputeGTTExtendWindow(&oldStart, &oldExp, 30, now)
	if !gotStart.Equal(oldStart) || gotExp.Format("2006-01-02") != "2027-01-19" {
		t.Fatalf("未过期顺延计算错误: start=%v exp=%v", gotStart, gotExp)
	}

	// 2. 已过期或首次开通：从当前 CST 时间起算 90 天
	expired := time.Date(2026, 11, 30, 23, 59, 59, 0, cst)
	gotStart2, gotExp2 := ComputeGTTExtendWindow(&oldStart, &expired, 90, now)
	if !gotStart2.Equal(now) || gotExp2.Format("2006-01-02") != "2027-03-05" {
		t.Fatalf("已过期重开计算错误: start=%v exp=%v", gotStart2, gotExp2)
	}

	// 3. 订阅模板映射校验
	if tmpl, ok := ResolveDefaultGTTSubTemplateID(models.GTTSubEventFavoriteDailyReport); !ok || tmpl != gttDailyReportTmplID {
		t.Fatalf("日报订阅模板解析错误: tmpl=%s ok=%v", tmpl, ok)
	}
	if _, ok := ResolveDefaultGTTSubTemplateID("unknown_event"); ok {
		t.Fatalf("非法订阅事件必须被拦截")
	}

	// 4. 下游运维代理白名单校验
	t.Setenv("GTT_INTERNAL_BASE_URL", "http://127.0.0.1:9")
	t.Setenv("GTT_INTERNAL_TOKEN", "ops-test-token")
	if _, err := TriggerGTTInternalOpsAction(context.Background(), "wx_test", "../evil", nil); err == nil {
		t.Fatalf("非法 ops action 必须被白名单阻断")
	}
}

func TestAdminMCPGTTOperationsAndGuardrailsUnit(t *testing.T) {
	// 1. 确认全部 25 个歌推推运营 MCP 操作均已登记，且读写分级准确
	expectedReads := []string{
		"gtt.user.search", "gtt.user.profile", "gtt.entitlements.get",
		"gtt.quota.list", "gtt.quota.ledgers", "gtt.shield.list", "gtt.shield.summary",
		"gtt.custom_rank.list", "gtt.kf.get", "gtt.promotion.list", "gtt.ticket.list",
	}
	expectedWrites := []string{
		"gtt.vip.save", "gtt.access.save", "gtt.quota.grant", "gtt.subscription.save",
		"gtt.shield.save", "gtt.shield.delete", "gtt.shield.sync",
		"gtt.custom_rank.save", "gtt.custom_rank.delete", "gtt.custom_rank.warm",
		"gtt.kf.save", "gtt.promotion.save", "gtt.ticket.update", "gtt.ops.execute",
	}
	for _, op := range expectedReads {
		if !containsString(AdminMCPOperations, op) {
			t.Fatalf("只读操作 %s 缺失于 AdminMCPOperations", op)
		}
		if !adminMCPReadOperations[op] {
			t.Fatalf("操作 %s 必须登记在 adminMCPReadOperations", op)
		}
	}
	for _, op := range expectedWrites {
		if !containsString(AdminMCPOperations, op) {
			t.Fatalf("写操作 %s 缺失于 AdminMCPOperations", op)
		}
		if adminMCPReadOperations[op] {
			t.Fatalf("写操作 %s 严禁误入 adminMCPReadOperations", op)
		}
	}

	// 2. 严禁管理员账号与 MCP Token 管理出现在白名单，且任何调用均被硬拦截
	for _, forbidden := range []string{"admin.list", "admin.create", "admin.update", "admin.delete", "admin_user.list", "mcp_token.list", "mcp_token.create", "mcp_token.delete"} {
		if containsString(AdminMCPOperations, forbidden) {
			t.Fatalf("红线违规：禁止操作 %s 出现在 AdminMCPOperations", forbidden)
		}
		if _, err := ExecuteAdminMCPOperation("agent_ops", "wx65fe7dea9481f691", forbidden, map[string]interface{}{"confirmed": true}); err == nil || !strings.Contains(err.Error(), "禁止") {
			t.Fatalf("红线违规：调用 %s 未被永久拒绝，err=%v", forbidden, err)
		}
	}

	// 3. 歌推推写操作缺少 confirmed=true 必须被拦截
	mcpSvc := NewMCPService()
	for _, writeOp := range []string{"gtt.vip.save", "gtt.quota.grant", "gtt.shield.save", "gtt.ops.execute"} {
		if _, err := mcpSvc.ExecuteToolWithContext("agent_ops", "", []string{"read", "write:draft", "release"}, "sdui.admin.execute", map[string]interface{}{
			"app_id":    "wx65fe7dea9481f691",
			"operation": writeOp,
			"payload":   map[string]interface{}{},
			"confirmed": false,
		}); err == nil || !strings.Contains(err.Error(), "confirmed") {
			t.Fatalf("写操作 %s 缺少 confirmed=true 时应被拒绝，实际 err=%v", writeOp, err)
		}
	}

	// 4. P0-1 回归：MCP 审计日志参数脱敏必须彻底屏蔽 cookie 与 authorization（含嵌套对象与数组）
	sanitized := sanitizeMCPArgs(map[string]interface{}{
		"operation": "gtt.shield.save",
		"payload": map[string]interface{}{
			"artist_id":     "12345",
			"cookie":        "MUSIC_U=super_secret_netease_cookie_value",
			"Authorization": "Bearer secret_header",
			"targets": []interface{}{
				map[string]interface{}{"artist_id": "999", "cookie": "MUSIC_U=nested_cookie"},
			},
		},
	})
	rawAuditBytes, _ := json.Marshal(sanitized)
	rawAudit := string(rawAuditBytes)
	if strings.Contains(rawAudit, "MUSIC_U") || strings.Contains(rawAudit, "super_secret") || strings.Contains(rawAudit, "nested_cookie") || strings.Contains(rawAudit, "secret_header") {
		t.Fatalf("安全漏洞：MCP 审计日志泄露明文 Cookie 或 Authorization: %s", rawAudit)
	}
}

// TestExecuteGTTAsyncAggregatedFetchUnit 验证歌手/达人聚合查询的 40901 锁冲突秒返 processing、慢查询切后台不中断与快返直出。
func TestExecuteGTTAsyncAggregatedFetchUnit(t *testing.T) {
	origFastWait := gttAsyncAggFastWait
	origBgTimeout := gttAsyncAggBgTimeout
	gttAsyncAggFastWait = 80 * time.Millisecond
	gttAsyncAggBgTimeout = 2 * time.Second
	t.Cleanup(func() {
		gttAsyncAggFastWait = origFastWait
		gttAsyncAggBgTimeout = origBgTimeout
	})

	bgCompleted := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/artists/100/songs-metrics":
			// 分支 1：命中分布式锁 40901
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":40901,"message":"正在后台获取数据，请稍后重试"}`))
		case "/internal/v1/artists/200/songs-metrics":
			// 分支 2：耗时超过快返窗口，但后台独立 Context 不被中断并成功写缓存
			time.Sleep(180 * time.Millisecond)
			select {
			case bgCompleted <- struct{}{}:
			default:
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"artist_id":"200","artist_name":"慢热歌手","from_cache":true}}`))
		default:
			// 分支 3：快返命中缓存直接返回
			_, _ = w.Write([]byte(`{"code":0,"data":{"artist_id":"300","artist_name":"缓存歌手","from_cache":true}}`))
		}
	}))
	defer srv.Close()

	client := &GTTInternalClient{
		BaseURL:          srv.URL,
		Token:            "test-token",
		AllowPrivateHost: true,
		Transport:        srv.Client().Transport,
	}

	// 1. 40901 LOCK_BUSY 应返回 200 + is_processing=true（而非 502）
	res1, code1, err1 := executeGTTAsyncAggregatedFetch(context.Background(), client, gttAsyncAggFetchSpec{
		InternalPath: "/internal/v1/artists/100/songs-metrics",
		IDField:      "artist_id",
		TargetID:     "100",
		StartDate:    "2026-11-29",
		EndDate:      "2026-12-05",
		EntityLabel:  "歌手",
	})
	if err1 != nil || code1 != http.StatusOK {
		t.Fatalf("40901 应平滑返回 200 processing，实际 code=%d err=%v", code1, err1)
	}
	m1 := res1.(map[string]interface{})
	if m1["is_processing"] != true || m1["status"] != "processing" {
		t.Fatalf("40901 返回体缺少 processing 标记: %#v", m1)
	}

	// 2. 慢查询超过快返窗口：先返回 200 processing，且后台继续跑完不被取消
	res2, code2, err2 := executeGTTAsyncAggregatedFetch(context.Background(), client, gttAsyncAggFetchSpec{
		InternalPath: "/internal/v1/artists/200/songs-metrics",
		IDField:      "artist_id",
		TargetID:     "200",
		StartDate:    "2026-11-29",
		EndDate:      "2026-12-05",
		EntityLabel:  "歌手",
	})
	if err2 != nil || code2 != http.StatusOK {
		t.Fatalf("慢查询切后台应返回 200 processing，实际 code=%d err=%v", code2, err2)
	}
	m2 := res2.(map[string]interface{})
	if m2["is_processing"] != true {
		t.Fatalf("慢查询返回体缺少 is_processing=true: %#v", m2)
	}
	select {
	case <-bgCompleted:
	case <-time.After(1 * time.Second):
		t.Fatalf("后台延续采集 goroutine 不应被快返超时中断")
	}

	// 3. 缓存命中快返：直接返回完整数据
	res3, code3, err3 := executeGTTAsyncAggregatedFetch(context.Background(), client, gttAsyncAggFetchSpec{
		InternalPath: "/internal/v1/artists/300/songs-metrics",
		IDField:      "artist_id",
		TargetID:     "300",
		StartDate:    "2026-11-29",
		EndDate:      "2026-12-05",
		EntityLabel:  "歌手",
	})
	if err3 != nil || code3 != http.StatusOK {
		t.Fatalf("缓存命中快返失败: code=%d err=%v", code3, err3)
	}
	m3 := res3.(map[string]interface{})
	if m3["artist_name"] != "缓存歌手" {
		t.Fatalf("缓存命中快返数据异常: %#v", m3)
	}
}
