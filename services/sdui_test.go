// Package services sdui_test.go
package services

import (
	"encoding/json"
	"hot_keyword/db"
	"hot_keyword/models"
	"strings"
	"testing"
	"time"
)

// TestValidation_AllStandardBlocksAndActions 验证协议白名单中的全部 block/action 均可校验并进入布局 IR。
func TestValidation_AllStandardBlocksAndActions(t *testing.T) {
	actionPayload := func(actionType string) map[string]interface{} {
		switch actionType {
		case "copy_text":
			return map[string]interface{}{"text": "matrix-test"}
		case "open_channels_activity":
			return map[string]interface{}{"feed_id": "export/test", "finder_user_name": "finder_test"}
		case "open_mini_program":
			return map[string]interface{}{"target_app_id": "wx516563cfe994bbc6"}
		case "subscribe_message":
			return map[string]interface{}{"template_id": "tmpl_test"}
		case "request":
			return map[string]interface{}{"endpoint": "game.redeem"}
		case "request_payment":
			return map[string]interface{}{"sku": "product_sku_matrix"}
		case "open_webview":
			return map[string]interface{}{"url_key": "component-lab"}
		case "set_state", "toggle_state":
			return map[string]interface{}{"key": "is_open", "value": true}
		case "show_error_state", "show_empty_state", "show_loading_state", "reset_block_state":
			return map[string]interface{}{"target": "matrix_target"}
		case "upload_file":
			return map[string]interface{}{"file_path": "$result.temp_file_path", "presigned_url": "https://upload.example.com/object"}
		case "delete_media":
			return map[string]interface{}{"endpoint": "media.delete"}
		case "open_map", "open_location":
			return map[string]interface{}{"latitude": 22.5431, "longitude": 114.0579, "scale": 16}
		case "open_wechat_service":
			return map[string]interface{}{"corp_id": "ww_matrix", "url": "https://work.weixin.qq.com/kfid/matrix"}
		case "save_qr", "save_image":
			return map[string]interface{}{"url": "https://example.com/customer-service.png"}
		case "open_miniprogram":
			return map[string]interface{}{"target_app_id": "wx_matrix_target"}
		case "open_internal_chat":
			return map[string]interface{}{"page_id": "customer_service"}
		case "check_capability":
			return map[string]interface{}{"capability": "payment"}
		default:
			return map[string]interface{}{}
		}
	}
	blocks := make([]models.BlockItem, 0, len(allowedBlockTypes))
	for blockType := range allowedBlockTypes {
		block := models.BlockItem{
			ID:   "matrix_" + blockType,
			Type: blockType,
			Props: map[string]interface{}{
				"title": "matrix " + blockType,
			},
		}
		blocks = append(blocks, block)
	}
	for actionType := range allowedActionTypes {
		blocks = append(blocks, models.BlockItem{
			ID:   "matrix_action_" + actionType,
			Type: "button",
			Props: map[string]interface{}{
				"text": actionType,
			},
			Action: &models.BlockAction{Type: actionType, Payload: actionPayload(actionType)},
		})
	}
	raw, err := json.Marshal(blocks)
	if err != nil {
		t.Fatalf("构造协议矩阵失败: %v", err)
	}
	page := &models.DynamicPage{
		AppID: "wx_test", PageID: "matrix", Title: "协议矩阵", BusinessType: "custom", Intent: "watch", Theme: "dark_glass",
		Blocks: string(raw),
	}
	report := ValidateDynamicPage(page)
	if !report.IsValid {
		t.Fatalf("全部标准 block/action 应通过校验: %+v", report.Errors)
	}
	ir, err := BuildPageLayoutIR(page, DefaultDeviceParams(), "normal")
	if err != nil || len(ir.Nodes) != len(blocks) {
		t.Fatalf("全部标准 block 应进入 Layout IR: err=%v nodes=%d expected=%d", err, len(ir.Nodes), len(blocks))
	}
}

// TestValidation_StateActionsRequireTargets 验证状态动作缺少目标字段时会在发布前被阻断。
func TestValidation_StateActionsRequireTargets(t *testing.T) {
	page := &models.DynamicPage{
		AppID:        "wx_state_target",
		PageID:       "state_target",
		Title:        "状态动作校验",
		BusinessType: "custom",
		Blocks: `[
			{"id":"set","type":"button","action":{"type":"set_state","payload":{"value":true}}},
			{"id":"block","type":"button","action":{"type":"show_error_state","payload":{}}}
		]`,
	}
	report := ValidateDynamicPage(page)
	if report.IsValid || len(report.Errors) < 2 {
		t.Fatalf("缺失状态目标必须阻断发布: %+v", report)
	}
}

// TestValidation_WebViewRequiresRegistryKey 验证 WebView 不能绕过登记表直接下发 URL。
func TestValidation_WebViewRequiresRegistryKey(t *testing.T) {
	page := &models.DynamicPage{AppID: "wx_webview", PageID: "webview", Title: "WebView", BusinessType: "custom", Intent: "watch", Theme: "light_clean", Blocks: `[{"id":"web","type":"button","action":{"type":"open_webview","payload":{"url":"https://wx.a0free.com"}}}]`}
	report := ValidateDynamicPage(page)
	if report.IsValid || !strings.Contains(strings.Join(report.Errors, " "), "url_key") {
		t.Fatalf("缺少 url_key 或直接 URL 的 WebView 动作必须被拒绝: %+v", report)
	}
	page.Blocks = `[{"id":"web","type":"button","action":{"type":"open_webview","payload":{"url_key":"component-lab"}}}]`
	if report := ValidateDynamicPage(page); !report.IsValid {
		t.Fatalf("合法 WebView url_key 不应被协议校验拒绝: %+v", report)
	}
}

// TestSDUIBlockSerialization 测试 SDUI 积木组件的 JSON 协议编解码
func TestSDUIBlockSerialization(t *testing.T) {
	action := models.BlockAction{
		Type:        "open_channels_activity",
		RequireAuth: false,
		Payload: map[string]interface{}{
			"feed_id":          "export/UzFfdHQ5M1F2cTVXWll4eW1GZz09",
			"finder_user_name": "gh_drama_official",
		},
	}

	block := models.BlockItem{
		ID:   "block_hero_test",
		Type: "view",
		TW:   "rounded-[24rpx] p-[24rpx]",
		Props: map[string]interface{}{
			"title":    "猴王下山",
			"subtitle": "全网爆火都市短剧",
		},
		Action: &action,
	}

	data, err := json.Marshal(block)
	if err != nil {
		t.Fatalf("序列化积木组件失败: %v", err)
	}

	var decoded models.BlockItem
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("反序列化积木组件失败: %v", err)
	}

	if decoded.ID != "block_hero_test" || decoded.Type != "view" {
		t.Fatalf("积木基础字段反序列化不一致")
	}
	if decoded.Action == nil || decoded.Action.Type != "open_channels_activity" {
		t.Fatalf("动作协议反序列化异常")
	}
	if decoded.TW != "rounded-[24rpx] p-[24rpx]" {
		t.Fatalf("SDUI 2.0 TW 样式属性反序列化异常")
	}
}

