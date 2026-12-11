// Package services gtt_template_test.go
package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hot_keyword/models"
	"hot_keyword/pkg/gttcrypto"
)

// TestGTTAllPagesValidationAndRelease 逐页验证歌推推 34 个 SDUI 页面通过协议校验、发布门禁校验、能力矩阵、WebView 与上游白名单校验（0 Error）。
func TestGTTAllPagesValidationAndRelease(t *testing.T) {
	const appID = "wx_gtt_test_app"
	preset := BuildGTTTenantPreset(appID, "https://api.getuitui.example.com")
	pages := BuildGTTAllPages(appID)

	if len(pages) != 34 {
		t.Fatalf("期望歌推推 SDUI 页面数为 34（含 game_hub 承载 2 个音游 WebView 覆盖原 36 页），实际为 %d", len(pages))
	}

	// 验证核心行业模板已注册
	reg := GetGlobalTemplateRegistry()
	for _, tplID := range []string{
		"tpl_gtt_music_home",
		"tpl_gtt_music_player",
		"tpl_gtt_analysis_home",
		"tpl_gtt_song_trace",
		"tpl_gtt_game_hub",
	} {
		if _, err := reg.GetTemplate(tplID); err != nil {
			t.Fatalf("核心歌推推模板未注册: %s (%v)", tplID, err)
		}
	}

	// 校验歌推推预置能力矩阵中的每一项都在全局能力注册表中合法登记
	knownCaps := make(map[string]bool, len(registryCapabilities))
	for _, def := range registryCapabilities {
		knownCaps[def.Key] = true
	}
	for capKey := range preset.CapabilityMatrix {
		if !knownCaps[capKey] {
			t.Fatalf("歌推推租户预置能力 %q 未在 registryCapabilities 中登记", capKey)
		}
	}

	// 构建租户 WebView 白名单索引与页面集合索引
	webViewEnabled := make(map[string]bool, len(preset.WebViewRegistry))
	for _, entry := range preset.WebViewRegistry {
		if err := ValidateWebViewEntry(entry); err != nil {
			t.Fatalf("歌推推 WebView 登记项非法 (%s): %v", entry.URLKey, err)
		}
		webViewEnabled[entry.URLKey] = entry.Enabled
	}
	pageIDSet := make(map[string]bool, len(pages))
	for _, page := range pages {
		pageIDSet[page.PageID] = true
	}

	gttUpstreamCfg, ok := preset.APIUpstreams["gtt_analytics"]
	if !ok || !gttUpstreamCfg.Enabled {
		t.Fatalf("歌推推租户预置缺少已启用的 gtt_analytics 上游配置")
	}

	hasGameHub := false
	for _, page := range pages {
		if report := ValidateDynamicPage(page); !report.IsValid {
			t.Fatalf("页面 %s 基础协议校验失败: %+v", page.PageID, report.Errors)
		}
		if report := ValidateDynamicPageForRelease(page); !report.IsValid {
			t.Fatalf("页面 %s 发布门禁校验失败: %+v", page.PageID, report.Errors)
		}

		// 校验数据源全部符合 gtt_analytics 上游路径与方法白名单
		var dataSources []models.PageDataSource
		if err := json.Unmarshal([]byte(page.DataSources), &dataSources); err != nil {
			t.Fatalf("页面 %s DataSources 反序列化失败: %v", page.PageID, err)
		}
		for _, ds := range dataSources {
			if err := validateRequestAgainstConfig(ds.Upstream, gttUpstreamCfg, ds.Method, ds.Path); err != nil {
				t.Fatalf("页面 %s 数据源 %s 未通过上游白名单校验: %v", page.PageID, ds.Key, err)
			}
		}

		// 校验页面积木 100% 使用 SDUI 2.0 12 原子原语（严禁旧业务组件），并校验能力矩阵、WebView 入口与站内导航目标
		var blocks []models.BlockItem
		if err := json.Unmarshal([]byte(page.Blocks), &blocks); err != nil {
			t.Fatalf("页面 %s Blocks 反序列化失败: %v", page.PageID, err)
		}
		sdui2Allowed := map[string]bool{
			"view": true, "text": true, "image": true, "scroll": true, "for": true, "for_virtual": true,
			"input": true, "picker": true, "button": true, "icon": true, "modal": true,
			"chart": true, "canvas_stage": true, "swiper": true, "video": true,
			"switch": true, "slider": true, "textarea": true, "webview": true,
		}
		_ = WalkBlocks(blocks, func(block *models.BlockItem) error {
			if !sdui2Allowed[block.Type] {
				t.Errorf("页面 %s 积木 %s 使用了非 SDUI 2.0 原语类型: %s", page.PageID, block.ID, block.Type)
			}
			if capKey := BlockCapabilityKey(block.Type); capKey != "" && preset.CapabilityMatrix[capKey].State != "enabled" {
				t.Errorf("页面 %s 积木 %s(%s) 依赖能力 %s 未在歌推推能力矩阵中启用", page.PageID, block.ID, block.Type, capKey)
			}
			return nil
		})
		_ = WalkActions(blocks, func(action *models.BlockAction) error {
			if capKey := ActionCapabilityKey(action.Type); capKey != "" && preset.CapabilityMatrix[capKey].State != "enabled" {
				t.Errorf("页面 %s 动作 %s 依赖能力 %s 未在歌推推能力矩阵中启用", page.PageID, action.Type, capKey)
			}
			if action.Type == "open_webview" {
				urlKey, _ := action.Payload["url_key"].(string)
				if !webViewEnabled[urlKey] {
					t.Errorf("页面 %s open_webview 引用了未启用或未登记的 url_key: %s", page.PageID, urlKey)
				}
			}
			if action.Type == "navigate_page" {
				targetPageID, _ := action.Payload["page_id"].(string)
				if targetPageID != "" && !pageIDSet[targetPageID] {
					t.Errorf("页面 %s navigate_page 引用了不存在的目标页: %s", page.PageID, targetPageID)
				}
			}
			return nil
		})

		if page.PageID == "game_hub" {
			hasGameHub = true
			if !strings.Contains(page.Blocks, "/subgames/beatEcho/index") || !strings.Contains(page.Blocks, "/subgames/orbitBeat/index") {
				t.Fatalf("game_hub 必须承载 /subgames/beatEcho/index 与 /subgames/orbitBeat/index 两个音游原生分包入口")
			}
		}
	}
	if !hasGameHub {
		t.Fatalf("缺少 game_hub 页面")
	}
}

