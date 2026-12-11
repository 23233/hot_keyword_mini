// Package services gtt_template.go
package services

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"hot_keyword/models"
)

// GTTTenantPreset 定义歌推推标准租户预置配置包。
type GTTTenantPreset struct {
	// 小程序 AppID。
	AppID string `json:"app_id"`
	// 小程序展示名称。
	AppName string `json:"app_name"`
	// 默认主页标识。
	CurrentPage string `json:"current_page"`
	// 兜底页面标识。
	FallbackPageID string `json:"fallback_page_id"`
	// 租户能力矩阵配置。
	CapabilityMatrix map[string]models.CapabilityMatrixEntry `json:"capability_matrix"`
	// 租户受控外部 API 上游配置。
	APIUpstreams map[string]APIUpstreamConfig `json:"api_upstreams"`
	// 租户主题设计令牌（歌推推清爽专业白底色板）。
	ThemeTokens map[string]string `json:"theme_tokens"`
	// 全局响应错误码拦截器列表。
	ResponseInterceptors []models.ResponseInterceptor `json:"response_interceptors"`
	// 已登记 WebView 入口列表。
	WebViewRegistry []WebViewEntry `json:"webview_registry"`
}

// BuildGTTTenantPreset 生成歌推推标准租户配置，包含上游代理、白底色板、拦截器与 WebView 注册表。
func BuildGTTTenantPreset(appID, gttBaseURL string) *GTTTenantPreset {
	baseURL := strings.TrimRight(strings.TrimSpace(gttBaseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.getuitui.example.com"
	}

	return &GTTTenantPreset{
		AppID:          strings.TrimSpace(appID),
		AppName:        "歌推推",
		CurrentPage:    "music_home",
		FallbackPageID: "music_home",
		CapabilityMatrix: map[string]models.CapabilityMatrixEntry{
			"upstream":          {State: "enabled"},
			"charts":            {State: "enabled"},
			"audio":             {State: "enabled"},
			"webview":           {State: "enabled"},
			"clipboard":         {State: "enabled"},
			"subscribe_message": {State: "enabled"},
			"bind_phone":        {State: "enabled"},
		},
		APIUpstreams: map[string]APIUpstreamConfig{
			"gtt_analytics": {
				Enabled:         true,
				BaseURL:         baseURL,
				AllowedPrefixes: []string{"/mini_analysis/", "/mini/", "/api/music/"},
				AllowedMethods:  []string{"GET", "POST"},
				TimeoutMS:       12000,
				Transport:       UpstreamTransportGTTEncryptedV1,
				CryptoKeyEnv:    "GTT_XXTEA_KEY",
				AuthBridgeMode:  AuthBridgeModeGTTJWTMint,
				JWTSecretEnv:    "GTT_JWT_SECRET",
				ErrorCodeMap: map[string]string{
					"1101": "PHONE_BINDING_REQUIRED",
					"1001": "QUOTA_EXCEEDED",
					"1002": "QUOTA_EXCEEDED",
				},
			},
		},
		ThemeTokens: map[string]string{
			"--sdui-bg":             "#f5f5f7",
			"--sdui-surface":        "#ffffff",
			"--sdui-card-bg":        "#ffffff",
			"--sdui-text":           "#101114",
			"--sdui-text-secondary": "#727882",
			"--sdui-text-muted":     "#8e8e93",
			"--sdui-accent":         "#ff2d55",
			"--sdui-border":         "#eceef2",
			"--sdui-success":        "#07c160",
			"--sdui-warning":        "#ff9f0a",
			"--sdui-danger":         "#f2475b",
		},
		ResponseInterceptors: []models.ResponseInterceptor{
			{
				ErrorCode: "UNAUTHORIZED",
				Action: models.BlockAction{
					Type: "navigate",
					Payload: map[string]interface{}{
						"page_id": "login",
					},
				},
			},
			{
				ErrorCode: "PHONE_BINDING_REQUIRED",
				Action: models.BlockAction{
					Type: "navigate",
					Payload: map[string]interface{}{
						"page_id": "login",
						"query": map[string]interface{}{
							"bind_phone": 1,
						},
					},
				},
			},
			{
				ErrorCode: "QUOTA_EXCEEDED",
				Action:    *gttOpenVIPModalAction(),
			},
		},
		WebViewRegistry: []WebViewEntry{
			{
				URLKey:  "music_web_upload",
				URL:     baseURL + "/music/upload",
				Purpose: "歌推推原创音乐上传工作台",
				Version: "1.0.0",
				Enabled: true,
			},
		},
	}
}

// ============================================================================
// SDUI 2.0 纯原语 + Tailwind 可复用业务拼装 Helper（零旧业务 variant）
// ============================================================================

const (
	// gttTmplDailyReport 歌推推官方日报通知订阅消息模板 ID（收藏日报与歌手盾日报共享）
	gttTmplDailyReport = "EzjsLtsyQKZomO9QW-l0rRaTuAI8Wa4XLwrrB-3TTVE"
	// gttTmplShieldAlert 歌推推官方歌手盾异常告警订阅消息模板 ID（独立使用）
	gttTmplShieldAlert = "k0-K86qgQD0zEm72EvI73cdydnadQbPCX5xFK8U6CTI"
	// gttTmplTaskComplete 歌推推官方任务完成提醒订阅消息模板 ID（全站 10 处搭便车静默累次）
	gttTmplTaskComplete = "G-RAhH9DoKyAXS8X92w0j9EcCFzMR2-CBpmTBNi6dfU"
	// gttQRCodeSVG 内联高质量二维码占位图（避免外链灰块死图）
	gttQRCodeSVG = "data:image/svg+xml;utf8,%3Csvg%20xmlns%3D%27http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%27%20viewBox%3D%270%200%20180%20180%27%3E%3Crect%20width%3D%27180%27%20height%3D%27180%27%20rx%3D%2716%27%20fill%3D%27%23ffffff%27%2F%3E%3Crect%20x%3D%2718%27%20y%3D%2718%27%20width%3D%2746%27%20height%3D%2746%27%20rx%3D%276%27%20fill%3D%27none%27%20stroke%3D%27%23101114%27%20stroke-width%3D%278%27%2F%3E%3Crect%20x%3D%2732%27%20y%3D%2732%27%20width%3D%2718%27%20height%3D%2718%27%20fill%3D%27%23101114%27%2F%3E%3Crect%20x%3D%27116%27%20y%3D%2718%27%20width%3D%2746%27%20height%3D%2746%27%20rx%3D%276%27%20fill%3D%27none%27%20stroke%3D%27%23101114%27%20stroke-width%3D%278%27%2F%3E%3Crect%20x%3D%27130%27%20y%3D%2732%27%20width%3D%2718%27%20height%3D%2718%27%20fill%3D%27%23101114%27%2F%3E%3Crect%20x%3D%2718%27%20y%3D%27116%27%20width%3D%2746%27%20height%3D%2746%27%20rx%3D%276%27%20fill%3D%27none%27%20stroke%3D%27%23101114%27%20stroke-width%3D%278%27%2F%3E%3Crect%20x%3D%2732%27%20y%3D%27130%27%20width%3D%2718%27%20height%3D%2718%27%20fill%3D%27%23101114%27%2F%3E%3Crect%20x%3D%2780%27%20y%3D%2780%27%20width%3D%2720%27%20height%3D%2720%27%20rx%3D%274%27%20fill%3D%27%23667eea%27%2F%3E%3Crect%20x%3D%27112%27%20y%3D%2782%27%20width%3D%2716%27%20height%3D%2716%27%20fill%3D%27%23101114%27%2F%3E%3Crect%20x%3D%27138%27%20y%3D%2782%27%20width%3D%2722%27%20height%3D%2716%27%20fill%3D%27%23101114%27%2F%3E%3Crect%20x%3D%2780%27%20y%3D%27114%27%20width%3D%2718%27%20height%3D%2718%27%20fill%3D%27%23101114%27%2F%3E%3Crect%20x%3D%27112%27%20y%3D%27114%27%20width%3D%2724%27%20height%3D%2724%27%20fill%3D%27%23101114%27%2F%3E%3Crect%20x%3D%27144%27%20y%3D%27144%27%20width%3D%2718%27%20height%3D%2718%27%20fill%3D%27%23101114%27%2F%3E%3C%2Fsvg%3E"
)

// gttNavAction 构建站内页面跳转动作。
func gttNavAction(pageID string, query map[string]interface{}) *models.BlockAction {
	payload := map[string]interface{}{"page_id": pageID}
	if len(query) > 0 {
		payload["query"] = query
	}
	return &models.BlockAction{Type: "navigate", Payload: payload}
}

// gttPiggyback 将主动点击的主动作包装为「任务完成提醒」搭便车静默累次订阅动作。
func gttPiggyback(mainAction *models.BlockAction) *models.BlockAction {
	return S2PiggybackSubscribe(gttTmplTaskComplete, "/mini_analysis/u/task_complete/add_auth", mainAction)
}

// gttPostAction 构建经由 BFF 代理发送 POST 写操作到上游的动作。
func gttPostAction(path string, reqBody map[string]interface{}, saveKey string, saveToData bool, onSuccess ...models.BlockAction) *models.BlockAction {
	body := map[string]interface{}{
		"upstream": "gtt_analytics",
		"path":     path,
		"method":   "POST",
	}
	if len(reqBody) > 0 {
		body["body"] = reqBody
	}
	payload := map[string]interface{}{
		"url":    "/api/v1/data/query",
		"method": "POST",
		"silent": true,
		"body":   body,
	}
	if saveKey != "" {
		respCfg := map[string]interface{}{}
		if saveToData {
			respCfg["save_to_data"] = saveKey
		} else {
			respCfg["save_as"] = saveKey
		}
		payload["response"] = respCfg
	}
	return &models.BlockAction{
		Type:      "request",
		Payload:   payload,
		OnSuccess: onSuccess,
	}
}

// gttHourOptions 构建 0:00 至 23:00 的小时选择器选项列表（整型 0..23）。
func gttHourOptions() []interface{} {
	opts := make([]interface{}, 0, 24)
	for h := 0; h < 24; h++ {
		opts = append(opts, map[string]interface{}{
			"label": fmt.Sprintf("%02d:00", h),
			"value": h,
		})
	}
	return opts
}

// gttVIPServiceModal 构建全站复用的客服/开通 VIP 弹窗（对接真实 POST /mini/kf_info，带兜底）。
func gttVIPServiceModal(idPrefix, title string) models.BlockItem {
	if title == "" {
		title = "联系专属客服开通 VIP"
	}
	return S2Modal(
		idPrefix+"_vip_modal",
		"show_vip_service_modal",
		"w-[620rpx] bg-white rounded-[28rpx] p-[32rpx] flex flex-col items-center shadow-lg",
		S2Text(idPrefix+"_vip_title", title, "text-[32rpx] font-bold text-[#101114] text-center").Build(),
		S2Text(idPrefix+"_vip_sub", "扫码添加歌推推专属宣发顾问，极速开通数据 VIP / 歌手盾服务", "text-[23rpx] text-[#727882] text-center mt-[8rpx] mb-[20rpx]").Build(),
		S2Image(idPrefix+"_vip_qr", "{{$state.kf_info.qr_code | default:'"+gttQRCodeSVG+"'}}", "w-[280rpx] h-[280rpx] rounded-[20rpx] border-[1rpx] border-[#eceef2] mb-[18rpx]").Build(),
		S2View(
			idPrefix+"_vip_wx_row",
			"w-full flex flex-row items-center justify-between bg-[#f5f6fa] rounded-[16rpx] px-[20rpx] py-[14rpx] mb-[20rpx]",
			S2Text(idPrefix+"_vip_wx_lbl", "客服微信号：{{$state.kf_info.wechat_id | default:'getuitui_vip'}}", "text-[24rpx] font-semibold text-[#101114]").Build(),
			S2Button(idPrefix+"_vip_copy_btn", "一键复制", "px-[20rpx] h-[52rpx] rounded-full bg-[#165dff] text-white text-[22rpx] font-semibold flex items-center justify-center").
				WithActiveTW("opacity-80").
				WithAction(&models.BlockAction{
					Type:    "copy_text",
					Payload: map[string]interface{}{"text": "{{$state.kf_info.wechat_id | default:'getuitui_vip'}}", "toast": "已复制客服微信号"},
				}).Build(),
		).Build(),
		S2Button(idPrefix+"_vip_close_btn", "我知道了", "w-full h-[76rpx] rounded-full bg-[#f5f5f7] text-[#101114] text-[26rpx] font-semibold flex items-center justify-center").
			WithActiveTW("opacity-80").
			WithAction(&models.BlockAction{
				Type:    "set_state",
				Payload: map[string]interface{}{"key": "show_vip_service_modal", "value": false},
			}).Build(),
	).Build()
}

// gttOpenVIPModalAction 拉取真实 POST /mini/kf_info 后打开 VIP 客服弹窗。
func gttOpenVIPModalAction() *models.BlockAction {
	return gttPostAction("/mini/kf_info", nil, "kf_info", false, models.BlockAction{
		Type:    "set_state",
		Payload: map[string]interface{}{"key": "show_vip_service_modal", "value": true},
	})
}

// gttDesktopUploadModal 构建 profile 页「电脑上传」二维码弹窗（对接真实 POST /mini/u/music/upload/session）。
func gttDesktopUploadModal(idPrefix string) models.BlockItem {
	return S2Modal(
		idPrefix+"_upload_modal",
		"show_desktop_upload_modal",
		"w-[620rpx] bg-white rounded-[28rpx] p-[32rpx] flex flex-col items-center shadow-lg",
		S2Text(idPrefix+"_up_title", "电脑端上传原创音乐", "text-[32rpx] font-bold text-[#101114] text-center").Build(),
		S2Text(idPrefix+"_up_sub", "请使用电脑浏览器扫码或复制下方动态链接，批量导入高清无损私密音乐", "text-[23rpx] text-[#727882] text-center mt-[8rpx] mb-[20rpx]").Build(),
		S2Image(idPrefix+"_up_qr", "{{$state.upload_session.qr_code | default:'"+gttQRCodeSVG+"'}}", "w-[260rpx] h-[260rpx] rounded-[20rpx] border-[1rpx] border-[#eceef2] mb-[20rpx]").Build(),
		S2Button(idPrefix+"_up_open_btn", "在当前设备打开", "w-full h-[78rpx] rounded-full bg-[#101114] text-white text-[26rpx] font-semibold flex items-center justify-center mb-[12rpx]").
			WithActiveTW("opacity-80").
			WithAction(gttNavAction("music_webview", nil)).Build(),
		S2Button(idPrefix+"_up_copy_btn", "复制电脑上传链接", "w-full h-[78rpx] rounded-full bg-[#eef4ff] text-[#165dff] text-[26rpx] font-semibold flex items-center justify-center mb-[12rpx]").
			WithActiveTW("opacity-80").
			WithAction(&models.BlockAction{
				Type:    "copy_text",
				Payload: map[string]interface{}{"text": "{{$state.upload_session.upload_url}}", "toast": "已复制电脑上传链接"},
			}).Build(),
		S2Button(idPrefix+"_up_close_btn", "关闭", "w-full h-[72rpx] rounded-full bg-[#f5f5f7] text-[#727882] text-[25rpx] font-medium flex items-center justify-center").
			WithActiveTW("opacity-80").
			WithAction(&models.BlockAction{
				Type:    "set_state",
				Payload: map[string]interface{}{"key": "show_desktop_upload_modal", "value": false},
			}).Build(),
	).Build()
}

// gttQueryAction 构建经由 BFF 代理拉取上游数据的动作。
func gttQueryAction(path, method string, query map[string]interface{}, saveKey string, saveToData bool, onSuccess ...models.BlockAction) *models.BlockAction {
	respCfg := map[string]interface{}{}
	if saveToData {
		respCfg["save_to_data"] = saveKey
	} else {
		respCfg["save_as"] = saveKey
	}
	body := map[string]interface{}{
		"upstream": "gtt_analytics",
		"path":     path,
		"method":   method,
	}
	if len(query) > 0 {
		body["query"] = query
	}
	return &models.BlockAction{
		Type: "request",
		Payload: map[string]interface{}{
			"url":      "/api/v1/data/query",
			"method":   "POST",
			"silent":   true,
			"body":     body,
			"response": respCfg,
		},
		OnSuccess: onSuccess,
	}
}

// gttBottomNavBlock 构建歌推推全局复用的底部三栏导航（纯 SDUI 2.0 view 原语 + fixed + is_bottom_nav）。
func gttBottomNavBlock(idPrefix, activeKey string) models.BlockItem {
	tabs := []struct {
		Key   string
		Label string
		Icon  string
	}{
		{"music_home", "听歌", "home"},
		{"game_hub", "游戏", "star"},
		{"profile", "我的", "user"},
	}
	children := make([]models.BlockItem, 0, len(tabs))
	for _, tab := range tabs {
		isActive := tab.Key == activeKey
		colorTW := "text-[#8e8e93]"
		fontTW := "font-medium"
		if isActive {
			colorTW = "text-[#ff2d55]"
			fontTW = "font-semibold"
		}
		children = append(children, S2View(
			idPrefix+"_tab_"+tab.Key,
			"flex-1 flex flex-col items-center justify-center gap-[6rpx] py-[6rpx]",
			S2Icon(idPrefix+"_tab_ico_"+tab.Key, tab.Icon, "w-[48rpx] h-[48rpx] text-[44rpx] "+colorTW).Build(),
			S2Text(idPrefix+"_tab_lbl_"+tab.Key, tab.Label, "text-[24rpx] leading-[1.2] "+colorTW+" "+fontTW).Build(),
		).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
			Type:    "redirect",
			Payload: map[string]interface{}{"page_id": tab.Key},
		}).Build())
	}
	return S2View(
		idPrefix+"_bottom_nav",
		"fixed bottom-[0] left-[0] right-[0] z-[50] flex flex-row items-center justify-around bg-white border-t-[1rpx] border-[#eceef2] pt-[14rpx] pb-[34rpx]",
		children...,
	).WithProps(map[string]interface{}{
		"fixed":         true,
		"is_bottom_nav": true,
		"active_key":    activeKey,
	}).Build()
}

// gttMiniPlayerBlock 构建全局悬浮吸底迷你播控条（纯 SDUI 2.0 view 原语），点击跳转全屏播放器页。
func gttMiniPlayerBlock(idPrefix string) models.BlockItem {
	return S2View(
		idPrefix+"_mini_player",
		"fixed bottom-[114rpx] left-[24rpx] right-[24rpx] z-[40] flex flex-row items-center justify-between bg-white rounded-full px-[20rpx] py-[14rpx] shadow-md border-[1rpx] border-[#eceef2]",
		S2View(
			idPrefix+"_mp_left",
			"flex flex-row items-center gap-[16rpx] flex-1 overflow-hidden",
			S2View(
				idPrefix+"_mp_cover",
				"w-[64rpx] h-[64rpx] rounded-full bg-[#1d1d1f] flex items-center justify-center shrink-0 overflow-hidden",
				S2Icon(idPrefix+"_mp_cover_ico", "play", "w-[26rpx] h-[26rpx] text-white").Build(),
			).Build(),
			S2View(
				idPrefix+"_mp_info",
				"flex flex-col flex-1 overflow-hidden",
				S2Text(idPrefix+"_mp_title", "{{$app.player.currentWork.title | default:'未在播放'}}", "text-[26rpx] font-semibold text-[#1d1d1f] truncate").Build(),
				S2Text(idPrefix+"_mp_artist", "{{$app.player.currentWork.artist | default:'点击进入播放器'}}", "text-[21rpx] text-[#8e8e93] truncate").Build(),
			).Build(),
		).Build(),
		S2View(
			idPrefix+"_mp_cta",
			"px-[22rpx] py-[10rpx] rounded-full bg-[#ff2d55] shrink-0",
			S2Text(idPrefix+"_mp_cta_txt", "继续", "text-[22rpx] font-semibold text-white").Build(),
		).Build(),
	).WithProps(map[string]interface{}{
		"fixed": true,
	}).WithVisibleWhen(map[string]interface{}{
		"and": []interface{}{
			map[string]interface{}{"path": "$app.player.currentWork.title", "exists": true},
			map[string]interface{}{"path": "$app.player.currentWork.title", "neq": ""},
		},
	}).WithActiveTW("opacity-80").WithAction(gttNavAction("music_player", nil)).Build()
}

// gttAppleKickerHeader 构建无框苹果大标题（Kicker + 大号粗体标题 + 可选副标题）。
func gttAppleKickerHeader(idPrefix, kicker, title, subtitle string) models.BlockItem {
	children := make([]models.BlockItem, 0, 3)
	if kicker != "" {
		children = append(children, S2Text(idPrefix+"_kicker", kicker, "text-[24rpx] font-semibold text-[#ff2d55] leading-[1.2]").Build())
	}
	children = append(children, S2Text(idPrefix+"_title", title, "text-[44rpx] font-extrabold text-[#101114] leading-[1.2] mt-[4rpx]").Build())
	if subtitle != "" {
		children = append(children, S2Text(idPrefix+"_sub", subtitle, "text-[24rpx] text-[#727882] leading-[1.4] mt-[8rpx]").Build())
	}
	return S2View(idPrefix+"_hdr", "flex flex-col px-[4rpx] pt-[8rpx] pb-[16rpx]", children...).Build()
}

// gttSectionTitle 构建简洁区块小标题。
func gttSectionTitle(id, title string) models.BlockItem {
	return S2Text(id, title, "text-[30rpx] font-bold text-[#101114] leading-[1.3] mt-[24rpx] mb-[14rpx] px-[4rpx]").Build()
}

// gttSearchPill 构建圆角白底搜索胶囊 + 右侧主色按钮。
func gttSearchPill(idPrefix, stateKey, placeholder, submitText, btnBG string, action *models.BlockAction) models.BlockItem {
	return gttSearchPillWithValue(idPrefix, stateKey, "", placeholder, submitText, btnBG, action)
}

// gttSearchPillWithValue 构建支持默认预填值表达式的圆角白底搜索胶囊 + 右侧主色按钮。
func gttSearchPillWithValue(idPrefix, stateKey, valueExpr, placeholder, submitText, btnBG string, action *models.BlockAction) models.BlockItem {
	inputBuilder := S2Input(idPrefix+"_search_input", stateKey, placeholder, "flex-1 h-[56rpx] text-[26rpx] text-[#101114]")
	if valueExpr != "" {
		inputBuilder = inputBuilder.WithProps(map[string]interface{}{"value": valueExpr})
	}
	return S2View(
		idPrefix+"_search_wrap",
		"flex flex-row items-center gap-[12rpx] bg-white rounded-full pl-[24rpx] pr-[10rpx] py-[10rpx] shadow-sm border-[1rpx] border-[#eceef2] mb-[16rpx]",
		S2Icon(idPrefix+"_search_ico", "search", "w-[28rpx] h-[28rpx] text-[#8e8e93] shrink-0").Build(),
		inputBuilder.Build(),
		S2Button(idPrefix+"_search_btn", submitText, "px-[28rpx] h-[56rpx] rounded-full "+btnBG+" text-white text-[24rpx] font-semibold flex items-center justify-center shrink-0").
			WithActiveTW("opacity-80").
			WithAction(action).
			Build(),
	).Build()
}

// gttWrapFetchingAction 将异步查询动作包装为带页面加载态切换的动作链（发起前 fetchingKey=true，无论成功或失败自动置回 false）。
func gttWrapFetchingAction(fetchingKey string, queryAction *models.BlockAction) *models.BlockAction {
	if queryAction == nil {
		return nil
	}
	wrapped := *queryAction
	clearAction := models.BlockAction{
		Type:    "set_state",
		Payload: map[string]interface{}{"key": fetchingKey, "value": false},
	}
	wrapped.OnSuccess = append([]models.BlockAction{clearAction}, wrapped.OnSuccess...)
	wrapped.OnError = append([]models.BlockAction{clearAction}, wrapped.OnError...)
	return &models.BlockAction{
		Type:    "set_state",
		Payload: map[string]interface{}{"key": fetchingKey, "value": true},
		OnSuccess: []models.BlockAction{
			wrapped,
		},
	}
}

// gttAsyncLoadingCard 构建苹果风格「实时采集中 / 加载中」白底状态卡片。
func gttAsyncLoadingCard(idPrefix, title, subtitle string) models.BlockItem {
	return S2View(
		idPrefix+"_loading_card",
		"flex flex-col items-center justify-center bg-white rounded-[22rpx] px-[36rpx] py-[56rpx] shadow-sm border-[1rpx] border-[#eceef2] mb-[16rpx] gap-[14rpx]",
		S2View(
			idPrefix+"_loading_badge",
			"w-[88rpx] h-[88rpx] rounded-full bg-[#edf4ff] flex items-center justify-center",
			S2Icon(idPrefix+"_loading_ico", "chart", "w-[42rpx] h-[42rpx] text-[#165dff]").Build(),
		).Build(),
		S2Text(idPrefix+"_loading_t", title, "text-[30rpx] font-bold text-[#101114] text-center").Build(),
		S2Text(idPrefix+"_loading_desc", subtitle, "text-[24rpx] text-[#727882] text-center leading-[1.55]").Build(),
		S2View(
			idPrefix+"_loading_pill",
			"px-[22rpx] py-[8rpx] rounded-full bg-[#f5f6fa] mt-[4rpx]",
			S2Text(idPrefix+"_loading_pill_t", "正在连接数据引擎并汇总全量指标…", "text-[21rpx] text-[#8e8e93]").Build(),
		).Build(),
	).Build()
}

// gttAsyncProcessingCard 构建「后台正在获取数据中」专属交互状态卡片（支持一键刷新结果与微信通知提示）。
func gttAsyncProcessingCard(idPrefix, dataKey, defaultTitle, defaultDesc string, refreshAction *models.BlockAction) models.BlockItem {
	return S2View(
		idPrefix+"_proc_card",
		"flex flex-col items-center bg-white rounded-[22rpx] px-[32rpx] py-[44rpx] shadow-sm border-[1rpx] border-[#dbe8ff] mb-[16rpx] gap-[16rpx]",
		S2View(
			idPrefix+"_proc_tag_row",
			"flex flex-row items-center gap-[8rpx] px-[20rpx] py-[8rpx] rounded-full bg-[#edf4ff]",
			S2Text(idPrefix+"_proc_dot", "●", "text-[18rpx] text-[#165dff]").Build(),
			S2Text(idPrefix+"_proc_tag", "后台采集中", "text-[22rpx] font-semibold text-[#165dff]").Build(),
		).Build(),
		S2Text(idPrefix+"_proc_t", "{{$data."+dataKey+".processing_title | default:'"+defaultTitle+"'}}", "text-[32rpx] font-bold text-[#101114] text-center").Build(),
		S2Text(idPrefix+"_proc_desc", "{{$data."+dataKey+".processing_message | default:'"+defaultDesc+"'}}", "text-[24rpx] text-[#555555] text-center leading-[1.6]").Build(),
		S2View(
			idPrefix+"_proc_tip_box",
			"w-full bg-[#f7f9fc] rounded-[14rpx] px-[20rpx] py-[16rpx] flex flex-col gap-[6rpx]",
			S2Text(idPrefix+"_proc_tip1", "⏳ 首次采集通常耗时 15～60 秒，完成后将自动缓存", "text-[22rpx] text-[#666666]").Build(),
			S2Text(idPrefix+"_proc_tip2", "📩 采集完成后会自动发送微信「任务完成提醒」，也可直接点击下方刷新", "text-[22rpx] text-[#666666]").Build(),
		).Build(),
		S2Button(idPrefix+"_proc_refresh_btn", "立即刷新结果", "w-full h-[80rpx] rounded-full bg-[#165dff] text-white text-[27rpx] font-semibold flex items-center justify-center mt-[6rpx]").
			WithActiveTW("opacity-85").
			WithAction(refreshAction).Build(),
	).Build()
}

// gttAsyncEmptyCard 构建未查询/暂无数据引导卡片（避免未拿到数据时裸露一屏 0 指标与空图表）。
func gttAsyncEmptyCard(idPrefix, title, subtitle string, retryAction *models.BlockAction) models.BlockItem {
	children := []models.BlockItem{
		S2Icon(idPrefix+"_empty_ico", "search", "w-[48rpx] h-[48rpx] text-[#8e8e93]").Build(),
		S2Text(idPrefix+"_empty_t", title, "text-[28rpx] font-bold text-[#101114] text-center").Build(),
		S2Text(idPrefix+"_empty_desc", subtitle, "text-[23rpx] text-[#8e8e93] text-center leading-[1.55]").Build(),
	}
	if retryAction != nil {
		children = append(children, S2Button(idPrefix+"_empty_retry_btn", "重新查询", "px-[44rpx] h-[68rpx] rounded-full bg-[#edf4ff] text-[#165dff] text-[24rpx] font-semibold flex items-center justify-center mt-[6rpx]").
			WithActiveTW("opacity-80").
			WithAction(retryAction).Build())
	}
	return S2View(
		idPrefix+"_empty_card",
		"flex flex-col items-center justify-center bg-white rounded-[22rpx] px-[32rpx] py-[48rpx] shadow-sm border-[1rpx] border-[#eceef2] mb-[16rpx] gap-[12rpx]",
		children...,
	).Build()
}

// gttAsyncErrorCard 构建块级网络/服务端异常态重试卡片。
func gttAsyncErrorCard(idPrefix, title, subtitle string, retryAction *models.BlockAction) models.BlockItem {
	return S2View(
		idPrefix+"_err_card",
		"flex flex-col items-center justify-center bg-white rounded-[22rpx] px-[32rpx] py-[48rpx] shadow-sm border-[1rpx] border-[#fde2e2] mb-[16rpx] gap-[14rpx]",
		S2Icon(idPrefix+"_err_ico", "shield", "w-[48rpx] h-[48rpx] text-[#ff9f0a]").Build(),
		S2Text(idPrefix+"_err_t", title, "text-[28rpx] font-bold text-[#101114] text-center").Build(),
		S2Text(idPrefix+"_err_desc", subtitle, "text-[23rpx] text-[#727882] text-center leading-[1.55]").Build(),
		S2Button(idPrefix+"_err_retry_btn", "重新加载", "px-[48rpx] h-[72rpx] rounded-full bg-[#165dff] text-white text-[25rpx] font-semibold flex items-center justify-center mt-[6rpx]").
			WithActiveTW("opacity-85").
			WithAction(retryAction).Build(),
	).Build()
}

// gttMusicTrackLoop 构建纯 SDUI 2.0 歌曲列表（支持整行跳转单曲详情 + 右侧点击播放 audio_play）。
func gttMusicTrackLoop(idPrefix, itemsExpr, emptyText string) models.BlockItem {
	if emptyText == "" {
		emptyText = "暂无歌曲"
	}
	playAction := &models.BlockAction{
		Type: "audio_play",
		Payload: map[string]interface{}{
			"work_id":           "$item.work_id",
			"track_id":          "$item.work_id",
			"title":             "$item.title",
			"artist":            "$item.creator.name",
			"cover_color":       "$item.cover_color",
			"play_url":          "$item.play_url",
			"url":               "$item.audio_url",
			"play_url_endpoint": "/mini/u/music/work/play_url",
			"play_url_upstream": "gtt_analytics",
		},
	}
	rowTpl := S2View(
		idPrefix+"_track_row",
		"flex flex-row items-center justify-between py-[16rpx] px-[20rpx] bg-white rounded-[20rpx] mb-[12rpx] border-[1rpx] border-[#f0f1f5]",
		S2View(
			idPrefix+"_track_left",
			"flex flex-row items-center gap-[16rpx] flex-1 overflow-hidden",
			S2Text(idPrefix+"_track_rank", "{{$rank}}", "w-[36rpx] text-[24rpx] font-semibold text-[#8e8e93] text-center shrink-0").Build(),
			S2View(
				idPrefix+"_track_cover",
				"relative w-[76rpx] h-[76rpx] rounded-[16rpx] bg-[#3b5998] flex items-center justify-center shrink-0 overflow-hidden",
				S2Text(idPrefix+"_track_note", "♪", "text-[34rpx] font-bold text-white").Build(),
				S2Image(idPrefix+"_track_img", "{{$item.cover_url}}", "absolute inset-[0] w-full h-full").
					WithVisibleWhen(map[string]interface{}{"path": "$item.cover_url", "neq": ""}).Build(),
			).WithProps(map[string]interface{}{
				"cover_color": "{{$item.cover_color | default:'#3b5998'}}",
			}).Build(),
			S2View(
				idPrefix+"_track_meta",
				"flex flex-col flex-1 overflow-hidden",
				S2Text(idPrefix+"_track_title", "{{$item.title | default:'未命名曲目'}}", "text-[28rpx] font-semibold text-[#101114] truncate").Build(),
				S2Text(idPrefix+"_track_artist", "{{$item.creator.name | default:'独立音乐人'}}", "text-[22rpx] text-[#727882] truncate mt-[4rpx]").Build(),
			).Build(),
		).Build(),
		S2View(
			idPrefix+"_track_play",
			"w-[64rpx] h-[64rpx] rounded-full bg-[#fff0f3] flex items-center justify-center shrink-0 ml-[12rpx]",
			S2Icon(idPrefix+"_track_play_ico", "play", "w-[26rpx] h-[26rpx] text-[#ff2d55]").Build(),
		).WithActiveTW("opacity-80").WithAction(playAction).Build(),
	).WithActiveTW("opacity-80").WithAction(gttNavAction("music_song", map[string]interface{}{"work_id": "$item.work_id"})).Build()

	return S2For(idPrefix+"_tracks", itemsExpr, "flex flex-col w-full", rowTpl).
		WithEmptyNode(
			S2View(idPrefix+"_tracks_empty", "py-[40rpx] flex items-center justify-center bg-white rounded-[20rpx]",
				S2Text(idPrefix+"_tracks_empty_txt", emptyText, "text-[24rpx] text-[#8e8e93]").Build(),
			).Build(),
		).Build()
}

// gttPosterScrollRow 构建 248rpx 横向滚动推荐歌单轨。
func gttPosterScrollRow(idPrefix, itemsExpr string) models.BlockItem {
	cardTpl := S2View(
		idPrefix+"_pl_card",
		"w-[248rpx] shrink-0 flex flex-col bg-white rounded-[22rpx] overflow-hidden shadow-sm border-[1rpx] border-[#f0f1f5] mr-[16rpx]",
		S2View(
			idPrefix+"_pl_cover_box",
			"relative w-[248rpx] h-[248rpx] bg-[#2c3e50] flex items-center justify-center overflow-hidden",
			S2Text(idPrefix+"_pl_cover_note", "♫", "text-[76rpx] font-bold text-white opacity-90").Build(),
			S2Image(idPrefix+"_pl_cover", "{{$item.cover_url}}", "absolute inset-[0] w-[248rpx] h-[248rpx]").
				WithVisibleWhen(map[string]interface{}{"path": "$item.cover_url", "neq": ""}).Build(),
		).WithProps(map[string]interface{}{
			"cover_color": "{{$item.cover_color | default:'#2c3e50'}}",
		}).Build(),
		S2View(
			idPrefix+"_pl_body",
			"p-[14rpx] flex flex-col",
			S2Text(idPrefix+"_pl_title", "{{$item.title | default:'精选歌单'}}", "text-[25rpx] font-semibold text-[#101114] truncate").Build(),
			S2Text(idPrefix+"_pl_sub", "{{$item.description | default:'编辑精选'}}", "text-[21rpx] text-[#8e8e93] truncate mt-[4rpx]").Build(),
		).Build(),
	).WithActiveTW("opacity-80").WithAction(gttNavAction("music_playlist", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build()

	return S2Scroll(
		idPrefix+"_pl_scroll",
		"x",
		"w-full",
		S2For(idPrefix+"_pl_for", itemsExpr, "flex flex-row items-stretch", cardTpl).
			WithEmptyNode(
				S2Text(idPrefix+"_pl_empty", "暂无歌单", "text-[24rpx] text-[#8e8e93] py-[20rpx]").Build(),
			).Build(),
	).Build()
}

// gttKPIGrid 构建 2 列白底圆角 KPI 指标网格。
func gttKPIGrid(idPrefix string, items [][2]string) models.BlockItem {
	cards := make([]models.BlockItem, 0, len(items))
	for idx, it := range items {
		cards = append(cards, S2View(
			fmt.Sprintf("%s_kpi_%d", idPrefix, idx),
			"flex flex-col bg-white rounded-[20rpx] p-[22rpx] border-[1rpx] border-[#eceef2] shadow-sm",
			S2Text(fmt.Sprintf("%s_kpi_lbl_%d", idPrefix, idx), it[0], "text-[22rpx] text-[#727882]").Build(),
			S2Text(fmt.Sprintf("%s_kpi_val_%d", idPrefix, idx), it[1], "text-[34rpx] font-bold text-[#101114] mt-[8rpx] truncate").Build(),
		).Build())
	}
	return S2View(idPrefix+"_kpi_grid", "grid grid-cols-2 gap-[14rpx] mb-[16rpx]", cards...).Build()
}

// gttMenuItem 定义白底分组菜单单行项。
type gttMenuItem struct {
	Title       string
	Subtitle    string
	Icon        string
	IconBG      string
	IconColor   string
	Badge       string
	Action      *models.BlockAction
	VisibleWhen map[string]interface{}
}

// gttMenuCard 构建白底分组菜单卡片（苹果设置列表风格）。
func gttMenuCard(idPrefix, title string, items []gttMenuItem) models.BlockItem {
	rows := make([]models.BlockItem, 0, len(items))
	for idx, it := range items {
		borderTW := "border-b-[1rpx] border-[#f2f3f5]"
		if idx == len(items)-1 {
			borderTW = ""
		}
		metaChildren := []models.BlockItem{
			S2Text(fmt.Sprintf("%s_m_t_%d", idPrefix, idx), it.Title, "text-[28rpx] font-medium text-[#101114]").Build(),
		}
		if it.Subtitle != "" {
			metaChildren = append(metaChildren, S2Text(fmt.Sprintf("%s_m_s_%d", idPrefix, idx), it.Subtitle, "text-[22rpx] text-[#8e8e93] mt-[2rpx] truncate").Build())
		}
		rightChildren := make([]models.BlockItem, 0, 2)
		if it.Badge != "" {
			rightChildren = append(rightChildren, S2Text(fmt.Sprintf("%s_m_b_%d", idPrefix, idx), it.Badge, "px-[12rpx] py-[4rpx] rounded-full bg-[#f3efff] text-[#5856d6] text-[20rpx] font-semibold mr-[8rpx]").Build())
		}
		rightChildren = append(rightChildren, S2Text(fmt.Sprintf("%s_m_arr_%d", idPrefix, idx), "›", "text-[32rpx] text-[#c7c7cc] leading-[1]").Build())

		rowBuilder := S2View(
			fmt.Sprintf("%s_m_row_%d", idPrefix, idx),
			"flex flex-row items-center justify-between py-[22rpx] px-[24rpx] "+borderTW,
			S2View(
				fmt.Sprintf("%s_m_left_%d", idPrefix, idx),
				"flex flex-row items-center gap-[18rpx] flex-1 overflow-hidden",
				S2View(
					fmt.Sprintf("%s_m_ico_bg_%d", idPrefix, idx),
					"w-[58rpx] h-[58rpx] rounded-[16rpx] "+it.IconBG+" flex items-center justify-center shrink-0",
					S2Icon(fmt.Sprintf("%s_m_ico_%d", idPrefix, idx), it.Icon, "w-[28rpx] h-[28rpx] "+it.IconColor).Build(),
				).Build(),
				S2View(fmt.Sprintf("%s_m_meta_%d", idPrefix, idx), "flex flex-col flex-1 overflow-hidden", metaChildren...).Build(),
			).Build(),
			S2View(fmt.Sprintf("%s_m_right_%d", idPrefix, idx), "flex flex-row items-center shrink-0", rightChildren...).Build(),
		).WithActiveTW("opacity-80").WithAction(it.Action)
		if len(it.VisibleWhen) > 0 {
			rowBuilder = rowBuilder.WithVisibleWhen(it.VisibleWhen)
		}
		rows = append(rows, rowBuilder.Build())
	}

	children := make([]models.BlockItem, 0, 2)
	if title != "" {
		children = append(children, gttSectionTitle(idPrefix+"_menu_title", title))
	}
	children = append(children, S2View(idPrefix+"_menu_box", "flex flex-col bg-white rounded-[24rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]", rows...).Build())
	return S2View(idPrefix+"_menu_wrap", "flex flex-col w-full", children...).Build()
}

// gttDataTableCard 构建纯 SDUI 2.0 白底数据表格卡片（表头 + for 行循环）。
func gttDataTableCard(idPrefix, rowsExpr string, cols [][2]string) models.BlockItem {
	return gttDataTableCardWithAction(idPrefix, rowsExpr, cols, nil)
}

// gttDataTableCardWithAction 构建支持整行点击交互的纯 SDUI 2.0 白底数据表格卡片。
func gttDataTableCardWithAction(idPrefix, rowsExpr string, cols [][2]string, rowAction *models.BlockAction) models.BlockItem {
	headerCells := make([]models.BlockItem, 0, len(cols))
	rowCells := make([]models.BlockItem, 0, len(cols))
	for idx, col := range cols {
		alignTW := "text-left"
		if idx == len(cols)-1 {
			alignTW = "text-right"
		}
		headerCells = append(headerCells, S2Text(
			fmt.Sprintf("%s_th_%d", idPrefix, idx),
			col[1],
			"flex-1 text-[22rpx] font-semibold text-[#8e8e93] "+alignTW+" truncate",
		).Build())
		rowCells = append(rowCells, S2Text(
			fmt.Sprintf("%s_td_%d", idPrefix, idx),
			"{{$item."+col[0]+" | default:'-'}}",
			"flex-1 text-[24rpx] text-[#101114] "+alignTW+" truncate",
		).Build())
	}
	rowBuilder := S2View(
		idPrefix+"_tr",
		"flex flex-row items-center gap-[12rpx] py-[18rpx] px-[20rpx] border-t-[1rpx] border-[#f2f3f5]",
		rowCells...,
	)
	if rowAction != nil {
		rowBuilder = rowBuilder.WithActiveTW("bg-[#f5f5f7]").WithAction(rowAction)
	}
	rowTpl := rowBuilder.Build()

	return S2View(
		idPrefix+"_table",
		"flex flex-col bg-white rounded-[22rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
		S2View(idPrefix+"_thead", "flex flex-row items-center gap-[12rpx] py-[16rpx] px-[20rpx] bg-[#f8f9fb]", headerCells...).Build(),
		S2For(idPrefix+"_tbody", rowsExpr, "flex flex-col w-full", rowTpl).
			WithEmptyNode(
				S2View(idPrefix+"_table_empty", "py-[36rpx] flex items-center justify-center",
					S2Text(idPrefix+"_table_empty_txt", "暂无明细数据", "text-[24rpx] text-[#8e8e93]").Build(),
				).Build(),
			).Build(),
	).Build()
}

// gttArtistChipsBlock 构建支持单歌手与多歌手逐一点击聚合分析的可复用苹果风芯片组（含权限门控与纯文本兜底）。
func gttArtistChipsBlock(idPrefix, itemsPath, fallbackNameExpr, alignTW string) models.BlockItem {
	// 单芯片三态：有权限且有 ID -> 直达 artist_search；无权限但有 ID -> 弹客服开通；无 ID -> 静态展示
	chipTpl := S2View(
		idPrefix+"_art_chip_wrap",
		"flex flex-row items-center",
		S2View(
			idPrefix+"_art_chip_ok",
			"flex flex-row items-center gap-[4rpx] px-[18rpx] py-[6rpx] rounded-full bg-[#edf4ff] border-[1rpx] border-[#d6e6ff]",
			S2Text(idPrefix+"_art_chip_ok_t", "{{$item.name}}", "text-[24rpx] font-medium text-[#1677ff] leading-[1.3]").Build(),
			S2Text(idPrefix+"_art_chip_ok_arr", "›", "text-[24rpx] text-[#1677ff] leading-[1]").Build(),
		).WithVisibleWhen(map[string]interface{}{
			"and": []interface{}{
				map[string]interface{}{"path": "$data.me.has_artist_permission", "eq": true},
				map[string]interface{}{"path": "$item.has_id", "eq": true},
			},
		}).WithActiveTW("opacity-75").WithAction(gttPiggyback(gttNavAction("artist_search", map[string]interface{}{
			"artist_id": "$item.id",
			"q":         "$item.id",
		}))).Build(),
		S2View(
			idPrefix+"_art_chip_lock",
			"flex flex-row items-center gap-[4rpx] px-[18rpx] py-[6rpx] rounded-full bg-[#edf4ff] border-[1rpx] border-[#d6e6ff]",
			S2Text(idPrefix+"_art_chip_lock_t", "{{$item.name}}", "text-[24rpx] font-medium text-[#1677ff] leading-[1.3]").Build(),
			S2Text(idPrefix+"_art_chip_lock_arr", "›", "text-[24rpx] text-[#1677ff] leading-[1]").Build(),
		).WithVisibleWhen(map[string]interface{}{
			"and": []interface{}{
				map[string]interface{}{"path": "$data.me.has_artist_permission", "neq": true},
				map[string]interface{}{"path": "$item.has_id", "eq": true},
			},
		}).WithActiveTW("opacity-75").WithAction(gttOpenVIPModalAction()).Build(),
		S2View(
			idPrefix+"_art_chip_plain",
			"flex flex-row items-center px-[16rpx] py-[6rpx] rounded-full bg-[#f5f6f8]",
			S2Text(idPrefix+"_art_chip_plain_t", "{{$item.name}}", "text-[24rpx] text-[#666666] leading-[1.3]").Build(),
		).WithVisibleWhen(map[string]interface{}{"path": "$item.has_id", "neq": true}).Build(),
	).Build()

	return S2View(
		idPrefix+"_art_chips_root",
		"flex flex-col w-full "+alignTW,
		S2For(idPrefix+"_art_for", "{{"+itemsPath+"}}", "flex flex-row flex-wrap items-center gap-[10rpx] "+alignTW, chipTpl).
			WithVisibleWhen(map[string]interface{}{"path": itemsPath, "length_gt": 0}).Build(),
		S2Text(idPrefix+"_art_fallback", fallbackNameExpr, "text-[25rpx] text-[#8e8e93]").
			WithVisibleWhen(map[string]interface{}{"path": itemsPath, "length_eq": 0}).Build(),
	).Build()
}

// gttChipRow 构建纯 SDUI 2.0 横向胶囊筛选栏（默认选中第 0 项，set_state + conditional_tw 动态切换）。
func gttChipRow(idPrefix, stateKey string, items [][2]string) models.BlockItem {
	return gttChipRowWithAction(idPrefix, stateKey, items, nil)
}

// gttChipRowWithAction 构建带联动动作的横向胶囊筛选栏，切换状态后自动执行 onSuccess 动作链。
func gttChipRowWithAction(idPrefix, stateKey string, items [][2]string, onSuccess []models.BlockAction) models.BlockItem {
	chips := make([]models.BlockItem, 0, len(items))
	for idx, it := range items {
		val := it[0]
		lbl := it[1]
		action := &models.BlockAction{
			Type:      "set_state",
			Payload:   map[string]interface{}{"key": stateKey, "value": val},
			OnSuccess: onSuccess,
		}
		if idx == 0 {
			// 第 0 项默认高亮选中；当 stateKey 切到其他任意项时恢复未选中态
			txtBuilder := S2Text(fmt.Sprintf("%s_chip_txt_%d", idPrefix, idx), lbl, "text-[24rpx] font-semibold text-white")
			boxBuilder := S2View(
				fmt.Sprintf("%s_chip_%d", idPrefix, idx),
				"px-[24rpx] py-[10rpx] rounded-full bg-[#07c160] border-[1rpx] border-[#07c160] mr-[12rpx] shrink-0",
			)
			for otherIdx, other := range items {
				if otherIdx == 0 {
					continue
				}
				txtBuilder = txtBuilder.WithCondTW(&models.ConditionRule{Path: "$state." + stateKey, Eq: other[0]}, "text-[#4b5563] font-medium")
				boxBuilder = boxBuilder.WithCondTW(&models.ConditionRule{Path: "$state." + stateKey, Eq: other[0]}, "bg-white border-[#e5e7eb]")
			}
			chips = append(chips, boxBuilder.
				WithChildren(txtBuilder.Build()).
				WithActiveTW("opacity-80").
				WithAction(action).Build())
			continue
		}
		chips = append(chips, S2View(
			fmt.Sprintf("%s_chip_%d", idPrefix, idx),
			"px-[24rpx] py-[10rpx] rounded-full bg-white border-[1rpx] border-[#e5e7eb] mr-[12rpx] shrink-0",
			S2Text(fmt.Sprintf("%s_chip_txt_%d", idPrefix, idx), lbl, "text-[24rpx] font-medium text-[#4b5563]").
				WithCondTW(&models.ConditionRule{Path: "$state." + stateKey, Eq: val}, "text-white font-semibold").
				Build(),
		).
			WithCondTW(&models.ConditionRule{Path: "$state." + stateKey, Eq: val}, "bg-[#07c160] border-[#07c160]").
			WithActiveTW("opacity-80").
			WithAction(action).Build())
	}
	return S2Scroll(idPrefix+"_chips", "x", "w-full mb-[16rpx]",
		S2View(idPrefix+"_chips_inner", "flex flex-row items-center", chips...).Build(),
	).Build()
}

// gttAnalysisSongList 构建数据分析页紧致歌曲榜单白卡（排名 1-3 金色/4+ 灰色 + 歌名/歌手 + 预估播放量）。
func gttAnalysisSongList(idPrefix, title, itemsExpr, emptyText string, action *models.BlockAction) models.BlockItem {
	if emptyText == "" {
		emptyText = "暂无榜单数据"
	}
	rowTpl := S2View(
		idPrefix+"_row",
		"flex flex-row items-center justify-between py-[16rpx] px-[20rpx] border-t-[1rpx] border-[#f2f3f5]",
		S2View(
			idPrefix+"_row_left",
			"flex flex-row items-center gap-[16rpx] flex-1 overflow-hidden",
			S2Text(idPrefix+"_row_idx", "{{$item.rank | default:$rank}}", "w-[44rpx] text-[26rpx] font-bold text-[#ff9f0a] text-center shrink-0").
				WithCondTW(&models.ConditionRule{Path: "$item.rank", Gt: 3}, "text-[#8e8e93]").Build(),
			S2View(
				idPrefix+"_row_meta",
				"flex flex-col flex-1 overflow-hidden",
				S2Text(idPrefix+"_row_name", "{{$item.song_name | default:$item.title}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
				S2Text(idPrefix+"_row_artist", "{{$item.artist_formats | default:$item.artists | default:$item.artist | default:'未知歌手'}}", "text-[21rpx] text-[#8e8e93] truncate mt-[2rpx]").Build(),
			).Build(),
		).Build(),
		S2Text(idPrefix+"_row_val", "{{$item.total_format | default:$item.yesterday_play_count | default:$item.yesterday_play}}", "text-[26rpx] font-bold text-[#f5222d] shrink-0 ml-[12rpx]").Build(),
	).WithActiveTW("opacity-80").WithAction(action).Build()

	return S2View(
		idPrefix+"_card",
		"flex flex-col bg-white rounded-[16rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
		S2View(
			idPrefix+"_card_hdr",
			"flex flex-row items-center px-[20rpx] py-[16rpx] bg-white",
			S2Text(idPrefix+"_card_t2", title, "text-[23rpx] font-normal text-[#8e8e93]").Build(),
		).Build(),
		S2For(idPrefix+"_list", itemsExpr, "flex flex-col w-full", rowTpl).
			WithEmptyNode(
				S2View(idPrefix+"_empty", "py-[40rpx] flex items-center justify-center",
					S2Text(idPrefix+"_empty_txt", emptyText, "text-[24rpx] text-[#8e8e93]").Build(),
				).Build(),
			).Build(),
	).Build()
}

// gttAnalysisPlaylistList 构建歌单增量榜单白卡（同时服务歌单榜 & 定制榜，1:1 对齐原版布局）。
func gttAnalysisPlaylistList(idPrefix, title, itemsExpr, emptyText string) models.BlockItem {
	if emptyText == "" {
		emptyText = "当前分类暂无歌单数据"
	}
	rowTpl := S2View(
		idPrefix+"_pl_row",
		"flex flex-row items-center justify-between py-[16rpx] px-[20rpx] border-t-[1rpx] border-[#f2f3f5]",
		S2View(
			idPrefix+"_pl_left",
			"flex flex-row items-center gap-[14rpx] flex-1 overflow-hidden",
			S2Text(idPrefix+"_pl_idx", "{{$item.rank | default:$rank}}", "min-w-[54rpx] text-[26rpx] font-bold text-[#ff9f0a] text-center shrink-0").
				WithCondTW(&models.ConditionRule{Path: "$item.rank", Gt: 3}, "text-[#8e8e93]").Build(),
			S2Image(idPrefix+"_pl_avatar", "{{$item.cover_img_url | default:$item.avatar | default:$item.cover_url}}", "w-[72rpx] h-[72rpx] rounded-[12rpx] bg-[#1d1d1f] text-white text-[30rpx] shrink-0 overflow-hidden").
				WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
			S2View(
				idPrefix+"_pl_meta",
				"flex flex-col flex-1 overflow-hidden",
				S2Text(idPrefix+"_pl_name", "{{$item.name | default:'精选歌单'}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
				S2Text(idPrefix+"_pl_creator", "{{$item.createUserName | default:$item.creator_name}}", "text-[21rpx] text-[#8e8e93] truncate mt-[2rpx]").
					WithVisibleWhen(map[string]interface{}{"path": "$item.createUserName", "neq": ""}).Build(),
				S2Text(idPrefix+"_pl_tags", "{{$item.tagsText}}", "text-[20rpx] text-[#999999] truncate mt-[2rpx]").
					WithVisibleWhen(map[string]interface{}{"path": "$item.tagsText", "neq": ""}).Build(),
			).Build(),
		).Build(),
		S2View(
			idPrefix+"_pl_right",
			"flex flex-col items-end shrink-0 ml-[12rpx]",
			S2Text(idPrefix+"_pl_inc", "{{$item.metricFormatted | default:$item.incrementFormatted | default:$item.increment_format | default:$item.increment}}", "text-[26rpx] font-bold text-[#f5222d] shrink-0").Build(),
			S2Text(idPrefix+"_pl_sub_metric", "{{$item.secondaryMetricText}}", "text-[20rpx] text-[#8e8e93] mt-[2rpx] shrink-0").
				WithVisibleWhen(map[string]interface{}{"path": "$item.secondaryMetricText", "neq": ""}).Build(),
		).Build(),
	).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_analysis", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build()

	return S2View(
		idPrefix+"_pl_card",
		"flex flex-col bg-white rounded-[16rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
		S2View(
			idPrefix+"_pl_hdr",
			"flex flex-row items-center justify-between px-[20rpx] py-[14rpx] bg-white",
			S2Text(idPrefix+"_pl_t1", "歌单", "text-[22rpx] font-normal text-[#999999]").Build(),
			S2Text(idPrefix+"_pl_t2", title, "text-[22rpx] font-normal text-[#999999]").Build(),
		).Build(),
		S2For(idPrefix+"_pl_for", itemsExpr, "flex flex-col w-full", rowTpl).
			WithEmptyNode(
				S2View(idPrefix+"_pl_empty", "py-[40rpx] flex items-center justify-center",
					S2Text(idPrefix+"_pl_empty_txt", emptyText, "text-[24rpx] text-[#8e8e93]").Build(),
				).Build(),
			).Build(),
	).Build()
}

// gttCustomRankPlaylistCard 构建定制榜歌单白卡：
// 新壳申报 for_virtual 能力时走虚拟滚动 + 触底自动加载，可平滑承载千级排名；
// 旧壳未申报该能力时由服务端能力协商下发 fallback 分页版（每页 50 条），绕过旧壳 200 条循环截断。
func gttCustomRankPlaylistCard() models.BlockItem {
	const rankPath = "/mini_analysis/u/custom_playlist_ranks/data"

	// rankQuery 统一拼装定制榜分页查询参数，保证主榜与翻页共用同一套绑定表达式
	rankQuery := func(pageExpr string) map[string]interface{} {
		return map[string]interface{}{
			"rank_id": "{{$state.active_custom_rank_id | default:$data.custom_ranks.ranks.0.rank_id}}",
			"date":    "{{$state.custom_rank_date}}",
			"page":    pageExpr,
		}
	}
	// scrollTopAction 翻页成功后回到列表顶部，避免用户停留在上一页尾部看不到新一页首条
	scrollTopAction := models.BlockAction{
		Type:    "page_scroll_to",
		Payload: map[string]interface{}{"scroll_top": 0, "duration": 200},
	}
	// buildRow 构建固定 128rpx 高度的歌单行；prefix 隔离虚拟版与降级版的积木 ID，防止同页 ID 冲突
	buildRow := func(prefix string) models.BlockItem {
		return S2View(
			prefix+"_row",
			"h-[128rpx] box-border overflow-hidden flex flex-row items-center justify-between py-[16rpx] px-[20rpx] border-t-[1rpx] border-[#f2f3f5]",
			S2View(
				prefix+"_left",
				"flex flex-row items-center gap-[14rpx] flex-1 overflow-hidden",
				S2Text(prefix+"_idx", "{{$item.rank | default:$rank}}", "min-w-[54rpx] text-[26rpx] font-bold text-[#ff9f0a] text-center shrink-0").
					WithCondTW(&models.ConditionRule{Path: "$item.rank", Gt: 3}, "text-[#8e8e93]").Build(),
				S2Image(prefix+"_avatar", "{{$item.cover_img_url | default:$item.avatar | default:$item.cover_url}}", "w-[72rpx] h-[72rpx] rounded-[12rpx] bg-[#1d1d1f] text-white text-[30rpx] shrink-0 overflow-hidden").
					WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
				S2View(
					prefix+"_meta",
					"flex flex-col flex-1 overflow-hidden",
					S2Text(prefix+"_name", "{{$item.name | default:'精选歌单'}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
					S2Text(prefix+"_creator", "{{$item.createUserName | default:$item.creator_name}}", "text-[21rpx] text-[#8e8e93] truncate mt-[2rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$item.createUserName", "neq": ""}).Build(),
					S2Text(prefix+"_tags", "{{$item.tagsText}}", "text-[20rpx] text-[#999999] truncate mt-[2rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$item.tagsText", "neq": ""}).Build(),
				).Build(),
			).Build(),
			S2View(
				prefix+"_right",
				"flex flex-col items-end shrink-0 ml-[12rpx]",
				S2Text(prefix+"_inc", "{{$item.metricFormatted | default:$item.incrementFormatted | default:$item.increment_format | default:$item.increment}}", "text-[26rpx] font-bold text-[#f5222d] shrink-0").Build(),
				S2Text(prefix+"_sub", "{{$item.secondaryMetricText}}", "text-[20rpx] text-[#8e8e93] mt-[2rpx] shrink-0").
					WithVisibleWhen(map[string]interface{}{"path": "$item.secondaryMetricText", "neq": ""}).Build(),
			).Build(),
		).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_analysis", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build()
	}
	// buildEmpty 构建空态占位；prefix 隔离不同版本的积木 ID
	buildEmpty := func(prefix string) models.BlockItem {
		return S2View(
			prefix+"_empty",
			"py-[40rpx] flex items-center justify-center",
			S2Text(prefix+"_empty_txt", "当前条件下暂无歌单数据", "text-[24rpx] text-[#8e8e93]").Build(),
		).Build()
	}

	// 降级版：旧壳走「整页 50 条 + 上一页/下一页」，保证 200 名之后的排名同样可达
	fallbackGroup := S2View(
		"ah_custom_list_fb",
		"flex flex-col w-full",
		S2For("ah_custom_list_fb_items", "{{$data.custom_rank_data.items}}", "flex flex-col w-full", buildRow("ah_custom_list_fb")).
			WithEmptyNode(buildEmpty("ah_custom_list_fb")).Build(),
		S2View(
			"ah_custom_rank_pager",
			"flex flex-row items-center justify-between gap-[16rpx] bg-white rounded-[16rpx] px-[20rpx] py-[16rpx] mb-[16rpx] border-[1rpx] border-[#eceef2] shadow-sm",
			S2Button("ah_custom_rank_prev", "上一页", "px-[28rpx] h-[64rpx] rounded-[12rpx] bg-[#e8f8ef] text-[#07c160] text-[24rpx] font-semibold flex items-center justify-center shrink-0").
				WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.has_prev", "eq": true}).
				WithActiveTW("opacity-80").
				WithAction(gttQueryAction(rankPath, "GET", rankQuery("{{$data.custom_rank_data.prev_page | default:1}}"), "custom_rank_data", true, scrollTopAction)).Build(),
			S2Text("ah_custom_rank_prev_dis", "上一页", "px-[28rpx] h-[64rpx] rounded-[12rpx] bg-[#f2f3f5] text-[#c0c4cc] text-[24rpx] font-medium flex items-center justify-center shrink-0").
				WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.has_prev", "neq": true}).Build(),
			S2View(
				"ah_custom_rank_page_info",
				"flex flex-col items-center justify-center flex-1",
				S2Text("ah_custom_rank_page_num", "第 {{$data.custom_rank_data.page | default:'1'}} / {{$data.custom_rank_data.total_pages | default:'1'}} 页", "text-[24rpx] font-semibold text-[#101114]").Build(),
				S2Text("ah_custom_rank_page_range", "排名 {{$data.custom_rank_data.range_text | default:'-'}} · 共 {{$data.custom_rank_data.total | default:'0'}} 条", "text-[20rpx] text-[#8e8e93] mt-[2rpx]").Build(),
			).Build(),
			S2Button("ah_custom_rank_next", "下一页", "px-[28rpx] h-[64rpx] rounded-[12rpx] bg-[#07c160] text-white text-[24rpx] font-semibold flex items-center justify-center shrink-0").
				WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.has_more", "eq": true}).
				WithActiveTW("opacity-80").
				WithAction(gttQueryAction(rankPath, "GET", rankQuery("{{$data.custom_rank_data.next_page | default:2}}"), "custom_rank_data", true, scrollTopAction)).Build(),
			S2Text("ah_custom_rank_next_dis", "下一页", "px-[28rpx] h-[64rpx] rounded-[12rpx] bg-[#f2f3f5] text-[#c0c4cc] text-[24rpx] font-medium flex items-center justify-center shrink-0").
				WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.has_more", "neq": true}).Build(),
		).WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.show_pager", "eq": true}).Build(),
		S2Text("ah_custom_rank_done", "已展示全部 {{$data.custom_rank_data.total | default:$data.custom_rank_data.loaded_count | default:'0'}} 条", "text-[22rpx] text-[#8e8e93] text-center py-[16rpx]").
			WithVisibleWhen(map[string]interface{}{
				"and": []interface{}{
					map[string]interface{}{"path": "$data.custom_rank_data.show_pager", "neq": true},
					map[string]interface{}{"path": "$data.custom_rank_data.loaded_count", "gt": 0},
				},
			}).Build(),
	).Build()

	// 主版：虚拟滚动按需切片，滚动逼近尾部时静默追加下一页并按 playlist_id 去重
	virtualList := S2ForVirtual(
		"ah_custom_list_virtual",
		"{{$data.custom_rank_data.items}}",
		"flex flex-col w-full",
		buildRow("ah_custom_list_virtual"),
	).
		WithProps(map[string]interface{}{
			"item_height":         "128rpx",
			"overscan":            6,
			"max_items":           5000,
			"has_more":            "{{$data.custom_rank_data.has_more}}",
			"load_more_threshold": 8,
			"show_footer":         true,
			"loading_text":        "正在加载更多...",
			"end_text":            "已展示全部 {{$data.custom_rank_data.loaded_count | default:'0'}} 条",
			"load_more_action": map[string]interface{}{
				"type": "request",
				"payload": map[string]interface{}{
					"url":         "/api/v1/data/query",
					"method":      "POST",
					"silent":      true,
					"silent_busy": true,
					"body": map[string]interface{}{
						"upstream": "gtt_analytics",
						"path":     rankPath,
						"method":   "GET",
						"query":    rankQuery("{{$data.custom_rank_data.next_page | default:2}}"),
					},
					"response": map[string]interface{}{
						"save_to_data": "custom_rank_data",
						"append":       true,
						"append_field": "items",
						"dedupe_key":   "playlist_id",
					},
				},
			},
		}).
		WithEmptyNode(buildEmpty("ah_custom_list_virtual")).
		WithFallback(fallbackGroup).
		Build()

	return S2View(
		"ah_custom_pl_card",
		"flex flex-col bg-white rounded-[16rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
		S2View(
			"ah_custom_pl_hdr",
			"flex flex-row items-center justify-between px-[20rpx] py-[14rpx] bg-white",
			S2Text("ah_custom_pl_t1", "歌单", "text-[22rpx] font-normal text-[#999999]").Build(),
			S2Text("ah_custom_pl_t2", "{{$data.custom_rank_data.metric_label | default:'昨日播放量增量'}}", "text-[22rpx] font-normal text-[#999999]").Build(),
		).Build(),
		virtualList,
	).Build()
}

// gttPageSpec 描述单个歌推推 SDUI 页面的装配元信息。
type gttPageSpec struct {
	PageID       string
	Title        string
	LayoutConfig string
	Blocks       []models.BlockItem
	DataSources  []models.PageDataSource
}

// buildGTTDynamicPage 将页面规格序列化为标准已发布状态的 DynamicPage 实体。
func buildGTTDynamicPage(appID string, spec gttPageSpec) *models.DynamicPage {
	blocksJSON, _ := json.Marshal(spec.Blocks)
	dsJSON := "[]"
	if len(spec.DataSources) > 0 {
		// 对所有需要登录态的用户域上游接口自动补齐 RequireAuth: true，防止冷启动无 token 401
		dataSources := make([]models.PageDataSource, len(spec.DataSources))
		for i, ds := range spec.DataSources {
			if strings.HasPrefix(ds.Path, "/mini/u/") || strings.HasPrefix(ds.Path, "/mini_analysis/u/") {
				ds.RequireAuth = true
			}
			dataSources[i] = ds
		}
		if raw, err := json.Marshal(dataSources); err == nil {
			dsJSON = string(raw)
		}
	}
	now := time.Now()
	return &models.DynamicPage{
		AppID:        appID,
		PageID:       spec.PageID,
		Title:        spec.Title,
		Theme:        "light_clean",
		AccentColor:  "#165DFF",
		BusinessType: "gtt_music",
		Intent:       "query",
		Blocks:       string(blocksJSON),
		LayoutConfig: spec.LayoutConfig,
		DataSources:  dsJSON,
		Status:       "published",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

// BuildGTTAllPages 返回歌推推全量 34 个纯 SDUI 2.0 页面（含 game_hub 承载 2 个音游 WebView 入口，完整覆盖原 36 页）。
func BuildGTTAllPages(appID string) []*models.DynamicPage {
	specs := buildGTTPageSpecs()
	pages := make([]*models.DynamicPage, 0, len(specs))
	for _, spec := range specs {
		pages = append(pages, buildGTTDynamicPage(appID, spec))
	}
	return pages
}

// buildGTTPageSpecs 定义歌推推全量 34 个纯 SDUI 2.0 页面规格（100% 原子原语 + Tailwind）。
func buildGTTPageSpecs() []gttPageSpec {
	cst := time.FixedZone("CST", 8*3600)
	yesterday := time.Now().In(cst).AddDate(0, 0, -1)
	defaultEndDate := yesterday.Format("2006-01-02")
	defaultStartDate := yesterday.AddDate(0, 0, -6).Format("2006-01-02")
	rankTabVisible := map[string]interface{}{
		"and": []interface{}{
			map[string]interface{}{"path": "$state.active_tab", "neq": "playlists"},
			map[string]interface{}{"path": "$state.active_tab", "neq": "custom_ranks"},
		},
	}
	boolFalse := false
	customRankDefaultFirst := &models.ConditionRule{
		And: []models.ConditionRule{
			{Path: "$item.rank_id", Eq: "$data.custom_ranks.ranks.0.rank_id"},
			{Path: "$state.active_custom_rank_id", Exists: &boolFalse},
		},
	}

	return []gttPageSpec{
		// 1. music_home（1:1 像素级复刻 b4_orig_music_home 苹果极简听歌首页）
		{
			PageID: "music_home",
			Title:  "听歌",
			DataSources: []models.PageDataSource{
				{Key: "home_feed", Upstream: "gtt_analytics", Path: "/mini/music/home", Method: "GET", Trigger: "on_load"},
			},
			Blocks: []models.BlockItem{
				S2View(
					"mh_root",
					"flex flex-col w-full bg-[#f5f5f7] pb-[220rpx]",
					// 1. 无框「音乐 / 现在听」
					gttAppleKickerHeader("mh", "音乐", "现在听", ""),
					// 2. 圆角白底搜索栏 & #ff2d55 搜索按钮
					gttSearchPill(
						"mh", "keyword", "搜索歌曲、歌单", "搜索", "bg-[#ff2d55]",
						gttQueryAction(
							"/mini/music/search", "GET",
							map[string]interface{}{"keyword": "{{$state.keyword}}"},
							"search_result", false,
							models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "has_searched", "value": true}},
						),
					),
					// 3. 搜索结果条件显隐区
					S2View(
						"mh_search_section",
						"flex flex-col w-full",
						S2View(
							"mh_search_top",
							"flex flex-row items-center justify-between mb-[12rpx]",
							S2Text("mh_search_hdr", "搜索结果", "text-[30rpx] font-bold text-[#101114]").Build(),
							S2Text("mh_search_clear", "收起搜索结果", "text-[24rpx] font-medium text-[#f2475b]").
								WithAction(&models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "has_searched", "value": false}}).Build(),
						).Build(),
						gttMusicTrackLoop("mh_sr_works", "{{$state.search_result.works}}", "暂无匹配歌曲"),
						gttPosterScrollRow("mh_sr_pl", "{{$state.search_result.playlists}}"),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.has_searched", "eq": true}).Build(),
					// 4. 今日推荐主推卡（1:1 复刻 b4_orig_music_home：左蓝/主色音符方图 + 中玫红今日推荐/粗歌名/灰歌手·标签 + 右黑圆白三角播放钮）
					S2View(
						"mh_hero_card",
						"flex flex-row items-center justify-between gap-[20rpx] bg-white rounded-[24rpx] p-[22rpx] mb-[24rpx] shadow-sm border-[1rpx] border-[#eceef2]",
						S2View(
							"mh_hero_cover",
							"w-[132rpx] h-[132rpx] rounded-[20rpx] bg-[#4f7dff] flex items-center justify-center shrink-0 overflow-hidden",
							S2Text("mh_hero_cover_note", "♪", "text-[56rpx] font-bold text-white").Build(),
						).Build(),
						S2View(
							"mh_hero_meta",
							"flex flex-col flex-1 overflow-hidden",
							S2Text("mh_hero_kicker", "今日推荐", "text-[22rpx] font-semibold text-[#ff2d55] leading-[1.2]").Build(),
							S2Text("mh_hero_title", "{{$data.home_feed.recommended_works.0.title | default:'今日主推单曲'}}", "text-[34rpx] font-bold text-[#101114] truncate mt-[6rpx]").Build(),
							S2View("mh_hero_sub_row", "flex flex-row items-center gap-[8rpx] mt-[6rpx]",
								S2Text("mh_hero_artist", "{{$data.home_feed.recommended_works.0.creator.name | default:'歌推推精选'}}", "text-[23rpx] text-[#8e8e93] truncate").Build(),
								S2Text("mh_hero_tag", "· {{$data.home_feed.recommended_works.0.tags.0 | default:'轻电子'}}", "text-[23rpx] text-[#8e8e93] shrink-0").
									WithAction(gttNavAction("music_tag", map[string]interface{}{"tag": "{{$data.home_feed.recommended_works.0.tags.0 | default:''}}"})).Build(),
							).Build(),
						).Build(),
						S2View(
							"mh_hero_play",
							"w-[68rpx] h-[68rpx] rounded-full bg-[#101114] flex items-center justify-center shrink-0",
							S2Icon("mh_hero_play_ico", "play", "w-[26rpx] h-[26rpx] text-white").Build(),
						).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
							Type: "audio_play",
							Payload: map[string]interface{}{
								"work_id":           "{{$data.home_feed.recommended_works.0.work_id}}",
								"track_id":          "{{$data.home_feed.recommended_works.0.work_id}}",
								"title":             "{{$data.home_feed.recommended_works.0.title}}",
								"artist":            "{{$data.home_feed.recommended_works.0.creator.name}}",
								"cover_color":       "{{$data.home_feed.recommended_works.0.cover_color}}",
								"play_url":          "{{$data.home_feed.recommended_works.0.play_url}}",
								"url":               "{{$data.home_feed.recommended_works.0.audio_url}}",
								"play_url_endpoint": "/mini/u/music/work/play_url",
								"play_url_upstream": "gtt_analytics",
							},
						}).Build(),
					).WithVisibleWhen(map[string]interface{}{
						"and": []interface{}{
							map[string]interface{}{"path": "$state.has_searched", "neq": true},
							map[string]interface{}{"path": "$data.home_feed.recommended_works", "length_gt": 0},
						},
					}).
						WithAction(gttNavAction("music_song", map[string]interface{}{"work_id": "{{$data.home_feed.recommended_works.0.work_id}}"})).Build(),
					// 5. 横向推荐歌单（248rpx 彩色圆角封面 + 标题 + 简介）
					S2View(
						"mh_pl_section",
						"flex flex-col w-full mb-[20rpx]",
						gttSectionTitle("mh_pl_hdr", "推荐歌单"),
						gttPosterScrollRow("mh_pl", "{{$data.home_feed.recommended_playlists}}"),
					).WithVisibleWhen(map[string]interface{}{
						"and": []interface{}{
							map[string]interface{}{"path": "$state.has_searched", "neq": true},
							map[string]interface{}{"path": "$data.home_feed.recommended_playlists", "length_gt": 0},
						},
					}).Build(),
					// 6. 推荐歌曲（1:1 对齐原版：仅当推荐曲目 > 1 首时展示列表，避免首屏只有 1 首时与上方主推卡重复）
					S2View(
						"mh_works_section",
						"flex flex-col w-full mb-[16rpx]",
						gttSectionTitle("mh_works_hdr", "推荐歌曲"),
						gttMusicTrackLoop("mh_works", "{{$data.home_feed.recommended_works}}", "暂无推荐歌曲"),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.home_feed.recommended_works", "length_gt": 1}).Build(),
					// 7. 场景横向轨（1:1 复刻原版纯白轻质感卡片）
					S2View(
						"mh_scenes_section",
						"flex flex-col w-full",
						gttSectionTitle("mh_scenes_hdr", "场景"),
						S2Scroll(
							"mh_scenes_scroll",
							"x",
							"w-full",
							S2For(
								"mh_scenes_for",
								"{{$data.home_feed.scenes}}",
								"flex flex-row items-stretch",
								S2View(
									"mh_scene_card",
									"w-[220rpx] min-h-[156rpx] shrink-0 rounded-[20rpx] bg-white border-[1rpx] border-[#eceef2] p-[22rpx] mr-[16rpx] flex flex-col justify-between shadow-sm",
									S2Text("mh_scene_title", "{{$item.title | default:'精选场景'}}", "text-[28rpx] font-bold text-[#101114] truncate").Build(),
									S2Text("mh_scene_sub", "{{$item.description | default:'随时开启好音乐'}}", "text-[22rpx] text-[#8e8e93] leading-[1.4] mt-[10rpx]").Build(),
								).WithActiveTW("opacity-80").WithAction(gttNavAction("music_scene", map[string]interface{}{"scene_id": "$item.scene_id"})).Build(),
							).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.home_feed.scenes", "length_gt": 0}).Build(),
				).Build(),
				// 8. 吸底迷你播控条 + 吸底 3-Tab 栏
				gttMiniPlayerBlock("mh"),
				gttBottomNavBlock("mh", "music_home"),
			},
		},

		// 2. music_scene（音乐场景流）
		{
			PageID: "music_scene",
			Title:  "音乐场景",
			DataSources: []models.PageDataSource{
				{Key: "scene", Upstream: "gtt_analytics", Path: "/mini/music/scene", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"scene_id": "{{$query.scene_id}}"}},
			},
			Blocks: []models.BlockItem{
				S2View(
					"ms_root",
					"flex flex-col w-full pb-[140rpx]",
					gttAppleKickerHeader("ms", "场景", "{{$data.scene.title | default:'精选场景'}}", "{{$data.scene.description}}"),
					gttChipRowWithAction("ms_mood", "scene_mood", [][2]string{{"work", "专注办公"}, {"drive", "深夜驾车"}, {"gym", "燃脂运动"}}, []models.BlockAction{
						*gttQueryAction("/mini/music/scene", "GET", map[string]interface{}{"scene_id": "{{$query.scene_id}}", "mood": "{{$state.scene_mood}}"}, "scene", true),
					}),
					gttSectionTitle("ms_list_hdr", "场景精选曲目"),
					gttMusicTrackLoop("ms_tracks", "{{$data.scene.works}}", "当前场景暂无曲目"),
				).Build(),
				gttMiniPlayerBlock("ms"),
			},
		},

		// 3. music_playlist（精选歌单详情）
		{
			PageID: "music_playlist",
			Title:  "歌单详情",
			DataSources: []models.PageDataSource{
				{Key: "playlist", Upstream: "gtt_analytics", Path: "/mini/music/playlist", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"playlist_id": "{{$query.playlist_id}}"}},
			},
			Blocks: []models.BlockItem{
				S2View(
					"mpl_root",
					"flex flex-col w-full pb-[140rpx]",
					gttAppleKickerHeader("mpl", "歌单", "{{$data.playlist.title | default:'精选歌单'}}", "{{$data.playlist.description}}"),
					S2Button("mpl_play_all", "播放全部", "w-full h-[80rpx] rounded-full bg-[#ff2d55] text-white text-[28rpx] font-semibold flex items-center justify-center mb-[20rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.playlist.works", "length_gt": 0}).
						WithActiveTW("opacity-80").
						WithAction(&models.BlockAction{Type: "audio_queue", Payload: map[string]interface{}{"items": "{{$data.playlist.works}}", "play_now": true}}).Build(),
					gttSectionTitle("mpl_tracks_hdr", "歌单曲目"),
					gttMusicTrackLoop("mpl_tracks", "{{$data.playlist.works}}", "暂无歌单曲目"),
				).Build(),
				gttMiniPlayerBlock("mpl"),
			},
		},

		// 4. music_song（单曲详情）
		{
			PageID: "music_song",
			Title:  "单曲详情",
			DataSources: []models.PageDataSource{
				{Key: "song", Upstream: "gtt_analytics", Path: "/mini/music/work", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"work_id": "{{$query.work_id}}"}},
			},
			Blocks: []models.BlockItem{
				S2View(
					"msong_root",
					"flex flex-col w-full pb-[140rpx]",
					gttAppleKickerHeader("msong", "单曲", "{{$data.song.title | default:'单曲详情'}}", "{{$data.song.creator.name}}"),
					S2View(
						"msong_actions",
						"grid grid-cols-2 gap-[16rpx] mb-[20rpx]",
						S2Button("msong_play", "立即播放", "h-[80rpx] rounded-full bg-[#ff2d55] text-white text-[27rpx] font-semibold flex items-center justify-center").
							WithActiveTW("opacity-80").
							WithAction(&models.BlockAction{
								Type: "audio_play",
								Payload: map[string]interface{}{
									"work_id":           "{{$data.song.work_id}}",
									"track_id":          "{{$data.song.work_id}}",
									"title":             "{{$data.song.title}}",
									"artist":            "{{$data.song.creator.name}}",
									"cover_color":       "{{$data.song.cover_color}}",
									"play_url":          "{{$data.song.play_url}}",
									"url":               "{{$data.song.audio_url}}",
									"play_url_endpoint": "/mini/u/music/work/play_url",
									"play_url_upstream": "gtt_analytics",
								},
							}).Build(),
						S2Button("msong_trace", "查看传播追踪", "h-[80rpx] rounded-full bg-white text-[#101114] text-[27rpx] font-semibold border-[1rpx] border-[#e5e7eb] flex items-center justify-center").
							WithActiveTW("opacity-80").
							WithAction(gttNavAction("song_trace", map[string]interface{}{"song_id": "{{$data.song.work_id}}", "work_id": "{{$data.song.work_id}}"})).Build(),
					).Build(),
					S2Button("msong_insights", "查看作品数据洞察", "w-full h-[76rpx] rounded-full bg-[#eef4ff] text-[#165dff] text-[26rpx] font-semibold flex items-center justify-center mb-[16rpx]").
						WithActiveTW("opacity-80").
						WithAction(gttNavAction("music_insights", map[string]interface{}{"work_id": "{{$data.song.work_id}}"})).Build(),
				).Build(),
				gttMiniPlayerBlock("msong"),
			},
		},

		// 5. music_player（全屏音频播放器）
		{
			PageID: "music_player",
			Title:  "正在播放",
			DataSources: []models.PageDataSource{
				{Key: "player_song", Upstream: "gtt_analytics", Path: "/mini/music/work", Method: "GET", Trigger: "on_load", Optional: true, Query: map[string]interface{}{"work_id": "{{$query.work_id}}"}},
			},
			Blocks: []models.BlockItem{
				S2View(
					"mp_stage",
					"flex flex-col items-center bg-[#141418] rounded-[32rpx] p-[36rpx] mb-[20rpx] shadow-md",
					S2View(
						"mp_cover_box",
						"w-[360rpx] h-[360rpx] rounded-[28rpx] bg-[#242428] overflow-hidden shadow-md mb-[28rpx] flex items-center justify-center",
						S2Image("mp_cover_img", "{{$app.player.currentWork.cover_url}}", "w-full h-full").
							WithProps(map[string]interface{}{"cover_color": "{{$app.player.currentWork.cover_color | default:'#242428'}}"}).Build(),
					).Build(),
					S2Text("mp_song_title", "{{$app.player.currentWork.title | default:$data.player_song.title | default:'正在播放'}}", "text-[36rpx] font-bold text-white text-center").Build(),
					S2Text("mp_song_artist", "{{$app.player.currentWork.artist | default:$data.player_song.creator.name | default:'原创音乐人'}}", "text-[25rpx] text-[#a1a1aa] text-center mt-[8rpx]").Build(),
					// 播放进度信息
					S2View(
						"mp_progress_row",
						"w-full flex flex-row items-center justify-between mt-[20rpx] px-[8rpx]",
						S2Text("mp_time_cur", "{{$app.player.currentTime | default:'00:00'}}", "text-[21rpx] text-[#a1a1aa]").Build(),
						S2View(
							"mp_progress_bar",
							"flex-1 h-[6rpx] rounded-full bg-[#2c2c34] mx-[16rpx] overflow-hidden",
							S2View("mp_progress_fill", "w-[35%] h-full bg-[#ff2d55] rounded-full").Build(),
						).Build(),
						S2Text("mp_time_dur", "{{$app.player.duration | default:'03:30'}}", "text-[21rpx] text-[#a1a1aa]").Build(),
					).Build(),
					// LRC 同步歌词展示区
					S2View(
						"mp_lrc_box",
						"w-full bg-[#1c1c22] rounded-[20rpx] px-[24rpx] py-[18rpx] mt-[20rpx] flex flex-col items-center",
						S2Text("mp_lrc_line", "{{$app.player.currentLyric | default:$data.player_song.lyric | default:'♪ 正在聆听原创音乐，支持 LRC 同步歌词 ♪'}}", "text-[24rpx] text-[#e4e4e7] text-center leading-[1.6]").Build(),
					).Build(),
					// 播控按钮栏（上一首 / 播放 / 暂停 / 下一首 / 收藏）
					S2View(
						"mp_controls",
						"flex flex-row items-center justify-center gap-[24rpx] mt-[28rpx]",
						S2View(
							"mp_prev_btn",
							"w-[72rpx] h-[72rpx] rounded-full bg-[#2c2c34] flex items-center justify-center",
							S2Text("mp_prev_txt", "⏮", "text-[28rpx] text-white").Build(),
						).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
							Type: "audio_prev",
						}).Build(),
						S2View(
							"mp_play_btn",
							"w-[100rpx] h-[100rpx] rounded-full bg-[#ff2d55] flex items-center justify-center",
							S2Icon("mp_play_ico", "play", "w-[38rpx] h-[38rpx] text-white").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$app.player.isPlaying", "neq": true}).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
							Type: "audio_play",
							Payload: map[string]interface{}{
								"work_id":           "{{$app.player.currentWork.work_id | default:$data.player_song.work_id}}",
								"track_id":          "{{$app.player.currentWork.work_id | default:$data.player_song.work_id}}",
								"title":             "{{$app.player.currentWork.title | default:$data.player_song.title | default:'正在播放'}}",
								"artist":            "{{$app.player.currentWork.artist | default:$data.player_song.creator.name | default:'原创音乐人'}}",
								"cover_color":       "{{$app.player.currentWork.cover_color | default:$data.player_song.cover_color | default:'#242428'}}",
								"play_url":          "{{$app.player.currentWork.play_url | default:$data.player_song.play_url}}",
								"url":               "{{$app.player.currentWork.audio_url}}",
								"play_url_endpoint": "/mini/u/music/work/play_url",
								"play_url_upstream": "gtt_analytics",
							},
						}).Build(),
						S2View(
							"mp_pause_btn",
							"w-[100rpx] h-[100rpx] rounded-full bg-[#ff2d55] flex items-center justify-center",
							S2Icon("mp_pause_ico", "pause", "w-[38rpx] h-[38rpx] text-white").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$app.player.isPlaying", "eq": true}).WithActiveTW("opacity-80").WithAction(&models.BlockAction{Type: "audio_pause"}).Build(),
						S2View(
							"mp_next_btn",
							"w-[72rpx] h-[72rpx] rounded-full bg-[#2c2c34] flex items-center justify-center",
							S2Text("mp_next_txt", "⏭", "text-[28rpx] text-white").Build(),
						).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
							Type: "audio_next",
						}).Build(),
						S2View(
							"mp_fav_btn",
							"w-[72rpx] h-[72rpx] rounded-full bg-[#2c2c34] flex items-center justify-center",
							S2Icon("mp_fav_ico", "heart", "w-[28rpx] h-[28rpx] text-[#ff2d55]").Build(),
						).WithActiveTW("opacity-80").WithAction(gttPostAction("/mini/u/music/work/favorite", map[string]interface{}{
							"work_id": "{{$app.player.currentWork.work_id | default:$data.player_song.work_id}}",
						}, "", false, models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已收藏歌曲"}})).Build(),
					).Build(),
				).Build(),
				gttMenuCard("mp_links", "", []gttMenuItem{
					{
						Title:     "查看音乐人主页",
						Subtitle:  "{{$app.player.currentWork.artist | default:$data.player_song.creator.name | default:'原创音乐人'}}",
						Icon:      "user",
						IconBG:    "bg-[#fff0f3]",
						IconColor: "text-[#ff2d55]",
						Action:    gttNavAction("music_creator", map[string]interface{}{"creator_id": "{{$app.player.currentWork.creator_id | default:$data.player_song.creator.creator_id | default:$data.player_song.creator.id}}"}),
					},
					{
						Title:     "查看传播追踪",
						Subtitle:  "全网播放趋势与渠道扩散",
						Icon:      "chart",
						IconBG:    "bg-[#eef4ff]",
						IconColor: "text-[#165dff]",
						Action:    gttNavAction("song_trace", map[string]interface{}{"work_id": "{{$app.player.currentWork.work_id | default:$data.player_song.work_id}}"}),
					},
				}),
			},
		},

		// 6. music_creator（音乐人主页）
		{
			PageID: "music_creator",
			Title:  "音乐人主页",
			DataSources: []models.PageDataSource{
				{Key: "creator", Upstream: "gtt_analytics", Path: "/mini/music/creator", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"creator_id": "{{$query.creator_id}}"}},
			},
			Blocks: []models.BlockItem{
				S2View(
					"mc_root",
					"flex flex-col w-full pb-[140rpx]",
					gttAppleKickerHeader("mc", "音乐人", "{{$data.creator.name | default:'音乐人'}}", "{{$data.creator.bio}}"),
					gttSectionTitle("mc_songs_hdr", "代表作品"),
					gttMusicTrackLoop("mc_songs", "{{$data.creator.works}}", "暂无代表作品"),
				).Build(),
				gttMiniPlayerBlock("mc"),
			},
		},

		// 7. music_tag（流派与标签广场 · 1:1 对齐原版使用 keyword 参数检索 /mini/music/search）
		{
			PageID: "music_tag",
			Title:  "音乐标签",
			DataSources: []models.PageDataSource{
				{Key: "tags", Upstream: "gtt_analytics", Path: "/mini/music/search", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"keyword": "{{$query.tag | default:''}}"}},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("mt", "标签", "{{$query.tag | default:'音乐标签广场'}}", ""),
				S2Scroll(
					"mt_chips",
					"x",
					"w-full mb-[16rpx]",
					S2For(
						"mt_chips_for",
						"{{$data.tags.tags}}",
						"flex flex-row items-center",
						S2View(
							"mt_chip",
							"px-[24rpx] py-[10rpx] rounded-full bg-white border-[1rpx] border-[#e5e7eb] mr-[12rpx] shrink-0",
							S2Text("mt_chip_txt", "{{$item.label | default:$item.name}}", "text-[24rpx] text-[#4b5563]").
								WithCondTW(&models.ConditionRule{Path: "$state.tag_id", Eq: "$item.value"}, "text-white font-semibold").Build(),
						).WithCondTW(&models.ConditionRule{Path: "$state.tag_id", Eq: "$item.value"}, "bg-[#07c160] border-[#07c160]").
							WithAction(&models.BlockAction{
								Type:    "set_state",
								Payload: map[string]interface{}{"key": "tag_id", "value": "$item.value"},
								OnSuccess: []models.BlockAction{
									*gttQueryAction("/mini/music/search", "GET", map[string]interface{}{"keyword": "{{$state.tag_id}}"}, "tags", true),
								},
							}).Build(),
					).Build(),
				).Build(),
				gttSectionTitle("mt_list_hdr", "标签精选单曲"),
				gttMusicTrackLoop("mt_list", "{{$data.tags.works}}", "暂无标签曲目"),
			},
		},

		// 8. music_webview（音乐上传工作台）
		{
			PageID: "music_webview",
			Title:  "音乐上传工作台",
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("mwv", "创作者工具", "电脑上传工作台", "通过安全 WebView 通道上传原创音频与分轨素材"),
				S2View(
					"mwv_card",
					"flex flex-col bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2Text("mwv_notice", "支持 WAV / FLAC / MP3 无损音频上传，自动同步至个人作品库。", "text-[25rpx] text-[#727882] leading-[1.5] mb-[24rpx]").Build(),
					S2Button("mwv_btn", "打开音乐上传工作台", "w-full h-[84rpx] rounded-full bg-[#165dff] text-white text-[28rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-80").
						WithAction(&models.BlockAction{Type: "open_webview", Payload: map[string]interface{}{"url_key": "music_web_upload"}}).Build(),
				).Build(),
			},
		},

		// 9. music_token_ledger（Token 明细 · 1:1 复刻 b4_orig_token_ledger 深黑大卡 + 3 规则胶囊 + 消费历史）
		{
			PageID: "music_token_ledger",
			Title:  "Token 明细",
			DataSources: []models.PageDataSource{
				{Key: "ledger", Upstream: "gtt_analytics", Path: "/mini/u/music/credits", Method: "POST", Trigger: "on_load"},
			},
			Blocks: []models.BlockItem{
				// 1. 深黑创作 Token 大卡
				S2View(
					"mtl_hero",
					"flex flex-col bg-[#141416] rounded-[24rpx] px-[28rpx] py-[28rpx] mb-[28rpx] shadow-md",
					S2View("mtl_hero_top", "flex flex-row items-center justify-between",
						S2Text("mtl_hero_k", "创作 Token", "text-[25rpx] font-semibold text-white").Build(),
						S2Text("mtl_hero_sub", "当前可用", "text-[22rpx] text-[#8e8e93]").Build(),
					).Build(),
					S2Text("mtl_hero_val", "{{$data.ledger.balance | default:'0'}}", "text-[64rpx] font-extrabold text-white leading-[1.15] mt-[14rpx] mb-[20rpx]").Build(),
					S2View("mtl_rules_row", "flex flex-row items-center gap-[12rpx] flex-wrap",
						S2Text("mtl_r1", "签到 +{{$data.ledger.rules.check_in | default:'30'}}", "px-[16rpx] py-[8rpx] rounded-[10rpx] bg-[#26262a] text-[#d1d1d6] text-[22rpx]").Build(),
						S2Text("mtl_r2", "歌曲 -{{$data.ledger.rules.song_cost | default:'10'}}", "px-[16rpx] py-[8rpx] rounded-[10rpx] bg-[#26262a] text-[#d1d1d6] text-[22rpx]").Build(),
						S2Text("mtl_r3", "纯音乐 -{{$data.ledger.rules.sound_cost | default:'15'}}", "px-[16rpx] py-[8rpx] rounded-[10rpx] bg-[#26262a] text-[#d1d1d6] text-[22rpx]").Build(),
					).Build(),
				).Build(),
				// 2. 消费历史标题行 + 列表/空态
				S2View("mtl_sec_hdr", "flex flex-row items-center justify-between pb-[18rpx] border-b-[1rpx] border-[#eceef2] mb-[20rpx]",
					S2Text("mtl_sec_t", "消费历史", "text-[30rpx] font-bold text-[#101114]").Build(),
					S2Text("mtl_sec_cnt", "{{$data.ledger.records | count}} 条", "text-[23rpx] text-[#8e8e93]").Build(),
				).Build(),
				S2For("mtl_list", "{{$data.ledger.records}}", "flex flex-col gap-[12rpx]",
					S2View("mtl_row", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[24rpx] py-[20rpx] border-[1rpx] border-[#eceef2]",
						S2View("mtl_row_l", "flex flex-col gap-[4rpx]",
							S2Text("mtl_row_reason", "{{$item.reason | default:'Token 变动'}}", "text-[26rpx] font-semibold text-[#101114]").Build(),
							S2Text("mtl_row_time", "{{$item.created_at | default:'-'}}", "text-[21rpx] text-[#8e8e93]").Build(),
						).Build(),
						S2Text("mtl_row_delta", "{{$item.delta | default:'0'}}", "text-[28rpx] font-bold text-[#101114]").Build(),
					).Build(),
				).WithEmptyNode(
					S2View("mtl_empty", "py-[80rpx] flex items-center justify-center",
						S2Text("mtl_empty_t", "暂无 Token 记录", "text-[26rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
			},
		},

		// 10. music_insights（作品数据 · 1:1 复刻 b4_orig_music_insights 极简空态 + 有作品时的表现洞察）
		{
			PageID: "music_insights",
			Title:  "作品数据",
			DataSources: []models.PageDataSource{
				{Key: "works", Upstream: "gtt_analytics", Path: "/mini/u/music/works/list", Method: "POST", Trigger: "on_load"},
				{Key: "work_detail", Upstream: "gtt_analytics", Path: "/mini/music/work", Method: "GET", Trigger: "on_load", Optional: true, Query: map[string]interface{}{"work_id": "{{$query.work_id}}"}},
			},
			Blocks: []models.BlockItem{
				S2View("mi_empty_box", "py-[120rpx] flex items-center justify-center",
					S2Text("mi_empty_txt", "还没有可查看的作品数据", "text-[26rpx] text-[#8e8e93]").Build(),
				).WithVisibleWhen(map[string]interface{}{
					"or": []interface{}{
						map[string]interface{}{"path": "$data.works.total", "exists": false},
						map[string]interface{}{"path": "$data.works.total", "lte": 0},
					},
				}).Build(),
				S2View(
					"mi_content",
					"flex flex-col w-full",
					gttAppleKickerHeader("mi", "作品数据", "{{$data.work_detail.title | default:'作品表现洞察'}}", "{{$data.work_detail.creator.name | default:'原创音乐作品播放与互动数据概览'}}"),
					gttKPIGrid("mi", [][2]string{
						{"作品总数", "{{$data.works.total | default:'0'}}"},
						{"当前作品播放", "{{$data.work_detail.play_count | format_wan}}"},
					}),
					gttMusicTrackLoop("mi_works", "{{$data.works.works}}", "暂无作品数据"),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.works.total", "gt": 0}).Build(),
			},
		},

		// 11. music_rights（权利材料 · 1:1 复刻 b4_orig_music_rights 极简苹果表单 + 黑色主按钮）
		{
			PageID: "music_rights",
			Title:  "权利材料",
			DataSources: []models.PageDataSource{
				{Key: "rights", Upstream: "gtt_analytics", Path: "/mini/u/music/work/rights", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				S2Text("mr_intro", "提交作品的权利主体和公开使用范围，审核通过后才会进入平台公开音乐库。", "text-[25rpx] text-[#666666] leading-[1.6] mb-[20rpx]").Build(),
				// 白底分组表单卡（权利主体 / 授权范围 / 地域范围 / 使用渠道）
				S2View(
					"mr_form_card",
					"flex flex-col bg-white rounded-[22rpx] px-[24rpx] py-[10rpx] mb-[20rpx] shadow-sm",
					S2View("mr_f1", "flex flex-col py-[18rpx] border-b-[1rpx] border-[#f2f3f5] gap-[8rpx]",
						S2Text("mr_l1", "权利主体", "text-[23rpx] text-[#8e8e93]").Build(),
						S2Input("mr_holder_name", "rights_holder_name", "个人或公司名称", "h-[60rpx] bg-transparent text-[28rpx] text-[#101114]").Build(),
					).Build(),
					S2View("mr_f2", "flex flex-col py-[18rpx] border-b-[1rpx] border-[#f2f3f5] gap-[8rpx]",
						S2Text("mr_l2", "授权范围", "text-[23rpx] text-[#8e8e93]").Build(),
						S2Input("mr_scope", "rights_scope", "例如：公开展示、在线播放、推荐", "h-[60rpx] bg-transparent text-[28rpx] text-[#101114]").Build(),
					).Build(),
					S2View("mr_f3", "flex flex-col py-[18rpx] border-b-[1rpx] border-[#f2f3f5] gap-[8rpx]",
						S2Text("mr_l3", "地域范围", "text-[23rpx] text-[#8e8e93]").Build(),
						S2Input("mr_region", "rights_region", "例如：中国大陆", "h-[60rpx] bg-transparent text-[28rpx] text-[#101114]").Build(),
					).Build(),
					S2View("mr_f4", "flex flex-col py-[18rpx] gap-[8rpx]",
						S2Text("mr_l4", "使用渠道", "text-[23rpx] text-[#8e8e93]").Build(),
						S2Input("mr_channels", "rights_channels", "例如：小程序、网页", "h-[60rpx] bg-transparent text-[28rpx] text-[#101114]").Build(),
					).Build(),
				).Build(),
				// 独立白卡：权利证明材料
				S2View(
					"mr_evidence_card",
					"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[24rpx] py-[28rpx] mb-[24rpx] shadow-sm",
					S2Text("mr_ev_lbl", "权利证明材料", "text-[28rpx] font-bold text-[#101114]").Build(),
					S2Text("mr_ev_btn", "选择文件", "text-[25rpx] text-[#8e8e93]").Build(),
				).WithActiveTW("opacity-75").WithAction(&models.BlockAction{
					Type:    "toast",
					Payload: map[string]interface{}{"text": "请通过电脑上传工作台上传完整权利证明附件"},
				}).Build(),
				// 全宽纯黑圆角提交按钮
				S2Button("mr_submit_btn", "提交并申请公开", "w-full h-[88rpx] rounded-[16rpx] bg-[#141416] text-white text-[28rpx] font-semibold flex items-center justify-center shadow-sm").
					WithActiveTW("opacity-85").
					WithAction(gttPostAction("/mini/u/music/work/rights", map[string]interface{}{
						"work_id":     "{{$query.work_id | default:$state.rights_work_id}}",
						"holder_name": "{{$state.rights_holder_name}}",
						"scope":       "{{$state.rights_scope}}",
						"region":      "{{$state.rights_region}}",
						"channels":    "{{$state.rights_channels}}",
					}, "", false,
						models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "权利材料已提交审核"}},
						*gttQueryAction("/mini/u/music/work/rights", "GET", nil, "rights", true),
					)).Build(),
			},
		},

		// 12-14. game_hub（1:1 复刻 b5_orig_game_hub：音乐游戏/选择一个挑战 + 节拍回声 & 聚心音符两张深黑大视觉卡片）
		{
			PageID: "game_hub",
			Title:  "游戏",
			Blocks: []models.BlockItem{
				S2View(
					"gh_root",
					"flex flex-col w-full pb-[160rpx]",
					gttAppleKickerHeader("gh", "音乐游戏", "选择一个挑战", ""),
					// 卡片 1：节拍回声（节奏记忆 · 聆听、记忆、复现）
					S2View(
						"gh_card_echo",
						"flex flex-col bg-white rounded-[24rpx] mb-[24rpx] shadow-sm border-[1rpx] border-[#eceef2] overflow-hidden",
						S2View(
							"gh_echo_stage",
							"w-full h-[280rpx] bg-[#12131a] p-[20rpx] grid grid-cols-2 gap-[14rpx]",
							S2View("gh_pad_1", "w-full h-full rounded-[16rpx] bg-[#ff5a5f]").Build(),
							S2View("gh_pad_2", "w-full h-full rounded-[16rpx] bg-[#2fb36d]").Build(),
							S2View("gh_pad_3", "w-full h-full rounded-[16rpx] bg-[#f4c542]").Build(),
							S2View("gh_pad_4", "w-full h-full rounded-[16rpx] bg-[#4a7bf7]").Build(),
						).Build(),
						S2View(
							"gh_echo_bottom",
							"flex flex-row items-center justify-between gap-[16rpx] bg-white px-[24rpx] py-[22rpx]",
							S2View(
								"gh_echo_info",
								"flex flex-col flex-1 overflow-hidden",
								S2Text("gh_echo_cat", "节奏记忆", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("gh_echo_title", "节拍回声", "text-[34rpx] font-extrabold text-[#101114] leading-[1.25] mt-[4rpx]").Build(),
								S2Text("gh_echo_sub", "聆听、记忆、复现", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
							).Build(),
							S2View(
								"gh_echo_cta",
								"flex flex-col items-end shrink-0 gap-[4rpx]",
								S2Text("gh_echo_enter", "最佳", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("gh_echo_best", "0", "text-[32rpx] font-extrabold text-[#ff2d55]").Build(),
							).Build(),
						).Build(),
					).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
						Type:    "navigate",
						Payload: map[string]interface{}{"url": "/subgames/beatEcho/index", "page_id": "/subgames/beatEcho/index"},
					}).Build(),
					// 卡片 2：聚心音符（聚心挑战 · 全向汇聚，精准命中）
					S2View(
						"gh_card_orbit",
						"flex flex-col bg-white rounded-[24rpx] mb-[24rpx] shadow-sm border-[1rpx] border-[#eceef2] overflow-hidden",
						S2View(
							"gh_orbit_stage",
							"relative w-full h-[280rpx] bg-[#121318] flex items-center justify-center overflow-hidden",
							S2View(
								"gh_orbit_ring_outer",
								"relative w-[196rpx] h-[196rpx] rounded-full border-[2rpx] border-[rgba(255,255,255,0.28)] flex items-center justify-center",
								S2View("gh_orbit_dot_1", "absolute top-[12rpx] left-[-68rpx] w-[22rpx] h-[22rpx] rounded-full bg-[#38e2b5]").Build(),
								S2View(
									"gh_orbit_ring_mid",
									"w-[100rpx] h-[100rpx] rounded-full border-[5rpx] border-[#ff2d55] flex items-center justify-center",
								).Build(),
							).Build(),
						).Build(),
						S2View(
							"gh_orbit_bottom",
							"flex flex-row items-center justify-between gap-[16rpx] bg-white px-[24rpx] py-[22rpx]",
							S2View(
								"gh_orbit_info",
								"flex flex-col flex-1 overflow-hidden",
								S2Text("gh_orbit_cat", "聚心挑战", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("gh_orbit_title", "聚心音符", "text-[34rpx] font-extrabold text-[#101114] leading-[1.25] mt-[4rpx]").Build(),
								S2Text("gh_orbit_sub", "全向汇聚，精准命中", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
							).Build(),
							S2View(
								"gh_orbit_cta",
								"flex flex-col items-end shrink-0 gap-[4rpx]",
								S2Text("gh_orbit_enter", "最佳", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("gh_orbit_best", "0", "text-[32rpx] font-extrabold text-[#ff2d55]").Build(),
							).Build(),
						).Build(),
					).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
						Type:    "navigate",
						Payload: map[string]interface{}{"url": "/subgames/orbitBeat/index", "page_id": "/subgames/orbitBeat/index"},
					}).Build(),
				).Build(),
				gttBottomNavBlock("gh", "game_hub"),
			},
		},

		// 15. analysis_home（1:1 复刻歌推推数据分析工作台首页）
		{
			PageID:       "analysis_home",
			Title:        "歌推推",
			LayoutConfig: `{"content_padding":{"top":14,"right":20,"bottom":20,"left":20}}`,
			DataSources: []models.PageDataSource{
				{Key: "rankings", Upstream: "gtt_analytics", Path: "/mini_analysis/rank_list", Method: "GET", Trigger: "on_load"},
				{Key: "top_playlists", Upstream: "gtt_analytics", Path: "/mini_analysis/playlist/top_increment", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "custom_ranks", Upstream: "gtt_analytics", Path: "/mini_analysis/u/custom_playlist_ranks", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "shield_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/summary_report", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_artist_shield", Eq: true}},
			},
			Blocks: []models.BlockItem{
				// 1. 蓝紫渐变外胶囊搜索栏（左白胶囊按权限动态裁剪 picker + 中白圆角输入框含清除✕ + 右蓝紫渐变分析按钮）
				S2View(
					"ah_search",
					"bg-[linear-gradient(135deg,#667eea,#764ba2)] rounded-[50rpx] p-[6rpx] flex flex-row items-center gap-[8rpx] mb-[14rpx] shadow-sm",
					S2Picker(
						"ah_search_type",
						"selector",
						"analysis_search_type",
						"h-[64rpx] min-w-[108rpx] px-[18rpx] rounded-[32rpx] bg-white flex flex-row items-center justify-center gap-[6rpx] shrink-0",
						S2Text("ah_search_type_lbl", "{{$state.analysis_search_type | map_label:'song=歌曲,artist=歌手,playlist=歌单,user=用户歌单' | default:'歌曲'}}", "text-[24rpx] font-semibold text-[#667eea] whitespace-nowrap").Build(),
						S2Icon("ah_search_type_caret", "caret-down", "w-[14rpx] h-[14rpx] text-[#667eea]").Build(),
					).WithProps(map[string]interface{}{
						"range_key": "label",
						"value_key": "value",
						"range":     "{{$data.me.search_type_options}}",
					}).Build(),
					S2View(
						"ah_search_input_wrap",
						"flex-1 h-[64rpx] rounded-[32rpx] bg-white px-[20rpx] flex flex-row items-center gap-[8rpx] overflow-hidden",
						S2Input("ah_search_input", "analysis_query", "请输入 ID 或粘贴歌曲链接", "flex-1 h-[64rpx] bg-transparent text-[25rpx] text-[#101114]").Build(),
						S2View(
							"ah_search_clear",
							"w-[36rpx] h-[36rpx] rounded-full bg-[#e5e7eb] flex items-center justify-center shrink-0",
							S2Text("ah_search_clear_x", "✕", "text-[20rpx] text-[#666666] leading-[1]").Build(),
						).WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$state.analysis_query", "exists": true},
								map[string]interface{}{"path": "$state.analysis_query", "neq": ""},
							},
						}).WithActiveTW("opacity-70").WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "analysis_query", "value": ""},
						}).Build(),
					).Build(),
					S2Button("ah_search_btn", "分析", "w-[104rpx] h-[64rpx] rounded-[32rpx] bg-[linear-gradient(135deg,#667eea,#764ba2)] text-white text-[24rpx] font-semibold flex items-center justify-center shrink-0").
						WithActiveTW("opacity-80").
						WithAction(gttPiggyback(&models.BlockAction{
							Type: "navigate",
							Condition: map[string]interface{}{
								"and": []interface{}{
									map[string]interface{}{"path": "$state.analysis_query", "exists": true},
									map[string]interface{}{"path": "$state.analysis_query", "neq": ""},
								},
							},
							Payload: map[string]interface{}{
								"page_id":   "search_result",
								"route_key": "{{$state.analysis_search_type | default:'song'}}",
								"route_map": map[string]interface{}{
									"song":     "search_result",
									"playlist": "playlist_analysis",
									"artist":   "artist_search",
									"user":     "user_search",
								},
								"query": map[string]interface{}{
									"q":           "{{$state.analysis_query}}",
									"query":       "{{$state.analysis_query}}",
									"song_id":     "{{$state.analysis_query}}",
									"playlist_id": "{{$state.analysis_query}}",
									"artist_id":   "{{$state.analysis_query}}",
									"user_id":     "{{$state.analysis_query}}",
									"type":        "{{$state.analysis_search_type | default:'song'}}",
								},
							},
							OnReject: []models.BlockAction{
								{Type: "toast", Payload: map[string]interface{}{"text": "请输入搜索内容"}},
							},
						})).Build(),
				).Build(),
				// 2. 歌手盾蓝紫渐变横幅卡
				S2View(
					"ah_shield_card",
					"flex flex-row items-center justify-between bg-[linear-gradient(135deg,#667eea,#764ba2)] rounded-[16rpx] px-[24rpx] py-[18rpx] mb-[12rpx] shadow-sm",
					S2View(
						"ah_shield_left",
						"flex flex-row items-center gap-[14rpx]",
						S2Icon("ah_shield_ico", "shield", "w-[36rpx] h-[36rpx] text-white shrink-0").Build(),
						S2View(
							"ah_shield_meta",
							"flex flex-col",
							S2Text("ah_shield_t", "歌手盾", "text-[27rpx] font-bold text-white").Build(),
							S2Text("ah_shield_desc", "实时监控保护歌手数据", "text-[21rpx] text-white opacity-85 mt-[2rpx]").Build(),
						).Build(),
					).Build(),
					S2View(
						"ah_shield_right",
						"flex flex-row items-center gap-[10rpx]",
						S2Text("ah_shield_val", "{{$data.shield_status.status | map_label:'abnormal=异常,normal=正常'}}", "px-[16rpx] py-[6rpx] rounded-full bg-[rgba(7,193,96,0.28)] text-white text-[22rpx] font-semibold").
							WithCondTW(&models.ConditionRule{Path: "$data.shield_status.status", Eq: "abnormal"}, "bg-[#ff3b30]").Build(),
						S2Text("ah_shield_arr", "›", "text-[30rpx] text-white").Build(),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_shield", "eq": true}).WithActiveTW("opacity-80").WithAction(gttNavAction("artist_shield", nil)).Build(),
				// 3. 22rpx 居中单行更新提示
				S2Text("ah_update_tips", "数据{{$data.rankings.update_time | default:'每日10点'}}更新，数据来源于系统预测，仅供参考", "text-[22rpx] text-[#999999] text-center leading-[1.25] whitespace-nowrap truncate mb-[12rpx]").Build(),
				// 4. 单行横排白条三栏快捷入口（我的收藏 / 溯源报告 / 我的数据服务）
				S2View(
					"ah_quick_access",
					"h-[72rpx] bg-white rounded-[14rpx] px-[10rpx] flex flex-row items-center border-[1rpx] border-[#eceff5] mb-[12rpx]",
					S2View(
						"ah_qa_fav",
						"flex-1 flex flex-row items-center justify-center gap-[8rpx]",
						S2Icon("ah_qa_fav_ico", "heart", "w-[28rpx] h-[28rpx] text-[#666666]").Build(),
						S2Text("ah_qa_fav_lbl", "我的收藏", "text-[23rpx] font-medium text-[#101114] whitespace-nowrap").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("my_favorites", nil)).Build(),
					S2View("ah_qa_div1", "w-[1rpx] h-[30rpx] bg-[#e6ebf2] shrink-0").Build(),
					S2View(
						"ah_qa_trace",
						"flex-1 flex flex-row items-center justify-center gap-[8rpx]",
						S2Icon("ah_qa_trace_ico", "chart", "w-[28rpx] h-[28rpx] text-[#667eea]").Build(),
						S2Text("ah_qa_trace_lbl", "溯源报告", "text-[23rpx] font-medium text-[#101114] whitespace-nowrap").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("song_trace", nil)).Build(),
					S2View("ah_qa_div2", "w-[1rpx] h-[30rpx] bg-[#e6ebf2] shrink-0").Build(),
					S2View(
						"ah_qa_profile",
						"flex-1 flex flex-row items-center justify-center gap-[8rpx]",
						S2Icon("ah_qa_profile_ico", "user", "w-[28rpx] h-[28rpx] text-[#8e8e93]").Build(),
						S2Text("ah_qa_profile_lbl", "我的数据服务", "text-[23rpx] font-medium text-[#101114] whitespace-nowrap").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("analysis_profile", nil)).Build(),
				).Build(),
				// 5. 左侧绝对定位日期 picker + 整屏绝对居中「排行榜 / 歌单 / 定制榜」三 Tab
				S2View(
					"ah_main_tabs",
					"relative flex flex-row items-center justify-center min-h-[56rpx] mb-[12rpx]",
					S2Picker(
						"ah_rank_date",
						"date",
						"selected_date",
						"absolute left-[0] top-[50%] -translate-y-1/2 flex flex-row items-center gap-[4rpx] z-[2]",
						S2Text("ah_rank_date_txt", "{{$state.selected_date | default:$data.rankings.date}}", "text-[23rpx] text-[#333333]").Build(),
					).WithProps(map[string]interface{}{
						"end": "{{$data.rankings.max_date}}",
					}).WithVisibleWhen(rankTabVisible).WithAction(
						gttQueryAction("/mini_analysis/rank_list", "GET", map[string]interface{}{"date": "{{$state.selected_date}}"}, "rankings", true,
							models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "rank_show_all", "value": false}},
						),
					).Build(),
					S2View(
						"ah_main_tab_group",
						"flex flex-row items-center justify-center gap-[8rpx]",
						// Tab 1: 排行榜（首屏默认选中绿字绿底线，切到歌单/定制榜时恢复灰字透明底线）
						S2View(
							"ah_tab_rankings",
							"px-[16rpx] py-[8rpx] border-b-[4rpx] border-b-[#07c160]",
							S2Text("ah_tab_rankings_txt", "排行榜", "text-[27rpx] text-[#07c160] font-bold").
								WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "playlists"}, "text-[#666666] font-medium").
								WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "custom_ranks"}, "text-[#666666] font-medium").Build(),
						).WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "playlists"}, "border-b-transparent").
							WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "custom_ranks"}, "border-b-transparent").
							WithAction(&models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "active_tab", "value": "rankings"}}).Build(),
						// Tab 2: 歌单
						S2View(
							"ah_tab_playlists",
							"px-[16rpx] py-[8rpx] border-b-[4rpx] border-b-transparent",
							S2Text("ah_tab_playlists_txt", "歌单", "text-[27rpx] text-[#666666] font-medium").
								WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "playlists"}, "text-[#07c160] font-bold").Build(),
						).WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "playlists"}, "border-b-[#07c160]").
							WithAction(&models.BlockAction{
								Type:    "set_state",
								Payload: map[string]interface{}{"key": "active_tab", "value": "playlists"},
								OnSuccess: []models.BlockAction{
									{Type: "set_state", Payload: map[string]interface{}{"key": "playlist_rank_type", "value": "unofficial"}},
								},
							}).Build(),
						// Tab 3: 定制榜（仅当存在定制榜权限时显示，切换时自动加载首榜数据）
						S2View(
							"ah_tab_custom",
							"px-[16rpx] py-[8rpx] border-b-[4rpx] border-b-transparent",
							S2Text("ah_tab_custom_txt", "定制榜", "text-[27rpx] text-[#666666] font-medium").
								WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "custom_ranks"}, "text-[#07c160] font-bold").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.custom_ranks.ranks", "length_gt": 0}).
							WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "custom_ranks"}, "border-b-[#07c160]").
							WithAction(&models.BlockAction{
								Type:    "set_state",
								Payload: map[string]interface{}{"key": "active_tab", "value": "custom_ranks"},
								OnSuccess: []models.BlockAction{
									*gttQueryAction(
										"/mini_analysis/u/custom_playlist_ranks/data", "GET",
										map[string]interface{}{
											"rank_id": "{{$state.active_custom_rank_id | default:$data.custom_ranks.ranks.0.rank_id}}",
											"page":    1,
										},
										"custom_rank_data", true,
									),
								},
							}).Build(),
					).Build(),
				).Build(),
				// 6A. 排行榜内容区：动态横向子 Tab 绿胶囊 + 默认前20条/显示全部折叠卡 + VIP 流量分布柱状图 + 非 VIP 锁提示
				S2View(
					"ah_sub_tabs",
					"w-full mb-[14rpx]",
					S2Scroll(
						"ah_sub_scroll",
						"x",
						"w-full",
						S2For(
							"ah_sub_for",
							"{{$data.rankings.ranking_tabs}}",
							"flex flex-row items-center",
							S2View(
								"ah_sub_pill",
								"px-[24rpx] py-[10rpx] rounded-full bg-white border-[1rpx] border-[#e5e7eb] mr-[12rpx] shrink-0",
								S2Text("ah_sub_pill_lbl", "{{$item.name}}", "text-[24rpx] font-medium text-[#4b5563] whitespace-nowrap").
									WithCondTW(&models.ConditionRule{And: []models.ConditionRule{
										{Path: "$state.active_ranking_tab", Exists: &boolFalse},
										{Path: "$item.value", Eq: "飙升榜"},
									}}, "text-white font-bold").
									WithCondTW(&models.ConditionRule{Path: "$state.active_ranking_tab", Eq: "$item.value"}, "text-white font-bold").Build(),
							).WithCondTW(&models.ConditionRule{And: []models.ConditionRule{
								{Path: "$state.active_ranking_tab", Exists: &boolFalse},
								{Path: "$item.value", Eq: "飙升榜"},
							}}, "bg-[#07c160] border-[#07c160]").
								WithCondTW(&models.ConditionRule{Path: "$state.active_ranking_tab", Eq: "$item.value"}, "bg-[#07c160] border-[#07c160]").
								WithAction(&models.BlockAction{
									Type:    "set_state",
									Payload: map[string]interface{}{"key": "active_ranking_tab", "value": "$item.value"},
									OnSuccess: []models.BlockAction{
										{Type: "set_state", Payload: map[string]interface{}{"key": "rank_show_all", "value": false}},
									},
								}).Build(),
						).Build(),
					).Build(),
				).WithVisibleWhen(rankTabVisible).Build(),
				// 排行榜卡片（默认展示前 20 条，点击「显示全部 ▼」展开全部并变为「收起 ▲」）
				S2View(
					"ah_song_rank_list",
					"flex flex-col bg-white rounded-[16rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
					S2View(
						"ah_song_hdr",
						"flex flex-row items-center px-[20rpx] py-[16rpx] bg-white",
						S2Text("ah_song_hdr_t", "{{$data.rankings.play_count_header | default:'预估昨日播放量'}}", "text-[23rpx] font-normal text-[#8e8e93]").Build(),
					).Build(),
					// 折叠态：前 20 条
					S2View(
						"ah_song_top20_box",
						"flex flex-col w-full",
						S2For(
							"ah_song_top20_for",
							"{{$data.rankings.top20_rankings | pick_key:$state.active_ranking_tab | default:$data.rankings.default_top20 | default:$data.rankings.default_items}}",
							"flex flex-col w-full",
							S2View(
								"ah_song_row20",
								"flex flex-row items-center justify-between py-[16rpx] px-[20rpx] border-t-[1rpx] border-[#f2f3f5]",
								S2View(
									"ah_song_row20_l",
									"flex flex-row items-center gap-[16rpx] flex-1 overflow-hidden",
									S2Text("ah_song_row20_idx", "{{$item.rank | default:$rank}}", "w-[44rpx] text-[26rpx] font-bold text-[#ff9f0a] text-center shrink-0").
										WithCondTW(&models.ConditionRule{Path: "$item.rank", Gt: 3}, "text-[#8e8e93]").Build(),
									S2View(
										"ah_song_row20_meta",
										"flex flex-col flex-1 overflow-hidden",
										S2Text("ah_song_row20_name", "{{$item.song_name | default:$item.title}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
										S2Text("ah_song_row20_artist", "{{$item.artist_formats | default:$item.artists | default:$item.artist | default:'未知歌手'}}", "text-[21rpx] text-[#8e8e93] truncate mt-[2rpx]").Build(),
									).Build(),
								).Build(),
								S2Text("ah_song_row20_val", "{{$item.total_format | default:$item.yesterday_play_count | default:$item.yesterday_play}}", "text-[26rpx] font-bold text-[#f5222d] shrink-0 ml-[12rpx]").Build(),
							).WithActiveTW("opacity-80").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
						).WithEmptyNode(
							S2View("ah_song_empty20", "py-[40rpx] flex items-center justify-center",
								S2Text("ah_song_empty20_t", "暂无榜单数据", "text-[24rpx] text-[#8e8e93]").Build(),
							).Build(),
						).Build(),
						S2View(
							"ah_show_all_btn",
							"py-[22rpx] flex items-center justify-center border-t-[1rpx] border-[#f2f3f5]",
							S2Text("ah_show_all_lbl", "显示全部 ▼", "text-[25rpx] font-medium text-[#07c160]").Build(),
						).WithActiveTW("opacity-70").WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "rank_show_all", "value": true},
						}).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.rank_show_all", "neq": true}).Build(),
					// 展开态：完整列表
					S2View(
						"ah_song_all_box",
						"flex flex-col w-full",
						S2For(
							"ah_song_all_for",
							"{{$data.rankings.rankings | pick_key:$state.active_ranking_tab | default:$data.rankings.default_items}}",
							"flex flex-col w-full",
							S2View(
								"ah_song_rowall",
								"flex flex-row items-center justify-between py-[16rpx] px-[20rpx] border-t-[1rpx] border-[#f2f3f5]",
								S2View(
									"ah_song_rowall_l",
									"flex flex-row items-center gap-[16rpx] flex-1 overflow-hidden",
									S2Text("ah_song_rowall_idx", "{{$item.rank | default:$rank}}", "w-[44rpx] text-[26rpx] font-bold text-[#ff9f0a] text-center shrink-0").
										WithCondTW(&models.ConditionRule{Path: "$item.rank", Gt: 3}, "text-[#8e8e93]").Build(),
									S2View(
										"ah_song_rowall_meta",
										"flex flex-col flex-1 overflow-hidden",
										S2Text("ah_song_rowall_name", "{{$item.song_name | default:$item.title}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
										S2Text("ah_song_rowall_artist", "{{$item.artist_formats | default:$item.artists | default:$item.artist | default:'未知歌手'}}", "text-[21rpx] text-[#8e8e93] truncate mt-[2rpx]").Build(),
									).Build(),
								).Build(),
								S2Text("ah_song_rowall_val", "{{$item.total_format | default:$item.yesterday_play_count | default:$item.yesterday_play}}", "text-[26rpx] font-bold text-[#f5222d] shrink-0 ml-[12rpx]").Build(),
							).WithActiveTW("opacity-80").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
						).Build(),
						S2View(
							"ah_collapse_btn",
							"py-[22rpx] flex items-center justify-center border-t-[1rpx] border-[#f2f3f5]",
							S2Text("ah_collapse_lbl", "收起 ▲", "text-[25rpx] font-medium text-[#07c160]").Build(),
						).WithActiveTW("opacity-70").WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "rank_show_all", "value": false},
						}).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.rank_show_all", "eq": true}).Build(),
				).WithVisibleWhen(rankTabVisible).Build(),
				S2View(
					"ah_traffic_paywall",
					"flex flex-col w-full mb-[16rpx]",
					// 老 VIP 解锁柱状图（1:1 对齐原版居中标题、无冗余图例、整洁 Y 轴刻度与“主动”标签）
					S2View(
						"ah_traffic_chart_box",
						"bg-white rounded-[16rpx] p-[22rpx] shadow-sm border-[1rpx] border-[#eceef2]",
						S2Chart("ah_traffic_chart", "bar", "w-full").WithProps(map[string]interface{}{
							"title":       "“{{$state.active_ranking_tab | default:$data.rankings.default_board | default:'飙升榜'}}”流量分布",
							"show_legend": false,
							"height":      210,
							"x_axis":      "{{$data.rankings.traffic_x_axis_by_board | pick_key:$state.active_ranking_tab | default:$data.rankings.default_traffic_x_axis | default:$data.rankings.traffic_x_axis}}",
							"series":      "{{$data.rankings.traffic_series_by_board | pick_key:$state.active_ranking_tab | default:$data.rankings.default_traffic_series}}",
						}).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
					// 非 VIP 锁提示
					S2View(
						"ah_traffic_lock",
						"flex flex-col items-center justify-center bg-white rounded-[22rpx] p-[32rpx] border-[1rpx] border-[#eceef2] shadow-sm",
						S2Text("ah_traffic_lock_ico", "🔒", "text-[44rpx] mb-[10rpx]").Build(),
						S2Text("ah_traffic_lock_t", "流量分布图表仅VIP可见", "text-[26rpx] font-semibold text-[#101114] mb-[14rpx]").Build(),
						S2Button("ah_traffic_lock_btn", "申请开通VIP", "px-[36rpx] h-[64rpx] rounded-full bg-[#07c160] text-white text-[24rpx] font-semibold flex items-center justify-center").
							WithAction(gttOpenVIPModalAction()).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
				).WithVisibleWhen(rankTabVisible).Build(),
				// 6B. 歌单内容区：1:1 对齐原版 50%/50% 等宽双分段切换条（纯本地切换不重发请求）+ 互斥达人/非达人列表
				S2View(
					"ah_playlist_section",
					"flex flex-col w-full",
					S2View(
						"ah_pl_seg_card",
						"bg-white rounded-[16rpx] p-[12rpx] mb-[14rpx] shadow-sm flex flex-row items-center gap-[12rpx]",
						S2View(
							"ah_pl_seg_unofficial",
							"flex-1 h-[72rpx] rounded-[12rpx] bg-[#07c160] flex items-center justify-center",
							S2Text("ah_pl_seg_u_lbl", "达人 {{$data.top_playlists.unofficial_count | default:'0'}}", "text-[26rpx] font-semibold text-white").
								WithCondTW(&models.ConditionRule{Path: "$state.playlist_rank_type", Eq: "official"}, "text-[#666666] font-medium").Build(),
						).WithCondTW(&models.ConditionRule{Path: "$state.playlist_rank_type", Eq: "official"}, "bg-[#f2f3f5]").
							WithAction(&models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "playlist_rank_type", "value": "unofficial"}}).Build(),
						S2View(
							"ah_pl_seg_official",
							"flex-1 h-[72rpx] rounded-[12rpx] bg-[#f2f3f5] flex items-center justify-center",
							S2Text("ah_pl_seg_o_lbl", "非达人 {{$data.top_playlists.official_count | default:'0'}}", "text-[26rpx] font-medium text-[#666666]").
								WithCondTW(&models.ConditionRule{Path: "$state.playlist_rank_type", Eq: "official"}, "text-white font-semibold").Build(),
						).WithCondTW(&models.ConditionRule{Path: "$state.playlist_rank_type", Eq: "official"}, "bg-[#07c160]").
							WithAction(&models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "playlist_rank_type", "value": "official"}}).Build(),
					).Build(),
					// 达人歌单列表
					S2View(
						"ah_pl_unofficial_card",
						"flex flex-col bg-white rounded-[18rpx] px-[24rpx] py-[18rpx] mb-[16rpx] shadow-sm",
						S2Text("ah_pl_u_hdr", "昨日播放量增量", "text-[23rpx] text-[#8e8e93] mb-[14rpx]").Build(),
						S2For(
							"ah_pl_u_for",
							"{{$data.top_playlists.unofficial_playlists}}",
							"flex flex-col w-full",
							S2View(
								"ah_pl_u_row",
								"flex flex-row items-center gap-[18rpx] py-[18rpx] border-b-[1rpx] border-[#f2f3f5]",
								S2Image("ah_pl_u_cov", "{{$item.cover_img_url | default:$item.avatar}}", "w-[104rpx] h-[104rpx] rounded-[14rpx] bg-[#eef1f6] shrink-0 overflow-hidden").
									WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
								S2View(
									"ah_pl_u_meta",
									"flex flex-col flex-1 overflow-hidden gap-[6rpx]",
									S2Text("ah_pl_u_name", "{{$item.name}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
									S2Text("ah_pl_u_creator", "{{$item.createUserName}}", "text-[22rpx] text-[#8e8e93] truncate").Build(),
									S2View(
										"ah_pl_u_tag_wrap",
										"flex flex-row items-center",
										S2Text("ah_pl_u_tags", "{{$item.tagsText}}", "px-[12rpx] py-[3rpx] rounded-[6rpx] bg-[#edf4ff] text-[#1677ff] text-[20rpx] truncate").Build(),
									).WithVisibleWhen(map[string]interface{}{"path": "$item.tagsText", "neq": ""}).Build(),
								).Build(),
								S2Text("ah_pl_u_val", "{{$item.metricFormatted}}", "text-[28rpx] font-bold text-[#ff3b30] shrink-0").Build(),
							).WithActiveTW("bg-[#f5f5f7]").WithAction(gttNavAction("playlist_analysis", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build(),
						).WithEmptyNode(
							S2View("ah_pl_u_empty", "py-[44rpx] flex items-center justify-center",
								S2Text("ah_pl_u_empty_t", "当前分类暂无歌单数据", "text-[24rpx] text-[#8e8e93]").Build(),
							).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.playlist_rank_type", "neq": "official"}).Build(),
					// 非达人歌单列表
					S2View(
						"ah_pl_official_card",
						"flex flex-col bg-white rounded-[18rpx] px-[24rpx] py-[18rpx] mb-[16rpx] shadow-sm",
						S2Text("ah_pl_o_hdr", "昨日播放量增量", "text-[23rpx] text-[#8e8e93] mb-[14rpx]").Build(),
						S2For(
							"ah_pl_o_for",
							"{{$data.top_playlists.official_playlists}}",
							"flex flex-col w-full",
							S2View(
								"ah_pl_o_row",
								"flex flex-row items-center gap-[18rpx] py-[18rpx] border-b-[1rpx] border-[#f2f3f5]",
								S2Image("ah_pl_o_cov", "{{$item.cover_img_url | default:$item.avatar}}", "w-[104rpx] h-[104rpx] rounded-[14rpx] bg-[#eef1f6] shrink-0 overflow-hidden").
									WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
								S2View(
									"ah_pl_o_meta",
									"flex flex-col flex-1 overflow-hidden gap-[6rpx]",
									S2Text("ah_pl_o_name", "{{$item.name}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
									S2Text("ah_pl_o_creator", "{{$item.createUserName}}", "text-[22rpx] text-[#8e8e93] truncate").Build(),
									S2View(
										"ah_pl_o_tag_wrap",
										"flex flex-row items-center",
										S2Text("ah_pl_o_tags", "{{$item.tagsText}}", "px-[12rpx] py-[3rpx] rounded-[6rpx] bg-[#edf4ff] text-[#1677ff] text-[20rpx] truncate").Build(),
									).WithVisibleWhen(map[string]interface{}{"path": "$item.tagsText", "neq": ""}).Build(),
								).Build(),
								S2Text("ah_pl_o_val", "{{$item.metricFormatted}}", "text-[28rpx] font-bold text-[#ff3b30] shrink-0").Build(),
							).WithActiveTW("bg-[#f5f5f7]").WithAction(gttNavAction("playlist_analysis", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build(),
						).WithEmptyNode(
							S2View("ah_pl_o_empty", "py-[44rpx] flex items-center justify-center",
								S2Text("ah_pl_o_empty_t", "当前分类暂无歌单数据", "text-[24rpx] text-[#8e8e93]").Build(),
							).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.playlist_rank_type", "eq": "official"}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.active_tab", "eq": "playlists"}).Build(),
				// 6C. 定制榜内容区：多定制榜横向子 Tab + 3 行元信息白卡（含静态/可切日期与有效期）+ 列表 + 加载更多/已展示全部
				S2View(
					"ah_custom_section",
					"flex flex-col w-full",
					S2Scroll(
						"ah_custom_rank_tabs",
						"x",
						"w-full mb-[14rpx]",
						S2For(
							"ah_custom_tabs_for",
							"{{$data.custom_ranks.ranks}}",
							"flex flex-row items-center",
							S2View(
								"ah_custom_tab_pill",
								"px-[24rpx] py-[10rpx] rounded-full bg-white border-[1rpx] border-[#e5e7eb] mr-[12rpx] shrink-0",
								S2Text("ah_custom_tab_lbl", "{{$item.name}}", "text-[24rpx] font-medium text-[#4b5563]").
									WithCondTW(customRankDefaultFirst, "text-white font-bold").
									WithCondTW(&models.ConditionRule{Path: "$state.active_custom_rank_id", Eq: "$item.rank_id"}, "text-white font-bold").Build(),
							).WithCondTW(customRankDefaultFirst, "bg-[#07c160] border-[#07c160]").
								WithCondTW(&models.ConditionRule{Path: "$state.active_custom_rank_id", Eq: "$item.rank_id"}, "bg-[#07c160] border-[#07c160]").
								WithAction(&models.BlockAction{
									Type:    "set_state",
									Payload: map[string]interface{}{"key": "active_custom_rank_id", "value": "$item.rank_id"},
									OnSuccess: []models.BlockAction{
										*gttQueryAction(
											"/mini_analysis/u/custom_playlist_ranks/data", "GET",
											map[string]interface{}{
												"rank_id": "$item.rank_id",
												"date":    "{{$state.custom_rank_date}}",
												"page":    1,
											},
											"custom_rank_data", true,
										),
									},
								}).Build(),
						).Build(),
					).Build(),
					S2View(
						"ah_custom_meta_row",
						"flex flex-col bg-white rounded-[16rpx] px-[20rpx] py-[16rpx] mb-[12rpx] border-[1rpx] border-[#eceef2] shadow-sm",
						// 第 1 行：榜单名 + 日期 picker 或静态数据日期
						S2View(
							"ah_custom_meta_top",
							"flex flex-row items-center justify-between gap-[12rpx]",
							S2Text("ah_custom_meta_t", "{{$data.custom_rank_data.rank_name | default:$data.custom_ranks.ranks.0.name | default:'定制歌单榜'}}", "text-[28rpx] font-bold text-[#101114] truncate flex-1").Build(),
							S2Picker(
								"ah_custom_rank_date",
								"date",
								"custom_rank_date",
								"flex flex-row items-center gap-[4rpx] pl-[12rpx] shrink-0",
								S2Text("ah_custom_date_txt", "{{$state.custom_rank_date | default:$data.custom_rank_data.date}}", "text-[23rpx] text-[#333333]").Build(),
								S2Icon("ah_custom_date_caret", "caret-down", "w-[12rpx] h-[12rpx] text-[#666666]").Build(),
							).WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.allow_date_switch", "eq": true}).WithAction(
								gttQueryAction(
									"/mini_analysis/u/custom_playlist_ranks/data", "GET",
									map[string]interface{}{
										"rank_id": "{{$state.active_custom_rank_id | default:$data.custom_ranks.ranks.0.rank_id}}",
										"date":    "{{$state.custom_rank_date}}",
										"page":    1,
									},
									"custom_rank_data", true,
								),
							).Build(),
							S2Text("ah_custom_static_date", "数据日期：{{$data.custom_rank_data.date | default:$data.custom_ranks.latest_date}}", "text-[22rpx] text-[#8e8e93] shrink-0").
								WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.allow_date_switch", "neq": true}).Build(),
						).Build(),
						// 第 2 行：条件摘要
						S2Text("ah_custom_meta_s", "{{$data.custom_rank_data.description | default:$data.custom_ranks.ranks.0.safe_summary | default:'按自定义条件实时追踪歌单增量'}}", "text-[22rpx] text-[#666666] leading-[1.4] mt-[8rpx]").Build(),
						// 第 3 行：左侧歌单总数与当前排名区间 + 右侧权限有效期标签
						S2View(
							"ah_custom_meta_sub",
							"flex flex-row items-center justify-between gap-[12rpx] mt-[10rpx] pt-[10rpx] border-t-[1rpx] border-[#f2f3f5]",
							S2Text("ah_custom_meta_count", "共 {{$data.custom_rank_data.total | default:'0'}} 个歌单 · 已加载 {{$data.custom_rank_data.loaded_count | default:'0'}} 条", "text-[21rpx] text-[#8e8e93] truncate flex-1").Build(),
							S2Text("ah_custom_meta_expire", "有效期至 {{$data.custom_rank_data.expire_time | default:$data.custom_ranks.ranks.0.expire_time | default:'-'}}", "px-[14rpx] py-[4rpx] rounded-full bg-[#e8f8ef] text-[#07c160] text-[20rpx] font-semibold shrink-0").Build(),
						).Build(),
					).Build(),
					gttCustomRankPlaylistCard(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.active_tab", "eq": "custom_ranks"}).Build(),
				// 非 VIP 锁提示与专属客服弹窗入口
				gttVIPServiceModal("ah", "申请开通VIP"),
			},
		},

		// 16. analysis_profile（数据服务 · 1:1 复刻原版蓝紫渐变头 + 7项纵向服务状态卡 + VIP会员卡 + 我的权限 + 定制榜/溯源/导出）
		{
			PageID:       "analysis_profile",
			Title:        "数据服务",
			LayoutConfig: `{"content_padding":{"top":16,"right":20,"bottom":28,"left":20}}`,
			DataSources: []models.PageDataSource{
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load"},
				{Key: "custom_ranks", Upstream: "gtt_analytics", Path: "/mini_analysis/u/custom_playlist_ranks", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"include_all": "1"}, Optional: true},
				{Key: "trace_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/song_trace_report/status", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "export_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist_export/status", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 原版蓝紫渐变用户信息横幅卡
				S2View(
					"ap_hdr",
					"flex flex-row items-center gap-[24rpx] bg-[linear-gradient(135deg,#667eea,#764ba2)] rounded-[22rpx] px-[32rpx] py-[36rpx] mb-[20rpx] shadow-sm",
					S2Image("ap_avatar", "{{$data.me.avatar_url}}", "w-[116rpx] h-[116rpx] rounded-full border-[4rpx] border-[rgba(255,255,255,0.45)] bg-[rgba(255,255,255,0.16)] shrink-0").
						WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$data.me.avatar_url", "exists": true},
								map[string]interface{}{"path": "$data.me.avatar_url", "neq": ""},
							},
						}).Build(),
					S2View(
						"ap_avatar_fallback",
						"w-[116rpx] h-[116rpx] rounded-full border-[4rpx] border-[rgba(255,255,255,0.45)] bg-[rgba(255,255,255,0.18)] flex items-center justify-center shrink-0",
						S2Icon("ap_avatar_ico", "user", "w-[56rpx] h-[56rpx] text-white opacity-90").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.avatar_url", "eq": ""}).Build(),
					S2Text("ap_name", "{{$data.me.display_name | default:$data.me.nickname | default:'听歌用户'}}", "text-[34rpx] font-bold text-white truncate flex-1").Build(),
				).Build(),
				// 2. 服务状态大白卡（左上标题 + 右上专属客服› + 7项纵向功能行）
				S2View(
					"ap_svc_card",
					"flex flex-col bg-white rounded-[22rpx] p-[28rpx] mb-[20rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2View(
						"ap_svc_card_hdr",
						"flex flex-row items-center justify-between mb-[20rpx]",
						S2Text("ap_svc_card_t", "服务状态", "text-[30rpx] font-bold text-[#101114]").Build(),
						S2View(
							"ap_svc_kf_link",
							"flex flex-row items-center gap-[4rpx]",
							S2Text("ap_svc_kf_txt", "专属客服 ›", "text-[25rpx] font-medium text-[#1677ff]").Build(),
						).WithActiveTW("opacity-75").WithAction(gttOpenVIPModalAction()).Build(),
					).Build(),
					// 第1项：VIP
					S2View(
						"ap_svc_vip",
						"flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] px-[22rpx] py-[20rpx] mb-[14rpx] border-[1rpx] border-[#f0f2f5]",
						S2View("ap_svc_vip_m", "flex flex-col flex-1 overflow-hidden pr-[12rpx]",
							S2View("ap_svc_vip_top", "flex flex-row items-center gap-[10rpx]",
								S2Text("ap_svc_vip_k", "VIP", "text-[27rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_svc_vip_s", "{{$data.me.is_vip | map_label:'true=已开通,false=未开通' | default:'未开通'}}", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithCondTW(&models.ConditionRule{Path: "$data.me.is_vip", Eq: true}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_svc_vip_d", "歌曲高级分析、歌单高级分析与收藏日报", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
						).Build(),
						S2Text("ap_svc_vip_act", "{{$data.me.is_vip | map_label:'true=联系客服,false=申请开通' | default:'申请开通'}} ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					// 第2项：歌手盾
					S2View(
						"ap_svc_shield",
						"flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] px-[22rpx] py-[20rpx] mb-[14rpx] border-[1rpx] border-[#f0f2f5]",
						S2View("ap_svc_shield_m", "flex flex-col flex-1 overflow-hidden pr-[12rpx]",
							S2View("ap_svc_shield_top", "flex flex-row items-center gap-[10rpx]",
								S2Text("ap_svc_shield_k", "歌手盾", "text-[27rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_svc_shield_s", "{{$data.me.has_artist_shield | map_label:'true=已开通,false=未开通' | default:'未开通'}}", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithCondTW(&models.ConditionRule{Path: "$data.me.has_artist_shield", Eq: true}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_svc_shield_d", "重点歌手数据监控", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
						).Build(),
						S2Text("ap_svc_shield_act", "{{$data.me.has_artist_shield | map_label:'true=联系客服配置,false=申请开通' | default:'申请开通'}} ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					// 第3项：歌手数据分析
					S2View(
						"ap_svc_artist",
						"flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] px-[22rpx] py-[20rpx] mb-[14rpx] border-[1rpx] border-[#f0f2f5]",
						S2View("ap_svc_artist_m", "flex flex-col flex-1 overflow-hidden pr-[12rpx]",
							S2View("ap_svc_artist_top", "flex flex-row items-center gap-[10rpx]",
								S2Text("ap_svc_artist_k", "歌手数据分析", "text-[27rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_svc_artist_s", "{{$data.me.has_artist_permission | map_label:'true=已开通,false=未开通' | default:'未开通'}}", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithCondTW(&models.ConditionRule{Path: "$data.me.has_artist_permission", Eq: true}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_svc_artist_d", "查看歌手周期数据", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
						).Build(),
						S2Text("ap_svc_artist_act", "{{$data.me.has_artist_permission | map_label:'true=联系客服,false=申请开通' | default:'申请开通'}} ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					// 第4项：用户歌单分析
					S2View(
						"ap_svc_user_pl",
						"flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] px-[22rpx] py-[20rpx] mb-[14rpx] border-[1rpx] border-[#f0f2f5]",
						S2View("ap_svc_user_pl_m", "flex flex-col flex-1 overflow-hidden pr-[12rpx]",
							S2View("ap_svc_user_pl_top", "flex flex-row items-center gap-[10rpx]",
								S2Text("ap_svc_user_pl_k", "用户歌单分析", "text-[27rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_svc_user_pl_s", "{{$data.me.has_user_playlist_permission | map_label:'true=已开通,false=未开通' | default:'未开通'}}", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithCondTW(&models.ConditionRule{Path: "$data.me.has_user_playlist_permission", Eq: true}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_svc_user_pl_d", "查看用户歌单增量表现", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
						).Build(),
						S2Text("ap_svc_user_pl_act", "{{$data.me.has_user_playlist_permission | map_label:'true=联系客服,false=申请开通' | default:'申请开通'}} ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					// 第5项：定制歌单榜
					S2View(
						"ap_svc_custom",
						"flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] px-[22rpx] py-[20rpx] mb-[14rpx] border-[1rpx] border-[#f0f2f5]",
						S2View("ap_svc_custom_m", "flex flex-col flex-1 overflow-hidden pr-[12rpx]",
							S2View("ap_svc_custom_top", "flex flex-row items-center gap-[10rpx]",
								S2Text("ap_svc_custom_k", "定制歌单榜", "text-[27rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_svc_custom_s_on", "已开通 {{$data.custom_ranks.active_count}} 个", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#e8f8ef] text-[#07c160] text-[20rpx] font-medium").
									WithVisibleWhen(map[string]interface{}{"path": "$data.custom_ranks.active_count", "gt": 0}).Build(),
								S2Text("ap_svc_custom_s_off", "未开通", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithVisibleWhen(map[string]interface{}{"path": "$data.custom_ranks.active_count", "lte": 0}).Build(),
							).Build(),
							S2Text("ap_svc_custom_d", "按条件定制专属歌单排行榜", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
						).Build(),
						S2Text("ap_svc_custom_act_on", "联系客服配置 ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").
							WithVisibleWhen(map[string]interface{}{"path": "$data.custom_ranks.active_count", "gt": 0}).Build(),
						S2Text("ap_svc_custom_act_off", "申请开通 ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").
							WithVisibleWhen(map[string]interface{}{"path": "$data.custom_ranks.active_count", "lte": 0}).Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					// 第6项：溯源报告
					S2View(
						"ap_svc_trace",
						"flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] px-[22rpx] py-[20rpx] mb-[14rpx] border-[1rpx] border-[#f0f2f5]",
						S2View("ap_svc_trace_m", "flex flex-col flex-1 overflow-hidden pr-[12rpx]",
							S2View("ap_svc_trace_top", "flex flex-row items-center gap-[10rpx]",
								S2Text("ap_svc_trace_k", "溯源报告", "text-[27rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_svc_trace_s", "剩余 {{$data.trace_status.available_report_count | default:'0'}} 次", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithCondTW(&models.ConditionRule{Path: "$data.trace_status.available_report_count", Gt: 0}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_svc_trace_d", "按日期生成歌曲来源报告", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
						).Build(),
						S2Text("ap_svc_trace_act", "申请增加次数 ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					// 第7项：歌单数据导出
					S2View(
						"ap_svc_export",
						"flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] px-[22rpx] py-[20rpx] border-[1rpx] border-[#f0f2f5]",
						S2View("ap_svc_export_m", "flex flex-col flex-1 overflow-hidden pr-[12rpx]",
							S2View("ap_svc_export_top", "flex flex-row items-center gap-[10rpx]",
								S2Text("ap_svc_export_k", "歌单数据导出", "text-[27rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_svc_export_s", "剩余 {{$data.export_status.available_export_count | default:'0'}} 次", "px-[12rpx] py-[3rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithCondTW(&models.ConditionRule{Path: "$data.export_status.available_export_count", Gt: 0}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_svc_export_d", "导出歌单快照和歌曲列表", "text-[22rpx] text-[#8e8e93] mt-[6rpx] truncate").Build(),
						).Build(),
						S2Text("ap_svc_export_act", "申请增加次数 ›", "text-[24rpx] font-medium text-[#1677ff] shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 3. 独立 VIP 会员卡片
				S2View(
					"ap_vip_card",
					"flex flex-col bg-white rounded-[22rpx] p-[28rpx] mb-[20rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2View(
						"ap_vip_hdr",
						"flex flex-row items-center justify-between mb-[16rpx]",
						S2Text("ap_vip_t", "VIP 会员", "text-[30rpx] font-bold text-[#101114]").Build(),
						S2Text("ap_vip_badge", "{{$data.me.is_vip | map_label:'true=VIP有效,false=未开通' | default:'未开通'}}", "px-[18rpx] py-[6rpx] rounded-full bg-[#f2f3f5] text-[#8e8e93] text-[22rpx] font-semibold").
							WithCondTW(&models.ConditionRule{Path: "$data.me.is_vip", Eq: true}, "bg-[#ffd60a] text-[#664d00]").Build(),
					).Build(),
					S2View(
						"ap_vip_rows",
						"flex flex-col gap-[10rpx]",
						S2View("ap_vip_r1", "flex flex-row items-center justify-between",
							S2Text("ap_vip_r1_k", "开始时间:", "text-[24rpx] text-[#8e8e93]").Build(),
							S2Text("ap_vip_r1_v", "{{$data.me.vip_start_time_formatted | default:'-'}}", "text-[24rpx] text-[#101114]").Build(),
						).Build(),
						S2View("ap_vip_r2", "flex flex-row items-center justify-between",
							S2Text("ap_vip_r2_k", "结束时间:", "text-[24rpx] text-[#8e8e93]").Build(),
							S2Text("ap_vip_r2_v", "{{$data.me.vip_expire_time_formatted | default:'-'}}", "text-[24rpx] text-[#101114]").Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
					S2View("ap_vip_empty", "py-[24rpx] flex items-center justify-center",
						S2Text("ap_vip_empty_t", "暂无VIP权限", "text-[24rpx] text-[#8e8e93]").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
				).Build(),
				// 4. 我的权限卡片（中文权限名 + 有效/已过期徽章 + 格式化起止北京时间）
				S2View(
					"ap_access_card",
					"flex flex-col bg-white rounded-[22rpx] p-[28rpx] mb-[20rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2Text("ap_access_t", "我的权限", "text-[30rpx] font-bold text-[#101114] mb-[16rpx]").Build(),
					S2For("ap_access_for", "{{$data.me.access_list}}", "flex flex-col w-full gap-[14rpx]",
						S2View("ap_access_item", "flex flex-col bg-[#fafbfc] rounded-[16rpx] p-[20rpx] border-[1rpx] border-[#f0f2f5] gap-[6rpx]",
							S2View("ap_access_top", "flex flex-row items-center justify-between",
								S2Text("ap_access_name", "{{$item.display_name | default:$item.name}}", "text-[26rpx] font-semibold text-[#101114]").Build(),
								S2Text("ap_access_st", "{{$item.status_text | default:'已过期'}}", "px-[14rpx] py-[4rpx] rounded-full bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium").
									WithCondTW(&models.ConditionRule{Path: "$item.is_valid", Eq: true}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_access_s", "开始: {{$item.start_time_formatted | default:'-'}}", "text-[22rpx] text-[#8e8e93]").Build(),
							S2Text("ap_access_e", "结束: {{$item.expire_time_formatted | default:'-'}}", "text-[22rpx] text-[#8e8e93]").Build(),
						).Build(),
					).WithEmptyNode(
						S2View("ap_access_empty", "py-[24rpx] flex items-center justify-center",
							S2Text("ap_access_empty_t", "暂无权限", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).Build(),
				// 5. 我的定制歌单榜卡片
				S2View(
					"ap_custom_card",
					"flex flex-col bg-white rounded-[22rpx] p-[28rpx] mb-[20rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2View("ap_custom_hdr", "flex flex-row items-center justify-between mb-[16rpx]",
						S2Text("ap_custom_t", "我的定制歌单榜", "text-[30rpx] font-bold text-[#101114]").Build(),
						S2Text("ap_custom_cnt", "{{$data.custom_ranks.active_count}} 个有效", "px-[16rpx] py-[4rpx] rounded-full bg-[#e8f8ef] text-[#07c160] text-[21rpx] font-medium").
							WithVisibleWhen(map[string]interface{}{"path": "$data.custom_ranks.active_count", "gt": 0}).Build(),
					).Build(),
					S2For("ap_custom_for", "{{$data.custom_ranks.ranks}}", "flex flex-col w-full gap-[14rpx]",
						S2View("ap_custom_row", "flex flex-col bg-[#fafbfc] rounded-[16rpx] p-[20rpx] border-[1rpx] border-[#f0f2f5] gap-[6rpx]",
							S2View("ap_custom_top", "flex flex-row items-center justify-between",
								S2Text("ap_custom_n", "{{$item.name | default:'定制歌单榜'}}", "text-[26rpx] font-semibold text-[#101114] truncate flex-1").Build(),
								S2Text("ap_custom_st", "{{$item.status_text | default:'有效'}}", "px-[14rpx] py-[4rpx] rounded-full bg-[#f2f3f5] text-[#8e8e93] text-[20rpx] font-medium shrink-0").
									WithCondTW(&models.ConditionRule{Path: "$item.is_valid", Eq: true}, "bg-[#e8f8ef] text-[#07c160]").Build(),
							).Build(),
							S2Text("ap_custom_sum", "{{$item.safe_summary}}", "text-[22rpx] text-[#666666]").
								WithVisibleWhen(map[string]interface{}{"path": "$item.safe_summary", "neq": ""}).Build(),
							S2Text("ap_custom_s", "开始: {{$item.start_time | default:'-'}}", "text-[22rpx] text-[#8e8e93]").Build(),
							S2Text("ap_custom_e", "结束: {{$item.expire_time | default:'-'}}", "text-[22rpx] text-[#8e8e93]").Build(),
							S2Text("ap_custom_go", "进入该定制榜 ›", "text-[23rpx] text-[#1677ff] font-medium mt-[4rpx]").
								WithVisibleWhen(map[string]interface{}{"path": "$item.is_valid", "eq": true}).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("analysis_home", map[string]interface{}{"tab": "custom_ranks", "rank_id": "$item.rank_id"})).Build(),
					).WithEmptyNode(
						S2View("ap_custom_empty", "py-[24rpx] flex items-center justify-center",
							S2Text("ap_custom_empty_t", "暂无定制歌单榜", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).Build(),
				// 6. 溯源报告卡片（右上剩余次数徽章 + 最近 5 条）
				S2View(
					"ap_trace_card",
					"flex flex-col bg-white rounded-[22rpx] p-[28rpx] mb-[20rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2View("ap_trace_hdr", "flex flex-row items-center justify-between mb-[16rpx]",
						S2Text("ap_trace_t", "溯源报告", "text-[30rpx] font-bold text-[#101114]").Build(),
						S2Text("ap_trace_quota", "剩余 {{$data.trace_status.available_report_count | default:'0'}} 次", "px-[16rpx] py-[5rpx] rounded-full bg-[#e8f8ef] text-[#07c160] text-[21rpx] font-semibold").Build(),
					).Build(),
					S2For("ap_trace_for", "{{$data.trace_status.recent_reports | default:$data.trace_status.reports}}", "flex flex-col w-full gap-[12rpx]",
						S2View("ap_trace_row", "flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] p-[20rpx] border-[1rpx] border-[#f0f2f5]",
							S2View("ap_trace_l", "flex flex-col flex-1 overflow-hidden gap-[4rpx]",
								S2Text("ap_trace_n", "{{$item.song_name | default:'歌曲溯源报告'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
								S2Text("ap_trace_m1", "{{$item.date_text | default:$item.date | default:'-'}} · 命中{{$item.playlist_source_count | default:'0'}}个歌单", "text-[22rpx] text-[#8e8e93] truncate").Build(),
								S2Text("ap_trace_m2", "过期: {{$item.expire_time_text | default:'-'}}", "text-[21rpx] text-[#999999]").Build(),
							).Build(),
							S2View("ap_trace_r", "flex flex-col items-end gap-[6rpx] shrink-0 ml-[12rpx]",
								S2Text("ap_trace_st", "{{$item.status_text | default:'已生成'}}", "text-[22rpx] text-[#07c160] font-medium").Build(),
								S2Text("ap_trace_arr", "详情 ›", "text-[22rpx] text-[#1677ff]").Build(),
							).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("song_trace_report_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
					).WithEmptyNode(
						S2View("ap_trace_empty", "py-[24rpx] flex items-center justify-center",
							S2Text("ap_trace_empty_t", "近30天暂无溯源报告", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).Build(),
				// 7. 歌单数据导出卡片（右上剩余次数徽章 + 最近 5 条）
				S2View(
					"ap_export_card",
					"flex flex-col bg-white rounded-[22rpx] p-[28rpx] mb-[20rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2View("ap_export_hdr", "flex flex-row items-center justify-between mb-[16rpx]",
						S2Text("ap_export_t", "歌单数据导出", "text-[30rpx] font-bold text-[#101114]").Build(),
						S2Text("ap_export_quota", "剩余 {{$data.export_status.available_export_count | default:'0'}} 次", "px-[16rpx] py-[5rpx] rounded-full bg-[#e8f8ef] text-[#07c160] text-[21rpx] font-semibold").Build(),
					).Build(),
					S2For("ap_export_for", "{{$data.export_status.recent_tasks | default:$data.export_status.tasks}}", "flex flex-col w-full gap-[12rpx]",
						S2View("ap_export_row", "flex flex-row items-center justify-between bg-[#fafbfc] rounded-[16rpx] p-[20rpx] border-[1rpx] border-[#f0f2f5]",
							S2View("ap_export_l", "flex flex-col flex-1 overflow-hidden gap-[4rpx]",
								S2Text("ap_export_n", "{{$item.name | default:$item.task_name | default:$item.playlist_name | default:'歌单数据导出'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
								S2Text("ap_export_m1", "{{$item.date_text | default:$item.date | default:'-'}} · {{$item.item_count | default:'0'}} 条歌曲", "text-[22rpx] text-[#8e8e93] truncate").Build(),
								S2Text("ap_export_m2", "过期: {{$item.expire_time_text | default:'-'}}", "text-[21rpx] text-[#999999]").Build(),
							).Build(),
							S2View("ap_export_r", "flex flex-col items-end gap-[6rpx] shrink-0 ml-[12rpx]",
								S2Text("ap_export_st", "{{$item.status_text | default:'已生成'}}", "text-[22rpx] text-[#07c160] font-medium").Build(),
								S2Text("ap_export_arr", "详情 ›", "text-[22rpx] text-[#1677ff]").Build(),
							).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_export_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
					).WithEmptyNode(
						S2View("ap_export_empty", "py-[24rpx] flex items-center justify-center",
							S2Text("ap_export_empty_t", "近30天暂无歌单数据导出", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).Build(),
				gttVIPServiceModal("ap", "专属客服"),
			},
		},

		// 17. promotion（热歌推广 · 1:1 复刻原版白底绿线横向 Tab + 居中大标题多段图文混排 + 底部真实客服二维码与浅绿微信号胶囊）
		{
			PageID:       "promotion",
			Title:        "歌推推",
			LayoutConfig: `{"content_padding":{"top":14,"right":20,"bottom":28,"left":20}}`,
			DataSources: []models.PageDataSource{
				{Key: "promo", Upstream: "gtt_analytics", Path: "/mini/promotion/config", Method: "GET", Trigger: "on_load"},
				{Key: "kf_info", Upstream: "gtt_analytics", Path: "/mini/kf_info", Method: "POST", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 原版白底横向滚动渠道 Tab（抖音/快手/音乐平台/QQ音乐/汽水音乐 + 底部绿线激活指示）
				S2View(
					"pr_tabs_card",
					"bg-white rounded-[18rpx] px-[12rpx] mb-[18rpx] shadow-sm border-[1rpx] border-[#eceef2]",
					S2Scroll(
						"pr_tabs_scroll",
						"x",
						"w-full",
						S2For(
							"pr_tabs_for",
							"{{$data.promo.tabs}}",
							"flex flex-row items-center",
							S2View(
								"pr_tab_item",
								"px-[24rpx] py-[22rpx] border-b-[5rpx] border-b-transparent shrink-0",
								S2Text("pr_tab_lbl", "{{$item.label | default:$item.tab_name | default:$item.name}}", "text-[27rpx] font-medium text-[#666666] whitespace-nowrap").
									WithCondTW(&models.ConditionRule{And: []models.ConditionRule{
										{Path: "$state.promo_tab", Exists: &boolFalse},
										{Path: "$index", Eq: 0},
									}}, "text-[#07c160] font-bold").
									WithCondTW(&models.ConditionRule{Path: "$state.promo_tab", Eq: "$item.key"}, "text-[#07c160] font-bold").Build(),
							).WithCondTW(&models.ConditionRule{And: []models.ConditionRule{
								{Path: "$state.promo_tab", Exists: &boolFalse},
								{Path: "$index", Eq: 0},
							}}, "border-b-[#07c160]").
								WithCondTW(&models.ConditionRule{Path: "$state.promo_tab", Eq: "$item.key"}, "border-b-[#07c160]").
								WithAction(&models.BlockAction{
									Type:    "set_state",
									Payload: map[string]interface{}{"key": "promo_tab", "value": "$item.key"},
								}).Build(),
						).Build(),
					).Build(),
				).Build(),
				// 2. 当前选中渠道的图文混排介绍卡片（遍历 tabs 按选中态精确匹配，1:1 渲染 title + content_items 段落与图片）
				S2For(
					"pr_panels_for",
					"{{$data.promo.tabs}}",
					"flex flex-col w-full",
					S2View(
						"pr_detail_card",
						"flex flex-col bg-white rounded-[22rpx] px-[30rpx] py-[32rpx] border-[1rpx] border-[#eceef2] shadow-sm mb-[20rpx] gap-[20rpx]",
						S2Text("pr_detail_title", "{{$item.title}}", "text-[34rpx] font-bold text-[#101114] text-center mb-[4rpx]").Build(),
						S2For(
							"pr_items_for",
							"{{$item.content_items}}",
							"flex flex-col w-full gap-[18rpx]",
							S2View(
								"pr_item_wrap",
								"flex flex-col w-full",
								S2Text("pr_item_text", "{{$item.content}}", "text-[27rpx] text-[#333333] leading-[1.7]").
									WithVisibleWhen(map[string]interface{}{"path": "$item.type", "eq": "text"}).Build(),
								S2Image("pr_item_img", "{{$item.url}}", "w-full rounded-[12rpx] bg-[#f5f6fa]").
									WithProps(map[string]interface{}{"mode": "widthFix", "preview": true}).
									WithVisibleWhen(map[string]interface{}{"path": "$item.type", "eq": "image"}).Build(),
							).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{
						"or": []interface{}{
							map[string]interface{}{"path": "$state.promo_tab", "eq": "$item.key"},
							map[string]interface{}{
								"and": []interface{}{
									map[string]interface{}{"path": "$state.promo_tab", "exists": false},
									map[string]interface{}{"path": "$index", "eq": 0},
								},
							},
						},
					}).Build(),
				).Build(),
				// 3. 底部联系专属客服卡片（居中标题 + 真实客服二维码 + 浅绿圆角微信号点击复制胶囊）
				S2View(
					"pr_kf_card",
					"flex flex-col items-center bg-white rounded-[22rpx] px-[30rpx] py-[32rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2Text("pr_kf_title", "联系专属客服", "text-[30rpx] font-bold text-[#101114] mb-[22rpx]").Build(),
					S2Image("pr_kf_qr", "{{$data.kf_info.qr_code}}", "w-[320rpx] h-[320rpx] rounded-[12rpx] bg-[#f5f6fa] mb-[22rpx]").
						WithProps(map[string]interface{}{"mode": "aspectFit", "preview": true}).
						WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$data.kf_info.qr_code", "exists": true},
								map[string]interface{}{"path": "$data.kf_info.qr_code", "neq": ""},
							},
						}).Build(),
					S2View(
						"pr_kf_wx_pill",
						"flex flex-row items-center justify-center gap-[8rpx] px-[36rpx] py-[18rpx] rounded-full bg-[#edf9f2] border-[1rpx] border-[#c8eed7]",
						S2Text("pr_kf_wx_lbl", "微信号:", "text-[26rpx] text-[#333333]").Build(),
						S2Text("pr_kf_wx_val", "{{$data.kf_info.wechat_id}}", "text-[26rpx] font-bold text-[#07c160]").Build(),
						S2Text("pr_kf_wx_tip", "(点击复制)", "text-[23rpx] text-[#8e8e93]").Build(),
					).WithVisibleWhen(map[string]interface{}{
						"and": []interface{}{
							map[string]interface{}{"path": "$data.kf_info.wechat_id", "exists": true},
							map[string]interface{}{"path": "$data.kf_info.wechat_id", "neq": ""},
						},
					}).WithActiveTW("opacity-75").WithAction(&models.BlockAction{
						Type:    "copy_text",
						Payload: map[string]interface{}{"text": "{{$data.kf_info.wechat_id}}"},
						OnSuccess: []models.BlockAction{
							{Type: "toast", Payload: map[string]interface{}{"text": "复制成功"}},
						},
					}).Build(),
				).WithVisibleWhen(map[string]interface{}{
					"or": []interface{}{
						map[string]interface{}{"and": []interface{}{map[string]interface{}{"path": "$data.kf_info.qr_code", "exists": true}, map[string]interface{}{"path": "$data.kf_info.qr_code", "neq": ""}}},
						map[string]interface{}{"and": []interface{}{map[string]interface{}{"path": "$data.kf_info.wechat_id", "exists": true}, map[string]interface{}{"path": "$data.kf_info.wechat_id", "neq": ""}}},
					},
				}).Build(),
			},
		},

		// 18. search_result（歌曲分析结果 · 1:1 对齐原版主卡 + 双向收藏切换 + 6 大来源明细 + 高级图表/溯源入口）
		{
			PageID: "search_result",
			Title:  "歌推推",
			DataSources: []models.PageDataSource{
				{Key: "results", Upstream: "gtt_analytics", Path: "/mini_analysis/u/analyze_song", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"query": "{{$query.q | default:$query.song_id | default:$query.query}}"}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "fav_check", Upstream: "gtt_analytics", Path: "/mini_analysis/u/favorite/is", Method: "GET", Trigger: "on_load", Optional: true, Query: map[string]interface{}{
					"type":      "song",
					"target_id": "{{$query.q | default:$query.song_id | default:$query.query}}",
				}},
			},
			Blocks: []models.BlockItem{
				// 1. 居中白底歌曲主卡（1:1 还原 orig_09：右上角双向爱心收藏 + 居中歌名/蓝字下划线歌手 + 居中大号微信绿预估播放量）
				S2View(
					"sr_main_card",
					"relative flex flex-col items-center bg-white rounded-[20rpx] px-[28rpx] py-[32rpx] shadow-sm mb-[18rpx]",
					// 未收藏态：灰空心爱心 -> 点击收藏并刷新 fav_check
					S2View(
						"sr_fav_add_btn",
						"absolute right-[24rpx] top-[24rpx] w-[60rpx] h-[60rpx] flex items-center justify-center",
						S2Text("sr_fav_add_ico", "♡", "text-[44rpx] text-[#8e8e93]").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.fav_check.is_favorite", "neq": true}).
						WithActiveTW("opacity-70").
						WithAction(gttPostAction("/mini_analysis/u/favorite/add", map[string]interface{}{
							"type":      "song",
							"target_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}",
						}, "", false,
							*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
								"type":      "song",
								"target_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}",
							}, "fav_check", true),
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "收藏成功"}},
						)).Build(),
					// 已收藏态：红实心爱心 -> 点击取消收藏并刷新 fav_check
					S2View(
						"sr_fav_rm_btn",
						"absolute right-[24rpx] top-[24rpx] w-[60rpx] h-[60rpx] flex items-center justify-center",
						S2Text("sr_fav_rm_ico", "♥", "text-[44rpx] text-[#ff3b30]").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.fav_check.is_favorite", "eq": true}).
						WithActiveTW("opacity-70").
						WithAction(gttPostAction("/mini_analysis/u/favorite/remove", map[string]interface{}{
							"type":      "song",
							"target_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}",
						}, "", false,
							*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
								"type":      "song",
								"target_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}",
							}, "fav_check", true),
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "取消收藏成功"}},
						)).Build(),
					S2Text("sr_song_name", "{{$data.results.song_name | default:'加载中...'}}", "text-[38rpx] font-bold text-[#101114] text-center px-[48rpx]").Build(),
					gttArtistChipsBlock("sr", "$data.results.artist_items", "{{$data.results.artist_name | default:'未知歌手'}}", "justify-center mt-[12rpx]"),
					S2Text("sr_play_lbl", "{{$data.results.day_label | default:'昨日'}}预估播放量", "text-[23rpx] text-[#8e8e93] text-center mt-[24rpx]").Build(),
					S2Text("sr_play_val", "{{$data.results.total_exact | default:$data.results.yesterday_play | default:'0'}}", "text-[52rpx] font-bold text-[#07c160] text-center mt-[8rpx]").Build(),
				).Build(),
				// 2. 白底「数据来源」6 行竖排清单卡（1:1 还原 orig_09）
				S2View(
					"sr_src_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("sr_src_hdr", "数据来源", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
					S2View("sr_src_toplist", "flex flex-row items-center justify-between py-[20rpx] border-b-[1rpx] border-[#f2f3f5]",
						S2Text("sr_src_toplist_k", "榜单", "text-[27rpx] text-[#555555]").Build(),
						S2Text("sr_src_toplist_v", "{{$data.results.source_top_list | default:'0'}}", "text-[27rpx] font-medium text-[#101114]").Build(),
					).Build(),
					S2View("sr_src_search", "flex flex-row items-center justify-between py-[20rpx] border-b-[1rpx] border-[#f2f3f5]",
						S2Text("sr_src_search_k", "搜索", "text-[27rpx] text-[#555555]").Build(),
						S2Text("sr_src_search_v", "{{$data.results.source_search | default:'0'}}", "text-[27rpx] font-medium text-[#101114]").Build(),
					).Build(),
					S2View("sr_src_alg", "flex flex-row items-center justify-between py-[20rpx] border-b-[1rpx] border-[#f2f3f5]",
						S2Text("sr_src_alg_k", "算法", "text-[27rpx] text-[#555555]").Build(),
						S2Text("sr_src_alg_v", "{{$data.results.source_alg | default:'0'}}", "text-[27rpx] font-medium text-[#101114]").Build(),
					).Build(),
					S2View("sr_src_auto", "flex flex-row items-center justify-between py-[20rpx] border-b-[1rpx] border-[#f2f3f5]",
						S2Text("sr_src_auto_k", "主动", "text-[27rpx] text-[#555555]").Build(),
						S2Text("sr_src_auto_v", "{{$data.results.source_auto | default:'0'}}", "text-[27rpx] font-medium text-[#101114]").Build(),
					).Build(),
					S2View("sr_src_playlist", "flex flex-row items-center justify-between py-[20rpx] border-b-[1rpx] border-[#f2f3f5]",
						S2Text("sr_src_playlist_k", "歌单", "text-[27rpx] text-[#555555]").Build(),
						S2Text("sr_src_playlist_v", "{{$data.results.source_playlist | default:'0'}}", "text-[27rpx] font-medium text-[#101114]").Build(),
					).Build(),
					S2View("sr_src_other", "flex flex-row items-center justify-between py-[20rpx]",
						S2Text("sr_src_other_k", "其他", "text-[27rpx] text-[#555555]").Build(),
						S2Text("sr_src_other_v", "{{$data.results.source_other | default:'0'}}", "text-[27rpx] font-medium text-[#101114]").Build(),
					).Build(),
				).Build(),
				// 3. 白底「查看高级数据分析」卡片（蓝紫面积折线示意图 + VIP/非 VIP 提示 + 双按钮并排）
				S2View(
					"sr_adv_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("sr_adv_t", "查看高级数据分析", "text-[30rpx] font-bold text-[#101114] mb-[16rpx]").Build(),
					S2Chart("sr_adv_preview", "line", "w-full mb-[16rpx]").WithProps(map[string]interface{}{
						"height": 150,
						"area":   true,
						"x_axis": []string{"D1", "D2", "D3", "D4", "D5", "D6", "D7"},
						"series": []interface{}{
							map[string]interface{}{"name": "趋势示例", "data": []float64{220, 680, 740, 310, 460, 420, 180}, "color": "#5470c6"},
						},
					}).Build(),
					S2Text("sr_adv_tip_vip", "VIP已开通，可查看歌曲高级分析。", "text-[24rpx] text-[#666666] text-center mb-[18rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
					S2Text("sr_adv_tip_lock", "歌曲高级分析属于VIP，可联系客服申请开通。", "text-[24rpx] text-[#666666] text-center mb-[18rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
					S2View(
						"sr_adv_btns",
						"flex flex-row items-center gap-[16rpx]",
						S2Button("sr_chart_vip_btn", "查看详细图表", "flex-1 h-[76rpx] rounded-[14rpx] bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).
							WithActiveTW("opacity-80").
							WithAction(gttPiggyback(gttNavAction("search_chart", map[string]interface{}{"song_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}"}))).Build(),
						S2Button("sr_chart_lock_btn", "申请开通VIP", "flex-1 h-[76rpx] rounded-[14rpx] bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).
							WithActiveTW("opacity-80").
							WithAction(gttOpenVIPModalAction()).Build(),
						S2Button("sr_share_btn", "分享给好友", "flex-1 h-[76rpx] rounded-[14rpx] bg-[#f2f3f5] text-[#333333] text-[26rpx] font-medium flex items-center justify-center").
							WithProps(map[string]interface{}{"open_type": "share"}).Build(),
					).Build(),
				).Build(),
				// 4. 歌曲溯源分析卡片
				S2View(
					"sr_trace_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("sr_trace_t", "🔍 歌曲溯源分析", "text-[30rpx] font-bold text-[#101114] mb-[10rpx]").Build(),
					S2Text("sr_trace_desc", "分析歌曲在各大歌单中的排名及流量贡献。", "text-[24rpx] text-[#666666] mb-[18rpx]").Build(),
					S2Button("sr_trace_btn", "查看歌曲溯源", "w-full h-[76rpx] rounded-[14rpx] bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-80").
						WithAction(gttPiggyback(gttNavAction("song_trace", map[string]interface{}{"song_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}"}))).Build(),
				).Build(),
				gttVIPServiceModal("sr", "申请开通VIP"),
			},
		},

		// 19. search_chart（歌曲详细走势 · 1:1 对齐原版：歌曲头 + 起止日期 + 大绿块5项统计 + 绿面积折线图 + 趋势卡 + 蓝柱来源分布）
		{
			PageID: "search_chart",
			Title:  "高级数据分析",
			DataSources: []models.PageDataSource{
				{Key: "chart_data", Upstream: "gtt_analytics", Path: "/mini_analysis/u/song_detail", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.is_vip", Eq: true}, Query: map[string]interface{}{
					"song_id":    "{{$query.song_id | default:$query.id | default:$query.q}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 顶部白底歌曲信息卡（左对齐大粗体歌名 + 可逐一点击的多歌手芯片）
				S2View(
					"sc_song_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] shadow-sm mb-[16rpx]",
					S2Text("sc_song_name", "{{$data.chart_data.song_name | default:'加载中...'}}", "text-[34rpx] font-bold text-[#101114]").Build(),
					gttArtistChipsBlock("sc", "$data.chart_data.artist_items", "{{$data.chart_data.artist_name | default:''}}", "justify-start mt-[10rpx]"),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// 2. 日期范围选择白卡（开始时间 [YYYY-MM-DD] 至 结束时间 [YYYY-MM-DD]）
				S2View(
					"sc_date_row",
					"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[28rpx] py-[22rpx] shadow-sm mb-[16rpx]",
					S2Picker("sc_start_picker", "date", "chart_start_date", "flex-1 flex flex-col items-center gap-[8rpx]",
						S2Text("sc_start_t", "开始时间", "text-[23rpx] text-[#8e8e93]").Build(),
						S2Text("sc_start_lbl", "{{$state.chart_start_date | default:$data.chart_data.start_date | default:'"+defaultStartDate+"'}}", "px-[24rpx] py-[10rpx] rounded-[10rpx] bg-[#f5f6f8] text-[27rpx] font-medium text-[#101114]").Build(),
					).WithProps(map[string]interface{}{"end": defaultEndDate}).
						WithAction(gttQueryAction("/mini_analysis/u/song_detail", "GET", map[string]interface{}{
							"song_id":    "{{$query.song_id | default:$query.id | default:$query.q}}",
							"start_date": "{{$state.chart_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.chart_end_date | default:'" + defaultEndDate + "'}}",
						}, "chart_data", true)).Build(),
					S2Text("sc_date_sep", "至", "text-[26rpx] text-[#8e8e93] px-[16rpx] pt-[24rpx] shrink-0").Build(),
					S2Picker("sc_end_picker", "date", "chart_end_date", "flex-1 flex flex-col items-center gap-[8rpx]",
						S2Text("sc_end_t", "结束时间", "text-[23rpx] text-[#8e8e93]").Build(),
						S2Text("sc_end_lbl", "{{$state.chart_end_date | default:$data.chart_data.end_date | default:'"+defaultEndDate+"'}}", "px-[24rpx] py-[10rpx] rounded-[10rpx] bg-[#f5f6f8] text-[27rpx] font-medium text-[#101114]").Build(),
					).WithProps(map[string]interface{}{"end": defaultEndDate}).
						WithAction(gttQueryAction("/mini_analysis/u/song_detail", "GET", map[string]interface{}{
							"song_id":    "{{$query.song_id | default:$query.id | default:$query.q}}",
							"start_date": "{{$state.chart_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.chart_end_date | default:'" + defaultEndDate + "'}}",
						}, "chart_data", true)).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// 3. VIP 解锁区：1:1 原版「数据统计」大绿块+4彩色格 + 播放量增量趋势 + 歌曲趋势 + 播放来源分布
				S2View(
					"sc_vip_content",
					"flex flex-col w-full",
					// 3A. 数据统计卡片（大绿块总播放量 + 蓝/橙/紫/青四宫格）
					S2View(
						"sc_stats_card",
						"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("sc_stats_t", "数据统计", "text-[30rpx] font-bold text-[#101114] mb-[18rpx]").Build(),
						S2View(
							"sc_total_hero",
							"w-full rounded-[16rpx] bg-[linear-gradient(135deg,#07c160,#26d07c)] py-[34rpx] px-[24rpx] flex flex-col items-center justify-center mb-[16rpx] shadow-sm",
							S2Text("sc_total_val", "{{$data.chart_data.total_play_formatted | default:'0'}}", "text-[52rpx] font-bold text-white leading-[1.15]").Build(),
							S2Text("sc_total_lbl", "总播放量", "text-[24rpx] text-white opacity-95 mt-[8rpx]").Build(),
						).Build(),
						S2View(
							"sc_stats_grid",
							"grid grid-cols-2 gap-[14rpx]",
							S2View("sc_st_1", "bg-[#fafbfc] rounded-[14rpx] py-[24rpx] px-[16rpx] border-[1rpx] border-[#eef0f4] flex flex-col items-center gap-[8rpx]",
								S2Text("sc_st_1v", "{{$data.chart_data.total_settled_formatted | default:'0'}}", "text-[36rpx] font-bold text-[#1677ff]").Build(),
								S2Text("sc_st_1k", "总到账", "text-[23rpx] text-[#8e8e93]").Build(),
							).Build(),
							S2View("sc_st_2", "bg-[#fafbfc] rounded-[14rpx] py-[24rpx] px-[16rpx] border-[1rpx] border-[#eef0f4] flex flex-col items-center gap-[8rpx]",
								S2Text("sc_st_2v", "{{$data.chart_data.settled_rate | default:'0.00%'}}", "text-[36rpx] font-bold text-[#ff7a00]").Build(),
								S2Text("sc_st_2k", "到账率", "text-[23rpx] text-[#8e8e93]").Build(),
							).Build(),
							S2View("sc_st_3", "bg-[#fafbfc] rounded-[14rpx] py-[24rpx] px-[16rpx] border-[1rpx] border-[#eef0f4] flex flex-col items-center gap-[8rpx]",
								S2Text("sc_st_3v", "{{$data.chart_data.avg_play_formatted | default:'0'}}", "text-[36rpx] font-bold text-[#7b2ff7]").Build(),
								S2Text("sc_st_3k", "平均播放量", "text-[23rpx] text-[#8e8e93]").Build(),
							).Build(),
							S2View("sc_st_4", "bg-[#fafbfc] rounded-[14rpx] py-[24rpx] px-[16rpx] border-[1rpx] border-[#eef0f4] flex flex-col items-center gap-[8rpx]",
								S2Text("sc_st_4v", "{{$data.chart_data.avg_settled_rate | default:'0.00%'}}", "text-[36rpx] font-bold text-[#00b5ad]").Build(),
								S2Text("sc_st_4k", "平均到账率", "text-[23rpx] text-[#8e8e93]").Build(),
							).Build(),
						).Build(),
					).Build(),
					// 3B. 播放量增量趋势折线图（绿色面积渐变 + 左上角“播放量”单位 + MM-DD 短日期）
					S2View(
						"sc_chart_card",
						"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("sc_chart_t", "播放量增量趋势", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
						S2Chart("sc_chart", "line", "w-full").WithProps(map[string]interface{}{
							"height":      210,
							"area":        true,
							"y_axis_name": "播放量",
							"x_axis":      "{{$data.chart_data.short_dates | default:$data.chart_data.dates}}",
							"series":      "{{$data.chart_data.series}}",
						}).Build(),
					).Build(),
					// 3C. 歌曲趋势逐日详情卡片（健康分 + 6 项网格 + 智能解读）
					S2View(
						"sc_trend_card",
						"flex flex-col bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("sc_trend_t", "歌曲趋势", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
						S2For(
							"sc_trend_for",
							"{{$data.chart_data.trend_list}}",
							"flex flex-col gap-[16rpx]",
							S2View(
								"sc_tr_item",
								"flex flex-col bg-[#f8f9fb] rounded-[16rpx] p-[20rpx] border-[1rpx] border-[#eef0f4] gap-[12rpx]",
								S2View(
									"sc_tr_hdr",
									"flex flex-row items-center justify-between",
									S2View("sc_tr_hdr_l", "flex flex-row items-center gap-[10rpx]",
										S2Text("sc_tr_dt", "{{$item.dt}}", "text-[26rpx] font-bold text-[#101114]").Build(),
										S2Text("sc_tr_lvl", "{{$item.health_score_level}}", "px-[12rpx] py-[3rpx] rounded-full bg-[#eefbf3] text-[#07c160] text-[20rpx] font-semibold").
											WithVisibleWhen(map[string]interface{}{"path": "$item.health_score_level", "neq": ""}).Build(),
									).Build(),
									S2Text("sc_tr_score", "健康分 {{$item.health_score | default:'-'}}", "text-[24rpx] font-semibold text-[#1677ff]").Build(),
								).Build(),
								S2View(
									"sc_tr_grid",
									"grid grid-cols-3 gap-[10rpx]",
									S2View("sc_tr_m1", "bg-white rounded-[10rpx] py-[12rpx] flex flex-col items-center", S2Text("sc_tr_m1v", "{{$item.play_cnt}}", "text-[25rpx] font-bold text-[#101114]").Build(), S2Text("sc_tr_m1k", "播放", "text-[20rpx] text-[#8e8e93]").Build()).Build(),
									S2View("sc_tr_m2", "bg-white rounded-[10rpx] py-[12rpx] flex flex-col items-center", S2Text("sc_tr_m2v", "{{$item.collect_cnt}}", "text-[25rpx] font-bold text-[#101114]").Build(), S2Text("sc_tr_m2k", "收藏", "text-[20rpx] text-[#8e8e93]").Build()).Build(),
									S2View("sc_tr_m3", "bg-white rounded-[10rpx] py-[12rpx] flex flex-col items-center", S2Text("sc_tr_m3v", "{{$item.share_cnt}}", "text-[25rpx] font-bold text-[#101114]").Build(), S2Text("sc_tr_m3k", "分享", "text-[20rpx] text-[#8e8e93]").Build()).Build(),
									S2View("sc_tr_m4", "bg-white rounded-[10rpx] py-[12rpx] flex flex-col items-center", S2Text("sc_tr_m4v", "{{$item.fans_play_cnt}}", "text-[25rpx] font-bold text-[#101114]").Build(), S2Text("sc_tr_m4k", "粉丝播放", "text-[20rpx] text-[#8e8e93]").Build()).Build(),
									S2View("sc_tr_m5", "bg-white rounded-[10rpx] py-[12rpx] flex flex-col items-center", S2Text("sc_tr_m5v", "{{$item.full_play_cnt_rate}}", "text-[25rpx] font-bold text-[#101114]").Build(), S2Text("sc_tr_m5k", "完播率", "text-[20rpx] text-[#8e8e93]").Build()).Build(),
									S2View("sc_tr_m6", "bg-white rounded-[10rpx] py-[12rpx] flex flex-col items-center", S2Text("sc_tr_m6v", "{{$item.repeat_play_unt_rate}}", "text-[25rpx] font-bold text-[#101114]").Build(), S2Text("sc_tr_m6k", "复播率", "text-[20rpx] text-[#8e8e93]").Build()).Build(),
								).Build(),
								S2Text("sc_tr_interp", "{{$item.interpret}}", "text-[22rpx] text-[#555555] leading-[1.5] bg-white rounded-[10rpx] p-[14rpx]").
									WithVisibleWhen(map[string]interface{}{"path": "$item.interpret", "neq": ""}).Build(),
							).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.chart_data.trend_list", "length_gt": 0}).Build(),
					// 3D. 播放来源分布
					S2View(
						"sc_src_chart_card",
						"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("sc_src_chart_t", "播放来源分布", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
						S2Chart("sc_src_chart", "bar", "w-full").WithProps(map[string]interface{}{
							"height":      210,
							"y_axis_name": "播放量",
							"x_axis":      "{{$data.chart_data.source_x_axis}}",
							"series":      "{{$data.chart_data.source_series}}",
						}).Build(),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// 非 VIP 锁屏卡片
				S2View(
					"sc_vip_lock",
					"flex flex-col items-center justify-center bg-white rounded-[20rpx] p-[36rpx] shadow-sm mb-[16rpx]",
					S2Icon("sc_lock_ico", "shield", "w-[48rpx] h-[48rpx] text-[#ff9f0a] mb-[12rpx]").Build(),
					S2Text("sc_lock_t", "歌曲高级分析属于VIP，可联系客服申请开通。", "text-[25rpx] font-medium text-[#333333] mb-[18rpx]").Build(),
					S2Button("sc_lock_btn", "申请开通VIP", "px-[48rpx] h-[72rpx] rounded-[14rpx] bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
				gttVIPServiceModal("sc", "申请开通VIP"),
			},
		},

		// 20. playlist_analysis（歌单详情分析 · 1:1 还原原版：左上双向爱心+大图封面+已监听绿标+创建者头像蓝名+淡蓝标签+整行绿按钮获取联系方式+简介+对数纵轴核心数据柱状图+淡绿2x2增量网格+高级分析卡+浅橙徽章数据导出卡+简洁歌曲列表）
		{
			PageID: "playlist_analysis",
			Title:  "歌单详情分析",
			DataSources: []models.PageDataSource{
				{Key: "pl_stat", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist/detail_analyze", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"playlist_id": "{{$query.playlist_id | default:$query.id | default:$query.q}}", "q": "{{$query.q}}"}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "export_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist_export/status", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "fav_check", Upstream: "gtt_analytics", Path: "/mini_analysis/u/favorite/is", Method: "GET", Trigger: "on_load", Optional: true, Query: map[string]interface{}{
					"type":      "playlist",
					"target_id": "{{$query.playlist_id | default:$query.id | default:$query.q}}",
				}},
			},
			Blocks: []models.BlockItem{
				// 1. 白底歌单头部主卡（1:1 还原原版）
				S2View(
					"pa_hdr_card",
					"relative flex flex-row items-start gap-[22rpx] bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[18rpx]",
					S2View(
						"pa_left_col",
						"flex flex-col items-start gap-[12rpx] shrink-0",
						// 未收藏灰空心
						S2View(
							"pa_fav_add_btn",
							"w-[48rpx] h-[48rpx] flex items-center justify-center",
							S2Text("pa_fav_add_ico", "♡", "text-[40rpx] text-[#8e8e93]").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.fav_check.is_favorite", "neq": true}).
							WithActiveTW("opacity-70").
							WithAction(gttPostAction("/mini_analysis/u/favorite/add", map[string]interface{}{
								"type":      "playlist",
								"target_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id | default:$query.id}}",
							}, "", false,
								*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
									"type":      "playlist",
									"target_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id | default:$query.id}}",
								}, "fav_check", true),
								models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "收藏成功"}},
							)).Build(),
						// 已收藏红实心
						S2View(
							"pa_fav_rm_btn",
							"w-[48rpx] h-[48rpx] flex items-center justify-center",
							S2Text("pa_fav_rm_ico", "♥", "text-[40rpx] text-[#ff3b30]").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.fav_check.is_favorite", "eq": true}).
							WithActiveTW("opacity-70").
							WithAction(gttPostAction("/mini_analysis/u/favorite/remove", map[string]interface{}{
								"type":      "playlist",
								"target_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id | default:$query.id}}",
							}, "", false,
								*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
									"type":      "playlist",
									"target_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id | default:$query.id}}",
								}, "fav_check", true),
								models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "取消收藏成功"}},
							)).Build(),
						S2Image("pa_cover", "{{$data.pl_stat.cover_img_url}}", "w-[172rpx] h-[172rpx] rounded-[16rpx] bg-[#eef1f6] shrink-0 overflow-hidden").
							WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
					).Build(),
					S2View(
						"pa_hdr_meta",
						"flex flex-col flex-1 overflow-hidden gap-[10rpx] pt-[4rpx]",
						S2Text("pa_name", "{{$data.pl_stat.name | default:'加载中...'}}", "text-[30rpx] font-bold text-[#101114] leading-[1.35]").Build(),
						S2View(
							"pa_mon_row",
							"flex flex-row items-center",
							S2Text("pa_mon_badge", "{{$data.pl_stat.monitor_status_text | default:'未监听'}}", "px-[14rpx] py-[4rpx] rounded-[8rpx] bg-[#07c160] text-white text-[20rpx] font-semibold").
								WithCondTW(&models.ConditionRule{Path: "$data.pl_stat.is_monitored", Neq: true}, "bg-[#e5e7eb] text-[#666666]").Build(),
						).Build(),
						S2View(
							"pa_creator_row",
							"flex flex-row items-center gap-[10rpx]",
							S2Image("pa_creator_ava", "{{$data.pl_stat.creator_avatar}}", "w-[36rpx] h-[36rpx] rounded-full bg-[#eef1f6] shrink-0").
								WithVisibleWhen(map[string]interface{}{"path": "$data.pl_stat.creator_avatar", "neq": ""}).Build(),
							S2Text("pa_creator_ok", "{{$data.pl_stat.creator_name | default:'达人精选'}}", "text-[24rpx] text-[#1677ff] truncate").
								WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "eq": true}).
								WithAction(gttPiggyback(gttNavAction("user_search", map[string]interface{}{"user_id": "{{$data.pl_stat.create_user_id}}", "q": "{{$data.pl_stat.create_user_id}}"}))).Build(),
							S2Text("pa_creator_lock", "{{$data.pl_stat.creator_name | default:'达人精选'}}", "text-[24rpx] text-[#1677ff] truncate").
								WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "neq": true}).
								WithAction(gttOpenVIPModalAction()).Build(),
						).Build(),
						S2View(
							"pa_tags_wrap",
							"flex flex-row items-center",
							S2Text("pa_tags", "{{$data.pl_stat.tags_text}}", "px-[12rpx] py-[4rpx] rounded-[6rpx] bg-[#edf4ff] text-[#1677ff] text-[20rpx] truncate").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.pl_stat.tags_text", "neq": ""}).Build(),
						S2Button("pa_contact_btn", "获取联系方式", "w-full h-[68rpx] rounded-full bg-[#07c160] text-white text-[25rpx] font-semibold flex items-center justify-center mt-[6rpx]").
							WithActiveTW("opacity-85").
							WithAction(gttPostAction("/mini_analysis/u/playlist/contact", map[string]interface{}{
								"id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id | default:$query.id}}",
							}, "", false, models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已发送需求"}})).Build(),
					).Build(),
				).Build(),
				// 2. 歌单简介白卡
				S2View(
					"pa_desc_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[22rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_desc_v", "{{$data.pl_stat.description}}", "text-[25rpx] text-[#333333] leading-[1.55]").Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.pl_stat.description", "neq": ""}).Build(),
				// 3. 核心数据对数柱状图白卡（1:1 对齐原版 log 纵轴）
				S2View(
					"pa_core_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_core_t", "核心数据（{{$data.pl_stat.data_date | default:'实时数据'}}）", "text-[30rpx] font-bold text-[#101114] mb-[16rpx]").Build(),
					S2Chart("pa_core_chart", "bar", "w-full mb-[12rpx]").WithProps(map[string]interface{}{
						"height":  200,
						"y_scale": "log",
						"x_axis":  "{{$data.pl_stat.core_x_axis}}",
						"series":  "{{$data.pl_stat.core_series}}",
					}).Build(),
					S2View(
						"pa_core_nums",
						"w-full grid grid-cols-4 gap-[8rpx] pt-[14rpx] border-t-[1rpx] border-[#f2f3f5]",
						S2View("pa_cn_1", "w-full flex flex-col items-center justify-center text-center gap-[4rpx]", S2Text("pa_cn_1k", "总播放量", "text-[20rpx] text-[#8e8e93] text-center").Build(), S2Text("pa_cn_1v", "{{$data.pl_stat.play_count | format_wan}}", "text-[24rpx] font-bold text-[#101114] text-center").Build()).Build(),
						S2View("pa_cn_2", "w-full flex flex-col items-center justify-center text-center gap-[4rpx]", S2Text("pa_cn_2k", "订阅数", "text-[20rpx] text-[#8e8e93] text-center").Build(), S2Text("pa_cn_2v", "{{$data.pl_stat.subscribed_count | format_wan}}", "text-[24rpx] font-bold text-[#101114] text-center").Build()).Build(),
						S2View("pa_cn_3", "w-full flex flex-col items-center justify-center text-center gap-[4rpx]", S2Text("pa_cn_3k", "分享数", "text-[20rpx] text-[#8e8e93] text-center").Build(), S2Text("pa_cn_3v", "{{$data.pl_stat.share_count | default:'0'}}", "text-[24rpx] font-bold text-[#101114] text-center").Build()).Build(),
						S2View("pa_cn_4", "w-full flex flex-col items-center justify-center text-center gap-[4rpx]", S2Text("pa_cn_4k", "评论数", "text-[20rpx] text-[#8e8e93] text-center").Build(), S2Text("pa_cn_4v", "{{$data.pl_stat.comment_count | default:'0'}}", "text-[24rpx] font-bold text-[#101114] text-center").Build()).Build(),
					).Build(),
				).Build(),
				// 4. 增量数据（较前一日）2x2 淡绿网格卡
				S2View(
					"pa_incr_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_incr_t", "增量数据（较前一日）", "text-[30rpx] font-bold text-[#101114] mb-[16rpx]").Build(),
					S2View(
						"pa_incr_kpi_grid",
						"grid grid-cols-2 gap-[14rpx]",
						S2View("pa_in_1", "bg-[#f2fbf6] rounded-[16rpx] py-[22rpx] px-[16rpx] flex flex-col items-center gap-[8rpx]",
							S2Text("pa_in_1k", "播放量增长", "text-[23rpx] text-[#666666]").Build(),
							S2Text("pa_in_1v", "{{$data.pl_stat.play_incr_signed | default:'+0'}}", "text-[36rpx] font-bold text-[#07c160]").Build(),
						).Build(),
						S2View("pa_in_2", "bg-[#f2fbf6] rounded-[16rpx] py-[22rpx] px-[16rpx] flex flex-col items-center gap-[8rpx]",
							S2Text("pa_in_2k", "订阅数增长", "text-[23rpx] text-[#666666]").Build(),
							S2Text("pa_in_2v", "{{$data.pl_stat.subscribed_incr_signed | default:'+0'}}", "text-[36rpx] font-bold text-[#07c160]").Build(),
						).Build(),
						S2View("pa_in_3", "bg-[#f2fbf6] rounded-[16rpx] py-[22rpx] px-[16rpx] flex flex-col items-center gap-[8rpx]",
							S2Text("pa_in_3k", "分享数增长", "text-[23rpx] text-[#666666]").Build(),
							S2Text("pa_in_3v", "{{$data.pl_stat.share_incr_signed | default:'+0'}}", "text-[36rpx] font-bold text-[#07c160]").Build(),
						).Build(),
						S2View("pa_in_4", "bg-[#f2fbf6] rounded-[16rpx] py-[22rpx] px-[16rpx] flex flex-col items-center gap-[8rpx]",
							S2Text("pa_in_4k", "评论数增长", "text-[23rpx] text-[#666666]").Build(),
							S2Text("pa_in_4v", "{{$data.pl_stat.comment_incr_signed | default:'+0'}}", "text-[36rpx] font-bold text-[#07c160]").Build(),
						).Build(),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.pl_stat.has_incr", "eq": true}).Build(),
				// 5. 歌单高级分析独立白卡（胶囊绿按钮 1:1 对齐原版）
				S2View(
					"pa_adv_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_adv_t", "歌单高级分析", "text-[30rpx] font-bold text-[#101114] mb-[10rpx]").Build(),
					S2Text("pa_adv_desc_vip", "您是VIP用户，可查看任选日期的歌单数据分析和联系方式。", "text-[24rpx] text-[#666666] mb-[18rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
					S2Text("pa_adv_desc_lock", "VIP可查看歌单高级分析能力，包含任选日期的数据和联系方式。", "text-[24rpx] text-[#666666] mb-[18rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
					S2Button("pa_adv_btn_vip", "查看高级分析", "w-full h-[80rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).
						WithActiveTW("opacity-85").
						WithAction(gttPiggyback(gttNavAction("playlist_advanced_analysis", map[string]interface{}{"playlist_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id | default:$query.id}}"}))).Build(),
					S2Button("pa_adv_btn_lock", "申请开通VIP", "w-full h-[80rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).
						WithActiveTW("opacity-85").
						WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 6. 歌单数据导出独立白卡（浅橙底橙字剩余次数徽章 1:1 对齐原版）
				S2View(
					"pa_export_card",
					"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[24rpx] py-[22rpx] shadow-sm mb-[18rpx]",
					S2View(
						"pa_exp_left",
						"flex flex-col gap-[6rpx]",
						S2View(
							"pa_exp_t_row",
							"flex flex-row items-center gap-[12rpx]",
							S2Text("pa_exp_t", "歌单数据导出", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("pa_exp_q", "剩余 {{$data.export_status.available_export_count | default:'0'}} 次", "px-[14rpx] py-[4rpx] rounded-[8rpx] bg-[#fff7e6] text-[#d97706] text-[21rpx] font-semibold").Build(),
						).Build(),
						S2Text("pa_exp_desc", "导出歌单快照、歌曲列表和增量数据", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
					S2Text("pa_exp_go", "进入 ›", "text-[25rpx] text-[#1677ff] font-medium shrink-0").Build(),
				).WithActiveTW("opacity-80").
					WithAction(gttNavAction("playlist_export", map[string]interface{}{"playlist_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id | default:$query.id}}"})).Build(),
				// 7. 简洁歌曲列表白卡
				S2View(
					"pa_songs_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_songs_t", "歌曲列表", "text-[30rpx] font-bold text-[#101114] mb-[12rpx]").Build(),
					S2For(
						"pa_tracks",
						"{{$data.pl_stat.tracks}}",
						"flex flex-col w-full",
						S2View(
							"pa_tr_row",
							"flex flex-row items-center gap-[16rpx] py-[16rpx] border-b-[1rpx] border-[#f2f3f5]",
							S2Text("pa_tr_idx", "{{$item.rank}}", "w-[44rpx] text-[25rpx] text-[#8e8e93] text-center shrink-0").Build(),
							S2View(
								"pa_tr_meta",
								"flex flex-col flex-1 overflow-hidden gap-[4rpx]",
								S2Text("pa_tr_name", "{{$item.song_name}}", "text-[27rpx] font-medium text-[#101114] truncate").Build(),
								S2Text("pa_tr_artist", "{{$item.artists}}", "text-[22rpx] text-[#8e8e93] truncate").Build(),
							).Build(),
						).WithActiveTW("bg-[#f5f5f7]").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
					).WithProps(map[string]interface{}{"empty_text": "暂无曲目明细"}).Build(),
				).Build(),
				gttVIPServiceModal("pa", "申请开通VIP"),
			},
		},

		// 21. artist_search（歌手数据分析 · 严格前置 has_artist_permission 门控防 403 + 加载中/后台采集中/就绪/空态四态闭环）
		{
			PageID: "artist_search",
			Title:  "歌手数据分析",
			DataSources: []models.PageDataSource{
				{Key: "artists", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist/songs_data", Method: "GET", Trigger: "on_load", Optional: true, TargetBlocks: []string{"as_content_shell"}, When: &models.ConditionRule{Path: "$data.me.has_artist_permission", Eq: true}, Query: map[string]interface{}{
					"artist_id":  "{{$query.artist_id | default:$query.q | default:$query.query}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
				{Key: "fav_check", Upstream: "gtt_analytics", Path: "/mini_analysis/u/favorite/is", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_artist_permission", Eq: true}, Query: map[string]interface{}{
					"type":      "artist",
					"target_id": "{{$query.artist_id | default:$query.q | default:$query.query}}",
				}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 无权限锁定态（绝不盲发 403 请求）
				S2View(
					"as_perm_lock",
					"flex flex-col items-center justify-center bg-white rounded-[22rpx] px-[36rpx] py-[56rpx] shadow-sm mb-[16rpx] gap-[18rpx]",
					S2Icon("as_lock_ico", "shield", "w-[56rpx] h-[56rpx] text-[#ff9f0a]").Build(),
					S2Text("as_lock_t", "该服务需申请开通后使用", "text-[30rpx] font-bold text-[#101114] text-center").Build(),
					S2Text("as_lock_desc", "开通「歌手数据分析」权限后，可查看歌手全量作品播放、有效播放率、渠道分布与歌曲贡献明细。", "text-[24rpx] text-[#666666] text-center leading-[1.5]").Build(),
					S2Button("as_lock_btn", "联系客服申请开通", "px-[48rpx] h-[76rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center mt-[8rpx]").
						WithActiveTW("opacity-85").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_permission", "neq": true}).Build(),
				// 有权限完整分析内容
				S2View(
					"as_unlocked",
					"flex flex-col w-full",
					gttSearchPillWithValue(
						"as", "artist_kw", "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}", "输入歌手 ID 或主页链接", "分析", "bg-[#165dff]",
						gttPiggyback(gttWrapFetchingAction("as_fetching", gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
							"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
							"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
						}, "artists", true,
							*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
								"type":      "artist",
								"target_id": "{{$data.artists.artist_id | default:$state.artist_kw | default:$query.artist_id | default:$query.q}}",
							}, "fav_check", true),
						))),
					),
					S2View(
						"as_date_row",
						"grid grid-cols-2 gap-[12rpx] mb-[16rpx]",
						S2Picker("as_start_picker", "date", "artist_start_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
							S2Text("as_start_lbl", "起：{{$state.artist_start_date | default:'"+defaultStartDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
							S2Icon("as_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithAction(gttWrapFetchingAction("as_fetching", gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
							"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
							"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
						}, "artists", true))).Build(),
						S2Picker("as_end_picker", "date", "artist_end_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
							S2Text("as_end_lbl", "止：{{$state.artist_end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
							S2Icon("as_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithAction(gttWrapFetchingAction("as_fetching", gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
							"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
							"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
						}, "artists", true))).Build(),
					).Build(),
					// 数据内容壳（挂块级 Loading / Error 占位，并按 fetching / processing / ready / empty 互斥渲染）
					S2View(
						"as_content_shell",
						"flex flex-col w-full",
						// 态 1：页内主动刷新/切换日期加载态
						S2View(
							"as_fetching_wrap",
							"flex flex-col w-full",
							gttAsyncLoadingCard("as_inline", "正在获取歌手数据…", "正在采集该歌手全量作品与播放趋势，热门歌手首次查询约需 15～60 秒，请稍候。"),
						).WithVisibleWhen(map[string]interface{}{"path": "$state.as_fetching", "eq": true}).Build(),
						// 态 2：后台正在采集中（命中分布式锁或超出快返窗口）
						S2View(
							"as_processing_wrap",
							"flex flex-col w-full",
							gttAsyncProcessingCard(
								"as", "artists",
								"歌手数据正在后台获取中",
								"系统正在后台实时采集该歌手全部作品与播放数据，通常需要 15～60 秒，完成后将自动缓存；您可稍后点击「立即刷新结果」查看。",
								gttWrapFetchingAction("as_fetching", gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
									"artist_id":  "{{$state.artist_kw | default:$data.artists.artist_id | default:$query.artist_id | default:$query.q}}",
									"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
									"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
								}, "artists", true,
									*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
										"type":      "artist",
										"target_id": "{{$data.artists.artist_id | default:$state.artist_kw | default:$query.artist_id | default:$query.q}}",
									}, "fav_check", true),
								)),
							),
						).WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$state.as_fetching", "neq": true},
								map[string]interface{}{"path": "$data.artists.is_processing", "eq": true},
							},
						}).Build(),
						// 态 3：无数据 / 等待输入引导卡（绝不裸露全 0 指标与空图表）
						S2View(
							"as_empty_wrap",
							"flex flex-col w-full",
							gttAsyncEmptyCard(
								"as",
								"暂无歌手聚合数据",
								"请在上方输入歌手 ID 或主页链接点击「分析」，若刚刚点击歌手跳转且暂未返回，可点击下方按钮重新拉取。",
								gttWrapFetchingAction("as_fetching", gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
									"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
									"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
									"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
								}, "artists", true)),
							),
						).WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$state.as_fetching", "neq": true},
								map[string]interface{}{"path": "$data.artists.is_processing", "neq": true},
								map[string]interface{}{"path": "$data.artists.has_data", "neq": true},
							},
						}).Build(),
						// 态 4：数据就绪完整展示区
						S2View(
							"as_ready_wrap",
							"flex flex-col w-full",
							// 歌手头部总览卡（含头像与双向收藏爱心切换）
							S2View(
								"as_hdr_card",
								"relative flex flex-col bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx] gap-[14rpx]",
								S2View(
									"as_hdr_top",
									"flex flex-row items-center justify-between gap-[14rpx]",
									S2View(
										"as_hdr_left",
										"flex flex-row items-center gap-[14rpx] flex-1 overflow-hidden",
										S2Image("as_avatar", "{{$data.artists.artist_avatar}}", "w-[76rpx] h-[76rpx] rounded-full bg-[#eef1f6] shrink-0 overflow-hidden").
											WithVisibleWhen(map[string]interface{}{
												"and": []interface{}{
													map[string]interface{}{"path": "$data.artists.artist_avatar", "exists": true},
													map[string]interface{}{"path": "$data.artists.artist_avatar", "neq": ""},
												},
											}).Build(),
										S2Text("as_name", "{{$data.artists.artist_name | default:'歌手数据概览'}}", "text-[34rpx] font-bold text-[#101114] truncate flex-1").Build(),
									).Build(),
									S2View(
										"as_fav_add_btn",
										"w-[60rpx] h-[60rpx] flex items-center justify-center shrink-0",
										S2Text("as_fav_add_ico", "♡", "text-[42rpx] text-[#8e8e93]").Build(),
									).WithVisibleWhen(map[string]interface{}{
										"and": []interface{}{
											map[string]interface{}{"path": "$data.artists.artist_id", "neq": ""},
											map[string]interface{}{"path": "$data.fav_check.is_favorite", "neq": true},
										},
									}).WithActiveTW("opacity-70").WithAction(gttPostAction("/mini_analysis/u/favorite/add", map[string]interface{}{
										"type":      "artist",
										"target_id": "{{$data.artists.artist_id | default:$query.artist_id | default:$query.q}}",
									}, "", false,
										*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
											"type":      "artist",
											"target_id": "{{$data.artists.artist_id | default:$query.artist_id | default:$query.q}}",
										}, "fav_check", true),
										models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "收藏歌手成功"}},
									)).Build(),
									S2View(
										"as_fav_rm_btn",
										"w-[60rpx] h-[60rpx] flex items-center justify-center shrink-0",
										S2Text("as_fav_rm_ico", "♥", "text-[42rpx] text-[#ff3b30]").Build(),
									).WithVisibleWhen(map[string]interface{}{
										"and": []interface{}{
											map[string]interface{}{"path": "$data.artists.artist_id", "neq": ""},
											map[string]interface{}{"path": "$data.fav_check.is_favorite", "eq": true},
										},
									}).WithActiveTW("opacity-70").WithAction(gttPostAction("/mini_analysis/u/favorite/remove", map[string]interface{}{
										"type":      "artist",
										"target_id": "{{$data.artists.artist_id | default:$query.artist_id | default:$query.q}}",
									}, "", false,
										*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
											"type":      "artist",
											"target_id": "{{$data.artists.artist_id | default:$query.artist_id | default:$query.q}}",
										}, "fav_check", true),
										models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "取消收藏成功"}},
									)).Build(),
								).Build(),
								S2View(
									"as_kpi_grid",
									"grid grid-cols-2 gap-[12rpx]",
									S2View("as_k1", "bg-[#f8f9fb] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("as_k1v", "{{$data.artists.total_play_formatted | default:'0'}}", "text-[32rpx] font-bold text-[#07c160]").Build(), S2Text("as_k1k", "区间总播放量", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
									S2View("as_k2", "bg-[#f8f9fb] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("as_k2v", "{{$data.artists.total_eff_formatted | default:'0'}}", "text-[32rpx] font-bold text-[#1677ff]").Build(), S2Text("as_k2k", "总有效播放量", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
									S2View("as_k3", "bg-[#f8f9fb] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("as_k3v", "{{$data.artists.efficiency_rate | default:'0%'}}", "text-[32rpx] font-bold text-[#ff7a00]").Build(), S2Text("as_k3k", "有效播放率", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
									S2View("as_k4", "bg-[#f8f9fb] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("as_k4v", "{{$data.artists.song_count | default:'0'}}", "text-[32rpx] font-bold text-[#7b2ff7]").Build(), S2Text("as_k4k", "收录作品数", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
								).Build(),
							).Build(),
							S2View(
								"as_chart_card",
								"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
								S2Text("as_chart_t", "播放量趋势", "text-[28rpx] font-bold text-[#101114] mb-[12rpx]").Build(),
								S2Chart("as_chart", "line", "w-full").WithProps(map[string]interface{}{"height": 190, "area": true, "y_axis_name": "播放量", "x_axis": "{{$data.artists.dates}}", "series": "{{$data.artists.trend_series}}"}).Build(),
							).Build(),
							S2View(
								"as_eff_card",
								"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
								S2Text("as_eff_t", "有效播放率趋势 (%)", "text-[28rpx] font-bold text-[#101114] mb-[12rpx]").Build(),
								S2Chart("as_eff_chart", "line", "w-full").WithProps(map[string]interface{}{"height": 180, "x_axis": "{{$data.artists.dates}}", "series": "{{$data.artists.eff_rate_series}}"}).Build(),
							).Build(),
							S2View(
								"as_ch_card",
								"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
								S2Text("as_ch_t", "渠道分布", "text-[28rpx] font-bold text-[#101114] mb-[12rpx]").Build(),
								S2Chart("as_ch_chart", "bar", "w-full").WithProps(map[string]interface{}{"height": 190, "y_axis_name": "播放量", "x_axis": "{{$data.artists.channel_x_axis}}", "series": "{{$data.artists.channel_series}}"}).Build(),
							).Build(),
							gttAnalysisSongList("as_list", "区间播放", "{{$data.artists.songs}}", "暂无歌手作品数据", gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})),
						).WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$state.as_fetching", "neq": true},
								map[string]interface{}{"path": "$data.artists.has_data", "eq": true},
							},
						}).Build(),
					).WithLoading(
						gttAsyncLoadingCard("as_init", "正在获取歌手数据…", "正在实时采集该歌手全量作品与播放数据，热门歌手首次查询约需 15～60 秒，请稍候。"),
					).WithError(
						gttAsyncErrorCard("as", "获取歌手数据暂未完成", "后台采集耗时较长或网络波动，请稍后点击下方按钮重新加载。", gttWrapFetchingAction("as_fetching", gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
							"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
							"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
						}, "artists", true))),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_permission", "eq": true}).Build(),
				gttVIPServiceModal("as", "申请开通歌手数据分析"),
			},
		},

		// 22. user_search（达人/用户歌单聚合 · 严格前置 has_user_playlist_permission 门控防 403 + 加载中/后台采集中/就绪/空态四态闭环）
		{
			PageID: "user_search",
			Title:  "用户歌单分析",
			DataSources: []models.PageDataSource{
				{Key: "users", Upstream: "gtt_analytics", Path: "/mini_analysis/u/user/playlists_data", Method: "GET", Trigger: "on_load", Optional: true, TargetBlocks: []string{"us_content_shell"}, When: &models.ConditionRule{Path: "$data.me.has_user_playlist_permission", Eq: true}, Query: map[string]interface{}{
					"user_id":    "{{$query.user_id | default:$query.q | default:$query.query}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
				{Key: "fav_check", Upstream: "gtt_analytics", Path: "/mini_analysis/u/favorite/is", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_user_playlist_permission", Eq: true}, Query: map[string]interface{}{
					"type":      "user_playlist",
					"target_id": "{{$query.user_id | default:$query.q | default:$query.query}}",
				}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 无权限锁定态（绝不盲发 403 请求）
				S2View(
					"us_perm_lock",
					"flex flex-col items-center justify-center bg-white rounded-[22rpx] px-[36rpx] py-[56rpx] shadow-sm mb-[16rpx] gap-[18rpx]",
					S2Icon("us_lock_ico", "shield", "w-[56rpx] h-[56rpx] text-[#ff9f0a]").Build(),
					S2Text("us_lock_t", "该服务需申请开通后使用", "text-[30rpx] font-bold text-[#101114] text-center").Build(),
					S2Text("us_lock_desc", "开通「用户歌单数据分析」权限后，可查看达人名下全部歌单汇总、日增量趋势与一键批量监听。", "text-[24rpx] text-[#666666] text-center leading-[1.5]").Build(),
					S2Button("us_lock_btn", "联系客服申请开通", "px-[48rpx] h-[76rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center mt-[8rpx]").
						WithActiveTW("opacity-85").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "neq": true}).Build(),
				// 有权限完整分析内容
				S2View(
					"us_unlocked",
					"flex flex-col w-full",
					gttSearchPillWithValue(
						"us", "user_kw", "{{$state.user_kw | default:$query.user_id | default:$query.q}}", "输入达人用户 ID 或主页链接", "分析", "bg-[#165dff]",
						gttPiggyback(gttWrapFetchingAction("us_fetching", gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
							"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
							"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
						}, "users", true,
							*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
								"type":      "user_playlist",
								"target_id": "{{$data.users.user_id | default:$state.user_kw | default:$query.user_id | default:$query.q}}",
							}, "fav_check", true),
						))),
					),
					S2View(
						"us_date_row",
						"grid grid-cols-2 gap-[12rpx] mb-[16rpx]",
						S2Picker("us_start_picker", "date", "user_start_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
							S2Text("us_start_lbl", "起：{{$state.user_start_date | default:'"+defaultStartDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
							S2Icon("us_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithAction(gttWrapFetchingAction("us_fetching", gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
							"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
							"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
						}, "users", true))).Build(),
						S2Picker("us_end_picker", "date", "user_end_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
							S2Text("us_end_lbl", "止：{{$state.user_end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
							S2Icon("us_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithAction(gttWrapFetchingAction("us_fetching", gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
							"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
							"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
						}, "users", true))).Build(),
					).Build(),
					// 数据内容壳（挂块级 Loading / Error 占位，并按 fetching / processing / ready / empty 互斥渲染）
					S2View(
						"us_content_shell",
						"flex flex-col w-full",
						S2View(
							"us_fetching_wrap",
							"flex flex-col w-full",
							gttAsyncLoadingCard("us_inline", "正在获取用户歌单数据…", "正在采集该达人名下全部歌单与增量趋势，首次查询约需 15～60 秒，请稍候。"),
						).WithVisibleWhen(map[string]interface{}{"path": "$state.us_fetching", "eq": true}).Build(),
						S2View(
							"us_processing_wrap",
							"flex flex-col w-full",
							gttAsyncProcessingCard(
								"us", "users",
								"用户歌单数据正在后台获取中",
								"系统正在后台实时采集该用户全部歌单及播放增量数据，通常需要 15～60 秒，完成后将自动缓存；您可稍后点击「立即刷新结果」查看。",
								gttWrapFetchingAction("us_fetching", gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
									"user_id":    "{{$state.user_kw | default:$data.users.user_id | default:$query.user_id | default:$query.q}}",
									"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
									"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
								}, "users", true,
									*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
										"type":      "user_playlist",
										"target_id": "{{$data.users.user_id | default:$state.user_kw | default:$query.user_id | default:$query.q}}",
									}, "fav_check", true),
								)),
							),
						).WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$state.us_fetching", "neq": true},
								map[string]interface{}{"path": "$data.users.is_processing", "eq": true},
							},
						}).Build(),
						S2View(
							"us_empty_wrap",
							"flex flex-col w-full",
							gttAsyncEmptyCard(
								"us",
								"暂无用户歌单数据",
								"请在上方输入达人用户 ID 或主页链接点击「分析」，若刚刚点击达人跳转且暂未返回，可点击下方按钮重新拉取。",
								gttWrapFetchingAction("us_fetching", gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
									"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
									"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
									"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
								}, "users", true)),
							),
						).WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$state.us_fetching", "neq": true},
								map[string]interface{}{"path": "$data.users.is_processing", "neq": true},
								map[string]interface{}{"path": "$data.users.has_data", "neq": true},
							},
						}).Build(),
						S2View(
							"us_ready_wrap",
							"flex flex-col w-full",
							S2View(
								"us_hdr_card",
								"flex flex-col bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx] gap-[14rpx]",
								S2View("us_hdr_top", "flex flex-row items-center justify-between gap-[12rpx]",
									S2View("us_hdr_left", "flex flex-row items-center gap-[12rpx] flex-1 overflow-hidden",
										S2Image("us_avatar", "{{$data.users.user_avatar}}", "w-[68rpx] h-[68rpx] rounded-full bg-[#eef1f6] shrink-0 overflow-hidden").
											WithVisibleWhen(map[string]interface{}{
												"and": []interface{}{
													map[string]interface{}{"path": "$data.users.user_avatar", "exists": true},
													map[string]interface{}{"path": "$data.users.user_avatar", "neq": ""},
												},
											}).Build(),
										S2View("us_hdr_meta", "flex flex-col flex-1 overflow-hidden",
											S2Text("us_name", "{{$data.users.nickname | default:'用户歌单矩阵'}}", "text-[32rpx] font-bold text-[#101114] truncate").Build(),
											S2Text("us_cnt", "共 {{$data.users.playlist_count | default:'0'}} 个歌单", "text-[22rpx] text-[#8e8e93]").Build(),
										).Build(),
									).Build(),
									S2View(
										"us_fav_add_btn",
										"w-[60rpx] h-[60rpx] flex items-center justify-center shrink-0",
										S2Text("us_fav_add_ico", "♡", "text-[42rpx] text-[#8e8e93]").Build(),
									).WithVisibleWhen(map[string]interface{}{
										"and": []interface{}{
											map[string]interface{}{"path": "$data.users.user_id", "neq": ""},
											map[string]interface{}{"path": "$data.fav_check.is_favorite", "neq": true},
										},
									}).WithActiveTW("opacity-70").WithAction(gttPostAction("/mini_analysis/u/favorite/add", map[string]interface{}{
										"type":      "user_playlist",
										"target_id": "{{$data.users.user_id | default:$query.user_id | default:$query.q}}",
									}, "", false,
										*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
											"type":      "user_playlist",
											"target_id": "{{$data.users.user_id | default:$query.user_id | default:$query.q}}",
										}, "fav_check", true),
										models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "收藏达人成功"}},
									)).Build(),
									S2View(
										"us_fav_rm_btn",
										"w-[60rpx] h-[60rpx] flex items-center justify-center shrink-0",
										S2Text("us_fav_rm_ico", "♥", "text-[42rpx] text-[#ff3b30]").Build(),
									).WithVisibleWhen(map[string]interface{}{
										"and": []interface{}{
											map[string]interface{}{"path": "$data.users.user_id", "neq": ""},
											map[string]interface{}{"path": "$data.fav_check.is_favorite", "eq": true},
										},
									}).WithActiveTW("opacity-70").WithAction(gttPostAction("/mini_analysis/u/favorite/remove", map[string]interface{}{
										"type":      "user_playlist",
										"target_id": "{{$data.users.user_id | default:$query.user_id | default:$query.q}}",
									}, "", false,
										*gttQueryAction("/mini_analysis/u/favorite/is", "GET", map[string]interface{}{
											"type":      "user_playlist",
											"target_id": "{{$data.users.user_id | default:$query.user_id | default:$query.q}}",
										}, "fav_check", true),
										models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "取消收藏成功"}},
									)).Build(),
								).Build(),
								S2View(
									"us_sum_grid",
									"grid grid-cols-2 gap-[12rpx]",
									S2View("us_k1", "bg-[#f8f9fb] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("us_k1v", "{{$data.users.total_play_formatted | default:'0'}}", "text-[30rpx] font-bold text-[#101114]").Build(), S2Text("us_k1k", "总播放量", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
									S2View("us_k2", "bg-[#f2fbf6] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("us_k2v", "+{{$data.users.total_play_incr_formatted | default:'0'}}", "text-[30rpx] font-bold text-[#07c160]").Build(), S2Text("us_k2k", "播放增量", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
									S2View("us_k3", "bg-[#f8f9fb] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("us_k3v", "{{$data.users.total_subscribed_formatted | default:'0'}}", "text-[30rpx] font-bold text-[#1677ff]").Build(), S2Text("us_k3k", "总收藏数", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
									S2View("us_k4", "bg-[#f2fbf6] rounded-[14rpx] p-[18rpx] flex flex-col items-center gap-[4rpx]", S2Text("us_k4v", "+{{$data.users.total_subscribed_incr_formatted | default:'0'}}", "text-[30rpx] font-bold text-[#07c160]").Build(), S2Text("us_k4k", "收藏增量", "text-[21rpx] text-[#8e8e93]").Build()).Build(),
								).Build(),
								S2Button("us_monitor_btn", "一键监听全部歌单", "w-full h-[74rpx] rounded-full bg-[#165dff] text-white text-[25rpx] font-semibold flex items-center justify-center").
									WithActiveTW("opacity-80").
									WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/user/monitor_all_playlists", map[string]interface{}{
										"user_id": "{{$data.users.user_id | default:$state.user_kw | default:$query.user_id}}",
									}, "", false, models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已开启监控该用户全部歌单"}}))).Build(),
							).Build(),
							S2View(
								"us_chart_card",
								"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
								S2Text("us_chart_t", "歌单核心数据汇总", "text-[28rpx] font-bold text-[#101114] mb-[12rpx]").Build(),
								S2Chart("us_chart", "bar", "w-full").WithProps(map[string]interface{}{"height": 190, "y_scale": "log", "x_axis": "{{$data.users.summary_x_axis}}", "series": "{{$data.users.summary_series}}"}).Build(),
							).Build(),
							gttAnalysisPlaylistList("us_list", "区间增量", "{{$data.users.playlists}}", "暂无达人歌单数据"),
						).WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$state.us_fetching", "neq": true},
								map[string]interface{}{"path": "$data.users.has_data", "eq": true},
							},
						}).Build(),
					).WithLoading(
						gttAsyncLoadingCard("us_init", "正在获取用户歌单数据…", "正在实时采集该达人名下全部歌单与播放增量，首次查询约需 15～60 秒，请稍候。"),
					).WithError(
						gttAsyncErrorCard("us", "获取用户歌单数据暂未完成", "后台采集耗时较长或网络波动，请稍后点击下方按钮重新加载。", gttWrapFetchingAction("us_fetching", gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
							"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
							"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
						}, "users", true))),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "eq": true}).Build(),
				gttVIPServiceModal("us", "申请开通用户歌单分析"),
			},
		},

		// 23. my_favorites（我的收藏 · 1:1 还原原版蓝紫收藏日报卡 + 4 Tab + 完整收藏列表 + 客服弹窗）
		{
			PageID: "my_favorites",
			Title:  "我的收藏",
			DataSources: []models.PageDataSource{
				{Key: "favorites", Upstream: "gtt_analytics", Path: "/mini_analysis/u/favorite/list", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"type": "song"}},
				{Key: "dr_sub", Upstream: "gtt_analytics", Path: "/mini_analysis/u/daily_report/status", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 蓝紫渐变收藏日报订阅卡片（1:1 对齐原版 anchor_03_favorites_songs.jpg）
				S2View(
					"mf_sub_card",
					"flex flex-col bg-[linear-gradient(135deg,#667eea,#764ba2)] rounded-[24rpx] p-[24rpx] mb-[16rpx] shadow-sm",
					S2View(
						"mf_sub_hdr",
						"flex flex-row items-center justify-between mb-[14rpx]",
						S2Text("mf_sub_title", "📊 收藏日报", "text-[29rpx] font-bold text-white").Build(),
						S2Text("mf_sub_badge", "{{$data.dr_sub.is_subscribed | map_label:'true=已订阅,false=未订阅' | default:'未订阅'}}", "px-[18rpx] py-[6rpx] rounded-full bg-[#34c759] text-white text-[22rpx] font-semibold").
							WithCondTW(&models.ConditionRule{Path: "$data.dr_sub.is_subscribed", Neq: true}, "bg-[rgba(255,255,255,0.22)]").Build(),
					).Build(),
					S2View(
						"mf_sub_info",
						"flex flex-col bg-[rgba(255,255,255,0.16)] rounded-[14rpx] px-[20rpx] py-[14rpx] mb-[16rpx] gap-[4rpx]",
						S2Text("mf_sub_desc1", "每天11点推送收藏数据报告", "text-[23rpx] text-white").Build(),
						S2Text("mf_sub_desc2", "持续订阅已开启，可用授权：{{$data.dr_sub.available_auth_count | default:'0'}}次", "text-[22rpx] text-white opacity-90").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.check_flag", "eq": true}).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).Build(),
					S2View(
						"mf_sub_actions",
						"flex flex-row items-center gap-[16rpx]",
						S2Button("mf_view_dr", "查看日报", "flex-1 h-[76rpx] rounded-[16rpx] bg-white text-[#5b6be1] text-[26rpx] font-semibold flex items-center justify-center").
							WithActiveTW("opacity-85").
							WithAction(gttPiggyback(gttNavAction("daily_report", nil))).Build(),
						S2Button("mf_sub_toggle", "订阅", "flex-1 h-[76rpx] rounded-[16rpx] bg-[rgba(255,255,255,0.26)] text-white text-[26rpx] font-semibold flex items-center justify-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "neq": true}).
							WithActiveTW("opacity-85").
							WithAction(S2SubscribeAction(
								[]string{gttTmplDailyReport},
								[]models.BlockAction{
									*gttPostAction("/mini_analysis/u/daily_report/subscribe", map[string]interface{}{"tmpl_id": gttTmplDailyReport, "check_flag": true}, "", false,
										*gttQueryAction("/mini_analysis/u/daily_report/status", "GET", nil, "dr_sub", true),
									),
									{Type: "toast", Payload: map[string]interface{}{"text": "收藏日报订阅已开启"}},
								},
								[]models.BlockAction{
									{Type: "toast", Payload: map[string]interface{}{"text": "未授权订阅消息，可在微信订阅设置中开启"}},
								},
								nil, false,
							)).Build(),
						S2Button("mf_unsub_btn", "取消订阅", "flex-1 h-[76rpx] rounded-[16rpx] bg-[rgba(255,255,255,0.26)] text-white text-[26rpx] font-semibold flex items-center justify-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).
							WithActiveTW("opacity-85").
							WithAction(gttPostAction("/mini_analysis/u/daily_report/unsubscribe", nil, "", false,
								*gttQueryAction("/mini_analysis/u/daily_report/status", "GET", nil, "dr_sub", true),
							)).Build(),
					).Build(),
				).Build(),
				// 2. 1:1 复刻原版连体白底 4 等分 Tab 栏（蓝底选中 + 无权限带🔒置灰直接弹客服，绝不盲发无权限请求）
				S2View(
					"mf_tabs_bar",
					"flex flex-row items-center bg-white rounded-[14rpx] overflow-hidden mb-[16rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					// Tab 1: 歌曲（首屏默认蓝色高亮）
					S2View(
						"mf_tab_btn_song",
						"flex-1 h-[78rpx] flex items-center justify-center bg-[#007aff]",
						S2Text("mf_tab_btn_song_t", "歌曲", "text-[26rpx] font-semibold text-white").
							WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "playlist"}, "text-[#333333] font-normal").
							WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "artist"}, "text-[#333333] font-normal").
							WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "user_playlist"}, "text-[#333333] font-normal").Build(),
					).WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "playlist"}, "bg-white").
						WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "artist"}, "bg-white").
						WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "user_playlist"}, "bg-white").
						WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "fav_type", "value": "song"},
							OnSuccess: []models.BlockAction{
								*gttQueryAction("/mini_analysis/u/favorite/list", "GET", map[string]interface{}{"type": "song"}, "favorites", true),
							},
						}).Build(),
					// Tab 2: 歌单
					S2View(
						"mf_tab_btn_pl",
						"flex-1 h-[78rpx] flex items-center justify-center bg-white",
						S2Text("mf_tab_btn_pl_t", "歌单", "text-[26rpx] font-normal text-[#333333]").
							WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "playlist"}, "text-white font-semibold").Build(),
					).WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "playlist"}, "bg-[#007aff]").
						WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "fav_type", "value": "playlist"},
							OnSuccess: []models.BlockAction{
								*gttQueryAction("/mini_analysis/u/favorite/list", "GET", map[string]interface{}{"type": "playlist"}, "favorites", true),
							},
						}).Build(),
					// Tab 3A: 歌手（有权限可切 Tab）
					S2View(
						"mf_tab_btn_artist_ok",
						"flex-1 h-[78rpx] flex items-center justify-center bg-white",
						S2Text("mf_tab_btn_artist_ok_t", "歌手", "text-[26rpx] font-normal text-[#333333]").
							WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "artist"}, "text-white font-semibold").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_permission", "eq": true}).
						WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "artist"}, "bg-[#007aff]").
						WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "fav_type", "value": "artist"},
							OnSuccess: []models.BlockAction{
								*gttQueryAction("/mini_analysis/u/favorite/list", "GET", map[string]interface{}{"type": "artist"}, "favorites", true),
							},
						}).Build(),
					// Tab 3B: 歌手🔒（无权限置灰，点击直接弹客服弹窗）
					S2View(
						"mf_tab_btn_artist_lock",
						"flex-1 h-[78rpx] flex items-center justify-center bg-white",
						S2Text("mf_tab_btn_artist_lock_t", "歌手 🔒", "text-[25rpx] text-[#c0c4cc]").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_permission", "neq": true}).
						WithAction(gttOpenVIPModalAction()).Build(),
					// Tab 4A: 用户歌单（有权限可切 Tab）
					S2View(
						"mf_tab_btn_user_ok",
						"flex-1 h-[78rpx] flex items-center justify-center bg-white",
						S2Text("mf_tab_btn_user_ok_t", "用户歌单", "text-[26rpx] font-normal text-[#333333]").
							WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "user_playlist"}, "text-white font-semibold").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "eq": true}).
						WithCondTW(&models.ConditionRule{Path: "$state.fav_type", Eq: "user_playlist"}, "bg-[#007aff]").
						WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "fav_type", "value": "user_playlist"},
							OnSuccess: []models.BlockAction{
								*gttQueryAction("/mini_analysis/u/favorite/list", "GET", map[string]interface{}{"type": "user_playlist"}, "favorites", true),
							},
						}).Build(),
					// Tab 4B: 用户歌单🔒（无权限置灰，点击直接弹客服弹窗）
					S2View(
						"mf_tab_btn_user_lock",
						"flex-1 h-[78rpx] flex items-center justify-center bg-white",
						S2Text("mf_tab_btn_user_lock_t", "用户歌单 🔒", "text-[25rpx] text-[#c0c4cc]").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "neq": true}).
						WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 3. 收藏歌曲列表（1:1 复刻原版：歌名 + 蓝色歌手名 + 绿色昨日播放 + 灰色收藏时间）
				S2View(
					"mf_tab_songs",
					"flex flex-col bg-white rounded-[18rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
					S2For("mf_song_for", "{{$data.favorites.songs | default:$data.favorites.items}}", "flex flex-col w-full",
						S2View(
							"mf_song_row",
							"flex flex-col py-[20rpx] px-[24rpx] border-b-[1rpx] border-[#f2f3f5] gap-[6rpx]",
							S2Text("mf_song_name", "{{$item.song_name | default:$item.title}}", "text-[29rpx] font-semibold text-[#101114] truncate").Build(),
							S2Text("mf_song_artist", "{{$item.artist_formats | default:$item.artists | default:$item.artist | default:'未知歌手'}}", "text-[24rpx] text-[#1677ff] truncate").Build(),
							S2Text("mf_song_play", "昨日播放: {{$item.total_format | default:$item.yesterday_play_count | default:'0'}}", "text-[24rpx] font-semibold text-[#34a853]").Build(),
							S2Text("mf_song_time", "收藏时间: {{$item.favorite_time_format}}", "text-[21rpx] text-[#999999]").
								WithVisibleWhen(map[string]interface{}{"path": "$item.favorite_time_format", "neq": ""}).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
					).WithEmptyNode(
						S2View("mf_song_empty", "py-[48rpx] flex items-center justify-center",
							S2Text("mf_song_empty_txt", "还没有收藏任何歌曲哦～", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{
					"and": []interface{}{
						map[string]interface{}{"path": "$state.fav_type", "neq": "playlist"},
						map[string]interface{}{"path": "$state.fav_type", "neq": "artist"},
						map[string]interface{}{"path": "$state.fav_type", "neq": "user_playlist"},
					},
				}).Build(),
				// 4. 收藏歌单列表（1:1 复刻原版：cover_img_url 封面 + 歌单名 + 昨日增量 + 收藏时间）
				S2View(
					"mf_tab_playlists",
					"flex flex-col bg-white rounded-[18rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
					S2For("mf_pl_for", "{{$data.favorites.playlists | default:$data.favorites.items}}", "flex flex-col w-full",
						S2View(
							"mf_pl_row",
							"flex flex-row items-center gap-[18rpx] py-[20rpx] px-[24rpx] border-b-[1rpx] border-[#f2f3f5]",
							S2Image("mf_pl_cover", "{{$item.cover_img_url | default:$item.avatar | default:$item.cover_url}}", "w-[100rpx] h-[100rpx] rounded-[14rpx] bg-[#eef1f6] text-[#8e8e93] text-[30rpx] shrink-0 overflow-hidden").
								WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
							S2View(
								"mf_pl_meta",
								"flex flex-col flex-1 overflow-hidden gap-[6rpx]",
								S2Text("mf_pl_name", "{{$item.name | default:'精选歌单'}}", "text-[28rpx] font-semibold text-[#101114] truncate").Build(),
								S2Text("mf_pl_inc", "昨日增量: {{$item.incrementFormatted | default:$item.increment_format | default:$item.increment}}", "text-[24rpx] font-semibold text-[#34a853]").Build(),
								S2Text("mf_pl_time", "收藏时间: {{$item.favorite_time_format}}", "text-[21rpx] text-[#999999]").
									WithVisibleWhen(map[string]interface{}{"path": "$item.favorite_time_format", "neq": ""}).Build(),
							).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_analysis", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build(),
					).WithEmptyNode(
						S2View("mf_pl_empty", "py-[48rpx] flex items-center justify-center",
							S2Text("mf_pl_empty_txt", "还没有收藏任何歌单哦～", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.fav_type", "eq": "playlist"}).Build(),
				// 5. 收藏歌手列表（含无权限锁提示）
				S2View(
					"mf_tab_artists",
					"flex flex-col w-full",
					S2View(
						"mf_artist_lock",
						"flex flex-col items-center justify-center bg-white rounded-[20rpx] p-[32rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
						S2Icon("mf_artist_lock_ico", "shield", "w-[44rpx] h-[44rpx] text-[#ff9f0a] mb-[10rpx]").Build(),
						S2Text("mf_artist_lock_t", "🔒 歌手收藏监控需开通歌手数据分析权限", "text-[25rpx] font-semibold text-[#101114] mb-[14rpx]").Build(),
						S2Button("mf_artist_lock_btn", "联系客服开通", "px-[36rpx] h-[64rpx] rounded-full bg-[#07c160] text-white text-[24rpx] font-semibold flex items-center justify-center").
							WithAction(gttOpenVIPModalAction()).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_permission", "neq": true}).Build(),
					S2View(
						"mf_artist_unlocked",
						"flex flex-col bg-white rounded-[18rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
						S2For("mf_artist_for", "{{$data.favorites.artists | default:$data.favorites.items}}", "flex flex-col w-full",
							S2View(
								"mf_artist_row",
								"flex flex-row items-center justify-between gap-[18rpx] py-[20rpx] px-[24rpx] border-b-[1rpx] border-[#f2f3f5]",
								S2Image("mf_artist_ava", "{{$item.cover_img_url | default:$item.artist_avatar | default:$item.avatar}}", "w-[92rpx] h-[92rpx] rounded-full bg-[#eef1f6] text-[#8e8e93] text-[30rpx] shrink-0 overflow-hidden").
									WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
								S2View(
									"mf_artist_meta",
									"flex flex-col flex-1 overflow-hidden gap-[6rpx]",
									S2Text("mf_artist_name", "{{$item.artist_name | default:$item.name | default:$item.artist_id}}", "text-[28rpx] font-semibold text-[#101114] truncate").Build(),
									S2Text("mf_artist_inc", "昨日播放: {{$item.incrementFormatted | default:$item.increment_format | default:$item.yesterday_play | default:'0'}}", "text-[24rpx] font-semibold text-[#34a853]").Build(),
									S2Text("mf_artist_time", "收藏时间: {{$item.favorite_time_format}}", "text-[21rpx] text-[#999999]").
										WithVisibleWhen(map[string]interface{}{"path": "$item.favorite_time_format", "neq": ""}).Build(),
								).Build(),
								S2Text("mf_artist_arr", "›", "text-[34rpx] text-[#c7c7cc] shrink-0").Build(),
							).WithActiveTW("opacity-80").WithAction(gttPiggyback(gttNavAction("artist_search", map[string]interface{}{
								"artist_id": "$item.artist_id",
								"q":         "$item.artist_id",
							}))).Build(),
						).WithEmptyNode(
							S2View("mf_artist_empty", "py-[48rpx] flex items-center justify-center",
								S2Text("mf_artist_empty_txt", "还没有收藏任何歌手哦～", "text-[24rpx] text-[#8e8e93]").Build(),
							).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_permission", "eq": true}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.fav_type", "eq": "artist"}).Build(),
				// 6. 收藏用户歌单列表（含无权限锁提示；点击直达达人用户歌单聚合页 user_search）
				S2View(
					"mf_tab_user_playlists",
					"flex flex-col w-full",
					S2View(
						"mf_user_pl_lock",
						"flex flex-col items-center justify-center bg-white rounded-[20rpx] p-[32rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
						S2Icon("mf_user_pl_lock_ico", "shield", "w-[44rpx] h-[44rpx] text-[#ff9f0a] mb-[10rpx]").Build(),
						S2Text("mf_user_pl_lock_t", "🔒 用户歌单收藏监控需开通用户歌单分析权限", "text-[25rpx] font-semibold text-[#101114] mb-[14rpx]").Build(),
						S2Button("mf_user_pl_lock_btn", "联系客服开通", "px-[36rpx] h-[64rpx] rounded-full bg-[#07c160] text-white text-[24rpx] font-semibold flex items-center justify-center").
							WithAction(gttOpenVIPModalAction()).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "neq": true}).Build(),
					S2View(
						"mf_user_pl_unlocked",
						"flex flex-col bg-white rounded-[18rpx] overflow-hidden border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx]",
						S2For("mf_user_pl_for", "{{$data.favorites.user_playlists | default:$data.favorites.items}}", "flex flex-col w-full",
							S2View(
								"mf_user_pl_row",
								"flex flex-row items-center justify-between gap-[18rpx] py-[20rpx] px-[24rpx] border-b-[1rpx] border-[#f2f3f5]",
								S2Image("mf_user_pl_ava", "{{$item.cover_img_url | default:$item.user_avatar | default:$item.avatar}}", "w-[92rpx] h-[92rpx] rounded-full bg-[#eef1f6] text-[#8e8e93] text-[30rpx] shrink-0 overflow-hidden").
									WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
								S2View(
									"mf_user_pl_meta",
									"flex flex-col flex-1 overflow-hidden gap-[6rpx]",
									S2Text("mf_user_pl_name", "{{$item.nickname | default:$item.user_name | default:$item.name | default:$item.user_id}}", "text-[28rpx] font-semibold text-[#101114] truncate").Build(),
									S2Text("mf_user_pl_inc", "昨日歌单增量: {{$item.incrementFormatted | default:$item.increment_format | default:$item.increment | default:'0'}}", "text-[24rpx] font-semibold text-[#34a853]").Build(),
									S2Text("mf_user_pl_time", "收藏时间: {{$item.favorite_time_format}}", "text-[21rpx] text-[#999999]").
										WithVisibleWhen(map[string]interface{}{"path": "$item.favorite_time_format", "neq": ""}).Build(),
								).Build(),
								S2Text("mf_user_pl_arr", "›", "text-[34rpx] text-[#c7c7cc] shrink-0").Build(),
							).WithActiveTW("opacity-80").WithAction(gttPiggyback(gttNavAction("user_search", map[string]interface{}{
								"user_id": "$item.user_id",
								"q":       "$item.user_id",
							}))).Build(),
						).WithEmptyNode(
							S2View("mf_user_pl_empty", "py-[48rpx] flex items-center justify-center",
								S2Text("mf_user_pl_empty_txt", "还没有收藏任何用户歌单哦～", "text-[24rpx] text-[#8e8e93]").Build(),
							).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "eq": true}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.fav_type", "eq": "user_playlist"}).Build(),
				gttVIPServiceModal("mf", "申请开通高级收藏监控权限"),
			},
		},

		// 24. daily_report（收藏日报 · 1:1 复刻 b3_orig_daily_report：全屏紫蓝渐变底 + 粉红渐变订阅通知卡 + 紫蓝大格数据概览 + 按非空条件展示的分类收藏卡）
		{
			PageID:       "daily_report",
			Title:        "收藏日报",
			LayoutConfig: `{"content_padding":{"top":0,"right":0,"bottom":0,"left":0}}`,
			DataSources: []models.PageDataSource{
				{Key: "report", Upstream: "gtt_analytics", Path: "/mini_analysis/u/daily_report/data", Method: "GET", Trigger: "on_load"},
				{Key: "dr_sub", Upstream: "gtt_analytics", Path: "/mini_analysis/u/daily_report/status", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				S2View(
					"dr_page_bg",
					"flex flex-col w-full min-h-[100vh] bg-[linear-gradient(135deg,#667eea,#764ba2)] px-[24rpx] pt-[28rpx] pb-[48rpx]",
					// 1. 顶部居中白色大标题 + 推送时间
					S2View(
						"dr_header",
						"flex flex-col items-center mb-[26rpx]",
						S2Text("dr_title", "我的收藏日报", "text-[42rpx] font-bold text-white").Build(),
						S2Text("dr_subtitle", "每日11点推送", "text-[24rpx] text-white opacity-90 mt-[8rpx]").Build(),
					).Build(),
					// 2. 粉红渐变「订阅通知」大卡（1:1 复刻原版）
					S2View(
						"dr_sub_card",
						"flex flex-col bg-[linear-gradient(135deg,#f093fb,#f5576c)] rounded-[24rpx] p-[26rpx] mb-[22rpx] shadow-md gap-[18rpx]",
						S2View(
							"dr_sub_top",
							"flex flex-row items-center justify-between",
							S2Text("dr_sub_t", "订阅通知", "text-[30rpx] font-bold text-white").Build(),
							S2Text("dr_sub_badge", "{{$data.dr_sub.is_subscribed | map_label:'true=已订阅,false=未订阅' | default:'未订阅'}}", "px-[20rpx] py-[6rpx] rounded-full bg-[#4caf50] text-white text-[22rpx] font-semibold").
								WithCondTW(&models.ConditionRule{Path: "$data.dr_sub.is_subscribed", Neq: true}, "bg-[rgba(255,255,255,0.28)]").Build(),
						).Build(),
						// 内嵌白卡：持续订阅状态 + 可用授权次数 + 刷新提示
						S2View(
							"dr_sub_inner",
							"flex flex-col bg-white rounded-[18rpx] px-[24rpx] py-[20rpx] gap-[12rpx]",
							S2View("dr_sub_r1", "flex flex-row items-center justify-between",
								S2Text("dr_sub_r1k", "持续订阅：", "text-[25rpx] text-[#666666]").Build(),
								S2Text("dr_sub_r1v", "{{$data.dr_sub.check_flag | map_label:'true=已开启,false=未开启' | default:'未开启'}}", "text-[26rpx] font-bold text-[#101114]").Build(),
							).Build(),
							S2View("dr_sub_r2", "flex flex-row items-center justify-between",
								S2Text("dr_sub_r2k", "可用授权：", "text-[25rpx] text-[#666666]").Build(),
								S2Text("dr_sub_r2v", "{{$data.dr_sub.available_auth_count | default:'0'}}次", "text-[26rpx] font-bold text-[#101114]").Build(),
							).Build(),
							S2View("dr_sub_tip_box", "pt-[12rpx] border-t-[1rpx] border-[#f0f2f5] flex items-center justify-center",
								S2Text("dr_sub_tip", "提示：点击此处或补充授权可刷新授权，可积累多次", "text-[21rpx] text-[#999999] text-center").Build(),
							).WithActiveTW("opacity-75").WithAction(S2SubscribeAction(
								[]string{gttTmplDailyReport},
								[]models.BlockAction{
									*gttPostAction("/mini_analysis/u/daily_report/add_auth", map[string]interface{}{"tmpl_id": gttTmplDailyReport}, "", false,
										*gttQueryAction("/mini_analysis/u/daily_report/status", "GET", nil, "dr_sub", true),
									),
									{Type: "toast", Payload: map[string]interface{}{"text": "日报推送授权已 +1"}},
								},
								[]models.BlockAction{{Type: "toast", Payload: map[string]interface{}{"text": "未授权订阅消息"}}},
								nil, false,
							)).Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).Build(),
						// 未订阅态：开启订阅按钮
						S2Button("dr_sub_btn", "开启每日订阅通知", "w-full h-[84rpx] rounded-[20rpx] bg-white text-[#e94057] text-[28rpx] font-bold flex items-center justify-center shadow-sm").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "neq": true}).
							WithActiveTW("opacity-85").
							WithAction(S2SubscribeAction(
								[]string{gttTmplDailyReport},
								[]models.BlockAction{
									*gttPostAction("/mini_analysis/u/daily_report/subscribe", map[string]interface{}{"tmpl_id": gttTmplDailyReport, "check_flag": true}, "", false,
										*gttQueryAction("/mini_analysis/u/daily_report/status", "GET", nil, "dr_sub", true),
									),
									{Type: "toast", Payload: map[string]interface{}{"text": "收藏日报订阅已开启"}},
								},
								[]models.BlockAction{
									{Type: "toast", Payload: map[string]interface{}{"text": "需要授权通知权限，正在打开设置"}},
									{Type: "open_setting"},
								},
								nil, false,
							)).Build(),
						// 已订阅态：半透明粉白「取消订阅」+ 蓝紫渐变「立即发送通知」
						S2Button("dr_unsub_btn", "取消订阅", "w-full h-[84rpx] rounded-[20rpx] bg-[rgba(255,255,255,0.32)] text-white text-[28rpx] font-semibold flex items-center justify-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).
							WithActiveTW("opacity-85").
							WithAction(gttPostAction("/mini_analysis/u/daily_report/unsubscribe", nil, "", false,
								*gttQueryAction("/mini_analysis/u/daily_report/status", "GET", nil, "dr_sub", true),
							)).Build(),
						S2Button("dr_send_now_btn", "📨 立即发送通知", "w-full h-[84rpx] rounded-full bg-[linear-gradient(135deg,#667eea,#764ba2)] text-white text-[28rpx] font-bold flex items-center justify-center shadow-sm").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).
							WithActiveTW("opacity-85").
							WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/daily_report/send_now", nil, "", false,
								models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已触发立即发送日报，请留意微信通知"}},
							))).Build(),
						S2Text("dr_send_tip", "消耗1次授权，立即收到日报消息", "text-[21rpx] text-white opacity-90 text-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).Build(),
					).Build(),
					// 3. 白底「数据概览」大卡片（2 枚紫蓝渐变主格 + 分类增量统计胶囊）
					S2View(
						"dr_overview_card",
						"flex flex-col bg-white rounded-[24rpx] p-[26rpx] mb-[26rpx] shadow-md",
						S2Text("dr_ov_t", "数据概览", "text-[30rpx] font-bold text-[#101114] mb-[18rpx]").Build(),
						S2View(
							"dr_kpi_grid",
							"grid grid-cols-2 gap-[16rpx] mb-[22rpx]",
							S2View("dr_ov_1", "rounded-[18rpx] bg-[linear-gradient(135deg,#667eea,#764ba2)] py-[28rpx] px-[16rpx] flex flex-col items-center gap-[8rpx]",
								S2Text("dr_ov_1v", "{{$data.report.total_favorites | default:'0'}}", "text-[48rpx] font-bold text-white leading-[1.1]").Build(),
								S2Text("dr_ov_1k", "总收藏数", "text-[23rpx] text-white opacity-90").Build(),
							).Build(),
							S2View("dr_ov_2", "rounded-[18rpx] bg-[linear-gradient(135deg,#667eea,#764ba2)] py-[28rpx] px-[16rpx] flex flex-col items-center gap-[8rpx]",
								S2Text("dr_ov_2v", "{{$data.report.total_yesterday_play_formatted | default:$data.report.total_yesterday_play | default:$data.report.yesterday_play | default:'0'}}", "text-[48rpx] font-bold text-white leading-[1.1]").Build(),
								S2Text("dr_ov_2k", "昨日总增量", "text-[23rpx] text-white opacity-90").Build(),
							).Build(),
						).Build(),
						S2Text("dr_cat_t", "分类增量统计", "text-[25rpx] text-[#666666] mb-[14rpx]").Build(),
						S2View(
							"dr_cat_grid",
							"grid grid-cols-2 gap-[14rpx]",
							S2View("dr_cat_song", "flex flex-row items-center justify-between bg-[#f8f9fb] rounded-[12rpx] px-[18rpx] py-[16rpx] border-l-[6rpx] border-l-[#667eea]",
								S2Text("dr_cat_song_k", "🎵 歌曲", "text-[24rpx] text-[#333333]").Build(),
								S2Text("dr_cat_song_v", "+{{$data.report.song_total_play_formatted | default:$data.report.song_total_play | default:'0'}}", "text-[26rpx] font-bold text-[#07c160]").Build(),
							).Build(),
							S2View("dr_cat_pl", "flex flex-row items-center justify-between bg-[#f8f9fb] rounded-[12rpx] px-[18rpx] py-[16rpx] border-l-[6rpx] border-l-[#667eea]",
								S2Text("dr_cat_pl_k", "💿 歌单", "text-[24rpx] text-[#333333]").Build(),
								S2Text("dr_cat_pl_v", "+{{$data.report.playlist_total_increment_formatted | default:$data.report.playlist_total_increment | default:$data.report.total_increment | default:'0'}}", "text-[26rpx] font-bold text-[#07c160]").Build(),
							).Build(),
							S2View("dr_cat_art", "flex flex-row items-center justify-between bg-[#f8f9fb] rounded-[12rpx] px-[18rpx] py-[16rpx] border-l-[6rpx] border-l-[#667eea]",
								S2Text("dr_cat_art_k", "🎤 歌手", "text-[24rpx] text-[#333333]").Build(),
								S2Text("dr_cat_art_v", "+{{$data.report.artist_total_play_formatted | default:$data.report.artist_total_play | default:'0'}}", "text-[26rpx] font-bold text-[#07c160]").Build(),
							).WithVisibleWhen(map[string]interface{}{"path": "$data.report.artist_count", "gt": 0}).Build(),
							S2View("dr_cat_upl", "flex flex-row items-center justify-between bg-[#f8f9fb] rounded-[12rpx] px-[18rpx] py-[16rpx] border-l-[6rpx] border-l-[#667eea]",
								S2Text("dr_cat_upl_k", "👤 用户歌单", "text-[24rpx] text-[#333333]").Build(),
								S2Text("dr_cat_upl_v", "+{{$data.report.user_playlist_total_increment_formatted | default:$data.report.user_playlist_total_increment | default:'0'}}", "text-[26rpx] font-bold text-[#07c160]").Build(),
							).WithVisibleWhen(map[string]interface{}{"path": "$data.report.user_playlist_count", "gt": 0}).Build(),
						).Build(),
					).Build(),
					// 4. 歌曲收藏分组（仅非空显示）
					S2View(
						"dr_songs_sec",
						"flex flex-col mb-[22rpx]",
						S2View("dr_songs_hdr", "flex flex-row items-center justify-between mb-[14rpx] px-[6rpx]",
							S2Text("dr_songs_t", "歌曲收藏", "text-[30rpx] font-bold text-white").Build(),
							S2Text("dr_songs_cnt", "{{$data.report.song_count | default:'0'}}首", "px-[16rpx] py-[4rpx] rounded-full bg-[rgba(255,255,255,0.22)] text-white text-[22rpx]").Build(),
						).Build(),
						S2For("dr_songs_for", "{{$data.report.songs}}", "flex flex-col gap-[12rpx]",
							S2View("dr_song_card", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[24rpx] py-[20rpx] shadow-sm",
								S2View("dr_song_l", "flex flex-col flex-1 overflow-hidden gap-[6rpx]",
									S2Text("dr_song_n", "{{$item.song_name | default:$item.name}}", "text-[28rpx] font-semibold text-[#101114] truncate").Build(),
									S2Text("dr_song_a", "{{$item.artist_name | default:'未知歌手'}}", "text-[22rpx] text-[#8e8e93] truncate").Build(),
								).Build(),
								S2Text("dr_song_v", "{{$item.yesterday_play_text | default:'+0'}}", "text-[28rpx] font-bold text-[#07c160] shrink-0 ml-[16rpx]").Build(),
							).WithActiveTW("opacity-85").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.report.songs", "length_gt": 0}).Build(),
					// 5. 歌单收藏分组（仅非空显示）
					S2View(
						"dr_pl_sec",
						"flex flex-col mb-[22rpx]",
						S2View("dr_pl_hdr", "flex flex-row items-center justify-between mb-[14rpx] px-[6rpx]",
							S2Text("dr_pl_t", "歌单收藏", "text-[30rpx] font-bold text-white").Build(),
							S2Text("dr_pl_cnt", "{{$data.report.playlist_count | default:'0'}}个", "px-[16rpx] py-[4rpx] rounded-full bg-[rgba(255,255,255,0.22)] text-white text-[22rpx]").Build(),
						).Build(),
						S2For("dr_pl_for", "{{$data.report.playlists}}", "flex flex-col gap-[12rpx]",
							S2View("dr_pl_card", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[24rpx] py-[20rpx] shadow-sm gap-[16rpx]",
								S2Image("dr_pl_cov", "{{$item.cover_img_url}}", "w-[80rpx] h-[80rpx] rounded-[12rpx] bg-[#eef1f6] shrink-0 overflow-hidden").
									WithVisibleWhen(map[string]interface{}{"path": "$item.cover_img_url", "neq": ""}).Build(),
								S2View("dr_pl_l", "flex flex-col flex-1 overflow-hidden gap-[6rpx]",
									S2Text("dr_pl_n", "{{$item.playlist_name | default:$item.name}}", "text-[28rpx] font-semibold text-[#101114] truncate").Build(),
									S2Text("dr_pl_c", "by {{$item.creator_name}}", "text-[22rpx] text-[#8e8e93] truncate").
										WithVisibleWhen(map[string]interface{}{"path": "$item.creator_name", "neq": ""}).Build(),
								).Build(),
								S2Text("dr_pl_v", "{{$item.increment_text | default:'+0'}}", "text-[28rpx] font-bold text-[#07c160] shrink-0").Build(),
							).WithActiveTW("opacity-85").WithAction(gttNavAction("playlist_analysis", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.report.playlists", "length_gt": 0}).Build(),
					// 6. 歌手收藏分组（仅非空显示）
					S2View(
						"dr_art_sec",
						"flex flex-col mb-[22rpx]",
						S2View("dr_art_hdr", "flex flex-row items-center justify-between mb-[14rpx] px-[6rpx]",
							S2Text("dr_art_t", "歌手收藏", "text-[30rpx] font-bold text-white").Build(),
							S2Text("dr_art_cnt", "{{$data.report.artist_count | default:'0'}}位", "px-[16rpx] py-[4rpx] rounded-full bg-[rgba(255,255,255,0.22)] text-white text-[22rpx]").Build(),
						).Build(),
						S2For("dr_art_for", "{{$data.report.artists}}", "flex flex-col gap-[12rpx]",
							S2View("dr_art_card", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[24rpx] py-[20rpx] shadow-sm",
								S2Text("dr_art_n", "{{$item.artist_name | default:$item.name}}", "text-[28rpx] font-semibold text-[#101114] flex-1 truncate").Build(),
								S2Text("dr_art_v", "{{$item.yesterday_play_text | default:'+0'}}", "text-[28rpx] font-bold text-[#07c160] shrink-0 ml-[16rpx]").Build(),
							).WithActiveTW("opacity-85").WithAction(gttNavAction("artist_search", map[string]interface{}{"artist_id": "$item.artist_id", "q": "$item.artist_id"})).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.report.artists", "length_gt": 0}).Build(),
					// 7. 用户歌单收藏分组（仅非空显示）
					S2View(
						"dr_upl_sec",
						"flex flex-col mb-[22rpx]",
						S2View("dr_upl_hdr", "flex flex-row items-center justify-between mb-[14rpx] px-[6rpx]",
							S2Text("dr_upl_t", "用户歌单收藏", "text-[30rpx] font-bold text-white").Build(),
							S2Text("dr_upl_cnt", "{{$data.report.user_playlist_count | default:'0'}}位", "px-[16rpx] py-[4rpx] rounded-full bg-[rgba(255,255,255,0.22)] text-white text-[22rpx]").Build(),
						).Build(),
						S2For("dr_upl_for", "{{$data.report.user_playlists}}", "flex flex-col gap-[12rpx]",
							S2View("dr_upl_card", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[24rpx] py-[20rpx] shadow-sm",
								S2Text("dr_upl_n", "{{$item.nickname | default:$item.name}}", "text-[28rpx] font-semibold text-[#101114] flex-1 truncate").Build(),
								S2Text("dr_upl_v", "{{$item.increment_text | default:'+0'}}", "text-[28rpx] font-bold text-[#07c160] shrink-0 ml-[16rpx]").Build(),
							).WithActiveTW("opacity-85").WithAction(gttNavAction("user_search", map[string]interface{}{"user_id": "$item.user_id", "q": "$item.user_id"})).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.report.user_playlists", "length_gt": 0}).Build(),
				).Build(),
			},
		},

		// 25. playlist_advanced_analysis（歌单高级分析 · 1:1 复刻原版：日期选框 + 歌单头 + 简介 + 3大图表[汇总对数柱/4线趋势/4柱增量] + 每日歌曲排名变化折叠卡）
		{
			PageID: "playlist_advanced_analysis",
			Title:  "歌单高级分析",
			DataSources: []models.PageDataSource{
				{Key: "adv", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist/analyze_advanced", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.is_vip", Eq: true}, Query: map[string]interface{}{
					"id":         "{{$query.playlist_id | default:$query.id | default:$query.q}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 顶部居中日期范围选择白卡（绿字日期胶囊 + 至）
				S2View(
					"paa_date_row",
					"flex flex-row items-center justify-center gap-[20rpx] bg-white rounded-[20rpx] px-[24rpx] py-[22rpx] shadow-sm mb-[16rpx]",
					S2Picker("paa_start_picker", "date", "paa_start_date", "px-[24rpx] py-[10rpx] rounded-[12rpx] bg-[#f2f4f7]",
						S2Text("paa_start_lbl", "{{$state.paa_start_date | default:'"+defaultStartDate+"'}}", "text-[27rpx] font-semibold text-[#07c160]").Build(),
					).WithProps(map[string]interface{}{"end": defaultEndDate}).
						WithAction(gttQueryAction("/mini_analysis/u/playlist/analyze_advanced", "GET", map[string]interface{}{
							"id":         "{{$query.playlist_id | default:$query.id | default:$query.q}}",
							"start_date": "{{$state.paa_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.paa_end_date | default:'" + defaultEndDate + "'}}",
						}, "adv", true)).Build(),
					S2Text("paa_date_sep", "至", "text-[26rpx] text-[#666666]").Build(),
					S2Picker("paa_end_picker", "date", "paa_end_date", "px-[24rpx] py-[10rpx] rounded-[12rpx] bg-[#f2f4f7]",
						S2Text("paa_end_lbl", "{{$state.paa_end_date | default:'"+defaultEndDate+"'}}", "text-[27rpx] font-semibold text-[#07c160]").Build(),
					).WithProps(map[string]interface{}{"end": defaultEndDate}).
						WithAction(gttQueryAction("/mini_analysis/u/playlist/analyze_advanced", "GET", map[string]interface{}{
							"id":         "{{$query.playlist_id | default:$query.id | default:$query.q}}",
							"start_date": "{{$state.paa_start_date | default:'" + defaultStartDate + "'}}",
							"end_date":   "{{$state.paa_end_date | default:'" + defaultEndDate + "'}}",
						}, "adv", true)).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// 2. VIP 解锁区（1:1 对齐原版完整 6 块内容）
				S2View(
					"paa_ret_unlocked",
					"flex flex-col w-full",
					// 2A. 歌单头部信息白卡（左方图 + 右歌单名 + 创建者头像/名）
					S2View(
						"paa_hdr_card",
						"flex flex-row items-center gap-[20rpx] bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Image("paa_cover", "{{$data.adv.cover_img_url}}", "w-[140rpx] h-[140rpx] rounded-[14rpx] bg-[#eef1f6] shrink-0 overflow-hidden").
							WithProps(map[string]interface{}{"fallback_text": "♪"}).Build(),
						S2View(
							"paa_hdr_meta",
							"flex flex-col flex-1 overflow-hidden gap-[10rpx]",
							S2Text("paa_name", "{{$data.adv.playlist_name | default:'歌单高级分析'}}", "text-[30rpx] font-bold text-[#101114] leading-[1.35]").Build(),
							S2View("paa_creator_row", "flex flex-row items-center gap-[10rpx]",
								S2Image("paa_creator_ava", "{{$data.adv.creator_avatar}}", "w-[36rpx] h-[36rpx] rounded-full bg-[#eef1f6] shrink-0").
									WithVisibleWhen(map[string]interface{}{"path": "$data.adv.creator_avatar", "neq": ""}).Build(),
								S2Text("paa_creator_ok", "{{$data.adv.creator_name}} ›", "text-[24rpx] text-[#1677ff] truncate").
									WithVisibleWhen(map[string]interface{}{
										"and": []interface{}{
											map[string]interface{}{"path": "$data.adv.create_user_id", "neq": ""},
											map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "eq": true},
										},
									}).
									WithAction(gttPiggyback(gttNavAction("user_search", map[string]interface{}{"user_id": "{{$data.adv.create_user_id}}", "q": "{{$data.adv.create_user_id}}"}))).Build(),
								S2Text("paa_creator_lock", "{{$data.adv.creator_name}} ›", "text-[24rpx] text-[#1677ff] truncate").
									WithVisibleWhen(map[string]interface{}{
										"and": []interface{}{
											map[string]interface{}{"path": "$data.adv.create_user_id", "neq": ""},
											map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "neq": true},
										},
									}).
									WithAction(gttOpenVIPModalAction()).Build(),
								S2Text("paa_creator_name", "{{$data.adv.creator_name}}", "text-[24rpx] text-[#666666] truncate").
									WithVisibleWhen(map[string]interface{}{"path": "$data.adv.create_user_id", "eq": ""}).Build(),
							).WithVisibleWhen(map[string]interface{}{"path": "$data.adv.creator_name", "neq": ""}).Build(),
						).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.adv.playlist_name", "neq": ""}).Build(),
					// 2B. 歌单简介白卡
					S2View(
						"paa_desc_card",
						"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[20rpx] shadow-sm mb-[16rpx]",
						S2Text("paa_desc_txt", "{{$data.adv.description}}", "text-[24rpx] text-[#444444] leading-[1.55]").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.adv.description", "neq": ""}).Build(),
					// 2C. 核心数据总览（汇总）对数柱状图
					S2View(
						"paa_total_card",
						"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("paa_total_t", "核心数据总览（汇总）", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
						S2Chart("paa_total_chart", "bar", "w-full").WithProps(map[string]interface{}{
							"height":  200,
							"y_scale": "log",
							"x_axis":  "{{$data.adv.total_core_x_axis}}",
							"series":  "{{$data.adv.total_core_series}}",
						}).Build(),
					).Build(),
					// 2D. 数据趋势（4 条折线图）
					S2View(
						"paa_trend_card",
						"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("paa_trend_t", "数据趋势", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
						S2Chart("paa_trend_chart", "line", "w-full").WithProps(map[string]interface{}{
							"height":      210,
							"show_legend": true,
							"x_axis":      "{{$data.adv.dates}}",
							"series":      "{{$data.adv.series}}",
						}).Build(),
					).Build(),
					// 2E. 增量趋势（4 组柱状图，至少 2 天快照时显示）
					S2View(
						"paa_incr_card",
						"bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("paa_incr_t", "增量趋势", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
						S2Chart("paa_incr_chart", "bar", "w-full").WithProps(map[string]interface{}{
							"height":      210,
							"show_legend": true,
							"x_axis":      "{{$data.adv.incr_dates}}",
							"series":      "{{$data.adv.incr_series}}",
						}).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.adv.has_increment_chart", "eq": true}).Build(),
					// 2F. 每日歌曲排名变化折叠列表（默认展开最新一天，点击日期头可切换展开天）
					S2View(
						"paa_changes_card",
						"flex flex-col bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
						S2Text("paa_changes_t", "每日歌曲排名变化", "text-[30rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
						S2For(
							"paa_days_for",
							"{{$data.adv.daily_track_changes}}",
							"flex flex-col w-full gap-[12rpx]",
							S2View(
								"paa_day_box",
								"flex flex-col rounded-[16rpx] border-[1rpx] border-[#eef0f4] overflow-hidden",
								S2View(
									"paa_day_hdr",
									"flex flex-row items-center justify-between bg-[#f8f9fb] px-[20rpx] py-[18rpx]",
									S2Text("paa_day_dt", "{{$item.date}}（{{$item.track_count}}首）", "text-[26rpx] font-semibold text-[#101114]").Build(),
									S2Text("paa_day_arr", "展开/切换 ▾", "text-[22rpx] text-[#1677ff]").Build(),
								).WithActiveTW("opacity-75").WithAction(&models.BlockAction{
									Type:    "set_state",
									Payload: map[string]interface{}{"key": "paa_open_date", "value": "$item.date"},
								}).Build(),
								S2View(
									"paa_day_tracks",
									"flex flex-col px-[16rpx] py-[8rpx] bg-white",
									S2For(
										"paa_tr_for",
										"{{$item.tracks}}",
										"flex flex-col w-full",
										S2View(
											"paa_tr_row",
											"flex flex-row items-center justify-between py-[14rpx] border-b-[1rpx] border-[#f2f3f5] gap-[12rpx]",
											S2Text("paa_tr_rank", "{{$item.rank}}", "w-[44rpx] text-[24rpx] text-[#8e8e93] text-center shrink-0").Build(),
											S2View(
												"paa_tr_info",
												"flex flex-col flex-1 overflow-hidden gap-[2rpx]",
												S2Text("paa_tr_name", "{{$item.name}}", "text-[26rpx] font-medium text-[#101114] truncate").Build(),
												S2Text("paa_tr_art", "{{$item.artists}}", "text-[21rpx] text-[#8e8e93] truncate").Build(),
											).Build(),
											S2Text("paa_tr_chg", "{{$item.change_text}}", "px-[12rpx] py-[4rpx] rounded-[8rpx] bg-[#f2f3f5] text-[#666666] text-[21rpx] font-semibold shrink-0").
												WithCondTW(&models.ConditionRule{Path: "$item.change_type", Eq: "new"}, "bg-[#e8f8ef] text-[#07c160]").
												WithCondTW(&models.ConditionRule{Path: "$item.change_type", Eq: "up"}, "bg-[#e8f8ef] text-[#07c160]").
												WithCondTW(&models.ConditionRule{Path: "$item.change_type", Eq: "down"}, "bg-[#fff1f0] text-[#ff4d4f]").
												WithCondTW(&models.ConditionRule{Path: "$item.change_type", Eq: "removed"}, "bg-[#fff1f0] text-[#cf1322]").Build(),
										).WithActiveTW("bg-[#f5f5f7]").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
									).Build(),
								).WithVisibleWhen(map[string]interface{}{
									"or": []interface{}{
										map[string]interface{}{"path": "$state.paa_open_date", "eq": "$item.date"},
										map[string]interface{}{
											"and": []interface{}{
												map[string]interface{}{"path": "$state.paa_open_date", "exists": false},
												map[string]interface{}{"path": "$index", "eq": 0},
											},
										},
									},
								}).Build(),
							).Build(),
						).WithEmptyNode(
							S2View("paa_days_empty", "py-[32rpx] flex items-center justify-center",
								S2Text("paa_days_empty_t", "该时段暂无歌单快照记录", "text-[24rpx] text-[#8e8e93]").Build(),
							).Build(),
						).Build(),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// 3. 非 VIP 锁屏卡片
				S2View(
					"paa_ret_locked",
					"flex flex-col items-center justify-center bg-white rounded-[22rpx] p-[36rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
					S2Icon("paa_lock_ico", "shield", "w-[48rpx] h-[48rpx] text-[#ff9f0a] mb-[12rpx]").Build(),
					S2Text("paa_lock_t", "歌单高级分析仅 VIP 可见", "text-[26rpx] font-semibold text-[#101114] mb-[16rpx]").Build(),
					S2Button("paa_lock_btn", "申请开通 VIP", "px-[40rpx] h-[68rpx] rounded-full bg-[#07c160] text-white text-[24rpx] font-semibold flex items-center justify-center").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
				gttVIPServiceModal("paa", "申请开通歌推推数据 VIP"),
			},
		},

		// 26. song_trace（歌曲溯源 · 1:1 复刻 b3_orig_song_trace 极简白卡栈 + 浅橙方角剩余次数 + 预填输入框 + 双日期 + 微信绿运行按钮）
		{
			PageID: "song_trace",
			Title:  "歌曲溯源",
			DataSources: []models.PageDataSource{
				{Key: "trace_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/song_trace_report/status", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"song_id": "{{$query.song_id}}", "work_id": "{{$query.work_id}}"}},
			},
			Blocks: []models.BlockItem{
				// 1. 顶部白底剩余次数卡片（左标题说明 + 右浅橙方角次数徽章，点击弹客服）
				S2View(
					"st_quota_card",
					"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm",
					S2View("st_quota_l", "flex flex-col gap-[8rpx]",
						S2Text("st_quota_t", "溯源报告", "text-[32rpx] font-bold text-[#101114]").Build(),
						S2Text("st_quota_k", "按选择日期数扣次数", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
					S2View(
						"st_quota_badge",
						"w-[168rpx] py-[16rpx] rounded-[14rpx] bg-[#fff7e6] border-[1rpx] border-[#ffe7ba] flex flex-col items-center justify-center shrink-0",
						S2Text("st_quota_v", "{{$data.trace_status.available_report_count | default:'0'}}", "text-[38rpx] font-bold text-[#d97706] leading-[1.15]").Build(),
						S2Text("st_quota_sub", "剩余次数", "text-[21rpx] text-[#d97706] mt-[4rpx]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 2. 歌曲链接或 ID 输入白卡（自动预填 $query.song_id + 清除按钮）
				S2View(
					"st_input_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm gap-[16rpx]",
					S2Text("st_input_t", "歌曲链接或ID", "text-[28rpx] font-semibold text-[#101114]").Build(),
					S2View(
						"st_input_box",
						"flex flex-row items-center bg-[#f5f6f8] rounded-[14rpx] px-[20rpx] h-[84rpx] gap-[12rpx]",
						S2Input("st_song_input", "trace_song_id", "请输入歌曲 ID 或粘贴分享链接", "flex-1 h-[84rpx] bg-transparent text-[27rpx] text-[#101114]").
							WithProps(map[string]interface{}{"value": "{{$state.trace_song_id | default:$query.song_id | default:$query.work_id}}"}).Build(),
						S2View("st_clear_btn", "w-[40rpx] h-[40rpx] rounded-full bg-[#e5e7eb] flex items-center justify-center shrink-0",
							S2Text("st_clear_x", "×", "text-[24rpx] text-[#666666]").Build(),
						).WithActiveTW("opacity-70").WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "trace_song_id", "value": ""},
						}).Build(),
					).Build(),
				).Build(),
				// 3. 选择日期范围白卡（开始 / 结束双浅灰选框）
				S2View(
					"st_date_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm gap-[16rpx]",
					S2Text("st_date_t", "选择日期范围", "text-[28rpx] font-semibold text-[#101114]").Build(),
					S2View(
						"st_date_row",
						"grid grid-cols-2 gap-[16rpx]",
						S2Picker("st_start_date", "date", "start_date", "flex flex-row items-center justify-between bg-[#f5f6f8] rounded-[14rpx] px-[20rpx] py-[18rpx]",
							S2View("st_start_col", "flex flex-col gap-[6rpx]",
								S2Text("st_start_k", "开始", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("st_start_lbl", "{{$state.start_date | default:'"+defaultEndDate+"'}}", "text-[27rpx] font-semibold text-[#101114]").Build(),
							).Build(),
							S2Icon("st_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithProps(map[string]interface{}{"end": defaultEndDate}).Build(),
						S2Picker("st_end_date", "date", "end_date", "flex flex-row items-center justify-between bg-[#f5f6f8] rounded-[14rpx] px-[20rpx] py-[18rpx]",
							S2View("st_end_col", "flex flex-col gap-[6rpx]",
								S2Text("st_end_k", "结束", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("st_end_lbl", "{{$state.end_date | default:'"+defaultEndDate+"'}}", "text-[27rpx] font-semibold text-[#101114]").Build(),
							).Build(),
							S2Icon("st_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithProps(map[string]interface{}{"end": defaultEndDate}).Build(),
					).Build(),
				).Build(),
				// 4. 本次选择摘要白卡
				S2View(
					"st_sel_card",
					"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[28rpx] py-[22rpx] mb-[18rpx] shadow-sm",
					S2View("st_sel_l", "flex flex-col gap-[6rpx]",
						S2Text("st_sel_k", "本次选择", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("st_sel_v", "{{$state.start_date | default:'"+defaultEndDate+"'}} 至 {{$state.end_date | default:'"+defaultEndDate+"'}}", "text-[27rpx] font-bold text-[#101114]").Build(),
					).Build(),
					S2Text("st_sel_cost", "按天数扣次", "px-[18rpx] py-[8rpx] rounded-[10rpx] bg-[#edf4ff] text-[#1677ff] text-[22rpx] font-semibold shrink-0").Build(),
				).Build(),
				// 5. 运行溯源报告白卡（微信绿按钮）
				S2View(
					"st_run_card",
					"bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm",
					S2Button("st_run_btn", "运行溯源报告", "w-full h-[84rpx] rounded-[14rpx] bg-[#07c160] text-white text-[28rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-85").
						WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/song_trace_report/create", map[string]interface{}{
							"song_id":    "{{$state.trace_song_id | default:$query.song_id | default:$query.work_id}}",
							"start_date": "{{$state.start_date | default:'" + defaultEndDate + "'}}",
							"end_date":   "{{$state.end_date | default:'" + defaultEndDate + "'}}",
						}, "", false,
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "溯源报告任务已创建"}},
							*gttQueryAction("/mini_analysis/u/song_trace_report/status", "GET", map[string]interface{}{"song_id": "{{$state.trace_song_id | default:$query.song_id | default:$query.work_id}}"}, "trace_status", true),
						))).Build(),
				).Build(),
				// 6. 近 30 天历史溯源报告白卡（中文状态与北京时间）
				S2View(
					"st_hist_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm",
					S2Text("st_hist_hdr", "近30天报告", "text-[28rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
					S2For("st_hist_for", "{{$data.trace_status.reports}}", "flex flex-col w-full gap-[12rpx]",
						S2View("st_hist_row", "flex flex-row items-center justify-between bg-[#fafbfc] rounded-[14rpx] px-[20rpx] py-[18rpx] border-[1rpx] border-[#f0f2f5]",
							S2View("st_hist_l", "flex flex-col flex-1 overflow-hidden gap-[4rpx]",
								S2Text("st_hist_n", "{{$item.song_name | default:'歌曲溯源报告'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
								S2Text("st_hist_t", "{{$item.date_text | default:'-'}} · 命中{{$item.playlist_source_count | default:'0'}}个歌单", "text-[22rpx] text-[#8e8e93] truncate").Build(),
								S2Text("st_hist_exp", "过期: {{$item.expire_time_text | default:'-'}}", "text-[20rpx] text-[#999999]").Build(),
							).Build(),
							S2View("st_hist_r", "flex flex-col items-end gap-[6rpx] shrink-0 ml-[12rpx]",
								S2Text("st_hist_st", "{{$item.status_text | default:'已生成'}}", "text-[22rpx] text-[#07c160] font-semibold").Build(),
								S2Text("st_hist_arr", "详情 ›", "text-[22rpx] text-[#1677ff]").Build(),
							).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("song_trace_report_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
					).WithEmptyNode(
						S2View("st_hist_empty", "py-[36rpx] flex items-center justify-center",
							S2Text("st_hist_empty_t", "暂无溯源记录", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).Build(),
				gttVIPServiceModal("st", "申请增加溯源报告次数"),
			},
		},

		// 27. song_trace_report_detail（单曲追踪报告详情 · 1:1 复刻原版歌曲主卡 + 3 项统计 + 命中歌单列表 + 下载）
		{
			PageID: "song_trace_report_detail",
			Title:  "溯源报告详情",
			DataSources: []models.PageDataSource{
				{Key: "trace_detail", Upstream: "gtt_analytics", Path: "/mini_analysis/song_trace_report/detail", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"report_id": "{{$query.report_id}}"}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 歌曲主卡（歌名支持回跳歌曲详情，多歌手芯片支持逐一跳转歌手聚合分析）
				S2View(
					"strd_hdr_card",
					"flex flex-col bg-white rounded-[20rpx] p-[28rpx] shadow-sm mb-[16rpx] gap-[8rpx]",
					S2View("strd_title_row", "flex flex-row items-center justify-between gap-[12rpx]",
						S2Text("strd_name", "{{$data.trace_detail.song_name | default:'单曲溯源报告'}}", "text-[34rpx] font-bold text-[#101114] flex-1 truncate").Build(),
						S2Text("strd_song_go", "歌曲详情 ›", "text-[23rpx] font-medium text-[#1677ff] shrink-0").
							WithVisibleWhen(map[string]interface{}{"path": "$data.trace_detail.song_id", "neq": ""}).
							WithActiveTW("opacity-75").
							WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "{{$data.trace_detail.song_id}}"})).Build(),
					).Build(),
					gttArtistChipsBlock("strd", "$data.trace_detail.artist_items", "{{$data.trace_detail.artist_name}}", "justify-start mt-[4rpx]"),
					S2Text("strd_date", "报告日期：{{$data.trace_detail.date_text | default:'-'}}", "text-[23rpx] text-[#8e8e93]").Build(),
				).Build(),
				// 2. 溯源统计 3 格白卡
				S2View(
					"strd_stats_card",
					"grid grid-cols-3 gap-[12rpx] bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[16rpx]",
					S2View("strd_s1", "bg-[#f8f9fb] rounded-[14rpx] py-[18rpx] flex flex-col items-center gap-[4rpx]",
						S2Text("strd_s1v", "{{$data.trace_detail.source_count | default:'0'}}", "text-[32rpx] font-bold text-[#1677ff]").Build(),
						S2Text("strd_s1k", "命中歌单", "text-[21rpx] text-[#8e8e93]").Build(),
					).Build(),
					S2View("strd_s2", "bg-[#f2fbf6] rounded-[14rpx] py-[18rpx] flex flex-col items-center gap-[4rpx]",
						S2Text("strd_s2v", "{{$data.trace_detail.estimated_traffic | default:'0'}}", "text-[32rpx] font-bold text-[#07c160]").Build(),
						S2Text("strd_s2k", "预估流量", "text-[21rpx] text-[#8e8e93]").Build(),
					).Build(),
					S2View("strd_s3", "bg-[#f8f9fb] rounded-[14rpx] py-[18rpx] flex flex-col items-center gap-[4rpx]",
						S2Text("strd_s3v", "{{$data.trace_detail.total_daily_increment | default:'0'}}", "text-[32rpx] font-bold text-[#ff7a00]").Build(),
						S2Text("strd_s3k", "歌单总增量", "text-[21rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
				// 3. 命中歌单来源列表
				S2View(
					"strd_list_card",
					"flex flex-col bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("strd_list_t", "命中歌单来源明细", "text-[28rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
					S2For("strd_for", "{{$data.trace_detail.records}}", "flex flex-col w-full gap-[12rpx]",
						S2View("strd_row", "flex flex-row items-center justify-between bg-[#fafbfc] rounded-[14rpx] p-[18rpx] border-[1rpx] border-[#f0f2f5]",
							S2View("strd_l", "flex flex-col flex-1 overflow-hidden gap-[4rpx]",
								S2Text("strd_pl_n", "{{$item.source | default:$item.name | default:'歌单'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
								S2Text("strd_pl_m", "{{$item.report_date | default:'-'}} · 歌单内排名 #{{$item.rank | default:'-'}}", "text-[21rpx] text-[#8e8e93]").Build(),
							).Build(),
							S2View("strd_r", "flex flex-col items-end gap-[4rpx] shrink-0 ml-[12rpx]",
								S2Text("strd_pl_inc", "日增 {{$item.daily_increment_text | default:'0'}}", "text-[24rpx] font-bold text-[#07c160]").Build(),
								S2Text("strd_pl_tr", "预估 {{$item.predicted_traffic_text | default:'0'}}", "text-[21rpx] text-[#1677ff]").Build(),
							).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_analysis", map[string]interface{}{"playlist_id": "$item.playlist_id"})).Build(),
					).WithEmptyNode(
						S2View("strd_empty", "py-[32rpx] flex items-center justify-center",
							S2Text("strd_empty_t", "暂无命中歌单明细", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).Build(),
				S2Button("strd_download", "下载溯源报告 JSON", "w-full h-[84rpx] rounded-[14rpx] bg-[#07c160] text-white text-[28rpx] font-semibold flex items-center justify-center").
					WithActiveTW("opacity-85").
					WithAction(&models.BlockAction{Type: "download_file", Payload: map[string]interface{}{
						"url":      "/api/v1/data/download?upstream=gtt_analytics&path=/mini_analysis/song_trace_report/download&report_id={{$query.report_id}}",
						"filename": "song_trace_report.json",
					}}).Build(),
				gttVIPServiceModal("strd", "申请开通歌手数据分析"),
			},
		},

		// 28. playlist_export（歌单数据导出 · 1:1 复刻 b3_orig_playlist_export 极简白卡栈 + 浅橙方角剩余次数 + 预填 + 微信绿按钮）
		{
			PageID: "playlist_export",
			Title:  "歌单数据导出",
			DataSources: []models.PageDataSource{
				{Key: "exports", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist_export/status", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"playlist_id": "{{$query.playlist_id}}"}},
			},
			Blocks: []models.BlockItem{
				// 1. 顶部白底剩余次数卡片
				S2View(
					"pe_quota_card",
					"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm",
					S2View("pe_quota_l", "flex flex-col gap-[8rpx]",
						S2Text("pe_quota_t", "歌单数据导出", "text-[32rpx] font-bold text-[#101114]").Build(),
						S2Text("pe_quota_k", "按选择日期数扣次数", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
					S2View(
						"pe_quota_badge",
						"w-[168rpx] py-[16rpx] rounded-[14rpx] bg-[#fff7e6] border-[1rpx] border-[#ffe7ba] flex flex-col items-center justify-center shrink-0",
						S2Text("pe_quota_v", "{{$data.exports.available_export_count | default:'0'}}", "text-[38rpx] font-bold text-[#d97706] leading-[1.15]").Build(),
						S2Text("pe_quota_sub", "剩余次数", "text-[21rpx] text-[#d97706] mt-[4rpx]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 2. 歌单链接或 ID 输入白卡（自动预填 $query.playlist_id + 清除按钮）
				S2View(
					"pe_input_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm gap-[16rpx]",
					S2Text("pe_input_t", "歌单链接或ID", "text-[28rpx] font-semibold text-[#101114]").Build(),
					S2View(
						"pe_input_box",
						"flex flex-row items-center bg-[#f5f6f8] rounded-[14rpx] px-[20rpx] h-[84rpx] gap-[12rpx]",
						S2Input("pe_playlist_input", "export_playlist_id", "请输入歌单 ID 或粘贴歌单链接", "flex-1 h-[84rpx] bg-transparent text-[27rpx] text-[#101114]").
							WithProps(map[string]interface{}{"value": "{{$state.export_playlist_id | default:$query.playlist_id | default:$query.id}}"}).Build(),
						S2View("pe_clear_btn", "w-[40rpx] h-[40rpx] rounded-full bg-[#e5e7eb] flex items-center justify-center shrink-0",
							S2Text("pe_clear_x", "×", "text-[24rpx] text-[#666666]").Build(),
						).WithActiveTW("opacity-70").WithAction(&models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "export_playlist_id", "value": ""},
						}).Build(),
					).Build(),
				).Build(),
				// 3. 选择日期范围白卡
				S2View(
					"pe_date_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm gap-[16rpx]",
					S2Text("pe_date_t", "选择日期范围", "text-[28rpx] font-semibold text-[#101114]").Build(),
					S2View(
						"pe_date_row",
						"grid grid-cols-2 gap-[16rpx]",
						S2Picker("pe_start_date", "date", "export_start_date", "flex flex-row items-center justify-between bg-[#f5f6f8] rounded-[14rpx] px-[20rpx] py-[18rpx]",
							S2View("pe_start_col", "flex flex-col gap-[6rpx]",
								S2Text("pe_start_k", "开始", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("pe_start_lbl", "{{$state.export_start_date | default:'"+defaultEndDate+"'}}", "text-[27rpx] font-semibold text-[#101114]").Build(),
							).Build(),
							S2Icon("pe_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithProps(map[string]interface{}{"end": defaultEndDate}).Build(),
						S2Picker("pe_end_date", "date", "export_end_date", "flex flex-row items-center justify-between bg-[#f5f6f8] rounded-[14rpx] px-[20rpx] py-[18rpx]",
							S2View("pe_end_col", "flex flex-col gap-[6rpx]",
								S2Text("pe_end_k", "结束", "text-[21rpx] text-[#8e8e93]").Build(),
								S2Text("pe_end_lbl", "{{$state.export_end_date | default:'"+defaultEndDate+"'}}", "text-[27rpx] font-semibold text-[#101114]").Build(),
							).Build(),
							S2Icon("pe_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
						).WithProps(map[string]interface{}{"end": defaultEndDate}).Build(),
					).Build(),
				).Build(),
				// 4. 生成数据导出按钮白卡（微信绿）
				S2View(
					"pe_run_card",
					"bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm",
					S2Button("pe_export_btn", "生成数据导出", "w-full h-[84rpx] rounded-[14rpx] bg-[#07c160] text-white text-[28rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-85").
						WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/playlist_export/create", map[string]interface{}{
							"playlist_id": "{{$state.export_playlist_id | default:$query.playlist_id | default:$query.id}}",
							"start_date":  "{{$state.export_start_date | default:'" + defaultEndDate + "'}}",
							"end_date":    "{{$state.export_end_date | default:'" + defaultEndDate + "'}}",
						}, "", false,
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "歌单导出任务已提交"}},
							*gttQueryAction("/mini_analysis/u/playlist_export/status", "GET", map[string]interface{}{"playlist_id": "{{$state.export_playlist_id | default:$query.playlist_id | default:$query.id}}"}, "exports", true),
						))).Build(),
				).Build(),
				// 5. 近 30 天导出记录白卡（中文状态与北京时间）
				S2View(
					"pe_hist_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] mb-[18rpx] shadow-sm",
					S2Text("pe_hist_hdr", "近30天导出", "text-[28rpx] font-bold text-[#101114] mb-[14rpx]").Build(),
					S2For("pe_hist_for", "{{$data.exports.tasks}}", "flex flex-col w-full gap-[12rpx]",
						S2View("pe_hist_row", "flex flex-row items-center justify-between bg-[#fafbfc] rounded-[14rpx] px-[20rpx] py-[18rpx] border-[1rpx] border-[#f0f2f5]",
							S2View("pe_hist_l", "flex flex-col flex-1 overflow-hidden gap-[4rpx]",
								S2Text("pe_hist_n", "{{$item.name | default:$item.task_name | default:$item.playlist_name | default:'歌单导出报告'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
								S2Text("pe_hist_t", "{{$item.date_text | default:'-'}} · {{$item.item_count | default:'0'}}条歌曲", "text-[22rpx] text-[#8e8e93] truncate").Build(),
								S2Text("pe_hist_exp", "过期: {{$item.expire_time_text | default:'-'}}", "text-[20rpx] text-[#999999]").Build(),
							).Build(),
							S2View("pe_hist_r", "flex flex-col items-end gap-[6rpx] shrink-0 ml-[12rpx]",
								S2Text("pe_hist_st", "{{$item.status_text | default:'已生成'}}", "text-[22rpx] text-[#07c160] font-semibold").Build(),
								S2Text("pe_hist_arr", "详情 ›", "text-[22rpx] text-[#1677ff]").Build(),
							).Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_export_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
					).WithEmptyNode(
						S2View("pe_hist_empty", "py-[36rpx] flex items-center justify-center",
							S2Text("pe_hist_empty_t", "暂无导出记录", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
				).Build(),
				gttVIPServiceModal("pe", "申请增加歌单导出次数"),
			},
		},

		// 29. playlist_export_detail（歌单导出详情 · 1:1 复刻原版歌单头 + 每日快照/增量网格 + 曲目列表 + 下载）
		{
			PageID: "playlist_export_detail",
			Title:  "歌单导出详情",
			DataSources: []models.PageDataSource{
				{Key: "export_detail", Upstream: "gtt_analytics", Path: "/mini_analysis/playlist_export/detail", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"report_id": "{{$query.report_id}}"}},
			},
			Blocks: []models.BlockItem{
				S2View(
					"ped_hdr_card",
					"flex flex-col bg-white rounded-[20rpx] p-[28rpx] shadow-sm mb-[16rpx] gap-[8rpx]",
					S2Text("ped_name", "{{$data.export_detail.playlist_name | default:$data.export_detail.task_name | default:'歌单数据导出'}}", "text-[34rpx] font-bold text-[#101114]").Build(),
					S2Text("ped_date", "导出日期：{{$data.export_detail.date_text | default:'-'}}", "text-[23rpx] text-[#8e8e93]").Build(),
				).Build(),
				S2For("ped_days_for", "{{$data.export_detail.formatted_days}}", "flex flex-col gap-[16rpx] mb-[18rpx]",
					S2View("ped_day_card", "flex flex-col bg-white rounded-[20rpx] p-[24rpx] shadow-sm gap-[14rpx]",
						S2View("ped_day_hdr", "flex flex-row items-center justify-between",
							S2Text("ped_day_dt", "{{$item.date}}", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("ped_day_cnt", "共 {{$item.track_count}} 首歌曲", "text-[22rpx] text-[#8e8e93]").Build(),
						).Build(),
						S2View("ped_day_grid", "grid grid-cols-2 gap-[10rpx]",
							S2View("ped_m1", "bg-[#f8f9fb] rounded-[12rpx] p-[14rpx] flex flex-col items-center", S2Text("ped_m1v", "{{$item.play_count_text}}", "text-[26rpx] font-bold text-[#101114]").Build(), S2Text("ped_m1k", "播放 (+{{$item.play_incr_text}})", "text-[20rpx] text-[#07c160]").Build()).Build(),
							S2View("ped_m2", "bg-[#f8f9fb] rounded-[12rpx] p-[14rpx] flex flex-col items-center", S2Text("ped_m2v", "{{$item.subscribed_text}}", "text-[26rpx] font-bold text-[#101114]").Build(), S2Text("ped_m2k", "订阅 (+{{$item.subscribed_incr_text}})", "text-[20rpx] text-[#07c160]").Build()).Build(),
							S2View("ped_m3", "bg-[#f8f9fb] rounded-[12rpx] p-[14rpx] flex flex-col items-center", S2Text("ped_m3v", "{{$item.share_text}}", "text-[26rpx] font-bold text-[#101114]").Build(), S2Text("ped_m3k", "分享 (+{{$item.share_incr_text}})", "text-[20rpx] text-[#07c160]").Build()).Build(),
							S2View("ped_m4", "bg-[#f8f9fb] rounded-[12rpx] p-[14rpx] flex flex-col items-center", S2Text("ped_m4v", "{{$item.comment_text}}", "text-[26rpx] font-bold text-[#101114]").Build(), S2Text("ped_m4k", "评论 (+{{$item.comment_incr_text}})", "text-[20rpx] text-[#07c160]").Build()).Build(),
						).Build(),
						S2For("ped_tr_for", "{{$item.tracks}}", "flex flex-col w-full",
							S2View("ped_tr_row", "flex flex-row items-center gap-[12rpx] py-[12rpx] border-t-[1rpx] border-[#f2f3f5]",
								S2Text("ped_tr_idx", "{{$item.index}}", "w-[40rpx] text-[22rpx] text-[#8e8e93] text-center shrink-0").Build(),
								S2View("ped_tr_meta", "flex flex-col flex-1 overflow-hidden",
									S2Text("ped_tr_n", "{{$item.name}}", "text-[25rpx] font-medium text-[#101114] truncate").Build(),
									S2Text("ped_tr_a", "{{$item.artists}}", "text-[21rpx] text-[#1677ff] truncate").Build(),
								).Build(),
							).WithActiveTW("bg-[#f5f5f7]").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
						).Build(),
					).Build(),
				).Build(),
				S2Button("ped_download", "下载导出文件 JSON", "w-full h-[84rpx] rounded-[14rpx] bg-[#07c160] text-white text-[28rpx] font-semibold flex items-center justify-center").
					WithActiveTW("opacity-85").
					WithAction(&models.BlockAction{Type: "download_file", Payload: map[string]interface{}{
						"url":      "/api/v1/data/download?upstream=gtt_analytics&path=/mini_analysis/playlist_export/download&report_id={{$query.report_id}}",
						"filename": "playlist_export.json",
					}}).Build(),
			},
		},

		// 30. artist_shield（歌手盾监控总览 · 严格前置 has_artist_shield 门控防 403 + 1:1 复刻 b3_orig_artist_shield）
		{
			PageID: "artist_shield",
			Title:  "歌手盾",
			DataSources: []models.PageDataSource{
				{Key: "shield_sub", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/subscription_status", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_artist_shield", Eq: true}},
				{Key: "shield", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/summary_report", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_artist_shield", Eq: true}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 无权限锁定态（1:1 对齐原版申请开通歌手盾服务引导，绝不盲发 403 请求）
				S2View(
					"ash_perm_lock",
					"flex flex-col items-center justify-center bg-white rounded-[24rpx] px-[36rpx] py-[56rpx] shadow-sm mb-[16rpx] gap-[18rpx]",
					S2Icon("ash_lock_ico", "shield", "w-[56rpx] h-[56rpx] text-[#5b6be1]").Build(),
					S2Text("ash_lock_t", "申请开通歌手盾服务", "text-[32rpx] font-bold text-[#101114] text-center").Build(),
					S2Text("ash_lock_desc", "7×24 小时实时监控保护歌手数据，每小时异常流量自动预警推送。", "text-[24rpx] text-[#666666] text-center leading-[1.5]").Build(),
					S2Button("ash_lock_kf_btn", "在线客服咨询", "w-full h-[80rpx] rounded-[16rpx] bg-[#07c160] text-white text-[28rpx] font-semibold flex items-center justify-center mt-[8rpx]").
						WithProps(map[string]interface{}{"open_type": "contact"}).Build(),
					S2Button("ash_lock_wx_btn", "添加专属客服微信", "w-full h-[80rpx] rounded-[16rpx] bg-[linear-gradient(135deg,#667eea,#764ba2)] text-white text-[28rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-85").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_shield", "neq": true}).Build(),
				// 有权限完整监控总览（1:1 还原 b3_orig_artist_shield 深蓝紫渐变大卡 + 4 灰格 + 歌手列表 + 订阅通知按钮）
				S2View(
					"ash_unlocked",
					"flex flex-col w-full",
					S2View(
						"ash_overview_card",
						"flex flex-col bg-white rounded-[22rpx] p-[24rpx] shadow-sm mb-[18rpx]",
						S2View("ash_ov_hdr", "flex flex-row items-center justify-between mb-[18rpx]",
							S2Text("ash_ov_t", "数据概览", "text-[30rpx] font-bold text-[#101114]").Build(),
							S2Text("ash_ov_badge", "{{$data.shield.status | map_label:'abnormal=异常,normal=正常' | default:'正常'}}", "px-[18rpx] py-[5rpx] rounded-full bg-[#07c160] text-white text-[22rpx] font-semibold").
								WithCondTW(&models.ConditionRule{Path: "$data.shield.status", Eq: "abnormal"}, "bg-[#ff3b30]").Build(),
						).Build(),
						S2View(
							"ash_hero_box",
							"w-full rounded-[18rpx] bg-[linear-gradient(135deg,#5a67d8,#764ba2)] py-[34rpx] flex flex-col items-center justify-center mb-[16rpx]",
							S2Text("ash_hero_v", "{{$data.shield.today_total_play_formatted | default:$data.shield.today_total_play | default:'0'}}", "text-[52rpx] font-bold text-white leading-[1.1]").Build(),
							S2Text("ash_hero_k", "今日总开播", "text-[24rpx] text-white opacity-90 mt-[8rpx]").Build(),
						).Build(),
						S2View(
							"ash_kpi_grid",
							"grid grid-cols-2 gap-[14rpx]",
							S2View("ash_g1", "bg-[#f5f6fa] rounded-[14rpx] py-[22rpx] flex flex-col items-center gap-[6rpx]", S2Text("ash_g1v", "{{$data.shield.artist_count | default:'0'}}", "text-[34rpx] font-bold text-[#4a55a2]").Build(), S2Text("ash_g1k", "保护歌手", "text-[22rpx] text-[#8e8e93]").Build()).Build(),
							S2View("ash_g2", "bg-[#f5f6fa] rounded-[14rpx] py-[22rpx] flex flex-col items-center gap-[6rpx]", S2Text("ash_g2v", "{{$data.shield.total_songs | default:'0'}}", "text-[34rpx] font-bold text-[#4a55a2]").Build(), S2Text("ash_g2k", "总歌曲数", "text-[22rpx] text-[#8e8e93]").Build()).Build(),
							S2View("ash_g3", "bg-[#f5f6fa] rounded-[14rpx] py-[22rpx] flex flex-col items-center gap-[6rpx]", S2Text("ash_g3v", "{{$data.shield.last_hour_play_formatted | default:$data.shield.last_hour_play | default:'0'}}", "text-[34rpx] font-bold text-[#4a55a2]").Build(), S2Text("ash_g3k", "上个小时", "text-[22rpx] text-[#8e8e93]").Build()).Build(),
							S2View("ash_g4", "bg-[#f5f6fa] rounded-[14rpx] py-[22rpx] flex flex-col items-center gap-[6rpx]", S2Text("ash_g4v", "{{$data.shield.abnormal_songs_count | default:'0'}}", "text-[34rpx] font-bold text-[#ff3b30]").Build(), S2Text("ash_g4k", "异常歌曲", "text-[22rpx] text-[#8e8e93]").Build()).Build(),
						).Build(),
					).Build(),
					S2For(
						"ash_artist_for",
						"{{$data.shield.artists}}",
						"flex flex-col w-full mb-[18rpx]",
						S2View(
							"ash_artist_row",
							"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[24rpx] py-[20rpx] mb-[12rpx] shadow-sm",
							S2View(
								"ash_artist_meta",
								"flex flex-col flex-1 overflow-hidden",
								S2Text("ash_artist_name", "{{$item.artist_name | default:'未命名歌手'}}", "text-[28rpx] font-semibold text-[#101114] truncate").Build(),
								S2Text("ash_artist_sub", "监控作品：{{$item.songs_count | default:'0'}} · 最近巡检：{{$item.updated_at | default:'刚刚'}}", "text-[22rpx] text-[#8e8e93] mt-[4rpx]").Build(),
							).Build(),
							S2Text("ash_artist_status", "{{$item.status_text | default:'正常'}} ›", "text-[23rpx] font-semibold text-[#165dff] shrink-0 ml-[12rpx]").Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("artist_shield_artist", map[string]interface{}{"artist_id": "$item.artist_id"})).Build(),
					).WithEmptyNode(
						S2View("ash_artist_empty", "py-[48rpx] flex flex-col items-center justify-center bg-white rounded-[20rpx] mb-[18rpx] shadow-sm",
							S2Text("ash_artist_empty_txt", "暂无保护歌手数据", "text-[24rpx] text-[#8e8e93]").Build(),
						).Build(),
					).Build(),
					S2Button("ash_sub_btn", "订阅通知", "w-full h-[84rpx] rounded-full bg-[linear-gradient(135deg,#5a67d8,#764ba2)] text-white text-[28rpx] font-semibold flex items-center justify-center shadow-sm").
						WithActiveTW("opacity-85").
						WithAction(gttNavAction("artist_shield_subscribe", nil)).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_shield", "eq": true}).Build(),
				gttVIPServiceModal("ash", "申请开通歌手盾服务"),
			},
		},

		// 31. artist_shield_artist（歌手盾详细报告 · 严格前置 has_artist_shield 门控防 403）
		{
			PageID: "artist_shield_artist",
			Title:  "歌手盾详细报告",
			DataSources: []models.PageDataSource{
				{Key: "shield_artists", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/artist_report", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_artist_shield", Eq: true}, Query: map[string]interface{}{"artist_id": "{{$query.artist_id}}"}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 无权限锁定态
				S2View(
					"asa_perm_lock",
					"flex flex-col items-center justify-center bg-white rounded-[24rpx] px-[36rpx] py-[56rpx] shadow-sm mb-[16rpx] gap-[18rpx]",
					S2Icon("asa_lock_ico", "shield", "w-[56rpx] h-[56rpx] text-[#5b6be1]").Build(),
					S2Text("asa_lock_t", "申请开通歌手盾服务", "text-[32rpx] font-bold text-[#101114]").Build(),
					S2Text("asa_lock_desc", "开通「歌手盾」权限后，可查看单歌手实时播放、粉丝变动与异常歌曲评分明细。", "text-[24rpx] text-[#666666] text-center leading-[1.5]").Build(),
					S2Button("asa_lock_btn", "联系客服申请开通", "px-[48rpx] h-[76rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_shield", "neq": true}).Build(),
				// 有权限详细报告
				S2View(
					"asa_unlocked",
					"flex flex-col w-full",
					gttAppleKickerHeader("asa", "护航报告", "{{$data.shield_artists.artist_name | default:'单歌手护航报告'}}", "实时异常监测与歌曲明细"),
					S2Button("asa_go_artist_btn", "查看歌手聚合数据分析 ›", "w-full h-[72rpx] rounded-[16rpx] bg-[#edf4ff] text-[#1677ff] text-[25rpx] font-semibold flex items-center justify-center mb-[16rpx]").
						WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$data.me.has_artist_permission", "eq": true},
								map[string]interface{}{"path": "$data.shield_artists.artist_id", "neq": ""},
							},
						}).
						WithActiveTW("opacity-80").
						WithAction(gttPiggyback(gttNavAction("artist_search", map[string]interface{}{
							"artist_id": "{{$data.shield_artists.artist_id | default:$query.artist_id}}",
							"q":         "{{$data.shield_artists.artist_id | default:$query.artist_id}}",
						}))).Build(),
					gttKPIGrid("asa", [][2]string{
						{"今日总开播", "{{$data.shield_artists.today_total_play | default:$data.shield_artists.daily_play | format_wan}}"},
						{"保护歌曲数", "{{$data.shield_artists.song_count | default:'0'}}"},
						{"歌手粉丝（增减）", "{{$data.shield_artists.artist_fans | format_wan}} ({{$data.shield_artists.artist_fans_incr | default:'0'}})"},
						{"用户粉丝（增减）", "{{$data.shield_artists.user_fans | format_wan}} ({{$data.shield_artists.user_fans_incr | default:'0'}})"},
					}),
					gttChipRowWithAction("asa_filter", "asa_status_filter", [][2]string{{"all", "全部"}, {"normal", "正常"}, {"abnormal", "异常"}}, nil),
					S2View(
						"asa_tbl_all_wrap",
						"flex flex-col w-full",
						gttDataTableCardWithAction("asa_tbl", "{{$data.shield_artists.items}}", [][2]string{
							{"song_name", "歌曲"},
							{"today_play_formatted", "今日总"},
							{"last_hour_play_formatted", "上个小时"},
							{"abnormal_score", "异常评分"},
							{"status_text", "状态"},
						}, gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})),
					).WithVisibleWhen(map[string]interface{}{
						"and": []interface{}{
							map[string]interface{}{"path": "$state.asa_status_filter", "neq": "normal"},
							map[string]interface{}{"path": "$state.asa_status_filter", "neq": "abnormal"},
						},
					}).Build(),
					S2View(
						"asa_tbl_normal_wrap",
						"flex flex-col w-full",
						gttDataTableCardWithAction("asa_tbl_normal", "{{$data.shield_artists.items | filter_eq:status=normal}}", [][2]string{
							{"song_name", "歌曲"},
							{"today_play_formatted", "今日总"},
							{"last_hour_play_formatted", "上个小时"},
							{"abnormal_score", "异常评分"},
							{"status_text", "状态"},
						}, gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.asa_status_filter", "eq": "normal"}).Build(),
					S2View(
						"asa_tbl_abnormal_wrap",
						"flex flex-col w-full",
						gttDataTableCardWithAction("asa_tbl_abnormal", "{{$data.shield_artists.items | filter_eq:status=abnormal}}", [][2]string{
							{"song_name", "歌曲"},
							{"today_play_formatted", "今日总"},
							{"last_hour_play_formatted", "上个小时"},
							{"abnormal_score", "异常评分"},
							{"status_text", "状态"},
						}, gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.asa_status_filter", "eq": "abnormal"}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_shield", "eq": true}).Build(),
				gttVIPServiceModal("asa", "申请开通歌手盾服务"),
			},
		},

		// 32. artist_shield_subscribe（防侵权告警订阅 · 严格前置 has_artist_shield 门控防 403 + 1:1 还原原版订阅设置）
		{
			PageID: "artist_shield_subscribe",
			Title:  "告警订阅设置",
			DataSources: []models.PageDataSource{
				{Key: "shield_sub", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/subscription_status", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_artist_shield", Eq: true}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 无权限锁定态
				S2View(
					"ass_perm_lock",
					"flex flex-col items-center justify-center bg-white rounded-[24rpx] px-[36rpx] py-[56rpx] shadow-sm mb-[16rpx] gap-[18rpx]",
					S2Icon("ass_lock_ico", "shield", "w-[56rpx] h-[56rpx] text-[#5b6be1]").Build(),
					S2Text("ass_lock_t", "申请开通歌手盾服务", "text-[32rpx] font-bold text-[#101114]").Build(),
					S2Text("ass_lock_desc", "开通「歌手盾」权限后，可配置每小时数据日报与异常流量告警微信推送。", "text-[24rpx] text-[#666666] text-center leading-[1.5]").Build(),
					S2Button("ass_lock_btn", "联系客服申请开通", "px-[48rpx] h-[76rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_shield", "neq": true}).Build(),
				// 有权限完整订阅设置
				S2View(
					"ass_unlocked",
					"flex flex-col w-full",
					// 1. 订阅状态卡片
					S2View(
						"ass_status_card",
						"flex flex-col bg-white rounded-[24rpx] p-[24rpx] mb-[16rpx] border-[1rpx] border-[#eceef2] shadow-sm",
						S2View(
							"ass_status_hdr",
							"flex flex-row items-center justify-between mb-[14rpx]",
							S2Text("ass_status_title", "订阅状态", "text-[30rpx] font-bold text-[#101114]").Build(),
							S2Text("ass_status_badge", "{{$data.shield_sub.is_subscribed | map_label:'true=已订阅,false=未订阅' | default:'未订阅'}}", "px-[18rpx] py-[6rpx] rounded-full bg-[#eefbf3] text-[#07c160] text-[22rpx] font-semibold").
								WithCondTW(&models.ConditionRule{Path: "$data.shield_sub.is_subscribed", Neq: true}, "bg-[#f2f3f5] text-[#8e8e93]").Build(),
						).Build(),
						S2View(
							"ass_desc_box",
							"flex flex-col gap-[8rpx] bg-[#f7f8fa] rounded-[16rpx] p-[18rpx] mb-[18rpx]",
							S2Text("ass_desc_t", "订阅后可接收：", "text-[23rpx] font-semibold text-[#4b5563]").Build(),
							S2Text("ass_desc_1", "📊 每小时数据日报（无异常时）", "text-[23rpx] text-[#727882]").Build(),
							S2Text("ass_desc_2", "⚠️ 异常流量告警（立即通知）", "text-[23rpx] text-[#727882]").Build(),
						).Build(),
						S2View(
							"ass_auth_daily",
							"flex flex-col bg-[#f8faff] rounded-[18rpx] p-[20rpx] mb-[12rpx] border-[1rpx] border-[#e6efff]",
							S2View(
								"ass_auth_daily_hdr",
								"flex flex-row items-center justify-between mb-[6rpx]",
								S2Text("ass_auth_daily_t", "📊 日报通知授权", "text-[26rpx] font-bold text-[#101114]").Build(),
								S2Text("ass_auth_daily_tag", "共享", "px-[14rpx] py-[4rpx] rounded-full bg-[#eef4ff] text-[#165dff] text-[20rpx] font-semibold").Build(),
							).Build(),
							S2Text("ass_auth_daily_sub", "与收藏日报共用授权次数", "text-[22rpx] text-[#8e8e93] mb-[12rpx]").Build(),
							S2View(
								"ass_auth_daily_row",
								"flex flex-row items-center justify-between",
								S2Text("ass_auth_daily_cnt", "可用次数: {{$data.shield_sub.daily_report_auth_count | default:'0'}}次", "text-[26rpx] font-bold text-[#07c160]").Build(),
								S2Button("ass_add_daily_btn", "补充授权", "px-[24rpx] h-[56rpx] rounded-full bg-[#165dff] text-white text-[22rpx] font-semibold flex items-center justify-center").
									WithActiveTW("opacity-80").
									WithAction(S2SubscribeAction(
										[]string{gttTmplDailyReport},
										[]models.BlockAction{
											*gttPostAction("/mini_analysis/u/artist_shield/subscribe", map[string]interface{}{"template_ids": []string{gttTmplDailyReport}, "type": "daily_report"}, "", false,
												*gttQueryAction("/mini_analysis/u/artist_shield/subscription_status", "GET", nil, "shield_sub", true),
											),
											{Type: "toast", Payload: map[string]interface{}{"text": "日报通知授权已补充"}},
										},
										[]models.BlockAction{
											{Type: "toast", Payload: map[string]interface{}{"text": "未授权订阅消息，可在微信订阅设置中开启"}},
										},
										nil, false,
									)).Build(),
							).Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.shield_sub.is_subscribed", "eq": true}).Build(),
						S2View(
							"ass_auth_alert",
							"flex flex-col bg-[#fff9f5] rounded-[18rpx] p-[20rpx] mb-[14rpx] border-[1rpx] border-[#ffe8d6]",
							S2View(
								"ass_auth_alert_hdr",
								"flex flex-row items-center justify-between mb-[6rpx]",
								S2Text("ass_auth_alert_t", "⚠️ 告警通知授权", "text-[26rpx] font-bold text-[#101114]").Build(),
								S2Text("ass_auth_alert_tag", "独立", "px-[14rpx] py-[4rpx] rounded-full bg-[#fff1e6] text-[#ff7d00] text-[20rpx] font-semibold").Build(),
							).Build(),
							S2Text("ass_auth_alert_sub", "仅用于歌手盾异常告警", "text-[22rpx] text-[#8e8e93] mb-[12rpx]").Build(),
							S2View(
								"ass_auth_alert_row",
								"flex flex-row items-center justify-between",
								S2Text("ass_auth_alert_cnt", "可用次数: {{$data.shield_sub.alert_auth_count | default:'0'}}次", "text-[26rpx] font-bold text-[#ff7d00]").Build(),
								S2Button("ass_add_alert_btn", "补充授权", "px-[24rpx] h-[56rpx] rounded-full bg-[#ff7d00] text-white text-[22rpx] font-semibold flex items-center justify-center").
									WithActiveTW("opacity-80").
									WithAction(S2SubscribeAction(
										[]string{gttTmplShieldAlert},
										[]models.BlockAction{
											*gttPostAction("/mini_analysis/u/artist_shield/subscribe", map[string]interface{}{"template_ids": []string{gttTmplShieldAlert}, "type": "alert"}, "", false,
												*gttQueryAction("/mini_analysis/u/artist_shield/subscription_status", "GET", nil, "shield_sub", true),
											),
											{Type: "toast", Payload: map[string]interface{}{"text": "告警通知授权已补充"}},
										},
										[]models.BlockAction{
											{Type: "toast", Payload: map[string]interface{}{"text": "未授权订阅消息，可在微信订阅设置中开启"}},
										},
										nil, false,
									)).Build(),
							).Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.shield_sub.is_subscribed", "eq": true}).Build(),
						S2Text("ass_auth_tip", "💡 每次通知消耗 1 次授权，授权不足时无法发送。日报授权可用于收藏日报和歌手盾日报", "text-[21rpx] text-[#8e8e93] leading-[1.45] mb-[18rpx]").Build(),
						S2View(
							"ass_sub_btns",
							"flex flex-row items-center gap-[14rpx] mb-[18rpx]",
							S2Button("ass_sub_both_btn", "订阅通知", "flex-1 h-[78rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
								WithVisibleWhen(map[string]interface{}{"path": "$data.shield_sub.is_subscribed", "neq": true}).
								WithActiveTW("opacity-80").
								WithAction(S2SubscribeAction(
									[]string{gttTmplDailyReport, gttTmplShieldAlert},
									[]models.BlockAction{
										*gttPostAction("/mini_analysis/u/artist_shield/subscribe", map[string]interface{}{"template_ids": "$accepted_template_ids", "type": "both"}, "", false,
											*gttQueryAction("/mini_analysis/u/artist_shield/subscription_status", "GET", nil, "shield_sub", true),
										),
										{Type: "toast", Payload: map[string]interface{}{"text": "订阅通知已更新"}},
									},
									[]models.BlockAction{
										{Type: "toast", Payload: map[string]interface{}{"text": "未授权订阅消息，可在微信订阅设置中开启"}},
									},
									nil, false,
								)).Build(),
							S2Button("ass_unsub_btn", "取消订阅", "flex-1 h-[78rpx] rounded-full bg-[#fff1f3] text-[#ff2d55] text-[26rpx] font-semibold flex items-center justify-center").
								WithVisibleWhen(map[string]interface{}{"path": "$data.shield_sub.is_subscribed", "eq": true}).
								WithActiveTW("opacity-80").
								WithAction(gttPostAction("/mini_analysis/u/artist_shield/unsubscribe", nil, "", false,
									*gttQueryAction("/mini_analysis/u/artist_shield/subscription_status", "GET", nil, "shield_sub", true),
								)).Build(),
						).Build(),
						S2View(
							"ass_test_box",
							"flex flex-col bg-[#f7f8fa] rounded-[18rpx] p-[18rpx]",
							S2Text("ass_test_hdr", "🧪 测试功能", "text-[24rpx] font-semibold text-[#101114] mb-[12rpx]").Build(),
							S2View(
								"ass_test_btns",
								"flex flex-row items-center gap-[12rpx] mb-[10rpx]",
								S2Button("ass_test_daily_btn", "📊 测试发送日报", "flex-1 h-[68rpx] rounded-[14rpx] bg-white text-[#165dff] text-[23rpx] font-semibold border-[1rpx] border-[#dce7ff] flex items-center justify-center").
									WithActiveTW("opacity-80").
									WithAction(gttPostAction("/mini_analysis/u/artist_shield/send_test_daily_report", nil, "", false,
										*gttQueryAction("/mini_analysis/u/artist_shield/subscription_status", "GET", nil, "shield_sub", true),
									)).Build(),
								S2Button("ass_test_alert_btn", "⚠️ 测试发送告警", "flex-1 h-[68rpx] rounded-[14rpx] bg-white text-[#ff7d00] text-[23rpx] font-semibold border-[1rpx] border-[#ffe2c6] flex items-center justify-center").
									WithActiveTW("opacity-80").
									WithAction(gttPostAction("/mini_analysis/u/artist_shield/send_test_alert", nil, "", false,
										*gttQueryAction("/mini_analysis/u/artist_shield/subscription_status", "GET", nil, "shield_sub", true),
									)).Build(),
							).Build(),
							S2Text("ass_test_tip", "💡 测试发送会消耗 1 次对应的授权次数，请确保有足够的授权", "text-[21rpx] text-[#8e8e93]").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.shield_sub.is_subscribed", "eq": true}).Build(),
					).Build(),
					S2View(
						"ass_time_card",
						"flex flex-col bg-white rounded-[24rpx] p-[24rpx] mb-[16rpx] border-[1rpx] border-[#eceef2] shadow-sm",
						S2Text("ass_time_title", "通知时间设置", "text-[28rpx] font-bold text-[#101114] mb-[16rpx]").Build(),
						S2View(
							"ass_time_start_row",
							"flex flex-row items-center justify-between py-[14rpx] border-b-[1rpx] border-[#f2f3f5]",
							S2Text("ass_time_start_lbl", "开始时间", "text-[25rpx] text-[#4b5563]").Build(),
							S2Picker(
								"ass_start_picker",
								"selector",
								"notify_start_hour",
								"flex flex-row items-center gap-[8rpx] px-[20rpx] py-[8rpx] rounded-[12rpx] bg-[#f5f6fa]",
								S2Text("ass_start_val", "{{$state.notify_start_hour | default:$data.shield_sub.notify_start_hour | default:'9'}}:00", "text-[25rpx] font-semibold text-[#101114]").Build(),
								S2Icon("ass_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#666666]").Build(),
							).WithProps(map[string]interface{}{"range_key": "label", "value_key": "value", "range": gttHourOptions()}).Build(),
						).Build(),
						S2View(
							"ass_time_end_row",
							"flex flex-row items-center justify-between py-[14rpx] mb-[14rpx]",
							S2Text("ass_time_end_lbl", "结束时间", "text-[25rpx] text-[#4b5563]").Build(),
							S2Picker(
								"ass_end_picker",
								"selector",
								"notify_end_hour",
								"flex flex-row items-center gap-[8rpx] px-[20rpx] py-[8rpx] rounded-[12rpx] bg-[#f5f6fa]",
								S2Text("ass_end_val", "{{$state.notify_end_hour | default:$data.shield_sub.notify_end_hour | default:'23'}}:00", "text-[25rpx] font-semibold text-[#101114]").Build(),
								S2Icon("ass_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#666666]").Build(),
							).WithProps(map[string]interface{}{"range_key": "label", "value_key": "value", "range": gttHourOptions()}).Build(),
						).Build(),
						S2Text("ass_time_tip1", "⏰ 仅在设置的时间段内发送日报通知；🚨 风险告警不受时间限制，立即发送", "text-[21rpx] text-[#8e8e93] mb-[16rpx]").Build(),
						S2Button("ass_save_time_btn", "保存设置", "w-full h-[76rpx] rounded-full bg-[#165dff] text-white text-[26rpx] font-semibold flex items-center justify-center").
							WithActiveTW("opacity-80").
							WithAction(gttPostAction("/mini_analysis/u/artist_shield/update_notify_time", map[string]interface{}{
								"notify_start_hour": "{{$state.notify_start_hour | default:9}}",
								"notify_end_hour":   "{{$state.notify_end_hour | default:23}}",
							}, "", false)).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.shield_sub.is_subscribed", "eq": true}).Build(),
					S2Button("ass_open_setting_btn", "打开微信订阅设置", "w-full h-[80rpx] rounded-full bg-white text-[#101114] text-[26rpx] font-semibold border-[1rpx] border-[#eceef2] flex items-center justify-center mb-[16rpx]").
						WithActiveTW("opacity-80").
						WithAction(&models.BlockAction{Type: "open_setting"}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_shield", "eq": true}).Build(),
				gttVIPServiceModal("ass", "申请开通歌手盾服务"),
			},
		},

		// 33. profile（1:1 复刻 b5_orig_profile 苹果极简个人中心：头像+你的音乐资料库 + 极简磁贴 + 非空才显示的收藏与歌单 + 账户与协议）
		{
			PageID: "profile",
			Title:  "我的",
			DataSources: []models.PageDataSource{
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "fav_works", Upstream: "gtt_analytics", Path: "/mini/u/music/favorites", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "my_playlists", Upstream: "gtt_analytics", Path: "/mini/u/music/playlists/list", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				S2View(
					"pf_root",
					"flex flex-col w-full pb-[160rpx]",
					// 1. 顶部无框头像与用户信息
					S2View(
						"pf_hdr",
						"flex flex-row items-center gap-[22rpx] py-[16rpx] mb-[18rpx]",
						S2View(
							"pf_avatar_box",
							"relative w-[104rpx] h-[104rpx] rounded-full bg-[#e5e7eb] flex items-center justify-center shrink-0 overflow-hidden shadow-sm",
							S2Icon("pf_avatar_initial", "user", "w-[48rpx] h-[48rpx] text-[#8e8e93]").Build(),
							S2Image("pf_avatar", "{{$data.me.avatar_url}}", "absolute inset-[0] w-[104rpx] h-[104rpx] rounded-full").
								WithVisibleWhen(map[string]interface{}{
									"and": []interface{}{
										map[string]interface{}{"path": "$data.me.avatar_url", "exists": true},
										map[string]interface{}{"path": "$data.me.avatar_url", "neq": ""},
									},
								}).Build(),
						).Build(),
						S2View(
							"pf_hdr_info",
							"flex flex-col flex-1 overflow-hidden",
							S2View(
								"pf_name_row",
								"flex flex-row items-center gap-[10rpx]",
								S2Text("pf_name", "{{$data.me.nickname | default:'听歌用户'}}", "text-[36rpx] font-bold text-[#101114] truncate").Build(),
								S2Text("pf_vip_badge", "{{$data.me.is_vip | map_label:'true=VIP,false='}}", "px-[14rpx] py-[4rpx] rounded-full bg-[#101114] text-[#ffd60a] text-[20rpx] font-bold shrink-0").
									WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
							).Build(),
							S2Text("pf_vip_expire", "你的音乐资料库", "text-[23rpx] text-[#8e8e93] mt-[6rpx]").Build(),
						).Build(),
					).Build(),
					// 2. 2 列苹果极简大磁贴（数据中心 / 电脑上传 / Token 明细）
					S2View(
						"pf_core_tiles",
						"grid grid-cols-2 gap-[14rpx] mb-[20rpx]",
						S2View(
							"pf_tile_analysis",
							"flex flex-col bg-white rounded-[24rpx] p-[22rpx] border-[1rpx] border-[#eceef2] shadow-sm",
							S2View(
								"pf_tile_top_1",
								"flex flex-row items-center justify-between mb-[16rpx]",
								S2View("pf_tile_ico_1", "w-[56rpx] h-[56rpx] rounded-[14rpx] bg-[#111111] flex items-center justify-center",
									S2Icon("pf_ico_1", "chart", "w-[26rpx] h-[26rpx] text-white").Build(),
								).Build(),
								S2Text("pf_tile_arr_1", "›", "text-[30rpx] text-[#c7c7cc]").Build(),
							).Build(),
							S2Text("pf_tile_t1", "数据中心", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("pf_tile_d1", "排行榜与歌单分析", "text-[21rpx] text-[#8e8e93] mt-[4rpx] truncate").Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("analysis_home", nil)).Build(),
						S2View(
							"pf_tile_upload",
							"flex flex-col bg-white rounded-[24rpx] p-[22rpx] border-[1rpx] border-[#eceef2] shadow-sm",
							S2View(
								"pf_tile_top_3",
								"flex flex-row items-center justify-between mb-[16rpx]",
								S2View("pf_tile_ico_3", "w-[56rpx] h-[56rpx] rounded-[14rpx] bg-[#2f6fed] flex items-center justify-center",
									S2Icon("pf_ico_3", "upload", "w-[26rpx] h-[26rpx] text-white").Build(),
								).Build(),
								S2Text("pf_tile_arr_3", "›", "text-[30rpx] text-[#c7c7cc]").Build(),
							).Build(),
							S2Text("pf_tile_t3", "电脑上传", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("pf_tile_d3", "导入私密音乐", "text-[21rpx] text-[#8e8e93] mt-[4rpx] truncate").Build(),
						).WithActiveTW("opacity-80").WithAction(gttPostAction("/mini/u/music/upload/session", nil, "upload_session", false, models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "show_desktop_upload_modal", "value": true},
						})).Build(),
						S2View(
							"pf_tile_ledger",
							"flex flex-col bg-white rounded-[24rpx] p-[22rpx] border-[1rpx] border-[#eceef2] shadow-sm",
							S2View(
								"pf_tile_top_2",
								"flex flex-row items-center justify-between mb-[16rpx]",
								S2View("pf_tile_ico_2", "w-[56rpx] h-[56rpx] rounded-[14rpx] bg-[#ff2d55] flex items-center justify-center",
									S2Icon("pf_ico_2", "star", "w-[26rpx] h-[26rpx] text-white").Build(),
								).Build(),
								S2Text("pf_tile_arr_2", "›", "text-[30rpx] text-[#c7c7cc]").Build(),
							).Build(),
							S2Text("pf_tile_t2", "Token 明细", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("pf_tile_d2", "创作 Token 消费历史", "text-[21rpx] text-[#8e8e93] mt-[4rpx] truncate").Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("music_token_ledger", nil)).Build(),
					).Build(),
					// 3. 我的收藏歌曲（仅非空显示，1:1 对齐原版清爽留白）
					S2View(
						"pf_fav_sec",
						"flex flex-col w-full mb-[16rpx]",
						gttSectionTitle("pf_fav_hdr", "我的收藏歌曲"),
						gttMusicTrackLoop("pf_fav_list", "{{$data.fav_works.works}}", "暂无收藏歌曲"),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.fav_works.works", "length_gt": 0}).Build(),
					// 4. 我的歌单横向轨（仅非空显示）
					S2View(
						"pf_pl_sec",
						"flex flex-col w-full mb-[16rpx]",
						gttSectionTitle("pf_pl_hdr", "我的歌单"),
						gttPosterScrollRow("pf_pl_rail", "{{$data.my_playlists.playlists}}"),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.my_playlists.playlists", "length_gt": 0}).Build(),
					// 5. 账户与协议
					gttMenuCard("pf_account_menu", "账户与协议", []gttMenuItem{
						{Title: "绑定手机号 / 登录", Subtitle: "用于数据分析权益与账户安全校验", Icon: "user", IconBG: "bg-[#eefbf3]", IconColor: "text-[#07c160]", Action: gttNavAction("login", nil)},
						{Title: "权利材料", Subtitle: "作品权利主体与公开授权提交", Icon: "shield", IconBG: "bg-[#f3efff]", IconColor: "text-[#5856d6]", Action: gttNavAction("music_rights", nil)},
						{Title: "用户服务协议", Icon: "check", IconBG: "bg-[#f2f3f5]", IconColor: "text-[#727882]", Action: gttNavAction("service_agreement", nil)},
						{Title: "隐私保护政策", Icon: "check", IconBG: "bg-[#f2f3f5]", IconColor: "text-[#727882]", Action: gttNavAction("privacy_policy", nil)},
					}),
				).Build(),
				gttDesktopUploadModal("pf"),
				gttBottomNavBlock("pf", "profile"),
			},
		},

		// 34. login（登录与手机号绑定）
		{
			PageID: "login",
			Title:  "登录与绑定",
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("lg", "账号安全", "欢迎使用歌推推", "绑定手机号以同步完整音乐数据与配额"),
				S2View(
					"lg_card",
					"flex flex-col gap-[16rpx] bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2Button("lg_auth", "微信一键登录", "w-full h-[84rpx] rounded-full bg-[#07c160] text-white text-[28rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-80").
						WithAction(&models.BlockAction{
							Type: "wechat_login",
							OnSuccess: []models.BlockAction{
								{Type: "toast", Payload: map[string]interface{}{"text": "登录成功"}},
								*gttNavAction("music_home", nil),
							},
						}).Build(),
					// 协议勾选行（微信小程序合规前置门禁）
					S2View(
						"lg_agree_row",
						"flex flex-row items-center gap-[12rpx] py-[8rpx]",
						S2View("lg_agree_box_off", "w-[36rpx] h-[36rpx] rounded-[8rpx] border-[2rpx] border-[#c7c7cc] bg-white shrink-0").
							WithVisibleWhen(map[string]interface{}{"path": "$state.agreed", "neq": true}).
							WithAction(&models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "agreed", "value": true}}).Build(),
						S2View("lg_agree_box_on", "w-[36rpx] h-[36rpx] rounded-[8rpx] bg-[#07c160] flex items-center justify-center shrink-0",
							S2Text("lg_agree_chk", "✓", "text-[22rpx] font-bold text-white").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$state.agreed", "eq": true}).
							WithAction(&models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "agreed", "value": false}}).Build(),
						S2Text("lg_agree_txt", "我已阅读并同意《用户服务协议》与《隐私保护政策》", "text-[22rpx] text-[#666666] flex-1").
							WithAction(&models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "agreed", "value": true}}).Build(),
					).Build(),
					S2Button("lg_bind_disabled", "请先勾选同意用户协议与隐私政策", "w-full h-[84rpx] rounded-full bg-[#e5e7eb] text-[#8e8e93] text-[26rpx] font-semibold flex items-center justify-center").
						WithVisibleWhen(map[string]interface{}{"path": "$state.agreed", "neq": true}).
						WithAction(&models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "请先阅读并勾选同意《用户服务协议》与《隐私保护政策》"}}).Build(),
					S2Button("lg_bind", "授权手机号并绑定", "w-full h-[84rpx] rounded-full bg-[#07c160] text-white text-[28rpx] font-semibold flex items-center justify-center").
						WithVisibleWhen(map[string]interface{}{"path": "$state.agreed", "eq": true}).
						WithProps(map[string]interface{}{"open_type": "getPhoneNumber"}).
						WithActiveTW("opacity-80").
						WithAction(&models.BlockAction{
							Type:    "bind_phone",
							Payload: map[string]interface{}{"scene": "gtt_login", "endpoint": "user.bind_phone"},
							OnSuccess: []models.BlockAction{
								{Type: "toast", Payload: map[string]interface{}{"text": "手机号绑定成功"}},
								*gttNavAction("music_home", nil),
							},
						}).Build(),
				).Build(),
			},
		},

		// 35. service_agreement（用户服务协议 · 1:1 对齐原版完整法律正文与运营主体）
		{
			PageID: "service_agreement",
			Title:  "用户服务协议",
			Blocks: []models.BlockItem{
				S2View(
					"sa_card",
					"flex flex-col bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] gap-[16rpx]",
					S2Text("sa_title", "歌推推用户服务协议", "text-[34rpx] font-bold text-[#101114]").Build(),
					S2Text("sa_meta", "发布日期：2025年10月17日\n生效日期：2025年10月17日", "text-[23rpx] text-[#8e8e93] leading-[1.6]").Build(),
					S2Text("sa_s1", "一、总则与协议生效\n欢迎您使用“歌推推”小程序（以下简称“本平台”）。本平台由重庆鼎铛有耳文化传播有限公司（以下简称“我们”）开发并运营，向用户提供听歌、歌单、播放清单、音乐创作辅助和专业数据分析等服务。为使用本平台的服务，您应当阅读并遵守本《用户服务协议》。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s2", "二、服务内容与账户注册\n1. 本平台向用户提供音乐内容浏览、播放清单同步、歌单管理、音乐作品数据查询、数据图表可视化分析、行业案例参考等服务。\n2. 听歌用户可通过微信登录完成账户创建；使用数据分析服务、VIP 状态、访问点权限等专业服务时需绑定手机号用于权益识别与安全校验。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s3", "三、用户行为规范\n您承诺遵守法律法规及“七条底线”，不得利用本平台制作、复制、发布、传播任何干扰正常运营或侵犯第三方合法权益的内容。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s4", "四、知识产权与免责声明\n1. 本平台所有内容、技术、软件、程序、数据及版面设计的相关知识产权均归我们所有。\n2. 本平台提供的数据和分析仅供参考，基于本平台数据所做的任何决策风险由您自行承担。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s5", "五、法律适用与争议解决\n本协议适用中华人民共和国法律。如发生争议协商不成，任何一方均可向重庆鼎铛有耳文化传播有限公司所在地有管辖权的人民法院提起诉讼。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
				).Build(),
			},
		},

		// 36. privacy_policy（隐私保护政策 · 1:1 对齐原版完整正文与联系方式）
		{
			PageID: "privacy_policy",
			Title:  "隐私保护政策",
			Blocks: []models.BlockItem{
				S2View(
					"pp_card",
					"flex flex-col bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] gap-[16rpx]",
					S2Text("pp_title", "歌推推隐私政策", "text-[34rpx] font-bold text-[#101114]").Build(),
					S2Text("pp_meta", "更新日期：2025年10月17日\n生效日期：2025年10月17日", "text-[23rpx] text-[#8e8e93] leading-[1.6]").Build(),
					S2Text("pp_s1", "一、我们如何收集和使用您的个人信息\n1. 账户登录信息（微信登录凭证、账户标识）：用于听歌账户创建、播放清单同步、收藏歌曲与个人歌单管理，该过程不要求提供手机号码。\n2. 专业数据分析服务信息（手机号码）：当您使用数据分析服务、VIP 状态、访问点权限时，用于服务权益识别与账户安全校验。\n3. 附加信息（微信昵称、头像）：用于平台内展示，可随时在微信设置中取消授权。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("pp_s2", "二、我们如何存储和保护您的个人信息\n您的个人信息均存储于中华人民共和国境内，采用符合业界标准的加密传输与安全防护措施，仅在实现目的所必需的期限内保留。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("pp_s3", "三、您的权利\n您对个人信息享有访问、更正、删除及撤回授权同意的权利，可通过下方联系方式联系我们行使。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("pp_s4", "四、如何联系我们\n公司名称：重庆鼎铛有耳文化传播有限公司\n客服联系方式（微信）：l1ll03\n我们将在 15 个工作日内回复您的请求。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
				).Build(),
			},
		},
	}
}

// registerGTTTemplates 在全局模板注册中心注册核心歌推推行业模板。
func registerGTTTemplates(r *TemplateRegistry) {
	specs := buildGTTPageSpecs()
	specMap := make(map[string]gttPageSpec, len(specs))
	for _, s := range specs {
		specMap[s.PageID] = s
	}

	coreTemplates := []struct {
		TemplateID  string
		PageID      string
		Name        string
		Description string
	}{
		{"tpl_gtt_music_home", "music_home", "歌推推 · 听歌首页", "歌推推纯 SDUI 2.0 听歌首页，集成搜索栏、主推卡、推荐歌单、推荐歌曲、场景轨、迷你播放器与三栏底部导航。"},
		{"tpl_gtt_music_player", "music_player", "歌推推 · 全屏音频播放器", "纯 SDUI 2.0 全屏音频播放舞台模板，支持播放控制与音乐人主页跳转。"},
		{"tpl_gtt_analysis_home", "analysis_home", "歌推推 · 数据分析工作台", "歌推推纯 SDUI 2.0 数据分析工作台首页，集成蓝紫渐变搜索胶囊、歌手盾、三栏快捷入口、多层 Tab 与定制榜。"},
		{"tpl_gtt_song_trace", "song_trace", "歌推推 · 单曲传播追踪", "单曲全网传播追踪模板，含日期选择、扩散曲线图表与多平台明细表。"},
		{"tpl_gtt_game_hub", "game_hub", "歌推推 · 音游大厅", "音游大厅模板，通过纯原语拼装深黑视觉大卡并承载《节拍回声》与《聚心音符》两款音游。"},
	}

	for _, item := range coreTemplates {
		spec, ok := specMap[item.PageID]
		if !ok {
			continue
		}
		dsJSON := ""
		if len(spec.DataSources) > 0 {
			if raw, err := json.Marshal(spec.DataSources); err == nil {
				dsJSON = string(raw)
			}
		}
		r.templates[item.TemplateID] = &SDUITemplate{
			TemplateID:         item.TemplateID,
			TemplateVersion:    "2.0.0",
			Name:               item.Name,
			BusinessType:       "gtt_music",
			Intent:             "query",
			Description:        item.Description,
			DefaultTheme:       "light_clean",
			DefaultAccentColor: "#165DFF",
			DefaultBlocks:      spec.Blocks,
			DataSources:        dsJSON,
		}
	}
}