// TestEnvelopeStructure 测试响应信封规范
func TestEnvelopeStructure(t *testing.T) {
	envelope := models.PageResponseEnvelope{
		ProtocolVersion: "2.0",
		SchemaVersion:   3,
		RequestID:       "req_test_123",
		Page: models.DynamicPageDTO{
			PageID:       "home",
			Revision:     1,
			Status:       "published",
			Title:        "猴王下山",
			BusinessType: "drama",
			Intent:       "watch",
			Theme:        "dark_glass",
			Blocks:       []models.BlockItem{},
		},
		Data: map[string]interface{}{
			"keyword": "猴王下山",
		},
		CapabilitiesRequired: []string{"video", "clipboard"},
		Cache: models.EnvelopeCache{
			ETag:   "test_etag",
			MaxAge: 30,
		},
		Fallback: models.EnvelopeFallback{
			PageID: "home",
			Mode:   "static_safe",
		},
	}

	bytes, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("序列化信封失败: %v", err)
	}

	var decoded models.PageResponseEnvelope
	if err := json.Unmarshal(bytes, &decoded); err != nil {
		t.Fatalf("反序列化信封失败: %v", err)
	}

	if decoded.ProtocolVersion != "2.0" || decoded.SchemaVersion != 3 {
		t.Fatalf("信封版本号不匹配")
	}
	if decoded.Fallback.PageID != "home" {
		t.Fatalf("降级页面配置错误")
	}
}

// TestRebuildEnvelopeLayoutIRUsesCurrentBlocks 验证能力协商后的积木树会同步生成 IR，避免小程序渲染旧布局。
func TestRebuildEnvelopeLayoutIRUsesCurrentBlocks(t *testing.T) {
	s := NewSDUIService()
	page := &models.DynamicPage{
		AppID: "wx_test", PageID: "capability_page", Revision: 1, Title: "能力协商", BusinessType: "custom",
		Blocks: `[{"id":"old_block","type":"video"}]`,
	}
	envelope := &models.PageResponseEnvelope{
		Page: models.DynamicPageDTO{Blocks: []models.BlockItem{{ID: "fallback_block", Type: "text", Props: map[string]interface{}{"text": "降级内容"}}}},
		Data: map[string]interface{}{},
	}

	s.rebuildEnvelopeLayoutIR(page, envelope)
	if envelope.LayoutIR == nil || len(envelope.LayoutIR.Nodes) != 1 || envelope.LayoutIR.Nodes[0].ID != "fallback_block" {
		t.Fatalf("IR 必须与协商后的积木树一致: %+v", envelope.LayoutIR)
	}
}

// TestAdminSDUIManagement 测试管理端小程序与页面操作逻辑
func TestAdminSDUIManagement(t *testing.T) {
	s := NewSDUIService()

	// 基础参数校验测试
	if err := s.SaveApp(nil); err == nil {
		t.Fatalf("传入空 App 应报错")
	}
	if err := s.SavePage(nil); err == nil {
		t.Fatalf("传入空 Page 应报错")
	}
	if err := s.SetCurrentPage("", ""); err == nil {
		t.Fatalf("空参数设为主页应报错")
	}
}

// TestValidation_ShareAndSubscribeActions 测试 share 与 subscribe_message 动作白名单合规校验
func TestValidation_ShareAndSubscribeActions(t *testing.T) {
	page := &models.DynamicPage{
		AppID:        "wx_test_app",
		PageID:       "test_actions",
		Title:        "测试页面",
		BusinessType: "custom",
		Blocks: `[
			{
				"id": "btn_share",
				"type": "button",
				"action": {
					"type": "share",
					"payload": { "title": "推荐一部好剧" }
				}
			},
			{
				"id": "btn_sub",
				"type": "button",
				"action": {
					"type": "subscribe_message",
					"payload": { "template_id": "tmpl_123" }
				}
			}
		]`,
	}

	report := ValidateDynamicPage(page)
	if !report.IsValid {
		t.Fatalf("share 与 subscribe_message 应为合法原子动作，校验失败: %v", report.Errors)
	}
}

// TestValidation_RequestDataSecurityURL 测试 request_data 对非法外部 URL 的安全拦截
func TestValidation_RequestDataSecurityURL(t *testing.T) {
	// 1. 包含非法外部第三方绝对 URL 时应被安全拦截
	maliciousPage := &models.DynamicPage{
		AppID:        "wx_test_app",
		PageID:       "test_sec",
		BusinessType: "custom",
		Blocks: `[
			{
				"id": "btn_steal",
				"type": "button",
				"action": {
					"type": "request",
					"payload": {
						"url": "https://evil-attacker.com/steal-token"
					}
				}
			}
		]`,
	}

	report := ValidateDynamicPage(maliciousPage)
	if report.IsValid {
		t.Fatalf("request_data 指定外部绝对 URL 必须被拦截，但校验未阻断")
	}

	// 2. 使用同源相对路径时应正常通过
	safePage := &models.DynamicPage{
		AppID:        "wx_test_app",
		PageID:       "test_safe",
		Title:        "安全页面",
		BusinessType: "custom",
		Blocks: `[
			{
				"id": "btn_safe",
				"type": "button",
				"action": {
					"type": "request",
					"payload": {
						"url": "/api/v1/action/execute",
						"endpoint": "game.redeem"
					}
				}
			}
		]`,
	}

	safeReport := ValidateDynamicPage(safePage)
	if !safeReport.IsValid {
		t.Fatalf("合法的相对路径与受控 endpoint 校验应通过: %v", safeReport.Errors)
	}
}

// TestValidation_RequestAliasSecurityURL 验证 request 别名与 request_data 使用同一 URL 安全规则。
func TestValidation_RequestAliasSecurityURL(t *testing.T) {
	page := &models.DynamicPage{
		AppID: "wx_test_app", PageID: "request_alias_sec", Title: "安全校验", BusinessType: "custom",
		Blocks: `[{"id":"btn","type":"button","action":{"type":"request","payload":{"url":"https://evil.example/steal"}}}]`,
	}
	if report := ValidateDynamicPage(page); report.IsValid {
		t.Fatalf("request 别名包含外部 URL 时必须被拦截")
	}
}

// TestShareCardExpiryAndUnpublishedFallback 测试下架与过期页面的安全兜底渲染
func TestShareCardExpiryAndUnpublishedFallback(t *testing.T) {
	cardService := NewShareCardService()

	// 1. 已下架草稿页面渲染应生成安全兜底图
	unpublishedPage := &models.DynamicPage{
		AppID:        "wx_test",
		PageID:       "offline_page",
		Status:       "draft",
		Title:        "绝密未发布营销案",
		BusinessType: "custom",
	}
	pngBytes, err := cardService.RenderShareCardFromPage(unpublishedPage, "app_message")
	if err != nil || len(pngBytes) == 0 {
		t.Fatalf("生成图片失败: %v", err)
	}

	// 2. 已过期的线上页面渲染
	expiredTime := time.Now().Add(-1 * time.Hour)
	expiredPage := &models.DynamicPage{
		AppID:        "wx_test",
		PageID:       "expired_page",
		Status:       "published",
		Title:        "限时免费抽奖",
		ExpiresAt:    &expiredTime,
		BusinessType: "custom",
	}
	expPng, err := cardService.RenderShareCardFromPage(expiredPage, "timeline")
	if err != nil || len(expPng) == 0 {
		t.Fatalf("生成过期兜底图失败: %v", err)
	}
}