// TestGTTEndToEndMockBFFAndPipes 端到端模拟 gtt_bk XXTEA 加密 API，验证上游代理、管道格式化与 1101/1001 错误码标准化。
func TestGTTEndToEndMockBFFAndPipes(t *testing.T) {
	const (
		appID   = "wx_gtt_e2e_app"
		testKey = "gtt-e2e-xxtea-key-2026"
	)
	t.Setenv("GTT_XXTEA_KEY", testKey)

	// 启动 Mock gtt_bk XXTEA 加密 MongoDB API 服务
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rawBody []byte
		if r.Method == http.MethodGet {
			rawBody = []byte(r.URL.Query().Get("secure_payload"))
		} else {
			var err error
			rawBody, err = io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("读取请求体失败: %v", err)
				return
			}
		}
		if !gttcrypto.IsEncryptedEnvelope(rawBody) {
			t.Errorf("路径 %s 期望收到 XXTEA 加密信封，实际收到明文", r.URL.Path)
			return
		}
		plainReq, err := gttcrypto.DecryptJSON(rawBody, testKey)
		if err != nil {
			t.Errorf("解密请求失败: %v", err)
			return
		}
		var reqObj map[string]interface{}
		_ = json.Unmarshal(plainReq, &reqObj)

		var respObj map[string]interface{}
		switch r.URL.Path {
		case "/mini_analysis/overview":
			if reqObj["simulate_err"] == "1101" {
				respObj = map[string]interface{}{"code": 1101, "msg": "请先绑定手机号"}
			} else if reqObj["simulate_err"] == "1001" {
				respObj = map[string]interface{}{"code": 1001, "msg": "今日查询配额已用尽"}
			} else {
				respObj = map[string]interface{}{
					"code": 0,
					"data": map[string]interface{}{
						"total_plays":  128500,
						"release_date": time.Now().AddDate(0, 0, -10).Format("2006-01-02"),
					},
				}
			}
		case "/api/music/home":
			respObj = map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"today_new_count":  23500,
					"active_listeners": 89000,
				},
			}
		case "/mini_analysis/song_trace":
			respObj = map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"play_count": 345600,
					"song_name":  "星河万里",
				},
			}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}

		respPlain, _ := json.Marshal(respObj)
		respEncrypted, err := gttcrypto.EncryptJSON(respPlain, testKey)
		if err != nil {
			t.Errorf("加密响应失败: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(respEncrypted)
	}))
	defer mockServer.Close()

	preset := BuildGTTTenantPreset(appID, mockServer.URL)
	gttCfg := preset.APIUpstreams["gtt_analytics"]
	proxySvc := NewUpstreamProxyService()
	auth := UpstreamAuthContext{
		AppID:      appID,
		UserID:     1001,
		OpenID:     "openid_gtt_1",
		AuthHeader: "Bearer tok_1",
	}
	ctx := context.Background()

	// 1. 验证 analysis_home 经由上游代理拉取并通过 EvaluatePipeExpression 格式化
	overviewRes, err := proxySvc.ExecuteWithConfig(ctx, gttCfg, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/overview",
		Method:   "POST",
		Body:     map[string]interface{}{"range": "7d"},
	})
	if err != nil {
		t.Fatalf("analysis_home 上游调用失败: %v", err)
	}
	overviewMap, _ := overviewRes.Data.(map[string]interface{})
	overviewData, _ := overviewMap["data"].(map[string]interface{})
	formattedPlays := EvaluatePipeExpression("$ds.overview.total_plays | format_wan", func(path string) interface{} {
		if path == "$ds.overview.total_plays" {
			return overviewData["total_plays"]
		}
		return nil
	})
	if formattedPlays != "12.9万" && formattedPlays != "12.8万" && formattedPlays != "12.85万" {
		t.Fatalf("format_wan 格式化结果异常: %v", formattedPlays)
	}
	diffDays := EvaluatePipeExpression("$ds.overview.release_date | date_diff_days", func(path string) interface{} {
		if path == "$ds.overview.release_date" {
			return overviewData["release_date"]
		}
		return nil
	})
	if diffDays == nil || diffDays == "" {
		t.Fatalf("date_diff_days 格式化结果为空")
	}

	// 2. 验证 music_home 与 song_trace 正常拉取
	if _, err := proxySvc.ExecuteWithConfig(ctx, gttCfg, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/api/music/home",
		Method:   "GET",
	}); err != nil {
		t.Fatalf("music_home 上游调用失败: %v", err)
	}
	if _, err := proxySvc.ExecuteWithConfig(ctx, gttCfg, auth, UpstreamCallRequest{
		Upstream: "gtt_analytics",
		Path:     "/mini_analysis/song_trace",
		Method:   "POST",
		Body:     map[string]interface{}{"song_id": "song_001"},
	}); err != nil {
		t.Fatalf("song_trace 上游调用失败: %v", err)
	}

	// 3. 验证 1101 -> PHONE_BINDING_REQUIRED 与 1001 -> QUOTA_EXCEEDED 错误码标准化
	for code, expectedDomainCode := range map[string]string{
		"1101": "PHONE_BINDING_REQUIRED",
		"1001": "QUOTA_EXCEEDED",
	} {
		_, err := proxySvc.ExecuteWithConfig(ctx, gttCfg, auth, UpstreamCallRequest{
			Upstream: "gtt_analytics",
			Path:     "/mini_analysis/overview",
			Method:   "POST",
			Body:     map[string]interface{}{"simulate_err": code},
		})
		if err == nil {
			t.Fatalf("错误码 %s 期望返回标准化错误，实际 nil", code)
		}
		var domainErr *DomainError
		if !errors.As(err, &domainErr) || domainErr.Code != expectedDomainCode {
			t.Fatalf("错误码 %s 期望映射为 %s，实际错误: %v", code, expectedDomainCode, err)
		}
	}
}