// TestDynamicDraftEnvelopeAssembly 测试 AssembleEnvelope 与草稿信封组装
func TestDynamicDraftEnvelopeAssembly(t *testing.T) {
	s := NewSDUIService()
	draftPage := &models.DynamicPage{
		AppID:        "wx_test",
		PageID:       "draft_preview_1",
		Revision:     2,
		Status:       "draft",
		Hidden:       true,
		Title:        "待审核的新版首页",
		BusinessType: "drama",
		Blocks: `[
			{
				"id": "hero_1",
				"type": "view",
				"props": { "title": "新剧预览" }
			}
		]`,
	}

	envelope, err := s.AssembleEnvelope(draftPage, map[string]string{"source": "mcp"}, "draft_preview")
	if err != nil {
		t.Fatalf("组装草稿信封失败: %v", err)
	}

	if envelope.Page.Title != "待审核的新版首页" {
		t.Fatalf("草稿信封标题未正确填充")
	}
	if envelope.Page.Status != "draft" {
		t.Fatalf("草稿信封状态应保留 draft")
	}
	if !envelope.Page.Hidden {
		t.Fatalf("草稿信封必须保留页面隐藏状态")
	}
	if len(envelope.Page.Blocks) != 1 || envelope.Page.Blocks[0].ID != "hero_1" {
		t.Fatalf("草稿积木树未正确组装")
	}
}

// TestAdminUser_UsernameValidation 测试管理员用户名强正则校验
func TestAdminUser_UsernameValidation(t *testing.T) {
	auth := NewAdminAuthService()

	// 非法用户名：含 XSS 攻击向量
	_, err := auth.CreateAdminUser("<script>alert(1)</script>", "validpass123", "攻击者", "editor")
	if err == nil {
		t.Fatalf("应拒绝包含脚本标签的非法用户名")
	}

	// 非法用户名：含单双引号与特殊字符
	_, err = auth.CreateAdminUser("admin' OR '1'='1", "validpass123", "注入者", "editor")
	if err == nil {
		t.Fatalf("应拒绝包含 SQL/JS 逃逸字符的用户名")
	}

	// 非法用户名：过短
	_, err = auth.CreateAdminUser("ab", "validpass123", "测试", "editor")
	if err == nil {
		t.Fatalf("应拒绝小于3个字符的用户名")
	}

	// 合法用户名
	u, err := auth.CreateAdminUser("valid_admin-01", "validpass123", "合格管理员", "editor")
	if err != nil {
		t.Fatalf("合法用户名应创建成功: %v", err)
	}
	if u.Username != "valid_admin-01" {
		t.Fatalf("用户名返回不一致")
	}
}

// TestScreenshotSignature_Security 测试截图签名安全与防篡改
func TestScreenshotSignature_Security(t *testing.T) {
	appID := "wx_test"
	pageID := "draft_p1"
	hash := "a1b2c3d4"
	expiresAt := time.Now().Add(10 * time.Minute).Unix()

	// 1. 生成正常有效签名
	sig := GenerateScreenshotSignature(appID, pageID, hash, expiresAt)
	if sig == "" {
		t.Fatalf("签名生成失败")
	}

	// 2. 正常验签应通过
	if !ValidateScreenshotSignature(appID, pageID, hash, expiresAt, sig) {
		t.Fatalf("有效签名验签失败")
	}

	// 3. 篡改参数 (如修改 pageID) 应验签失败
	if ValidateScreenshotSignature(appID, "another_page", hash, expiresAt, sig) {
		t.Fatalf("篡改 pageID 的签名不应通过")
	}

	// 4. 篡改 hash 应验签失败
	if ValidateScreenshotSignature(appID, pageID, "fake_hash", expiresAt, sig) {
		t.Fatalf("篡改 hash 的签名不应通过")
	}

	// 5. 过期签名应验签失败
	pastExpiresAt := time.Now().Add(-1 * time.Minute).Unix()
	pastSig := GenerateScreenshotSignature(appID, pageID, hash, pastExpiresAt)
	if ValidateScreenshotSignature(appID, pageID, hash, pastExpiresAt, pastSig) {
		t.Fatalf("过期签名不应通过验签")
	}
}

// TestSaveDraft_CASConflict 测试并发乐观锁 CAS 机制
func TestSaveDraft_CASConflict(t *testing.T) {
	if db.DB == nil {
		t.Skip("数据库未初始化，跳过持久化 CAS 并发测试")
	}

	s := NewSDUIService()
	appID := "cas_test_app"
	pageID := "cas_test_page"

	// 清理历史残留
	db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPageDraft{})

	draft1 := &models.DynamicPageDraft{
		AppID:        appID,
		PageID:       pageID,
		Title:        "CAS测试1",
		BusinessType: "drama",
		Intent:       "watch",
		Theme:        "dark_glass",
		Blocks:       `[]`,
	}

	// 第一次保存，版本应初始化为 1
	if err := s.SaveDraftWithAudit(draft1, "admin", 0); err != nil {
		t.Fatalf("首次保存草稿失败: %v", err)
	}

	// 用户 A 基于 v1 修改草稿
	draftA := &models.DynamicPageDraft{
		AppID:        appID,
		PageID:       pageID,
		Title:        "用户A修改",
		BusinessType: "drama",
		Intent:       "watch",
		Theme:        "dark_glass",
		Blocks:       `[]`,
	}
	if err := s.SaveDraftWithAudit(draftA, "adminA", 1); err != nil {
		t.Fatalf("用户 A 基于 v1 保存应成功: %v", err)
	}

	// 用户 B 仍基于 v1 保存，此时库内版本已是 v2，预期应触发 CAS 并发冲突
	draftB := &models.DynamicPageDraft{
		AppID:        appID,
		PageID:       pageID,
		Title:        "用户B并发冲突修改",
		BusinessType: "drama",
		Intent:       "watch",
		Theme:        "dark_glass",
		Blocks:       `[]`,
	}
	err := s.SaveDraftWithAudit(draftB, "adminB", 1)
	if err == nil {
		t.Fatalf("预期发生乐观锁并发冲突，但未报错")
	}
	if !strings.Contains(err.Error(), "乐观锁 CAS 拦截") {
		t.Fatalf("错误信息未包含乐观锁提示: %v", err)
	}

	// 清理测试数据
	db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPageDraft{})
}

// TestFilterBlocksByCapabilities 验证基于客户端能力集的积木协商过滤与 Fallback 优雅降级
func TestFilterBlocksByCapabilities(t *testing.T) {
	blocks := []models.BlockItem{
		{
			ID:   "block_1",
			Type: "text",
			Props: map[string]interface{}{
				"text": "Hello World",
			},
		},
		{
			ID:   "block_2_unsupported_with_fallback",
			Type: "unsupported_vr_3d_box",
			Props: map[string]interface{}{
				"title": "3D全息展示",
			},
			Fallback: &models.BlockItem{
				ID:   "block_2_fallback",
				Type: "image",
				Props: map[string]interface{}{
					"url": "https://cdn.example.com/fallback.jpg",
				},
			},
		},
		{
			ID:   "block_3_unsupported_no_fallback",
			Type: "unsupported_future_widget",
			Props: map[string]interface{}{
				"data": "xyz",
			},
		},
		{
			ID:   "block_4_container",
			Type: "view",
			Props: map[string]interface{}{
				"children": []models.BlockItem{
					{
						ID:   "sub_1",
						Type: "text",
						Props: map[string]interface{}{
							"text": "Sub Text",
						},
					},
					{
						ID:   "sub_2_unsupported",
						Type: "unsupported_child_sensor",
					},
				},
			},
		},
	}

	// 1. 测试空能力集（默认全量放行）
	rawList := FilterBlocksByCapabilities(blocks, "")
	if len(rawList) != 4 {
		t.Fatalf("空能力集应当全量放行全部积木，实际得到: %d", len(rawList))
	}

	// 2. 模拟客户端上报的能力集：仅支持 text, image, view
	clientCaps := "text, image, view"
	filtered := FilterBlocksByCapabilities(blocks, clientCaps)

	// 预期结果：
	// block_1 (text) -> 保留
	// block_2 (unsupported) -> 降级为 block_2_fallback (image) 保留
	// block_3 (unsupported, 无 fallback) -> 剔除
	// block_4 (container) -> 保留，其 sub_1 保留，sub_2 被剔除
	if len(filtered) != 3 {
		t.Fatalf("预期过滤后剩余 3 个根积木，实际得到: %d", len(filtered))
	}

	if filtered[0].ID != "block_1" || filtered[0].Type != "text" {
		t.Errorf("第一个积木应为 block_1 (text)，实际为: %+v", filtered[0])
	}

	if filtered[1].ID != "block_2_fallback" || filtered[1].Type != "image" {
		t.Errorf("第二个积木应成功降级为 fallback (image)，实际为: %+v", filtered[1])
	}

	if filtered[2].ID != "block_4_container" {
		t.Errorf("第三个积木应为 block_4_container，实际为: %+v", filtered[2])
	}

	// 验证容器内部子积木过滤
	children, ok := filtered[2].Props["children"].([]models.BlockItem)
	if !ok || len(children) != 1 {
		t.Fatalf("容器内子积木预期过滤后仅保留 1 个支持的 sub_1，实际: %+v", filtered[2].Props["children"])
	}
	if children[0].ID != "sub_1" {
		t.Errorf("容器保留的子积木 ID 错误: %s", children[0].ID)
	}
}

// TestFilterBlocksByCapabilitiesInTabs 验证 Tabs 子树同样执行能力协商与 fallback 降级。
func TestFilterBlocksByCapabilitiesInTabs(t *testing.T) {
	blocks := []models.BlockItem{
		{
			ID:   "tabs_root",
			Type: "tabs",
			Props: map[string]interface{}{
				"tabs": []interface{}{
					map[string]interface{}{
						"key": "main",
						"blocks": []interface{}{
							map[string]interface{}{"id": "tab_text", "type": "text", "props": map[string]interface{}{"text": "保留"}},
							map[string]interface{}{
								"id":       "tab_unknown_with_fallback",
								"type":     "unsupported_block",
								"fallback": map[string]interface{}{"id": "tab_fallback", "type": "text", "props": map[string]interface{}{"text": "降级"}},
							},
							map[string]interface{}{"id": "tab_unknown", "type": "unsupported_block"},
						},
					},
				},
			},
		},
	}

	filtered := FilterBlocksByCapabilities(blocks, "tabs,text")
	if len(filtered) != 1 {
		t.Fatalf("Tabs 根积木应保留，实际为 %d", len(filtered))
	}
	tabs, ok := filtered[0].Props["tabs"].([]interface{})
	if !ok || len(tabs) != 1 {
		t.Fatalf("Tabs 配置结构丢失: %+v", filtered[0].Props["tabs"])
	}
	tab, ok := tabs[0].(map[string]interface{})
	if !ok {
		t.Fatalf("Tab 配置类型异常: %+v", tabs[0])
	}
	tabBlocks, ok := tab["blocks"].([]interface{})
	if !ok || len(tabBlocks) != 2 {
		t.Fatalf("Tab 子块应保留 text 与 fallback，实际: %+v", tab["blocks"])
	}
	fallback, ok := tabBlocks[1].(map[string]interface{})
	if !ok || fallback["id"] != "tab_fallback" || fallback["type"] != "text" {
		t.Fatalf("Tab 子块 fallback 未正确替换: %+v", tabBlocks[1])
	}
}

// TestFilterBlocksByCapabilitiesForNativeActions 验证缺少原生动作能力时，整块必须 fallback 或剔除。
func TestFilterBlocksByCapabilitiesForNativeActions(t *testing.T) {
	blocks := []models.BlockItem{
		{
			ID:   "subscribe_button",
			Type: "button",
			Action: &models.BlockAction{
				Type:    "subscribe_message",
				Payload: map[string]interface{}{"template_id": "tmpl_1"},
				OnSuccess: []models.BlockAction{
					{Type: "copy_text", Payload: map[string]interface{}{"text": "subscribed"}},
				},
			},
			Fallback: &models.BlockItem{
				ID:    "subscribe_fallback",
				Type:  "text",
				Props: map[string]interface{}{"text": "当前版本暂不支持订阅"},
			},
		},
		{
			ID:     "payment_button",
			Type:   "button",
			Action: &models.BlockAction{Type: "request_payment", Payload: map[string]interface{}{"sku": "sku_1"}},
		},
	}

	filtered := FilterBlocksByCapabilities(blocks, "button,text")
	if len(filtered) != 1 || filtered[0].ID != "subscribe_fallback" || filtered[0].Type != "text" {
		t.Fatalf("不支持订阅能力时应使用 fallback，实际: %+v", filtered)
	}
	if supported := FilterBlocksByCapabilities(blocks, "button,text,clipboard,subscribe_message,payment"); len(supported) != 2 {
		t.Fatalf("声明全部动作能力后应保留所有积木，实际: %+v", supported)
	}
}