// TestGTTNewSafePipesAndAnalysisHomeProtocol 验证新增 5 个同构 Safe Pipes 与 analysis_home 多层交互协议完整性。
func TestGTTNewSafePipesAndAnalysisHomeProtocol(t *testing.T) {
	rankings := map[string]interface{}{
		"飙升榜": []interface{}{
			map[string]interface{}{"song_id": "s1", "song_name": "星河万里"},
			map[string]interface{}{"song_id": "s2", "song_name": "微风"},
			map[string]interface{}{"song_id": "s3", "song_name": "夜航"},
		},
	}
	playlists := []interface{}{
		map[string]interface{}{"playlist_id": "p1", "rank_type": "unofficial", "name": "达人热歌"},
		map[string]interface{}{"playlist_id": "p2", "rank_type": "official", "name": "官方精选"},
	}
	artists := []interface{}{
		map[string]interface{}{"name": "林深"},
		map[string]interface{}{"name": "陆远"},
	}

	resolver := func(path string) interface{} {
		switch path {
		case "$data.rankings":
			return rankings
		case "$state.active_ranking_tab":
			return "飙升榜"
		case "$data.playlists":
			return playlists
		case "$state.playlist_rank_type":
			return "unofficial"
		case "$item.artists":
			return artists
		default:
			return nil
		}
	}

	// 1. pick_key + slice + count
	picked := EvaluatePipeExpression("{{$data.rankings | pick_key:$state.active_ranking_tab | slice:2}}", resolver)
	pickedSlice, ok := picked.([]interface{})
	if !ok || len(pickedSlice) != 2 {
		t.Fatalf("pick_key + slice 期望返回 2 项，实际: %#v", picked)
	}
	cnt := EvaluatePipeExpression("{{$data.rankings | pick_key:$state.active_ranking_tab | count}}", resolver)
	if cnt != 3 {
		t.Fatalf("count 期望返回 3，实际: %#v", cnt)
	}

	// 2. join_field
	joined := EvaluatePipeExpression("{{$item.artists | join_field:name}}", resolver)
	if joined != "林深 / 陆远" {
		t.Fatalf("join_field 期望返回 '林深 / 陆远'，实际: %#v", joined)
	}

	// 3. filter_eq（含右侧动态路径）
	filtered := EvaluatePipeExpression("{{$data.playlists | filter_eq:rank_type=$state.playlist_rank_type}}", resolver)
	filteredSlice, ok := filtered.([]interface{})
	if !ok || len(filteredSlice) != 1 {
		t.Fatalf("filter_eq 期望返回 1 项，实际: %#v", filtered)
	}

	// 4. 校验 analysis_home 与 profile 关键协议元素
	pages := BuildGTTAllPages("wx_gtt_protocol_test")
	var analysisPage, profilePage *models.DynamicPage
	for _, p := range pages {
		if p.PageID == "analysis_home" {
			analysisPage = p
		}
		if p.PageID == "profile" {
			profilePage = p
		}
	}
	if analysisPage == nil || profilePage == nil {
		t.Fatalf("缺少 analysis_home 或 profile 页面")
	}
	for _, token := range []string{
		"/mini_analysis/rank_list",
		"/mini_analysis/playlist/top_increment",
		"/mini_analysis/u/custom_playlist_ranks",
		"/mini_analysis/u/artist_shield/summary_report",
		"/mini/u/info",
	} {
		if !strings.Contains(analysisPage.DataSources, token) {
			t.Errorf("analysis_home DataSources 缺少真实接口路径: %s", token)
		}
	}
	for _, token := range []string{
		"route_map",
		"ah_quick_access",
		"ah_shield_card",
		"ah_main_tabs",
		"ah_sub_tabs",
		"ah_song_rank_list",
		"ah_playlist_section",
		"ah_custom_section",
		"/mini_analysis/u/custom_playlist_ranks/data",
	} {
		if !strings.Contains(analysisPage.Blocks, token) {
			t.Errorf("analysis_home Blocks 缺少关键协议标记: %s", token)
		}
	}
	// 验证排行榜 4 个块的 VisibleWhen 均同时排除 playlists 与 custom_ranks
	var analysisBlocks []models.BlockItem
	if err := json.Unmarshal([]byte(analysisPage.Blocks), &analysisBlocks); err != nil {
		t.Fatalf("analysis_home Blocks 反序列化失败: %v", err)
	}
	rankBlockIDs := map[string]bool{
		"ah_rank_date":       false,
		"ah_sub_tabs":        false,
		"ah_song_rank_list":  false,
		"ah_traffic_paywall": false,
	}
	_ = WalkBlocks(analysisBlocks, func(block *models.BlockItem) error {
		if _, ok := rankBlockIDs[block.ID]; ok {
			rankBlockIDs[block.ID] = true
			rawVW, _ := json.Marshal(block.VisibleWhen)
			vwStr := string(rawVW)
			if !strings.Contains(vwStr, `"playlists"`) || !strings.Contains(vwStr, `"custom_ranks"`) {
				t.Errorf("排行榜块 %s 的 VisibleWhen 必须同时排除 playlists 与 custom_ranks，实际: %s", block.ID, vwStr)
			}
		}
		return nil
	})
	for id, found := range rankBlockIDs {
		if !found {
			t.Errorf("analysis_home 缺少排行榜块: %s", id)
		}
	}

	if !strings.Contains(profilePage.Blocks, "analysis_home") || !strings.Contains(profilePage.Blocks, "你的音乐资料库") || !strings.Contains(profilePage.Blocks, "pf_account_menu") {
		t.Errorf("profile 缺少数据中心入口(analysis_home)、音乐资料库副标题或账户与协议分组菜单(pf_account_menu)")
	}
	if strings.Contains(profilePage.Blocks, "artist_shield") {
		t.Errorf("profile 磁贴不应包含歌手盾监控(artist_shield)")
	}

	// 5. 校验 game_hub、music_player、底部 3-Tab 栏与核心子页 KPI 网格
	pageByID := make(map[string]*models.DynamicPage, len(pages))
	for _, p := range pages {
		pageByID[p.PageID] = p
	}
	for _, tabRootID := range []string{"music_home", "game_hub", "profile"} {
		if !strings.Contains(pageByID[tabRootID].Blocks, `"is_bottom_nav":true`) {
			t.Errorf("一级 Tab 根页 %s 必须包含 is_bottom_nav:true 底部导航", tabRootID)
		}
	}
	if !strings.Contains(pageByID["game_hub"].Blocks, "gh_card_echo") || !strings.Contains(pageByID["game_hub"].Blocks, "gh_card_orbit") {
		t.Errorf("game_hub 必须包含节奏回响与轨道节拍两张纯原语大视觉卡片")
	}
	if strings.Contains(pageByID["music_player"].Blocks, "mp_toggle") || !strings.Contains(pageByID["music_player"].Blocks, "cover_color") {
		t.Errorf("music_player 不应包含冗余 mp_toggle 且必须包含 cover_color")
	}
	for _, pid := range []string{"playlist_analysis", "artist_shield", "artist_search", "daily_report"} {
		if !strings.Contains(pageByID[pid].Blocks, "_kpi_grid") {
			t.Errorf("核心子页 %s 缺少 KPI 指标网格", pid)
		}
	}
}