// TestPersonalizedETagIsolation 验证 ETag 会随登录态、能力、查询参数和访问者摘要变化。
func TestPersonalizedETagIsolation(t *testing.T) {
	page := &models.DynamicPage{PageID: "home", Revision: 2, UpdatedAt: time.Unix(1700000000, 0)}
	base := computePersonalizedETag(page, nil, "", false, nil)
	if base == "" {
		t.Fatal("ETag 不应为空")
	}
	if base != computePersonalizedETag(page, nil, "", false, nil) {
		t.Fatal("相同输入应生成相同 ETag")
	}
	variants := map[string]string{
		"登录态": computePersonalizedETag(page, nil, "", true, nil),
		"能力":  computePersonalizedETag(page, nil, "video", false, nil),
		"查询":  computePersonalizedETag(page, map[string]string{"id": "1"}, "", false, nil),
		"访问者": computePersonalizedETag(page, nil, "", false, map[string]interface{}{"membership_level": 1}),
	}
	for name, etag := range variants {
		if etag == base {
			t.Fatalf("%s 变化后 ETag 不应相同", name)
		}
	}
}

// releaseTestPage 构造只包含一个动作按钮的发布页面。
func releaseTestPage(t *testing.T, actionType string, payload map[string]interface{}) *models.DynamicPage {
	t.Helper()
	blocks := []models.BlockItem{{
		ID: "release_action", Type: "button",
		Props:  map[string]interface{}{"text": "执行"},
		Action: &models.BlockAction{Type: actionType, Payload: payload},
	}}
	encoded, err := json.Marshal(blocks)
	if err != nil {
		t.Fatal(err)
	}
	return &models.DynamicPage{
		AppID: "wx_release_test", PageID: "release_test", Title: "发布校验",
		BusinessType: "custom", Intent: "watch", Theme: "light_clean", Status: "published", Blocks: string(encoded),
	}
}

// TestReleaseValidation_RejectsUnregisteredEndpoint 验证发布门禁拒绝未登记的受控端点。
func TestReleaseValidation_RejectsUnregisteredEndpoint(t *testing.T) {
	page := releaseTestPage(t, "request", map[string]interface{}{"endpoint": "not.registered"})
	report := ValidateDynamicPageForRelease(page)
	if report.IsValid || !strings.Contains(strings.Join(report.Errors, ";"), "未登记") {
		t.Fatalf("未登记端点应阻断发布: %+v", report)
	}
}

// TestReleaseValidation_RejectsUnsafeURL 验证发布门禁拒绝内部路由和动态 URL。
func TestReleaseValidation_RejectsUnsafeURL(t *testing.T) {
	for _, rawURL := range []string{"/api/v1/admin/pages", "https://example.com/x", "/api/v1/articles/$item.id"} {
		page := releaseTestPage(t, "request", map[string]interface{}{"url": rawURL})
		report := ValidateDynamicPageForRelease(page)
		if report.IsValid {
			t.Fatalf("URL %q 不应通过发布校验", rawURL)
		}
	}
	allowed := releaseTestPage(t, "request", map[string]interface{}{"url": "/api/v1/articles?id=1"})
	if report := ValidateDynamicPageForRelease(allowed); !report.IsValid {
		t.Fatalf("同源白名单 URL 应通过: %+v", report)
	}
}

// TestReleaseValidation_RequiresSKU 验证支付动作必须带 SKU。
func TestReleaseValidation_RequiresSKU(t *testing.T) {
	for _, actionType := range []string{"request_payment"} {
		page := releaseTestPage(t, actionType, map[string]interface{}{})
		if report := ValidateDynamicPageForRelease(page); report.IsValid {
			t.Fatalf("%s 缺少 SKU 时不应通过发布校验", actionType)
		}
		valid := releaseTestPage(t, actionType, map[string]interface{}{"sku": "sku-1"})
		if report := ValidateDynamicPageForRelease(valid); !report.IsValid {
			t.Fatalf("%s 携带 SKU 时应通过: %+v", actionType, report)
		}
	}
}

// TestValidation_RejectsOversizedPageAndRepeat 验证页面积木数、序列化大小与 repeat 上限。
func TestValidation_RejectsOversizedPageAndRepeat(t *testing.T) {
	blocks := make([]models.BlockItem, 0, maxBlocksPerPage+1)
	for index := 0; index <= maxBlocksPerPage; index++ {
		blocks = append(blocks, models.BlockItem{ID: "block_" + string(rune('a'+index%26)) + string(rune('a'+index/26)), Type: "text", Props: map[string]interface{}{"text": "块"}})
	}
	encoded, _ := json.Marshal(blocks)
	page := &models.DynamicPage{AppID: "wx_test", PageID: "too_many", Title: "超限", Blocks: string(encoded)}
	if report := ValidateDynamicPage(page); report.IsValid {
		t.Fatal("超过顶层积木上限应被拒绝")
	}

	unknownBlocks, _ := json.Marshal([]models.BlockItem{{
		ID: "unknown_block", Type: "unknown_legacy_block", Props: map[string]interface{}{"title": "未知原语"},
	}})
	unknownPage := &models.DynamicPage{AppID: "wx_test", PageID: "unknown_primitive", Title: "未知原语", Blocks: string(unknownBlocks)}
	if report := ValidateDynamicPage(unknownPage); report.IsValid {
		t.Fatal("未知原语且无 fallback 应被阻断")
	}
}

// TestBuildMaintenancePageIsValid 验证兜底维护页始终可以渲染。
func TestBuildMaintenancePageIsValid(t *testing.T) {
	page := buildMaintenancePage("wx_fallback_test")
	if report := ValidateDynamicPage(page); !report.IsValid {
		t.Fatalf("维护页协议应合法: %+v", report.Errors)
	}
	ir, err := BuildPageLayoutIR(page, DefaultDeviceParams(), "normal")
	if err != nil || len(ir.Nodes) == 0 {
		t.Fatalf("维护页应生成非空 Layout IR: err=%v nodes=%d", err, len(ir.Nodes))
	}
}

// TestRequestPaymentPayloadSupportsCartItems 验证支付动作支持购物车明细与数量边界。
func TestRequestPaymentPayloadSupportsCartItems(t *testing.T) {
	valid := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"sku": "sku-a", "quantity": float64(2)},
			map[string]interface{}{"sku": "sku-b", "quantity": float64(1)},
		},
	}
	if !isValidRequestPaymentPayload(valid) {
		t.Fatal("合法购物车明细应通过校验")
	}
	invalidQuantity := map[string]interface{}{
		"items": []interface{}{map[string]interface{}{"sku": "sku-a", "quantity": float64(0)}},
	}
	if isValidRequestPaymentPayload(invalidQuantity) {
		t.Fatal("数量为 0 应被拒绝")
	}
	missingSKU := map[string]interface{}{
		"items": []interface{}{map[string]interface{}{"quantity": float64(1)}},
	}
	if isValidRequestPaymentPayload(missingSKU) {
		t.Fatal("缺少 SKU 应被拒绝")
	}
	if isValidRequestPaymentPayload(map[string]interface{}{"items": []interface{}{}}) {
		t.Fatal("空购物车应被拒绝")
	}
}