// TestGTTSubscriptionTemplatesAndModals 验证歌推推 34 页中 3 套微信官方订阅消息模板、10 处搭便车静默累次及全站核心弹窗挂载完整。
func TestGTTSubscriptionTemplatesAndModals(t *testing.T) {
	pages := BuildGTTAllPages("wx_gtt_sub_test")
	if len(pages) != 34 {
		t.Fatalf("期望 34 页，实际 %d", len(pages))
	}
	pageByID := make(map[string]*models.DynamicPage, len(pages))
	for _, p := range pages {
		pageByID[p.PageID] = p
	}

	// 1. 验证全站 10 处「任务完成提醒」搭便车静默累次均已挂接
	piggybackPages := []string{
		"analysis_home", "song_trace", "playlist_export", "artist_search", "user_search",
		"playlist_analysis", "search_result", "search_chart", "my_favorites", "daily_report",
	}
	for _, pid := range piggybackPages {
		p := pageByID[pid]
		if p == nil {
			t.Fatalf("缺少页面 %s", pid)
		}
		if !strings.Contains(p.Blocks, gttTmplTaskComplete) || !strings.Contains(p.Blocks, "/mini_analysis/u/task_complete/add_auth") {
			t.Errorf("页面 %s 未正确挂接任务完成提醒搭便车静默累次", pid)
		}
	}

	// 2. 验证 artist_shield_subscribe 1:1 双模板与全部接口
	ass := pageByID["artist_shield_subscribe"]
	for _, want := range []string{
		gttTmplDailyReport,
		gttTmplShieldAlert,
		"/mini_analysis/u/artist_shield/subscribe",
		"/mini_analysis/u/artist_shield/unsubscribe",
		"/mini_analysis/u/artist_shield/send_test_daily_report",
		"/mini_analysis/u/artist_shield/send_test_alert",
		"/mini_analysis/u/artist_shield/update_notify_time",
		`"open_setting"`,
	} {
		if !strings.Contains(ass.Blocks, want) {
			t.Errorf("artist_shield_subscribe 缺少关键配置: %s", want)
		}
	}

	// 3. 验证 my_favorites 与 daily_report 收藏日报订阅闭环（对齐原版 2 按钮精简布局）
	mf := pageByID["my_favorites"]
	for _, want := range []string{
		gttTmplDailyReport,
		"/mini_analysis/u/daily_report/subscribe",
		"/mini_analysis/u/daily_report/unsubscribe",
		"show_vip_service_modal",
	} {
		if !strings.Contains(mf.Blocks, want) {
			t.Errorf("my_favorites 缺少关键配置: %s", want)
		}
	}
	dr := pageByID["daily_report"]
	if !strings.Contains(dr.Blocks, gttTmplDailyReport) || !strings.Contains(dr.Blocks, "/mini_analysis/u/daily_report/add_auth") || !strings.Contains(dr.Blocks, `"open_setting"`) {
		t.Errorf("daily_report 缺少日报补充授权或 open_setting 配置")
	}

	// 4. 验证全站客服/VIP 弹窗与 profile 电脑上传弹窗
	for _, pid := range []string{"analysis_home", "artist_shield", "my_favorites", "analysis_profile", "artist_shield_subscribe"} {
		if !strings.Contains(pageByID[pid].Blocks, "show_vip_service_modal") {
			t.Errorf("页面 %s 缺少客服/开通 VIP 弹窗", pid)
		}
	}
	pf := pageByID["profile"]
	if !strings.Contains(pf.Blocks, "show_desktop_upload_modal") || !strings.Contains(pf.Blocks, "/mini/u/music/upload/session") {
		t.Errorf("profile 缺少电脑上传二维码弹窗或动态上传会话接口")
	}
}

// TestGTTTemplateRemediationFixes 验证 34 页 SDUI 2.0 模板与订阅闭环的 6 大项修复。
func TestGTTTemplateRemediationFixes(t *testing.T) {
	pages := BuildGTTAllPages("wx_gtt_fix_verify")
	pageByID := make(map[string]*models.DynamicPage, len(pages))
	for _, p := range pages {
		pageByID[p.PageID] = p
	}

	// 1. 验证所有 selector S2Picker 均补齐 range_key=label 与 value_key=value
	for _, p := range pages {
		var blocks []models.BlockItem
		if err := json.Unmarshal([]byte(p.Blocks), &blocks); err != nil {
			t.Fatalf("页面 %s Blocks 反序列化失败: %v", p.PageID, err)
		}
		_ = WalkBlocks(blocks, func(b *models.BlockItem) error {
			if b.Type == "picker" && b.Props["mode"] == "selector" {
				if b.Props["range_key"] != "label" || b.Props["value_key"] != "value" {
					t.Errorf("页面 %s 选择器 %s 缺少 range_key=label 或 value_key=value", p.PageID, b.ID)
				}
			}
			// 6.3 验证所有 S2Chart 均包含 x_axis 字段
			if b.Type == "chart" {
				if _, ok := b.Props["x_axis"]; !ok {
					t.Errorf("页面 %s 图表 %s 缺少 x_axis 字段映射", p.PageID, b.ID)
				}
			}
			// 5.3 验证所有显式（非静默）subscribe_message 均包含 on_accept toast 与 on_reject toast
			if b.Action != nil && b.Action.Type == "subscribe_message" {
				if silent, _ := b.Action.Payload["silent"].(bool); !silent {
					if len(b.Action.OnReject) == 0 {
						t.Errorf("页面 %s 显式订阅按钮 %s 缺少 on_reject 提示", p.PageID, b.ID)
					}
					hasAcceptToast := false
					for _, act := range b.Action.OnAccept {
						if act.Type == "toast" {
							hasAcceptToast = true
						}
					}
					if !hasAcceptToast {
						t.Errorf("页面 %s 显式订阅按钮 %s 缺少 on_accept 成功反馈 toast", p.PageID, b.ID)
					}
				}
			}
			// 5.2 验证 daily_report 的 dr_date 不再挂载 gttPiggyback（subscribe_message）
			if p.PageID == "daily_report" && b.ID == "dr_date" && b.Action != nil && b.Action.Type == "subscribe_message" {
				t.Errorf("daily_report 的 dr_date 不应挂载 subscribe_message 搭便车")
			}
			return nil
		})
	}

	// 2. 验证 login 页 lg_bind 具备 open_type=getPhoneNumber 与 endpoint=user.bind_phone
	lg := pageByID["login"]
	if !strings.Contains(lg.Blocks, `"open_type":"getPhoneNumber"`) || !strings.Contains(lg.Blocks, `"endpoint":"user.bind_phone"`) {
		t.Errorf("login 页 lg_bind 缺少 open_type 或 endpoint 配置")
	}

	// 3. 验证详情/分析页 DataSources.Query 非空
	queryPages := []string{
		"music_scene", "music_playlist", "music_song", "music_player", "music_creator",
		"search_result", "search_chart", "playlist_analysis", "artist_search", "user_search",
		"playlist_advanced_analysis", "song_trace_report_detail",
		"playlist_export_detail", "artist_shield_artist",
	}
	for _, pid := range queryPages {
		var ds []models.PageDataSource
		if err := json.Unmarshal([]byte(pageByID[pid].DataSources), &ds); err != nil {
			t.Fatalf("页面 %s DataSources 反序列化失败: %v", pid, err)
		}
		if len(ds) == 0 || len(ds[0].Query) == 0 {
			t.Errorf("页面 %s 主数据源缺少 Query 映射", pid)
		}
	}

	// 4. 验证 music_playlist 播放全部按钮载荷
	mpl := pageByID["music_playlist"]
	if !strings.Contains(mpl.Blocks, `"items":"{{$data.playlist.works}}"`) || !strings.Contains(mpl.Blocks, `"play_now":true`) {
		t.Errorf("music_playlist mpl_play_all 载荷未正确更新")
	}

	// 5.1 验证 ass_sub_both_btn 使用 template_ids: $accepted_template_ids
	ass := pageByID["artist_shield_subscribe"]
	if !strings.Contains(ass.Blocks, `"template_ids":"$accepted_template_ids"`) {
		t.Errorf("artist_shield_subscribe ass_sub_both_btn 未使用 template_ids: $accepted_template_ids")
	}

	// 6.1 & 6.2 验证 music_insights 改用真实 /mini/u/music/works、ah_tab_rankings 使用 border-b-transparent
	mi := pageByID["music_insights"]
	if strings.Contains(mi.DataSources+"\n"+mi.Blocks, "/mini/u/music/work/stats") || !strings.Contains(mi.DataSources, "/mini/u/music/works") {
		t.Errorf("music_insights 应移除 /mini/u/music/work/stats 并加载 /mini/u/music/works")
	}
	ah := pageByID["analysis_home"]
	if strings.Contains(ah.Blocks, `"border-transparent"`) || !strings.Contains(ah.Blocks, `"border-b-transparent"`) {
		t.Errorf("analysis_home 应使用 border-b-transparent")
	}
}