// TestShareAccessModeValidation 验证分享访问策略只接受受控模式。
func TestShareAccessModeValidation(t *testing.T) {
	valid := &models.DynamicPage{AppID: "app", PageID: "p", Title: "t", Blocks: "[]", ShareConfig: `{"access":{"mode":"owner"}}`}
	if report := ValidateDynamicPage(valid); !report.IsValid {
		t.Fatalf("合法分享模式不应被拒绝: %#v", report.Errors)
	}
	invalid := &models.DynamicPage{AppID: "app", PageID: "p", Title: "t", Blocks: "[]", ShareConfig: `{"access":{"mode":"friends"}}`}
	if report := ValidateDynamicPage(invalid); report.IsValid {
		t.Fatal("未知分享模式必须被拒绝")
	}
	broken := &models.DynamicPage{AppID: "app", PageID: "p", Title: "t", Blocks: "[]", ShareConfig: `{bad`}
	if report := ValidateDynamicPage(broken); report.IsValid {
		t.Fatal("非法 share_config JSON 必须被拒绝")
	}
}

// TestShareAccessInference 验证仅付费文章默认会员守卫，AI 门户保持公开分享。
func TestShareAccessInference(t *testing.T) {
	service := NewSDUIService()
	raw := &models.DynamicPage{AppID: "app", PageID: "p", Theme: "dark_glass", Blocks: "[]"}
	build := func(businessType string) *models.PageResponseEnvelope {
		return &models.PageResponseEnvelope{
			Page:   models.DynamicPageDTO{PageID: "p", Title: "t", BusinessType: businessType, Blocks: []models.BlockItem{{ID: "b", Type: "text"}}},
			Viewer: map[string]interface{}{"logged_in": false, "membership_level": float64(0)},
			Data:   map[string]interface{}{},
		}
	}
	article := build("ai_article")
	service.applyShareAccess(article, raw, map[string]string{"from": "share"}, false, 0)
	if article.Viewer["share_guard"] == nil {
		t.Fatal("付费文章分享应默认触发会员/登录守卫")
	}
	portal := build("ai_breakthrough")
	service.applyShareAccess(portal, raw, map[string]string{"from": "share"}, false, 0)
	if portal.Viewer["share_guard"] != nil || len(portal.Page.Blocks) != 1 {
		t.Fatal("AI 门户分享不应被默认会员守卫拦截")
	}
}

// TestPageEntityProviders 验证内核按 business_type 调度领域装配器，未知类型只返回通用字段。
func TestPageEntityProviders(t *testing.T) {
	entity := AssemblePageEntity("app", "query", "查询词", map[string]string{"query_value": "42"})
	if entity["title"] != "查询词" || entity["query_value"] != "42" || entity["status"] != "ready" {
		t.Fatalf("query 领域装配结果错误: %#v", entity)
	}
	download := AssemblePageEntity("app", "download", "", nil)
	if download["platform"] != "Android / iOS" || download["status"] != "verified" {
		t.Fatalf("download 领域装配结果错误: %#v", download)
	}
	unknown := AssemblePageEntity("app", "unknown", "标题", nil)
	if unknown["title"] != "标题" || len(unknown) != 1 {
		t.Fatalf("未知业务类型应只返回通用字段: %#v", unknown)
	}
}

// TestSDUIDataSourcesLifecycle 端到端验证含 data_sources 的页面在编码/解码、派生草稿、打补丁、发布、回滚全生命周期中不丢失。
func TestSDUIDataSourcesLifecycle(t *testing.T) {
	dsV1 := `[{"key":"rank_list","upstream":"gtt_analytics","path":"/api/rank","method":"GET"}]`
	dsV2 := `[{"key":"rank_list","upstream":"gtt_analytics","path":"/api/rank/v2","method":"GET"}]`

	// 0. 校验 MCP 解码数组型 data_sources 与信封装配不丢失
	decoded, err := decodeMCPPage(map[string]interface{}{
		"app_id":        "wx_ds_lifecycle",
		"page_id":       "ds_home",
		"title":         "数据源测试页",
		"business_type": "custom",
		"blocks":        []interface{}{},
		"data_sources": []interface{}{
			map[string]interface{}{"key": "rank_list", "upstream": "gtt_analytics", "path": "/api/rank", "method": "GET"},
		},
	})
	if err != nil {
		t.Fatalf("decodeMCPPage 解析数组型 data_sources 失败: %v", err)
	}
	if !strings.Contains(decoded.DataSources, `"rank_list"`) {
		t.Fatalf("decodeMCPPage 丢失 data_sources: %s", decoded.DataSources)
	}

	if db.DB == nil {
		t.Skip("数据库未初始化，跳过持久化派生/发布/回滚闭环测试")
	}

	appID := "wx_ds_lifecycle"
	pageID := "ds_home"
	db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPageRevision{})
	db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPageDraft{})
	db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPage{})
	db.DB.Where("app_id = ?", appID).Delete(&models.MiniApp{})
	defer func() {
		db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPageRevision{})
		db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPageDraft{})
		db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).Delete(&models.DynamicPage{})
		db.DB.Where("app_id = ?", appID).Delete(&models.MiniApp{})
	}()

	if err := db.DB.Create(&models.MiniApp{AppID: appID, AppName: "数据源测试小程序", CurrentPage: pageID}).Error; err != nil {
		t.Fatalf("创建测试小程序失败: %v", err)
	}

	sdui := NewSDUIService()

	// 1. 先发布含 data_sources 的 v1 页面
	pageV1 := &models.DynamicPage{
		AppID:        appID,
		PageID:       pageID,
		Status:       "published",
		Title:        "数据源测试页 v1",
		BusinessType: "custom",
		Theme:        "dark_glass",
		Blocks:       `[{"id":"title_1","type":"text","props":{"text":"v1"}}]`,
		DataSources:  dsV1,
	}
	if err := sdui.SavePageWithAudit(pageV1, "admin", "初始发布 v1", 0); err != nil {
		t.Fatalf("发布 v1 失败: %v", err)
	}

	// 2. 派生草稿，校验 data_sources 完整继承
	draft, err := sdui.GetRawDraft(appID, pageID)
	if err != nil {
		t.Fatalf("派生草稿失败: %v", err)
	}
	if strings.TrimSpace(draft.DataSources) != dsV1 {
		t.Fatalf("派生草稿丢失 data_sources: got=%s want=%s", draft.DataSources, dsV1)
	}

	// 3. 通过 Patch 修改 /data_sources 并校验返回值保留
	patched, err := PatchDynamicPageDraft(appID, pageID, []PatchOp{
		{Op: "replace", Path: "/data_sources", Value: dsV2},
	})
	if err != nil {
		t.Fatalf("Patch /data_sources 失败: %v", err)
	}
	if strings.TrimSpace(patched.DataSources) != dsV2 {
		t.Fatalf("Patch 后草稿 data_sources 不匹配: got=%s want=%s", patched.DataSources, dsV2)
	}

	// 4. 从草稿发布为 v2，校验线上页面保留 dsV2
	publishedV2, err := sdui.PublishDraftWithRevision(appID, pageID, "admin", "发布 v2", patched.Revision)
	if err != nil {
		t.Fatalf("发布草稿 v2 失败: %v", err)
	}
	if strings.TrimSpace(publishedV2.DataSources) != dsV2 {
		t.Fatalf("发布 v2 后 data_sources 丢失: got=%s want=%s", publishedV2.DataSources, dsV2)
	}

	// 5. 回滚至 v1，校验线上页面与回滚返回值均恢复为 dsV1
	rolledBack, err := sdui.RollbackPageRevision(appID, pageID, 1)
	if err != nil {
		t.Fatalf("回滚至 v1 失败: %v", err)
	}
	if strings.TrimSpace(rolledBack.DataSources) != dsV1 {
		t.Fatalf("回滚至 v1 后 data_sources 丢失: got=%s want=%s", rolledBack.DataSources, dsV1)
	}
	var reloaded models.DynamicPage
	if err := db.DB.Where("app_id = ? AND page_id = ?", appID, pageID).First(&reloaded).Error; err != nil {
		t.Fatalf("重查线上页面失败: %v", err)
	}
	if strings.TrimSpace(reloaded.DataSources) != dsV1 {
		t.Fatalf("数据库内回滚后 data_sources 丢失: got=%s want=%s", reloaded.DataSources, dsV1)
	}
}