// TestGTTRealBackendAlignment 验证歌推推 34 页与真实 gtt_bk 1:1 业务对齐修复（404 路径、13 处参数、鉴权/TabBar 与核心交互）。
func TestGTTRealBackendAlignment(t *testing.T) {
	pages := BuildGTTAllPages("wx_gtt_align_test")
	pageByID := make(map[string]*models.DynamicPage, len(pages))
	for _, p := range pages {
		pageByID[p.PageID] = p

		// 1. 严禁残留 3 条 404 路径与假域名 h5.getuitui.example.com
		combined := p.DataSources + "\n" + p.Blocks
		for _, forbidden := range []string{
			"/mini_analysis/u/daily_report/subscription_status",
			"/mini_analysis/u/artist_shield/test_daily_report",
			"/mini_analysis/u/artist_shield/test_alert",
			"h5.getuitui.example.com",
		} {
			if strings.Contains(combined, forbidden) {
				t.Errorf("页面 %s 仍残留已废弃路径/假域名: %s", p.PageID, forbidden)
			}
		}

		// 2. 所有调用 /mini/u/* 或 /mini_analysis/u/* 的 PageDataSource 必须补齐 RequireAuth: true
		var dsList []models.PageDataSource
		if err := json.Unmarshal([]byte(p.DataSources), &dsList); err != nil {
			t.Fatalf("页面 %s DataSources 反序列化失败: %v", p.PageID, err)
		}
		for _, ds := range dsList {
			if (strings.HasPrefix(ds.Path, "/mini/u/") || strings.HasPrefix(ds.Path, "/mini_analysis/u/")) && !ds.RequireAuth {
				t.Errorf("页面 %s 用户域数据源 %s (%s) 缺少 RequireAuth: true", p.PageID, ds.Key, ds.Path)
			}
		}
	}

	// 3. 验证底部 3-Tab 改用 redirect 防爆栈
	for _, tabPageID := range []string{"music_home", "game_hub", "profile"} {
		if !strings.Contains(pageByID[tabPageID].Blocks, `"type":"redirect"`) {
			t.Errorf("页面 %s 底部导航未改用 redirect", tabPageID)
		}
	}

	// 4. 验证关键接口路径与真实参数名
	checks := []struct {
		pageID string
		substr string
		desc   string
	}{
		{"my_favorites", "/mini_analysis/u/daily_report/status", "日报状态路径修复"},
		{"my_favorites", `"check_flag":true`, "日报订阅补 check_flag"},
		{"my_favorites", `"type":"song"`, "收藏列表默认 type=song"},
		{"daily_report", "/mini_analysis/u/daily_report/send_now", "立即发送日报按钮"},
		{"artist_shield_subscribe", "/mini_analysis/u/artist_shield/send_test_daily_report", "测试日报路径修复"},
		{"artist_shield_subscribe", "/mini_analysis/u/artist_shield/send_test_alert", "测试告警路径修复"},
		{"artist_shield_subscribe", `"notify_start_hour"`, "通知时间改发 notify_start_hour"},
		{"artist_shield_subscribe", `"notify_end_hour"`, "通知时间改发 notify_end_hour"},
		{"search_result", `"query"`, "analyze_song 改传 query"},
		{"playlist_advanced_analysis", `"id"`, "analyze_advanced 改传 id"},
		{"artist_search", `"start_date"`, "artist songs_data 传 start_date"},
		{"user_search", "/mini_analysis/u/user/monitor_all_playlists", "监控全部歌单接口"},
		{"song_trace", "/mini_analysis/u/song_trace_report/status", "song_trace on_load 改为 status"},
		{"song_trace", "/mini_analysis/u/song_trace_report/create", "song_trace 创建表单提交"},
		{"song_trace_report_detail", `"report_id"`, "song_trace_report_detail 传 report_id"},
		{"song_trace_report_detail", "/api/v1/data/download", "song_trace_report_detail 下载指向代理"},
		{"playlist_export", "/mini_analysis/u/playlist_export/create", "playlist_export 创建表单"},
		{"playlist_export_detail", `"report_id"`, "playlist_export_detail 传 report_id"},
		{"playlist_export_detail", "/api/v1/data/download", "playlist_export_detail 下载指向代理"},
		{"music_tag", "/mini/music/search", "music_tag 改调 /mini/music/search"},
		{"music_insights", `"work_id"`, "music_insights 传 work_id"},
		{"music_home", `"page_id":"music_tag"`, "music_home 打通 music_tag 入口"},
		{"music_song", `"page_id":"music_insights"`, "music_song 打通 music_insights 入口"},
		{"analysis_profile", `"服务状态"`, "analysis_profile 1:1 复刻原版服务状态大卡"},
		{"analysis_profile", `"VIP 会员"`, "analysis_profile 1:1 复刻原版独立 VIP 会员卡"},
		{"promotion", `"method":"POST"`, "promotion 客服信息走 POST /mini/kf_info"},
		{"analysis_profile", "/mini/kf_info", "VIP 客服弹窗对接 /mini/kf_info"},
		{"profile", "/mini/u/music/upload/session", "电脑上传弹窗对接 /mini/u/music/upload/session"},
		{"music_home", `"play_url_endpoint":"/mini/u/music/work/play_url"`, "听歌播放附带动态换链"},
		{"music_player", `"type":"audio_prev"`, "music_player 上一首"},
		{"music_player", `"type":"audio_next"`, "music_player 下一首"},
		{"music_rights", "/mini/u/music/work/rights", "music_rights 权利材料提交"},
		{"artist_shield", `"artist_id":"$item.artist_id"`, "artist_shield 点选传 $item.artist_id"},
		{"service_agreement", "一、总则与协议生效", "service_agreement 完整法律正文"},
		{"privacy_policy", "一、我们如何收集和使用您的个人信息", "privacy_policy 完整法律正文"},
	}
	for _, c := range checks {
		p := pageByID[c.pageID]
		if !strings.Contains(p.DataSources+"\n"+p.Blocks, c.substr) {
			t.Errorf("页面 %s 缺少预期内容 [%s]: %s", c.pageID, c.desc, c.substr)
		}
	}
}