// TestProtocolRelativeURLPathTraversalBlocked 验证 isAllowedReleaseRelativeURL 阻断路径穿越与编码绕过。
func TestProtocolRelativeURLPathTraversalBlocked(t *testing.T) {
	blocked := []string{
		"/api/v1/articles/../admin/pages",
		"/api/v1/articles/%2e%2e/admin/pages",
		"/api/v1/articles/%2E%2E/admin/pages",
		"/api/v1/articles/%2fadmin/pages",
		"/api/v1/articles\\..\\admin",
		"/api/v1/articles/%5cadmin",
		"//evil.com/api/v1/articles",
	}
	for _, raw := range blocked {
		if isAllowedReleaseRelativeURL(raw) {
			t.Fatalf("危险路径 %q 必须被 isAllowedReleaseRelativeURL 拦截", raw)
		}
	}
	if !isAllowedReleaseRelativeURL("/api/v1/articles?id=123") {
		t.Fatal("合法同源白名单路径应当放行")
	}
}

// TestValidateTWStringBlocksInjections 验证 SDUI 2.0 ValidateTWString 拦截非法注入。
func TestValidateTWStringBlocksInjections(t *testing.T) {
	cases := []string{
		"bg-[url(javascript:alert(1))]",
		"text-[expression(1)]",
	}
	for _, tw := range cases {
		if err := ValidateTWString(tw); err == nil {
			t.Fatalf("非法 TW %q 必须被 ValidateTWString 拦截", tw)
		}
	}
	if err := ValidateTWString("flex flex-col p-[24rpx] rounded-[20rpx] bg-[#ffffff]"); err != nil {
		t.Fatalf("合法 TW 不应被拦截: %v", err)
	}
}

// TestSDUIDataSourcesCapabilityAndWalkActions 验证 DataSources 纳入 upstream 能力依赖及 WalkActions 全树遍历。
func TestSDUIDataSourcesCapabilityAndWalkActions(t *testing.T) {
	blocks := []models.BlockItem{
		{
			ID:   "card_1",
			Type: "custom",
			Props: map[string]interface{}{
				"purchase_action": map[string]interface{}{
					"type": "request_payment",
					"payload": map[string]interface{}{
						"sku": "vip_month",
						"on_complete": []interface{}{
							map[string]interface{}{
								"type":    "toast",
								"payload": map[string]interface{}{"text": "完成"},
							},
						},
					},
				},
			},
		},
	}

	seen := map[string]bool{}
	if err := WalkActions(blocks, func(a *models.BlockAction) error {
		seen[a.Type] = true
		return nil
	}); err != nil {
		t.Fatalf("WalkActions 遍历失败: %v", err)
	}
	if !seen["request_payment"] || !seen["toast"] {
		t.Fatalf("WalkActions 必须遍历 Props 内嵌动作及 payload.on_complete，实际: %#v", seen)
	}

	// 验证非空 DataSources 纳入 upstream 能力依赖
	matrix := map[string]models.CapabilityMatrixEntry{
		"payment":  {State: "enabled"},
		"upstream": {State: "disabled"},
	}
	report := ValidatePageCapabilitiesForMatrix(blocks, matrix, true, `[{"key":"list","upstream":"gtt","path":"/api/list"}]`)
	if report.IsValid {
		t.Fatal("存在非空 DataSources 且 upstream 能力未启用时应阻断发布")
	}
}

// TestMCPAdminExecuteConfirmedPassthrough 验证 sdui.admin.execute 将顶层 confirmed 写入 payload["confirmed"]。
func TestMCPAdminExecuteConfirmedPassthrough(t *testing.T) {
	server := NewMCPService()
	payload := map[string]interface{}{"app_id": "wx_test_confirmed"}
	// 传入未知写操作：在 ExecuteAdminMCPOperationWithTenant 中不会因缺少 payload["confirmed"] 被拦截，而是进入操作分发
	_, err := server.ExecuteToolWithContext("admin_tester", "wx_test_confirmed", []string{"release"}, "sdui.admin.execute", map[string]interface{}{
		"app_id":    "wx_test_confirmed",
		"operation": "unknown.write.op",
		"confirmed": true,
		"payload":   payload,
	})
	if err == nil {
		t.Fatal("未知操作应返回错误")
	}
	if strings.Contains(err.Error(), "confirmed") {
		t.Fatalf("顶层 confirmed=true 应已透传至 payload，不应再报 confirmed 错误: %v", err)
	}
	if got, ok := payload["confirmed"].(bool); !ok || !got {
		t.Fatalf("payload[\"confirmed\"] 应为 true，实际: %#v", payload["confirmed"])
	}
}

// TestSDUIVersionSupport 验证 X-SDUI-Version 白名单仅放行空值与 2.0，拦截 1.1 及其他非法版本。
func TestSDUIVersionSupport(t *testing.T) {
	for _, v := range []string{"", "2.0", " 2.0 "} {
		if !IsSupportedSDUIVersion(v) {
			t.Fatalf("版本 %q 应受支持", v)
		}
	}
	for _, v := range []string{"0.9", "1.0", "1.1", "2.1", "3.0"} {
		if IsSupportedSDUIVersion(v) {
			t.Fatalf("非法版本 %q 应被拒绝", v)
		}
	}
}

// TestSDUIMaintenancePagePrimitives 验证维护页仅使用纯 SDUI 2.0 原语（view / text / button）。
func TestSDUIMaintenancePagePrimitives(t *testing.T) {
	page := buildMaintenancePage("wx_test_maint")
	var blocks []models.BlockItem
	if err := json.Unmarshal([]byte(page.Blocks), &blocks); err != nil {
		t.Fatalf("解析维护页积木失败: %v", err)
	}
	allowed := map[string]bool{"view": true, "text": true, "button": true}
	if err := WalkBlocks(blocks, func(b *models.BlockItem) error {
		if !allowed[b.Type] {
			t.Fatalf("维护页包含非 SDUI 2.0 原语积木: %s", b.Type)
		}
		return nil
	}); err != nil {
		t.Fatalf("遍历维护页积木失败: %v", err)
	}
}

// TestProtocolValidatorNestedNativeActionsAndUploadFile 验证嵌套块原生动作校验与 upload_file 同源相对 url 放行。
func TestProtocolValidatorNestedNativeActionsAndUploadFile(t *testing.T) {
	blocks := []models.BlockItem{
		{
			ID:   "wrap",
			Type: "view",
			Children: []models.BlockItem{
				{ID: "loc", Type: "button", Props: map[string]interface{}{"label": "定位"}, Action: &models.BlockAction{Type: "open_location", Payload: map[string]interface{}{}}},
				{ID: "save", Type: "button", Props: map[string]interface{}{"label": "保存"}, Action: &models.BlockAction{Type: "save_image", Payload: map[string]interface{}{}}},
				{ID: "cs", Type: "button", Props: map[string]interface{}{"label": "客服"}, Action: &models.BlockAction{Type: "open_customer_service", Payload: map[string]interface{}{"url": "http://insecure.example.com"}}},
			},
		},
	}
	rawBlocks, _ := json.Marshal(blocks)
	report := ValidateDynamicPage(&models.DynamicPage{
		AppID: "wx_test", PageID: "p1", Title: "测试", BusinessType: "custom", Blocks: string(rawBlocks),
	})
	if report.IsValid {
		t.Fatal("嵌套块中的非法 open_location / save_image / open_customer_service 应校验失败")
	}

	uploadBlocks := []models.BlockItem{
		{
			ID:     "up",
			Type:   "button",
			Props:  map[string]interface{}{"label": "上传"},
			Action: &models.BlockAction{Type: "upload_file", Payload: map[string]interface{}{"file_path": "/tmp/a.png", "url": "/api/v1/media/upload"}},
		},
	}
	rawUpload, _ := json.Marshal(uploadBlocks)
	uploadReport := ValidateDynamicPage(&models.DynamicPage{
		AppID: "wx_test", PageID: "p2", Title: "上传", BusinessType: "custom", Blocks: string(rawUpload),
	})
	if !uploadReport.IsValid {
		t.Fatalf("upload_file 携带合法同源相对 url 应校验通过，实际错误: %v", uploadReport.Errors)
	}
}

// TestPipeNewTwelvePipes 验证 expr_pipes 新增 12 个受控管道与前端同构。
func TestPipeNewTwelvePipes(t *testing.T) {
	if got := ApplyPipe(1234.5, "format_currency"); got != "¥1,234.50" {
		t.Fatalf("format_currency 异常: %v", got)
	}
	if got := ApplyPipe("2026-12-01 10:00:00", "relative_time:2026-12-01 10:05:00"); got != "5分钟前" {
		t.Fatalf("relative_time 异常: %v", got)
	}
	if got := ApplyPipe("13812345678", "mask_phone"); got != "138****5678" {
		t.Fatalf("mask_phone 异常: %v", got)
	}
	if got := ApplyPipe("  hi  ", "trim"); got != "hi" {
		t.Fatalf("trim 异常: %v", got)
	}
	if got := ApplyPipe("abc", "upper"); got != "ABC" {
		t.Fatalf("upper 异常: %v", got)
	}
	if got := ApplyPipe("ABC", "lower"); got != "abc" {
		t.Fatalf("lower 异常: %v", got)
	}
	if got := ApplyPipe("a-b-c", "replace:-,_"); got != "a_b_c" {
		t.Fatalf("replace 异常: %v", got)
	}
	if got := ApplyPipe(10, "add:5"); got != float64(15) {
		t.Fatalf("add 异常: %v", got)
	}
	if got := ApplyPipe(10, "sub:3"); got != float64(7) {
		t.Fatalf("sub 异常: %v", got)
	}
	if got := ApplyPipe(4, "mul:2.5"); got != float64(10) {
		t.Fatalf("mul 异常: %v", got)
	}
	if got := ApplyPipe(10, "div:4"); got != float64(2.5) {
		t.Fatalf("div 异常: %v", got)
	}
	if got := ApplyPipe(10, "div:0"); got != float64(0) {
		t.Fatalf("div 除零保护异常: %v", got)
	}
	items := []interface{}{
		map[string]interface{}{"name": "b", "score": 20},
		map[string]interface{}{"name": "a", "score": 50},
	}
	sorted, ok := ApplyPipe(items, "sort_by:score,desc").([]interface{})
	if !ok || len(sorted) != 2 || sorted[0].(map[string]interface{})["name"] != "a" {
		t.Fatalf("sort_by 异常: %#v", sorted)
	}
}

// TestValidationConditionNewSixOperators 验证 EvaluateCondition 新增 6 个受控条件操作符。
func TestValidationConditionNewSixOperators(t *testing.T) {
	ctx := map[string]interface{}{
		"state": map[string]interface{}{
			"title": "hello_world",
			"tags":  []interface{}{"go", "sdui"},
			"empty": "",
		},
	}
	if !EvaluateCondition(map[string]interface{}{"path": "$state.title", "contains": "world"}, ctx) {
		t.Fatal("contains 字符串匹配失败")
	}
	if !EvaluateCondition(map[string]interface{}{"path": "$state.tags", "contains": "sdui"}, ctx) {
		t.Fatal("contains 数组匹配失败")
	}
	if !EvaluateCondition(map[string]interface{}{"path": "$state.title", "starts_with": "hello"}, ctx) {
		t.Fatal("starts_with 匹配失败")
	}
	if !EvaluateCondition(map[string]interface{}{"path": "$state.title", "ends_with": "world"}, ctx) {
		t.Fatal("ends_with 匹配失败")
	}
	if !EvaluateCondition(map[string]interface{}{"path": "$state.empty", "empty": true}, ctx) {
		t.Fatal("empty 匹配失败")
	}
	if !EvaluateCondition(map[string]interface{}{"path": "$state.tags", "length_gt": 1}, ctx) {
		t.Fatal("length_gt 匹配失败")
	}
	if !EvaluateCondition(map[string]interface{}{"path": "$state.tags", "length_lte": 2}, ctx) {
		t.Fatal("length_lte 匹配失败")
	}
}

// TestMCPContractsActionAlignment 验证 update_list_item / remove_list_item / storage_get 契约参数名对齐 action.ts。
func TestMCPContractsActionAlignment(t *testing.T) {
	actions := mcpActionContracts()
	checkPayload := func(name string, wantContains string) {
		entry, ok := actions[name].(map[string]interface{})
		if !ok {
			t.Fatalf("缺少动作契约 %s", name)
		}
		payload, _ := entry["payload"].([]string)
		joined := strings.Join(payload, ",")
		if !strings.Contains(joined, wantContains) {
			t.Fatalf("动作 %s 参数契约应包含 %q，实际: %v", name, wantContains, payload)
		}
	}
	checkPayload("update_list_item", "match_field")
	checkPayload("update_list_item", "patch")
	checkPayload("remove_list_item", "match_field")
	checkPayload("storage_get", "save_as")
}