// TestGTTR3FinalAlignment 验证 R3 收官阶段的全部 404 清理、参数类型修复与全链路对齐。
func TestGTTR3FinalAlignment(t *testing.T) {
	pages := BuildGTTAllPages("wx_gtt_r3_final")
	pageByID := make(map[string]*models.DynamicPage, len(pages))
	for _, p := range pages {
		pageByID[p.PageID] = p
		combined := p.DataSources + "\n" + p.Blocks
		for _, ghost := range []string{
			"/mini_analysis/u/song_trace_report/list",
			"/mini/u/music/work/rights/submit",
			"/mini/u/music/work/stats",
			`"/mini/music/work/play_url"`,
		} {
			if strings.Contains(combined, ghost) {
				t.Errorf("页面 %s 仍残留已废弃幽灵路由: %s", p.PageID, ghost)
			}
		}
	}

	// 1. gttHourOptions 返回整型 0..23
	opts := gttHourOptions()
	if len(opts) != 24 {
		t.Fatalf("gttHourOptions 应返回 24 项，实际 %d", len(opts))
	}
	for i, raw := range opts {
		m, ok := raw.(map[string]interface{})
		if !ok {
			t.Fatalf("gttHourOptions[%d] 类型异常", i)
		}
		v, ok := m["value"].(int)
		if !ok || v != i {
			t.Errorf("gttHourOptions[%d].value 应为整型 %d，实际 %T(%v)", i, i, m["value"], m["value"])
		}
	}

	// 2. BuildGTTTenantPreset 能力矩阵、错误码映射与拦截器
	preset := BuildGTTTenantPreset("wx_gtt_r3_final", "https://api.example.com")
	if preset.CapabilityMatrix["bind_phone"].State != "enabled" {
		t.Errorf("CapabilityMatrix 缺少 bind_phone enabled")
	}
	if preset.APIUpstreams["gtt_analytics"].ErrorCodeMap["1002"] != "QUOTA_EXCEEDED" {
		t.Errorf("ErrorCodeMap 缺少 1002 -> QUOTA_EXCEEDED")
	}
	hasUnauth := false
	hasQuotaKF := false
	for _, ic := range preset.ResponseInterceptors {
		if ic.ErrorCode == "UNAUTHORIZED" && ic.Action.Type == "navigate" && ic.Action.Payload["page_id"] == "login" {
			hasUnauth = true
		}
		if ic.ErrorCode == "QUOTA_EXCEEDED" && ic.Action.Type == "request" {
			raw, _ := json.Marshal(ic.Action)
			if strings.Contains(string(raw), "/mini/kf_info") && strings.Contains(string(raw), "show_vip_service_modal") {
				hasQuotaKF = true
			}
		}
	}
	if !hasUnauth {
		t.Errorf("ResponseInterceptors 缺少 UNAUTHORIZED -> login")
	}
	if !hasQuotaKF {
		t.Errorf("ResponseInterceptors QUOTA_EXCEEDED 未先调用 /mini/kf_info 再开弹窗")
	}

	// 3. analysis_home 定制榜首屏不裸调 /custom_playlist_ranks/data，胶囊点击传 $item.rank_id，搜索同时传 playlist_id 与 q
	ah := pageByID["analysis_home"]
	if strings.Contains(ah.DataSources, "/mini_analysis/u/custom_playlist_ranks/data") {
		t.Errorf("analysis_home 首屏 DataSources 不应裸调 /custom_playlist_ranks/data")
	}
	if !strings.Contains(ah.Blocks, `"rank_id":"$item.rank_id"`) {
		t.Errorf("analysis_home 定制榜胶囊点击应传 $item.rank_id")
	}
	if !strings.Contains(ah.Blocks, `"playlist_id":"{{$state.analysis_query}}"`) {
		t.Errorf("analysis_home 搜索跳 playlist_analysis 应同时传 playlist_id")
	}

	// 4. 扣配额页均挂载 gttVIPServiceModal
	for _, pid := range []string{"search_result", "playlist_analysis", "artist_search", "user_search", "song_trace"} {
		if !strings.Contains(pageByID[pid].Blocks, "show_vip_service_modal") {
			t.Errorf("扣配额页 %s 未挂载 gttVIPServiceModal", pid)
		}
	}

	// 5. music_rights 字段、music_player 收藏、profile 登录入口、login on_success、订阅默认未订阅
	if !strings.Contains(pageByID["music_rights"].Blocks, `"holder_name"`) || !strings.Contains(pageByID["music_rights"].Blocks, `"channels"`) {
		t.Errorf("music_rights 表单字段未对齐 holder_name / channels")
	}
	if !strings.Contains(pageByID["music_player"].Blocks, "/mini/u/music/work/favorite") {
		t.Errorf("music_player 收藏按钮应调用 /mini/u/music/work/favorite")
	}
	if !strings.Contains(pageByID["profile"].Blocks, `"page_id":"login"`) {
		t.Errorf("profile 页缺少绑定手机号 / 登录入口")
	}
	if !strings.Contains(pageByID["login"].Blocks, `"on_success"`) {
		t.Errorf("login 页绑定成功缺少 on_success")
	}
	if strings.Contains(pageByID["my_favorites"].Blocks, "default:'已订阅'") || strings.Contains(pageByID["artist_shield_subscribe"].Blocks, "default:'已订阅'") {
		t.Errorf("my_favorites / artist_shield_subscribe 订阅状态默认兜底应为未订阅")
	}

	// 6. registerGTTTemplates 补传 DataSources
	r := &TemplateRegistry{templates: make(map[string]*SDUITemplate)}
	registerGTTTemplates(r)
	for _, tid := range []string{"tpl_gtt_music_home", "tpl_gtt_music_player", "tpl_gtt_analysis_home", "tpl_gtt_song_trace"} {
		tpl := r.templates[tid]
		if tpl == nil || strings.TrimSpace(tpl.DataSources) == "" {
			t.Errorf("内置模板 %s 缺少 DataSources", tid)
		}
	}

	// 7. P1-4 契约收口：WebViewRegistry[0].URL 基于 gttBaseURL 拼接、traffic_series_by_board 绑定、报告下载文件名对齐 .json
	customPreset := BuildGTTTenantPreset("wx_gtt_custom", "https://gtt.custom.example.com/")
	if len(customPreset.WebViewRegistry) == 0 || customPreset.WebViewRegistry[0].URL != "https://gtt.custom.example.com/music/upload" {
		t.Errorf("WebViewRegistry[0].URL 未基于 gttBaseURL 拼接，实际: %#v", customPreset.WebViewRegistry)
	}
	if !strings.Contains(pageByID["analysis_home"].Blocks, "traffic_series_by_board") {
		t.Errorf("analysis_home 流量图表未绑定 traffic_series_by_board")
	}
	if !strings.Contains(pageByID["song_trace_report_detail"].Blocks, `"filename":"song_trace_report.json"`) {
		t.Errorf("song_trace_report_detail 下载文件名未对齐 .json")
	}
	if !strings.Contains(pageByID["playlist_export_detail"].Blocks, `"filename":"playlist_export.json"`) {
		t.Errorf("playlist_export_detail 下载文件名未对齐 .json")
	}
}

// TestGTTFavoriteAndMultiArtistNavigationTemplates 验证收藏歌手/用户歌单跳转、多歌手聚合芯片及全站同源跳转修复。
func TestGTTFavoriteAndMultiArtistNavigationTemplates(t *testing.T) {
	pages := BuildGTTAllPages("wx_gtt_nav_fix")
	pageByID := make(map[string]*models.DynamicPage, len(pages))
	for _, p := range pages {
		pageByID[p.PageID] = p
	}

	// 1. my_favorites：歌手 Tab 跳转 artist_search，用户歌单 Tab 跳转 user_search（不再用无点击表格或误跳 playlist_analysis）
	mfBlocks := pageByID["my_favorites"].Blocks
	if !strings.Contains(mfBlocks, `"page_id":"artist_search"`) || !strings.Contains(mfBlocks, `"artist_id":"$item.artist_id"`) {
		t.Errorf("my_favorites 歌手 Tab 必须支持点击跳转 artist_search 并携带 $item.artist_id")
	}
	if !strings.Contains(mfBlocks, `"page_id":"user_search"`) || !strings.Contains(mfBlocks, `"user_id":"$item.user_id"`) {
		t.Errorf("my_favorites 用户歌单 Tab 必须支持点击跳转 user_search 并携带 $item.user_id")
	}
	if strings.Contains(mfBlocks, `"mf_artist_list_table"`) || strings.Contains(mfBlocks, `"mf_user_pl_list_pl_card"`) {
		t.Errorf("my_favorites 不应再使用无点击的表格组件或误跳歌单页的列表组件")
	}

	// 2. search_result / search_chart / song_trace_report_detail：均支持多歌手 artist_items 循环芯片跳转 artist_search
	for _, pid := range []string{"search_result", "search_chart", "song_trace_report_detail"} {
		blk := pageByID[pid].Blocks
		if !strings.Contains(blk, `artist_items`) || !strings.Contains(blk, `"page_id":"artist_search"`) || !strings.Contains(blk, `"artist_id":"$item.id"`) {
			t.Errorf("页面 %s 必须支持基于 artist_items 的多歌手逐一点击跳转 artist_search", pid)
		}
	}

	// 3. artist_search 与 user_search：补齐双向收藏爱心交互与 fav_check 数据源
	for _, tc := range []struct {
		pageID  string
		favType string
	}{
		{"artist_search", "artist"},
		{"user_search", "user_playlist"},
	} {
		p := pageByID[tc.pageID]
		if !strings.Contains(p.DataSources, "/mini_analysis/u/favorite/is") {
			t.Errorf("页面 %s 缺少 fav_check 数据源", tc.pageID)
		}
		if !strings.Contains(p.Blocks, "/mini_analysis/u/favorite/add") || !strings.Contains(p.Blocks, "/mini_analysis/u/favorite/remove") || !strings.Contains(p.Blocks, `"`+tc.favType+`"`) {
			t.Errorf("页面 %s 缺少双向收藏/取消收藏交互（type=%s）", tc.pageID, tc.favType)
		}
	}

	// 4. playlist_advanced_analysis 创建者跳转 user_search；artist_shield_artist 表格行跳 search_result 与入口跳 artist_search
	paa := pageByID["playlist_advanced_analysis"].Blocks
	if !strings.Contains(paa, `"page_id":"user_search"`) || !strings.Contains(paa, `create_user_id`) {
		t.Errorf("playlist_advanced_analysis 缺少创建者点击跳转 user_search")
	}
	asa := pageByID["artist_shield_artist"].Blocks
	if !strings.Contains(asa, `"page_id":"search_result"`) || !strings.Contains(asa, `"page_id":"artist_search"`) {
		t.Errorf("artist_shield_artist 缺少歌曲行点击跳 search_result 或歌手聚合页入口跳 artist_search")
	}

	// 5. artist_search 与 user_search 均具备 TargetBlocks、块级 loading/error 占位与 is_processing 后台采集中状态卡
	for _, tc := range []struct {
		pageID  string
		shellID string
	}{
		{"artist_search", "as_content_shell"},
		{"user_search", "us_content_shell"},
	} {
		p := pageByID[tc.pageID]
		if !strings.Contains(p.DataSources, tc.shellID) {
			t.Errorf("页面 %s DataSources 未绑定 target_blocks=%s", tc.pageID, tc.shellID)
		}
		for _, want := range []string{`"loading":`, `"error":`, `is_processing`, `立即刷新结果`, `后台采集中`} {
			if !strings.Contains(p.Blocks, want) {
				t.Errorf("页面 %s 缺少异步后台采集中交互要素: %s", tc.pageID, want)
			}
		}
	}
}

// TestGTTCustomRankVirtualFallback 验证定制榜主版使用 for_virtual 虚拟滚动，且旧壳能力协商可降级为分页 fallback。
func TestGTTCustomRankVirtualFallback(t *testing.T) {
	var target *models.DynamicPage
	for _, page := range BuildGTTAllPages("wx_gtt_custom_rank_test") {
		if page.PageID == "analysis_home" {
			target = page
			break
		}
	}
	if target == nil {
		t.Fatal("未找到 analysis_home 页面")
	}
	var blocks []models.BlockItem
	if err := json.Unmarshal([]byte(target.Blocks), &blocks); err != nil {
		t.Fatalf("analysis_home Blocks 反序列化失败: %v", err)
	}

	// 1. 主版必须下发 for_virtual，并携带触底自动加载与去重参数
	var virtualBlock *models.BlockItem
	_ = WalkBlocks(blocks, func(block *models.BlockItem) error {
		if block.Type == "for_virtual" {
			virtualBlock = block
		}
		return nil
	})
	if virtualBlock == nil {
		t.Fatal("analysis_home 缺少 for_virtual 虚拟滚动积木")
	}
	for _, key := range []string{"items", "item_height", "has_more", "load_more_action", "max_items"} {
		if _, ok := virtualBlock.Props[key]; !ok {
			t.Errorf("for_virtual 缺少必要属性: %s", key)
		}
	}
	loadMorePayload, _ := virtualBlock.Props["load_more_action"].(map[string]interface{})
	if loadMorePayload == nil {
		t.Fatal("for_virtual.load_more_action 结构非法")
	}
	if respCfg, _ := loadMorePayload["payload"].(map[string]interface{})["response"].(map[string]interface{}); respCfg == nil || respCfg["dedupe_key"] != "playlist_id" {
		t.Errorf("load_more_action 必须按 playlist_id 去重追加，实际: %#v", respCfg)
	}

	// 2. 模拟旧壳能力集（不含 for_virtual）过滤，必须降级出分页器且不再出现 for_virtual
	oldClientCaps := "view,text,image,scroll,for,input,textarea,switch,slider,swiper,video,picker,button,icon,modal,chart,webview,canvas_stage,page_scroll_to,set_state,request"
	filtered := FilterBlocksByCapabilities(blocks, oldClientCaps)
	foundPager := false
	_ = WalkBlocks(filtered, func(block *models.BlockItem) error {
		if block.Type == "for_virtual" {
			t.Errorf("旧壳降级后仍出现 for_virtual 积木: %s", block.ID)
		}
		if block.ID == "ah_custom_rank_pager" {
			foundPager = true
		}
		return nil
	})
	if !foundPager {
		t.Fatal("旧壳能力协商未降级出 ah_custom_rank_pager 分页器")
	}

	// 3. 模拟新壳能力集（含 for_virtual），必须保留虚拟滚动且不下发分页器
	newClientCaps := oldClientCaps + ",for_virtual"
	filteredNew := FilterBlocksByCapabilities(blocks, newClientCaps)
	hasVirtual := false
	hasPager := false
	var walkVisible func(list []models.BlockItem)
	walkVisible = func(list []models.BlockItem) {
		for i := range list {
			block := &list[i]
			if block.Type == "for_virtual" {
				hasVirtual = true
			}
			if block.ID == "ah_custom_rank_pager" {
				hasPager = true
			}
			walkVisible(block.Children)
		}
	}
	walkVisible(filteredNew)
	if !hasVirtual {
		t.Fatal("新壳能力协商后应保留 for_virtual 虚拟滚动")
	}
	if hasPager {
		t.Fatal("新壳能力协商后顶层不应再出现分页器（仅允许作为 for_virtual 的 fallback 兜底）")
	}
}
