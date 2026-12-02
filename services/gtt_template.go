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
			"flex-1 flex flex-col items-center justify-center gap-[4rpx] py-[6rpx]",
			S2Icon(idPrefix+"_tab_ico_"+tab.Key, tab.Icon, "w-[36rpx] h-[36rpx] "+colorTW).Build(),
			S2Text(idPrefix+"_tab_lbl_"+tab.Key, tab.Label, "text-[20rpx] leading-[1.2] "+colorTW+" "+fontTW).Build(),
		).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
			Type:    "redirect",
			Payload: map[string]interface{}{"page_id": tab.Key},
		}).Build())
	}
	return S2View(
		idPrefix+"_bottom_nav",
		"fixed bottom-[0] left-[0] right-[0] z-[50] flex flex-row items-center justify-around bg-white border-t-[1rpx] border-[#eceef2] pt-[12rpx] pb-[28rpx]",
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
	return S2View(
		idPrefix+"_search_wrap",
		"flex flex-row items-center gap-[12rpx] bg-white rounded-full pl-[24rpx] pr-[10rpx] py-[10rpx] shadow-sm border-[1rpx] border-[#eceef2] mb-[16rpx]",
		S2Icon(idPrefix+"_search_ico", "search", "w-[28rpx] h-[28rpx] text-[#8e8e93] shrink-0").Build(),
		S2Input(idPrefix+"_search_input", stateKey, placeholder, "flex-1 h-[56rpx] text-[26rpx] text-[#101114]").Build(),
		S2Button(idPrefix+"_search_btn", submitText, "px-[28rpx] h-[56rpx] rounded-full "+btnBG+" text-white text-[24rpx] font-semibold flex items-center justify-center shrink-0").
			WithActiveTW("opacity-80").
			WithAction(action).
			Build(),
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
	rowTpl := S2View(
		idPrefix+"_tr",
		"flex flex-row items-center gap-[12rpx] py-[18rpx] px-[20rpx] border-t-[1rpx] border-[#f2f3f5]",
		rowCells...,
	).Build()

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

// gttAnalysisSongList 构建数据分析页紧致歌曲榜单白卡（排名 + 歌名/歌手 + 预估昨日播放量）。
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
			S2Text(idPrefix+"_row_idx", "{{$item.rank | default:$rank}}", "w-[44rpx] text-[26rpx] font-bold text-[#ff9f0a] text-center shrink-0").Build(),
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
			"flex flex-row items-center justify-between px-[20rpx] py-[14rpx] bg-white",
			S2Text(idPrefix+"_card_t1", "排名 / 歌曲", "text-[22rpx] font-normal text-[#999999]").Build(),
			S2Text(idPrefix+"_card_t2", title, "text-[22rpx] font-normal text-[#999999]").Build(),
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
			S2Text(idPrefix+"_pl_idx", "{{$item.rank | default:$rank}}", "w-[40rpx] text-[26rpx] font-bold text-[#ff9f0a] text-center shrink-0").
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
	defaultEndDate := time.Now().Format("2006-01-02")
	defaultStartDate := time.Now().AddDate(0, 0, -6).Format("2006-01-02")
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
		// 1. music_home（1:1 像素级苹果美学听歌首页）
		{
			PageID: "music_home",
			Title:  "歌推推",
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
						"mh", "keyword", "搜索歌曲、歌单、场景", "搜索", "bg-[#ff2d55]",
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
					// 4. 今日推荐主推卡（原版白底精巧卡：左 132rpx 深黑圆角音符封面 + 中间玫红今日推荐/粗歌名/灰歌手 + 右侧黑底白三角播放圆钮）
					S2View(
						"mh_hero_card",
						"flex flex-row items-center justify-between gap-[20rpx] bg-white rounded-[24rpx] p-[22rpx] mb-[20rpx] shadow-sm border-[1rpx] border-[#eceef2]",
						S2View(
							"mh_hero_cover",
							"w-[132rpx] h-[132rpx] rounded-[22rpx] bg-[#1d1d1f] flex items-center justify-center shrink-0 overflow-hidden",
							S2Text("mh_hero_cover_note", "♫", "text-[54rpx] font-bold text-white").Build(),
						).Build(),
						S2View(
							"mh_hero_meta",
							"flex flex-col flex-1 overflow-hidden",
							S2Text("mh_hero_kicker", "今日推荐", "text-[22rpx] font-semibold text-[#ff2d55] leading-[1.2]").Build(),
							S2Text("mh_hero_title", "{{$data.home_feed.recommended_works.0.title | default:'今日主推单曲'}}", "text-[32rpx] font-bold text-[#101114] truncate mt-[6rpx]").Build(),
							S2Text("mh_hero_artist", "{{$data.home_feed.recommended_works.0.creator.name | default:'歌推推编辑精选'}}", "text-[23rpx] text-[#8e8e93] truncate mt-[4rpx]").Build(),
						).Build(),
						S2View(
							"mh_hero_play",
							"w-[72rpx] h-[72rpx] rounded-full bg-[#101114] flex items-center justify-center shrink-0",
							S2Icon("mh_hero_play_ico", "play", "w-[28rpx] h-[28rpx] text-white").Build(),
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
					// 4.5 流派与标签广场入口
					S2Button("mh_tag_entry", "🏷️ 浏览全部流派与音乐标签", "w-full h-[72rpx] rounded-full bg-white text-[#101114] text-[24rpx] font-semibold border-[1rpx] border-[#eceef2] flex items-center justify-center mb-[16rpx]").
						WithActiveTW("opacity-80").
						WithAction(gttNavAction("music_tag", nil)).Build(),
					// 5. 248rpx 横向推荐歌单
					S2View(
						"mh_pl_section",
						"flex flex-col w-full",
						gttSectionTitle("mh_pl_hdr", "推荐歌单"),
						gttPosterScrollRow("mh_pl", "{{$data.home_feed.recommended_playlists}}"),
					).WithVisibleWhen(map[string]interface{}{
						"and": []interface{}{
							map[string]interface{}{"path": "$state.has_searched", "neq": true},
							map[string]interface{}{"path": "$data.home_feed.recommended_playlists", "length_gt": 0},
						},
					}).Build(),
					// 6. 推荐歌曲
					gttSectionTitle("mh_works_hdr", "推荐歌曲"),
					gttMusicTrackLoop("mh_works", "{{$data.home_feed.recommended_works}}", "暂无推荐歌曲"),
					// 7. 场景横向轨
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
									"w-[260rpx] h-[144rpx] shrink-0 rounded-[22rpx] bg-[linear-gradient(135deg,#2c2c34,#18181c)] p-[20rpx] mr-[16rpx] flex flex-col justify-between",
									S2Text("mh_scene_title", "{{$item.title | default:'精选场景'}}", "text-[28rpx] font-bold text-white truncate").Build(),
									S2Text("mh_scene_sub", "{{$item.description | default:'随时开启好音乐'}}", "text-[21rpx] text-[#c7c7cc] truncate").Build(),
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
					S2Text("mp_song_title", "{{$app.player.currentWork.title | default:'晨光微醺'}}", "text-[36rpx] font-bold text-white text-center").Build(),
					S2Text("mp_song_artist", "{{$app.player.currentWork.artist | default:'歌推推精选'}}", "text-[25rpx] text-[#a1a1aa] text-center mt-[8rpx]").Build(),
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
								"title":             "{{$app.player.currentWork.title | default:'晨光微醺'}}",
								"artist":            "{{$app.player.currentWork.artist | default:'歌推推精选'}}",
								"cover_color":       "{{$app.player.currentWork.cover_color | default:'#242428'}}",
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
						Subtitle:  "{{$app.player.currentWork.artist | default:'歌推推精选'}}",
						Icon:      "user",
						IconBG:    "bg-[#fff0f3]",
						IconColor: "text-[#ff2d55]",
						Action:    gttNavAction("music_creator", map[string]interface{}{"creator_id": "{{$app.player.currentWork.creator_id | default:$data.player_song.creator.id}}"}),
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

		// 7. music_tag（流派与标签广场）
		{
			PageID: "music_tag",
			Title:  "音乐标签",
			DataSources: []models.PageDataSource{
				{Key: "tags", Upstream: "gtt_analytics", Path: "/mini/music/search", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"tag": "{{$query.tag | default:''}}"}},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("mt", "流派", "音乐标签广场", ""),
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
									*gttQueryAction("/mini/music/search", "GET", map[string]interface{}{"tag": "{{$state.tag_id}}"}, "tags", true),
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

		// 9. music_token_ledger（激励账本）
		{
			PageID: "music_token_ledger",
			Title:  "激励账本",
			DataSources: []models.PageDataSource{
				{Key: "ledger", Upstream: "gtt_analytics", Path: "/mini/u/music/credits", Method: "POST", Trigger: "on_load"},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("mtl", "账户激励", "激励账本", "听歌激励余额与变动明细"),
				gttKPIGrid("mtl", [][2]string{
					{"可用激励余额", "{{$data.ledger.balance | default:'0'}}"},
					{"累计激励记录", "{{$data.ledger.records | count}}"},
				}),
				gttDataTableCard("mtl_tbl", "{{$data.ledger.records}}", [][2]string{
					{"created_at", "时间"},
					{"reason", "明细"},
					{"delta", "变动"},
				}),
			},
		},

		// 10. music_insights（音乐数据洞察）
		{
			PageID: "music_insights",
			Title:  "音乐洞察",
			DataSources: []models.PageDataSource{
				{Key: "works", Upstream: "gtt_analytics", Path: "/mini/u/music/works/list", Method: "POST", Trigger: "on_load"},
				{Key: "work_detail", Upstream: "gtt_analytics", Path: "/mini/music/work", Method: "GET", Trigger: "on_load", Optional: true, Query: map[string]interface{}{"work_id": "{{$query.work_id}}"}},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("mi", "数据洞察", "{{$data.work_detail.title | default:'作品表现洞察'}}", "{{$data.work_detail.creator.name | default:'原创音乐作品播放与互动数据概览'}}"),
				gttKPIGrid("mi", [][2]string{
					{"作品总数", "{{$data.works.total | default:'0'}}"},
					{"当前作品播放", "{{$data.work_detail.play_count | format_wan}}"},
				}),
				gttMusicTrackLoop("mi_works", "{{$data.works.works}}", "暂无作品数据"),
			},
		},

		// 11. music_rights（版权与发行权益）
		{
			PageID: "music_rights",
			Title:  "版权与权益",
			DataSources: []models.PageDataSource{
				{Key: "rights", Upstream: "gtt_analytics", Path: "/mini/u/music/work/rights", Method: "GET", Trigger: "on_load"},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("mr", "资产管理", "版权资产与授权管理", ""),
				gttDataTableCard("mr_tbl", "{{$data.rights.items}}", [][2]string{{"title", "作品"}, {"holder_name", "权利人"}, {"scope", "授权范围"}, {"status", "状态"}}),
				// 权利材料提交表单
				S2View(
					"mr_form_card",
					"flex flex-col bg-white rounded-[22rpx] p-[24rpx] border-[1rpx] border-[#eceef2] mb-[16rpx] gap-[14rpx]",
					S2Text("mr_form_title", "提交权利声明与授权信息", "text-[28rpx] font-bold text-[#101114]").Build(),
					S2Input("mr_work_id", "rights_work_id", "请输入作品 ID", "h-[76rpx] bg-[#f5f6fa] rounded-[14rpx] px-[20rpx] text-[25rpx] text-[#101114]").Build(),
					S2Input("mr_holder_name", "rights_holder_name", "权利人名称（词曲/录音著作权人）", "h-[76rpx] bg-[#f5f6fa] rounded-[14rpx] px-[20rpx] text-[25rpx] text-[#101114]").Build(),
					S2Input("mr_scope", "rights_scope", "授权范围（如：信息网络传播权 / 词曲同步权）", "h-[76rpx] bg-[#f5f6fa] rounded-[14rpx] px-[20rpx] text-[25rpx] text-[#101114]").Build(),
					S2Input("mr_region", "rights_region", "授权地区（如：中国大陆 / 全球）", "h-[76rpx] bg-[#f5f6fa] rounded-[14rpx] px-[20rpx] text-[25rpx] text-[#101114]").Build(),
					S2Input("mr_channels", "rights_channels", "发行渠道（如：网易云音乐,QQ音乐,汽水音乐）", "h-[76rpx] bg-[#f5f6fa] rounded-[14rpx] px-[20rpx] text-[25rpx] text-[#101114]").Build(),
					S2Button("mr_submit_btn", "提交权利材料审核", "w-full h-[80rpx] rounded-full bg-[#165dff] text-white text-[27rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-80").
						WithAction(gttPostAction("/mini/u/music/work/rights", map[string]interface{}{
							"work_id":     "{{$state.rights_work_id}}",
							"holder_name": "{{$state.rights_holder_name}}",
							"scope":       "{{$state.rights_scope}}",
							"region":      "{{$state.rights_region}}",
							"channels":    "{{$state.rights_channels}}",
						}, "", false,
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "权利材料已提交审核"}},
							*gttQueryAction("/mini/u/music/work/rights", "GET", nil, "rights", true),
						)).Build(),
				).Build(),
				S2Button("mr_upload", "前往上传新作品", "w-full h-[84rpx] rounded-full bg-white text-[#165dff] border-[1rpx] border-[#165dff] text-[28rpx] font-semibold flex items-center justify-center mt-[8rpx]").
					WithActiveTW("opacity-80").
					WithAction(gttNavAction("music_webview", nil)).Build(),
			},
		},

		// 12-14. game_hub（纯 S2View + Tailwind 拼出 280rpx 深黑 Apple Arcade 大视觉卡片）
		{
			PageID: "game_hub",
			Title:  "歌推推 · 音游大厅",
			Blocks: []models.BlockItem{
				S2View(
					"gh_root",
					"flex flex-col w-full pb-[160rpx]",
					gttAppleKickerHeader("gh", "音游", "精选音游", ""),
					// 卡片 1：节奏回响 Beat Echo（顶部 280rpx 深黑大视觉区 2×2 四色鼓垫 + 底部白底信息区）
					S2View(
						"gh_card_echo",
						"flex flex-col bg-white rounded-[28rpx] mb-[24rpx] shadow-sm border-[1rpx] border-[#eceef2] overflow-hidden",
						S2View(
							"gh_echo_stage",
							"w-full h-[280rpx] bg-[#12131a] p-[24rpx] grid grid-cols-2 gap-[16rpx]",
							S2View("gh_pad_1", "w-full h-full rounded-[20rpx] bg-[#ff453a] shadow-sm").Build(),
							S2View("gh_pad_2", "w-full h-full rounded-[20rpx] bg-[#30d158] shadow-sm").Build(),
							S2View("gh_pad_3", "w-full h-full rounded-[20rpx] bg-[#ffd60a] shadow-sm").Build(),
							S2View("gh_pad_4", "w-full h-full rounded-[20rpx] bg-[#0a84ff] shadow-sm").Build(),
						).Build(),
						S2View(
							"gh_echo_bottom",
							"flex flex-row items-center justify-between gap-[16rpx] bg-white px-[24rpx] py-[22rpx]",
							S2View(
								"gh_echo_info",
								"flex flex-col flex-1 overflow-hidden",
								S2Text("gh_echo_cat", "节奏鼓垫", "text-[20rpx] font-semibold text-[#8e8e93]").Build(),
								S2Text("gh_echo_title", "节奏回响 Beat Echo", "text-[32rpx] font-extrabold text-[#101114] leading-[1.25] mt-[4rpx]").Build(),
								S2Text("gh_echo_sub", "四键鼓点精准击打，跟随热歌冲击高分", "text-[22rpx] text-[#727882] mt-[6rpx] truncate").Build(),
							).Build(),
							S2View(
								"gh_echo_cta",
								"flex flex-col items-end shrink-0 gap-[6rpx]",
								S2Text("gh_echo_enter", "进入挑战", "text-[21rpx] text-[#8e8e93]").Build(),
								S2View(
									"gh_echo_play",
									"px-[28rpx] h-[56rpx] rounded-full bg-[#ff2d55] flex items-center justify-center",
									S2Text("gh_echo_play_txt", "PLAY", "text-[23rpx] font-extrabold text-white").Build(),
								).Build(),
							).Build(),
						).Build(),
					).WithActiveTW("opacity-80").WithAction(&models.BlockAction{
						Type:    "navigate",
						Payload: map[string]interface{}{"url": "/subgames/beatEcho/index", "page_id": "/subgames/beatEcho/index"},
					}).Build(),
					// 卡片 2：轨道节拍 Orbit Beat（顶部 280rpx 深黑大视觉区红白双同心圆环+霓虹绿节拍光点 + 底部白底信息区）
					S2View(
						"gh_card_orbit",
						"flex flex-col bg-white rounded-[28rpx] mb-[24rpx] shadow-sm border-[1rpx] border-[#eceef2] overflow-hidden",
						S2View(
							"gh_orbit_stage",
							"relative w-full h-[280rpx] bg-[#0d0e14] flex items-center justify-center overflow-hidden",
							S2View(
								"gh_orbit_ring_outer",
								"relative w-[196rpx] h-[196rpx] rounded-full border-[4rpx] border-[#ff2d55] flex items-center justify-center",
								S2View("gh_orbit_dot_1", "absolute top-[-10rpx] left-[50%] w-[20rpx] h-[20rpx] rounded-full bg-[#30d158]").Build(),
								S2View("gh_orbit_dot_2", "absolute bottom-[18rpx] right-[8rpx] w-[16rpx] h-[16rpx] rounded-full bg-[#30d158]").Build(),
								S2View(
									"gh_orbit_ring_mid",
									"w-[120rpx] h-[120rpx] rounded-full border-[3rpx] border-white flex items-center justify-center",
									S2View("gh_orbit_core", "w-[32rpx] h-[32rpx] rounded-full bg-[#ff2d55]").Build(),
								).Build(),
							).Build(),
						).Build(),
						S2View(
							"gh_orbit_bottom",
							"flex flex-row items-center justify-between gap-[16rpx] bg-white px-[24rpx] py-[22rpx]",
							S2View(
								"gh_orbit_info",
								"flex flex-col flex-1 overflow-hidden",
								S2Text("gh_orbit_cat", "星轨节拍", "text-[20rpx] font-semibold text-[#8e8e93]").Build(),
								S2Text("gh_orbit_title", "轨道节拍 Orbit Beat", "text-[32rpx] font-extrabold text-[#101114] leading-[1.25] mt-[4rpx]").Build(),
								S2Text("gh_orbit_sub", "环形星轨节奏捕捉，解锁限定曲库徽章", "text-[22rpx] text-[#727882] mt-[6rpx] truncate").Build(),
							).Build(),
							S2View(
								"gh_orbit_cta",
								"flex flex-col items-end shrink-0 gap-[6rpx]",
								S2Text("gh_orbit_enter", "进入挑战", "text-[21rpx] text-[#8e8e93]").Build(),
								S2View(
									"gh_orbit_play",
									"px-[28rpx] h-[56rpx] rounded-full bg-[#ff2d55] flex items-center justify-center",
									S2Text("gh_orbit_play_txt", "PLAY", "text-[23rpx] font-extrabold text-white").Build(),
								).Build(),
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
			Title:        "歌推推数据分析",
			LayoutConfig: `{"content_padding":{"top":14,"right":20,"bottom":20,"left":20}}`,
			DataSources: []models.PageDataSource{
				{Key: "rankings", Upstream: "gtt_analytics", Path: "/mini_analysis/rank_list", Method: "GET", Trigger: "on_load"},
				{Key: "top_playlists", Upstream: "gtt_analytics", Path: "/mini_analysis/playlist/top_increment", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "custom_ranks", Upstream: "gtt_analytics", Path: "/mini_analysis/u/custom_playlist_ranks", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "shield_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/summary_report", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.has_artist_shield", Eq: true}},
			},
			Blocks: []models.BlockItem{
				// 1. 蓝紫渐变外胶囊搜索栏（左白胶囊 picker + 中白圆角输入框 + 右蓝紫渐变按钮 + route_map）
				S2View(
					"ah_search",
					"bg-[linear-gradient(135deg,#667eea,#764ba2)] rounded-[50rpx] p-[6rpx] flex flex-row items-center gap-[8rpx] mb-[14rpx] shadow-sm",
					S2Picker(
						"ah_search_type",
						"selector",
						"analysis_search_type",
						"h-[64rpx] min-w-[108rpx] px-[18rpx] rounded-[32rpx] bg-white flex flex-row items-center justify-center gap-[6rpx] shrink-0",
						S2Text("ah_search_type_lbl", "{{$state.analysis_search_type | map_label:'song=歌曲,artist=歌手,playlist=歌单,user=用户' | default:'歌曲'}}", "text-[24rpx] font-semibold text-[#667eea] whitespace-nowrap").Build(),
						S2Icon("ah_search_type_caret", "caret-down", "w-[14rpx] h-[14rpx] text-[#667eea]").Build(),
					).WithProps(map[string]interface{}{
						"range_key": "label",
						"value_key": "value",
						"range": []interface{}{
							map[string]interface{}{"label": "歌曲", "value": "song"},
							map[string]interface{}{"label": "歌手", "value": "artist"},
							map[string]interface{}{"label": "歌单", "value": "playlist"},
							map[string]interface{}{"label": "用户", "value": "user"},
						},
					}).Build(),
					S2Input("ah_search_input", "analysis_query", "请输入 ID 或粘贴歌曲链接", "flex-1 h-[64rpx] rounded-[32rpx] bg-white px-[22rpx] text-[25rpx] text-[#101114]").Build(),
					S2Button("ah_search_btn", "分析", "w-[104rpx] h-[64rpx] rounded-[32rpx] bg-[linear-gradient(135deg,#667eea,#764ba2)] text-white text-[24rpx] font-semibold flex items-center justify-center shrink-0").
						WithActiveTW("opacity-80").
						WithAction(gttPiggyback(&models.BlockAction{
							Type: "navigate",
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
									"playlist_id": "{{$state.analysis_query}}",
									"type":        "{{$state.analysis_search_type | default:'song'}}",
								},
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
						S2Icon("ah_qa_fav_ico", "star", "w-[28rpx] h-[28rpx] text-[#ff9f0a]").Build(),
						S2Text("ah_qa_fav_lbl", "我的收藏", "text-[23rpx] font-medium text-[#101114] whitespace-nowrap").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("my_favorites", nil)).Build(),
					S2View("ah_qa_div1", "w-[1rpx] h-[30rpx] bg-[#e6ebf2] shrink-0").Build(),
					S2View(
						"ah_qa_trace",
						"flex-1 flex flex-row items-center justify-center gap-[8rpx]",
						S2Icon("ah_qa_trace_ico", "chart", "w-[28rpx] h-[28rpx] text-[#165dff]").Build(),
						S2Text("ah_qa_trace_lbl", "溯源报告", "text-[23rpx] font-medium text-[#101114] whitespace-nowrap").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("song_trace", nil)).Build(),
					S2View("ah_qa_div2", "w-[1rpx] h-[30rpx] bg-[#e6ebf2] shrink-0").Build(),
					S2View(
						"ah_qa_profile",
						"flex-1 flex flex-row items-center justify-center gap-[8rpx]",
						S2Icon("ah_qa_profile_ico", "user", "w-[28rpx] h-[28rpx] text-[#5856d6]").Build(),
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
						S2Icon("ah_rank_date_caret", "caret-down", "w-[12rpx] h-[12rpx] text-[#666666]").Build(),
					).WithVisibleWhen(rankTabVisible).WithAction(
						gttQueryAction("/mini_analysis/rank_list", "GET", map[string]interface{}{"date": "{{$state.selected_date}}"}, "rankings", true),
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
						// Tab 3: 定制榜（仅当存在定制榜权限时显示，1:1 对齐原版 wx:if="{{customRanks.length > 0}}"）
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
							}).Build(),
					).Build(),
				).Build(),
				// 6A. 排行榜内容区：动态横向子 Tab 绿胶囊（1:1 对齐原版全部真实榜单，默认选中飙升榜）+ 紧致榜单白卡 + 老 VIP 柱状图 + 非 VIP 锁提示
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
								}).Build(),
						).Build(),
					).Build(),
				).WithVisibleWhen(rankTabVisible).Build(),
				S2View(
					"ah_song_rank_list",
					"w-full",
					gttAnalysisSongList(
						"ah_song", "预估昨日播放量",
						"{{$data.rankings.rankings | pick_key:$state.active_ranking_tab | default:$data.rankings.default_items}}",
						"暂无榜单数据",
						gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"}),
					),
				).WithVisibleWhen(rankTabVisible).Build(),
				S2View(
					"ah_traffic_paywall",
					"flex flex-col w-full mb-[16rpx]",
					// 老 VIP 解锁柱状图
					S2View(
						"ah_traffic_chart_box",
						"bg-white rounded-[16rpx] p-[20rpx] shadow-sm",
						S2Text("ah_traffic_chart_t", "榜单流量分布", "text-[26rpx] font-semibold text-[#101114] mb-[12rpx]").Build(),
						S2Chart("ah_traffic_chart", "bar", "w-full").WithProps(map[string]interface{}{
							"height": 180,
							"x_axis": "{{$data.rankings.traffic_x_axis | default:$data.rankings.dates}}",
							"series": "{{$data.rankings.traffic_series_by_board | pick_key:$state.active_ranking_tab | default:$data.rankings.default_traffic_series}}",
						}).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
					// 非 VIP 锁提示
					S2View(
						"ah_traffic_lock",
						"flex flex-col items-center justify-center bg-white rounded-[22rpx] p-[32rpx] border-[1rpx] border-[#eceef2] shadow-sm",
						S2Icon("ah_traffic_lock_ico", "shield", "w-[44rpx] h-[44rpx] text-[#ff9f0a] mb-[10rpx]").Build(),
						S2Text("ah_traffic_lock_t", "流量分布图表仅 VIP 可见", "text-[26rpx] font-semibold text-[#101114] mb-[14rpx]").Build(),
						S2Button("ah_traffic_lock_btn", "申请开通 VIP", "px-[36rpx] h-[64rpx] rounded-full bg-[#07c160] text-white text-[24rpx] font-semibold flex items-center justify-center").
							WithAction(gttOpenVIPModalAction()).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
				).WithVisibleWhen(rankTabVisible).Build(),
				// 6B. 歌单内容区：1:1 对齐原版 50%/50% 等宽双分段切换条（纯本地切换不重发请求）+ 互斥达人/非达人列表（无序号、左封面、中三行含蓝标胶囊、右红字增量）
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
								S2Image("ah_pl_u_cov", "{{$item.cover_img_url}}", "w-[104rpx] h-[104rpx] rounded-[14rpx] bg-[#eef1f6] shrink-0 overflow-hidden").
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
						).WithProps(map[string]interface{}{"empty_text": "暂无达人歌单数据"}).Build(),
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
								S2Image("ah_pl_o_cov", "{{$item.cover_img_url}}", "w-[104rpx] h-[104rpx] rounded-[14rpx] bg-[#eef1f6] shrink-0 overflow-hidden").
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
						).WithProps(map[string]interface{}{"empty_text": "暂无非达人歌单数据"}).Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$state.playlist_rank_type", "eq": "official"}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.active_tab", "eq": "playlists"}).Build(),
				// 6C. 定制榜内容区：多定制榜横向子 Tab + 3 行元信息白卡（含权限有效期）+ 列表 + 轻量灰底「加载更多 ▼」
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
						// 第 1 行：榜单名 + 日期 picker
						S2View(
							"ah_custom_meta_top",
							"flex flex-row items-center justify-between gap-[12rpx]",
							S2Text("ah_custom_meta_t", "{{$data.custom_rank_data.rank_name | default:'定制歌单榜'}}", "text-[28rpx] font-bold text-[#101114] truncate flex-1").Build(),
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
										"rank_id": "{{$state.active_custom_rank_id}}",
										"date":    "{{$state.custom_rank_date}}",
										"page":    1,
									},
									"custom_rank_data", true,
								),
							).Build(),
						).Build(),
						// 第 2 行：条件摘要
						S2Text("ah_custom_meta_s", "{{$data.custom_rank_data.description | default:'按自定义条件实时追踪歌单增量'}}", "text-[22rpx] text-[#666666] leading-[1.4] mt-[8rpx]").Build(),
						// 第 3 行：左侧歌单总数与已加载条数 + 右侧权限有效期标签
						S2View(
							"ah_custom_meta_sub",
							"flex flex-row items-center justify-between gap-[12rpx] mt-[10rpx] pt-[10rpx] border-t-[1rpx] border-[#f2f3f5]",
							S2Text("ah_custom_meta_count", "共 {{$data.custom_rank_data.total | default:'0'}} 个歌单（已加载 {{$data.custom_rank_data.loaded_count | default:'0'}} 条）", "text-[21rpx] text-[#8e8e93] truncate flex-1").Build(),
							S2Text("ah_custom_meta_expire", "有效期至 {{$data.custom_rank_data.expire_time | default:$data.custom_ranks.ranks.0.expire_time | default:'-'}}", "px-[14rpx] py-[4rpx] rounded-full bg-[#e8f8ef] text-[#07c160] text-[20rpx] font-semibold shrink-0").Build(),
						).Build(),
					).Build(),
					gttAnalysisPlaylistList("ah_custom_list", "{{$data.custom_rank_data.metric_label | default:'昨日播放量增量'}}", "{{$data.custom_rank_data.items}}", "暂无定制榜数据"),
					S2Button("ah_custom_rank_more", "加载更多（已显示 {{$data.custom_rank_data.loaded_count | default:'0'}} / {{$data.custom_rank_data.total | default:'0'}}）▼", "w-full h-[72rpx] rounded-[16rpx] bg-[#f2f3f5] text-[#666666] text-[24rpx] font-medium flex items-center justify-center").
						WithVisibleWhen(map[string]interface{}{"path": "$data.custom_rank_data.has_more", "eq": true}).
						WithActiveTW("opacity-80").
						WithAction(&models.BlockAction{
							Type: "request",
							Payload: map[string]interface{}{
								"url":    "/api/v1/data/query",
								"method": "POST",
								"silent": true,
								"body": map[string]interface{}{
									"upstream": "gtt_analytics",
									"path":     "/mini_analysis/u/custom_playlist_ranks/data",
									"method":   "GET",
									"query": map[string]interface{}{
										"rank_id": "{{$state.active_custom_rank_id}}",
										"date":    "{{$state.custom_rank_date}}",
										"page":    "{{$data.custom_rank_data.next_page | default:2}}",
									},
								},
								"response": map[string]interface{}{
									"save_to_data": "custom_rank_data",
									"append":       true,
									"append_field": "items",
								},
							},
						}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.active_tab", "eq": "custom_ranks"}).Build(),
				// 非 VIP 锁提示与专属客服弹窗入口
				gttVIPServiceModal("ah", "申请开通歌推推数据 VIP"),
			},
		},

		// 16. analysis_profile（数据服务 · 1:1 对齐原版 7 项服务总览 + 权限列表 + 定制榜/溯源/导出近30天记录）
		{
			PageID: "analysis_profile",
			Title:  "数据服务",
			DataSources: []models.PageDataSource{
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load"},
				{Key: "custom_ranks", Upstream: "gtt_analytics", Path: "/mini_analysis/u/custom_playlist_ranks", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"include_all": "1"}, Optional: true},
				{Key: "trace_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/song_trace_report/status", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "export_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist_export/status", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				S2View(
					"ap_hdr",
					"flex flex-row items-center gap-[20rpx] bg-white rounded-[24rpx] p-[24rpx] mb-[16rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2Image("ap_avatar", "{{$data.me.avatar_url}}", "w-[104rpx] h-[104rpx] rounded-full bg-[#eceef2] shrink-0").
						WithVisibleWhen(map[string]interface{}{
							"and": []interface{}{
								map[string]interface{}{"path": "$data.me.avatar_url", "exists": true},
								map[string]interface{}{"path": "$data.me.avatar_url", "neq": ""},
							},
						}).Build(),
					S2View(
						"ap_avatar_fallback",
						"w-[104rpx] h-[104rpx] rounded-full bg-[#eef2ff] flex items-center justify-center shrink-0",
						S2Icon("ap_avatar_ico", "user", "w-[52rpx] h-[52rpx] text-[#667eea]").Build(),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.avatar_url", "eq": ""}).Build(),
					S2View(
						"ap_info",
						"flex flex-col flex-1",
						S2View(
							"ap_name_row",
							"flex flex-row items-center gap-[10rpx]",
							S2Text("ap_name", "{{$data.me.nickname | default:'数据分析师'}}", "text-[32rpx] font-bold text-[#101114]").Build(),
							S2Text("ap_badge", "{{$data.me.is_vip | map_label:'true=数据 VIP,false=体验版'}}", "px-[14rpx] py-[4rpx] rounded-full bg-[#eefbf3] text-[#07c160] text-[20rpx] font-semibold").Build(),
						).Build(),
						S2Text("ap_meta", "VIP 有效期：{{$data.me.vip_expire_time | default:'未开通'}}", "text-[22rpx] text-[#8e8e93] mt-[6rpx]").Build(),
					).Build(),
				).Build(),
				// 7 项服务状态总览卡片（点击任意项弹客服弹窗）
				gttSectionTitle("ap_svc_hdr", "服务状态总览（点击开通/续费）"),
				S2View(
					"ap_svc_grid",
					"grid grid-cols-2 gap-[12rpx] mb-[16rpx]",
					S2View("ap_svc_vip", "bg-white rounded-[18rpx] p-[20rpx] border-[1rpx] border-[#eceef2] flex flex-col gap-[6rpx]",
						S2Text("ap_svc_vip_k", "数据 VIP", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("ap_svc_vip_v", "{{$data.me.vip_expire_time | default:'未开通'}}", "text-[26rpx] font-bold text-[#101114] truncate").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					S2View("ap_svc_shield", "bg-white rounded-[18rpx] p-[20rpx] border-[1rpx] border-[#eceef2] flex flex-col gap-[6rpx]",
						S2Text("ap_svc_shield_k", "歌手盾", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("ap_svc_shield_v", "{{$data.me.has_artist_shield | map_label:'true=已开通,false=未开通' | default:'未开通'}}", "text-[26rpx] font-bold text-[#101114]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					S2View("ap_svc_artist", "bg-white rounded-[18rpx] p-[20rpx] border-[1rpx] border-[#eceef2] flex flex-col gap-[6rpx]",
						S2Text("ap_svc_artist_k", "歌手数据分析", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("ap_svc_artist_v", "{{$data.me.has_artist_permission | map_label:'true=已开通,false=未开通' | default:'未开通'}}", "text-[26rpx] font-bold text-[#101114]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					S2View("ap_svc_user_pl", "bg-white rounded-[18rpx] p-[20rpx] border-[1rpx] border-[#eceef2] flex flex-col gap-[6rpx]",
						S2Text("ap_svc_user_pl_k", "用户歌单分析", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("ap_svc_user_pl_v", "{{$data.me.has_user_playlist_permission | map_label:'true=已开通,false=未开通' | default:'未开通'}}", "text-[26rpx] font-bold text-[#101114]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					S2View("ap_svc_custom", "bg-white rounded-[18rpx] p-[20rpx] border-[1rpx] border-[#eceef2] flex flex-col gap-[6rpx]",
						S2Text("ap_svc_custom_k", "定制歌单榜", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("ap_svc_custom_v", "{{$data.custom_ranks.ranks | count}} 个榜单", "text-[26rpx] font-bold text-[#101114]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					S2View("ap_svc_trace", "bg-white rounded-[18rpx] p-[20rpx] border-[1rpx] border-[#eceef2] flex flex-col gap-[6rpx]",
						S2Text("ap_svc_trace_k", "溯源报告剩余", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("ap_svc_trace_v", "{{$data.trace_status.available_report_count | default:'0'}} 次", "text-[26rpx] font-bold text-[#165dff]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
					S2View("ap_svc_export", "bg-white rounded-[18rpx] p-[20rpx] border-[1rpx] border-[#eceef2] flex flex-col gap-[6rpx] col-span-2",
						S2Text("ap_svc_export_k", "歌单导出剩余次数", "text-[22rpx] text-[#8e8e93]").Build(),
						S2Text("ap_svc_export_v", "{{$data.export_status.available_export_count | default:'0'}} 次", "text-[26rpx] font-bold text-[#07c160]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 我的权限列表
				gttSectionTitle("ap_access_hdr", "我的权限列表"),
				gttDataTableCard("ap_access_tbl", "{{$data.me.access_list}}", [][2]string{
					{"name", "权限项"},
					{"expire_time", "到期时间"},
				}),
				// 我的定制歌单榜
				gttSectionTitle("ap_custom_hdr", "我的定制歌单榜"),
				S2For("ap_custom_for", "{{$data.custom_ranks.ranks}}", "flex flex-col w-full mb-[16rpx]",
					S2View("ap_custom_row", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[22rpx] py-[18rpx] mb-[10rpx] border-[1rpx] border-[#eceef2]",
						S2View("ap_custom_l", "flex flex-col flex-1 overflow-hidden",
							S2Text("ap_custom_n", "{{$item.name | default:'定制歌单榜'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
							S2Text("ap_custom_e", "有效期至：{{$item.expire_time | default:'-'}}", "text-[21rpx] text-[#8e8e93] mt-[4rpx]").Build(),
						).Build(),
						S2Text("ap_custom_arr", "{{$item.is_expired | map_label:'true=已过期,false=有效' | default:'查看'}} ›", "text-[23rpx] text-[#07c160] font-semibold shrink-0").
							WithCondTW(&models.ConditionRule{Path: "$item.is_expired", Eq: true}, "text-[#8e8e93]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("analysis_home", map[string]interface{}{"tab": "custom_ranks", "rank_id": "$item.rank_id"})).Build(),
				).WithEmptyNode(
					S2View("ap_custom_empty", "bg-white rounded-[18rpx] py-[28rpx] flex items-center justify-center mb-[16rpx] border-[1rpx] border-[#eceef2]",
						S2Text("ap_custom_empty_t", "暂无定制歌单榜权限", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
				// 近 30 天溯源报告
				gttSectionTitle("ap_trace_hdr", "近 30 天溯源报告"),
				S2For("ap_trace_for", "{{$data.trace_status.reports}}", "flex flex-col w-full mb-[16rpx]",
					S2View("ap_trace_row", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[22rpx] py-[18rpx] mb-[10rpx] border-[1rpx] border-[#eceef2]",
						S2View("ap_trace_l", "flex flex-col flex-1 overflow-hidden",
							S2Text("ap_trace_n", "{{$item.song_name | default:'歌曲溯源报告'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
							S2Text("ap_trace_t", "{{$item.created_at | default:'-'}} · {{$item.status | default:'已完成'}}", "text-[21rpx] text-[#8e8e93] mt-[4rpx]").Build(),
						).Build(),
						S2Text("ap_trace_arr", "详情 ›", "text-[23rpx] text-[#165dff] font-semibold shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("song_trace_report_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
				).WithEmptyNode(
					S2View("ap_trace_empty", "bg-white rounded-[18rpx] py-[28rpx] flex items-center justify-center mb-[16rpx] border-[1rpx] border-[#eceef2]",
						S2Text("ap_trace_empty_t", "近 30 天暂无溯源报告", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
				// 近 30 天歌单导出
				gttSectionTitle("ap_export_hdr", "近 30 天歌单导出"),
				S2For("ap_export_for", "{{$data.export_status.tasks}}", "flex flex-col w-full mb-[16rpx]",
					S2View("ap_export_row", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[22rpx] py-[18rpx] mb-[10rpx] border-[1rpx] border-[#eceef2]",
						S2View("ap_export_l", "flex flex-col flex-1 overflow-hidden",
							S2Text("ap_export_n", "{{$item.task_name | default:$item.playlist_name | default:'歌单导出报告'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
							S2Text("ap_export_t", "{{$item.created_at | default:'-'}} · {{$item.status | default:'已完成'}}", "text-[21rpx] text-[#8e8e93] mt-[4rpx]").Build(),
						).Build(),
						S2Text("ap_export_arr", "详情 ›", "text-[23rpx] text-[#165dff] font-semibold shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_export_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
				).WithEmptyNode(
					S2View("ap_export_empty", "bg-white rounded-[18rpx] py-[28rpx] flex items-center justify-center mb-[16rpx] border-[1rpx] border-[#eceef2]",
						S2Text("ap_export_empty_t", "近 30 天暂无歌单导出记录", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
				gttMenuCard("ap_menu", "常用数据工具", []gttMenuItem{
					{Title: "我的收藏夹", Subtitle: "已收藏的歌曲与歌单数据监控", Icon: "star", IconBG: "bg-[#fff7e6]", IconColor: "text-[#ff9f0a]", Action: gttNavAction("my_favorites", nil)},
					{Title: "收藏日报", Subtitle: "每日播放增量与收藏明细复盘", Icon: "chart", IconBG: "bg-[#eef4ff]", IconColor: "text-[#165dff]", Action: gttNavAction("daily_report", nil)},
					{Title: "歌曲溯源", Subtitle: "多平台扩散曲线与渠道归因", Icon: "chart", IconBG: "bg-[#f3efff]", IconColor: "text-[#5856d6]", Action: gttNavAction("song_trace", nil)},
					{Title: "歌手盾监控", Subtitle: "异常波动监控与告警订阅", Icon: "shield", IconBG: "bg-[#eefbf3]", IconColor: "text-[#07c160]", Action: gttNavAction("artist_shield", nil), VisibleWhen: map[string]interface{}{"path": "$data.me.has_artist_shield", "eq": true}},
					{Title: "热歌推广中心", Subtitle: "多渠道达人歌单投放与效果追踪", Icon: "star", IconBG: "bg-[#fff0f3]", IconColor: "text-[#ff2d55]", Action: gttNavAction("promotion", nil)},
					{Title: "联系专属客服 / 开通 VIP", Subtitle: "获取数据 VIP 与定制榜权限", Icon: "user", IconBG: "bg-[#fff0f3]", IconColor: "text-[#ff2d55]", Action: gttOpenVIPModalAction()},
				}),
				gttVIPServiceModal("ap", "开通 / 续费歌推推 VIP"),
			},
		},

		// 17. promotion（热歌推广 · 1:1 对齐原版横向渠道 Tab + 图文介绍卡 + 底部专属客服二维码与复制微信号）
		{
			PageID: "promotion",
			Title:  "热歌推广",
			DataSources: []models.PageDataSource{
				{Key: "promo", Upstream: "gtt_analytics", Path: "/mini/promotion/config", Method: "GET", Trigger: "on_load"},
				{Key: "kf_info", Upstream: "gtt_analytics", Path: "/mini/kf_info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 横向渠道 Tab（抖音/快手/音乐平台/QQ音乐/汽水音乐/酷狗音乐）
				S2Scroll(
					"pr_tabs_scroll",
					"x",
					"w-full mb-[16rpx]",
					S2For(
						"pr_tabs_for",
						"{{$data.promo.tabs}}",
						"flex flex-row items-center",
						S2View(
							"pr_tab_pill",
							"px-[26rpx] py-[12rpx] rounded-full bg-white border-[1rpx] border-[#e5e7eb] mr-[12rpx] shrink-0",
							S2Text("pr_tab_lbl", "{{$item.label | default:$item.name | default:$item.title}}", "text-[25rpx] font-medium text-[#4b5563] whitespace-nowrap").
								WithCondTW(&models.ConditionRule{And: []models.ConditionRule{
									{Path: "$state.promo_tab", Exists: &boolFalse},
									{Path: "$index", Eq: 0},
								}}, "text-white font-bold").
								WithCondTW(&models.ConditionRule{Path: "$state.promo_tab", Eq: "$item.key"}, "text-white font-bold").Build(),
						).WithCondTW(&models.ConditionRule{And: []models.ConditionRule{
							{Path: "$state.promo_tab", Exists: &boolFalse},
							{Path: "$index", Eq: 0},
						}}, "bg-[#07c160] border-[#07c160]").
							WithCondTW(&models.ConditionRule{Path: "$state.promo_tab", Eq: "$item.key"}, "bg-[#07c160] border-[#07c160]").
							WithAction(&models.BlockAction{
								Type:    "set_state",
								Payload: map[string]interface{}{"key": "promo_tab", "value": "$item.key"},
								OnSuccess: []models.BlockAction{
									{Type: "set_state", Payload: map[string]interface{}{"key": "promo_tab_image", "value": "$item.image"}},
								},
							}).Build(),
					).Build(),
				).Build(),
				// 当前选中渠道的图文介绍卡片
				S2View(
					"pr_detail_card",
					"flex flex-col bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] shadow-sm mb-[16rpx] gap-[14rpx]",
					S2Text("pr_detail_title", "{{$data.promo.tabs_by_key | pick_key:$state.promo_tab | default:$data.promo.default_tab | get:'title' | default:'热歌全渠道推广'}}", "text-[32rpx] font-bold text-[#101114]").Build(),
					S2Text("pr_detail_desc", "{{$data.promo.tabs_by_key | pick_key:$state.promo_tab | default:$data.promo.default_tab | get:'desc' | default:'覆盖抖音、快手、网易云、QQ音乐、汽水音乐、酷狗音乐等全渠道达人推广，定制投放方案，效果全程可追踪。'}}", "text-[25rpx] text-[#4b5563] leading-[1.6]").Build(),
					S2Image("pr_detail_img", "{{$state.promo_tab_image | default:$data.promo.default_tab.image}}", "w-full h-[360rpx] rounded-[16rpx] bg-[#f5f6fa]").
						WithVisibleWhen(map[string]interface{}{
							"or": []interface{}{
								map[string]interface{}{"and": []interface{}{map[string]interface{}{"path": "$state.promo_tab_image", "exists": true}, map[string]interface{}{"path": "$state.promo_tab_image", "neq": ""}}},
								map[string]interface{}{"and": []interface{}{map[string]interface{}{"path": "$state.promo_tab", "exists": false}, map[string]interface{}{"path": "$data.promo.default_tab.image", "exists": true}, map[string]interface{}{"path": "$data.promo.default_tab.image", "neq": ""}}},
							},
						}).Build(),
				).Build(),
				// 底部联系专属客服二维码与复制微信号
				S2View(
					"pr_kf_card",
					"flex flex-col items-center bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] shadow-sm",
					S2Text("pr_kf_title", "联系专属推广顾问", "text-[28rpx] font-bold text-[#101114] mb-[8rpx]").Build(),
					S2Text("pr_kf_sub", "扫码添加微信或复制微信号，获取一对一推广报价与案例", "text-[22rpx] text-[#8e8e93] mb-[18rpx]").Build(),
					S2Image("pr_kf_qr", "{{$data.kf_info.qr_code}}", "w-[280rpx] h-[280rpx] rounded-[16rpx] bg-[#f5f6fa] mb-[18rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.kf_info.qr_code", "neq": ""}).Build(),
					S2Text("pr_kf_wx", "客服微信：{{$data.kf_info.wechat_id | default:'联系客服获取'}}", "text-[24rpx] font-semibold text-[#101114] mb-[16rpx]").Build(),
					S2Button("pr_kf_copy_btn", "复制客服微信号", "w-full h-[80rpx] rounded-full bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-80").
						WithAction(&models.BlockAction{
							Type:    "copy_text",
							Payload: map[string]interface{}{"text": "{{$data.kf_info.wechat_id}}"},
							OnSuccess: []models.BlockAction{
								{Type: "toast", Payload: map[string]interface{}{"text": "微信号已复制"}},
							},
						}).Build(),
				).Build(),
			},
		},

		// 18. search_result（歌曲分析结果 · 1:1 对齐原版主卡 + 收藏 + 6 大来源明细 + 高级图表/溯源入口）
		{
			PageID: "search_result",
			Title:  "歌推推",
			DataSources: []models.PageDataSource{
				{Key: "results", Upstream: "gtt_analytics", Path: "/mini_analysis/u/analyze_song", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"query": "{{$query.q | default:$query.song_id}}"}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 居中白底歌曲主卡（1:1 还原 orig_09：右上角爱心收藏 + 居中歌名/蓝字下划线歌手 + 居中大号微信绿预估播放量）
				S2View(
					"sr_main_card",
					"relative flex flex-col items-center bg-white rounded-[20rpx] px-[28rpx] py-[32rpx] shadow-sm mb-[18rpx]",
					S2View(
						"sr_fav_btn",
						"absolute right-[24rpx] top-[24rpx] w-[60rpx] h-[60rpx] flex items-center justify-center",
						S2Text("sr_fav_ico", "♡", "text-[42rpx] text-[#8e8e93]").
							WithCondTW(&models.ConditionRule{Path: "$state.sr_favorited", Eq: true}, "text-[#ff3b30]").Build(),
					).WithActiveTW("opacity-70").
						WithAction(gttPostAction("/mini_analysis/u/favorite/add", map[string]interface{}{
							"type":      "song",
							"target_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}",
						}, "", false,
							models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "sr_favorited", "value": true}},
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已收藏该歌曲"}},
						)).Build(),
					S2Text("sr_song_name", "{{$data.results.song_name | default:'加载中...'}}", "text-[38rpx] font-bold text-[#101114] text-center px-[48rpx]").Build(),
					S2Text("sr_artist_name", "{{$data.results.artist_name | default:'未知歌手'}}", "text-[26rpx] text-[#1677ff] underline text-center mt-[10rpx]").Build(),
					S2Text("sr_play_lbl", "昨日预估播放量", "text-[23rpx] text-[#8e8e93] text-center mt-[24rpx]").Build(),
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
				// 3. 白底「查看高级数据分析」卡片（折线示意图 + VIP/非 VIP 提示 + 双按钮并排）
				S2View(
					"sr_adv_card",
					"flex flex-col bg-white rounded-[20rpx] px-[28rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("sr_adv_t", "查看高级数据分析", "text-[30rpx] font-bold text-[#101114] mb-[16rpx]").Build(),
					S2Chart("sr_adv_preview", "line", "w-full mb-[16rpx]").WithProps(map[string]interface{}{
						"height": 150,
						"x_axis": []string{"D1", "D2", "D3", "D4", "D5", "D6", "D7"},
						"series": []interface{}{
							map[string]interface{}{"name": "趋势示例", "data": []float64{220, 680, 740, 310, 460, 420, 180}},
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
							WithAction(gttNavAction("search_chart", map[string]interface{}{"song_id": "{{$data.results.song_id | default:$query.song_id | default:$query.q}}"})).Build(),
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

		// 19. search_chart（歌曲详细走势 · 补齐起止日期选择器 + 5 项统计 + 折线图 + 6 来源柱状图 + 非 VIP 锁屏）
		{
			PageID: "search_chart",
			Title:  "高级数据分析",
			DataSources: []models.PageDataSource{
				{Key: "chart_data", Upstream: "gtt_analytics", Path: "/mini_analysis/u/song_detail", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.is_vip", Eq: true}, Query: map[string]interface{}{
					"song_id":    "{{$query.song_id}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("sc", "走势监测", "{{$data.chart_data.song_name | default:'歌曲详细走势'}}", "{{$data.chart_data.artist_name | default:'多维度榜单与播放监测'}}"),
				// 默认近 7 日起止日期选择器（纳入 VIP 门禁）
				S2View(
					"sc_date_row",
					"grid grid-cols-2 gap-[12rpx] mb-[16rpx]",
					S2Picker("sc_start_picker", "date", "chart_start_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("sc_start_lbl", "起：{{$state.chart_start_date | default:'"+defaultStartDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("sc_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/song_detail", "GET", map[string]interface{}{
						"song_id":    "{{$query.song_id}}",
						"start_date": "{{$state.chart_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.chart_end_date | default:'" + defaultEndDate + "'}}",
					}, "chart_data", true)).Build(),
					S2Picker("sc_end_picker", "date", "chart_end_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("sc_end_lbl", "止：{{$state.chart_end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("sc_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/song_detail", "GET", map[string]interface{}{
						"song_id":    "{{$query.song_id}}",
						"start_date": "{{$state.chart_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.chart_end_date | default:'" + defaultEndDate + "'}}",
					}, "chart_data", true)).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// VIP 解锁区：5 项统计 + 播放折线图 + 6 大来源柱状图
				S2View(
					"sc_vip_content",
					"flex flex-col w-full",
					gttKPIGrid("sc", [][2]string{
						{"总播放量", "{{$data.chart_data.total_play | format_wan}}"},
						{"总到账播放", "{{$data.chart_data.total_settled | format_wan}}"},
						{"综合到账率", "{{$data.chart_data.settled_rate | default:'0.0%'}}"},
						{"日均播放量", "{{$data.chart_data.avg_play | format_wan}}"},
						{"日均到账率", "{{$data.chart_data.avg_settled_rate | default:'0.0%'}}"},
						{"昨日预估播放", "{{$data.chart_data.yesterday_play | format_wan}}"},
					}),
					S2View(
						"sc_chart_card",
						"bg-white rounded-[22rpx] p-[20rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
						S2Text("sc_chart_t", "播放量历史走势", "text-[26rpx] font-semibold text-[#101114] mb-[12rpx]").Build(),
						S2Chart("sc_chart", "line", "w-full").WithProps(map[string]interface{}{"height": 180, "x_axis": "{{$data.chart_data.dates | default:$data.chart_data.x_axis}}", "series": "{{$data.chart_data.series}}"}).Build(),
					).Build(),
					S2View(
						"sc_src_chart_card",
						"bg-white rounded-[22rpx] p-[20rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
						S2Text("sc_src_chart_t", "6 大来源分布", "text-[26rpx] font-semibold text-[#101114] mb-[12rpx]").Build(),
						S2Chart("sc_src_chart", "bar", "w-full").WithProps(map[string]interface{}{"height": 180, "x_axis": "{{$data.chart_data.source_x_axis}}", "series": "{{$data.chart_data.source_series}}"}).Build(),
					).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// 非 VIP 锁屏卡片
				S2View(
					"sc_vip_lock",
					"flex flex-col items-center justify-center bg-white rounded-[22rpx] p-[36rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
					S2Icon("sc_lock_ico", "shield", "w-[48rpx] h-[48rpx] text-[#ff9f0a] mb-[12rpx]").Build(),
					S2Text("sc_lock_t", "歌曲详细走势与来源分布仅 VIP 可见", "text-[26rpx] font-semibold text-[#101114] mb-[16rpx]").Build(),
					S2Button("sc_lock_btn", "申请开通 VIP", "px-[40rpx] h-[68rpx] rounded-full bg-[#07c160] text-white text-[24rpx] font-semibold flex items-center justify-center").
						WithAction(gttOpenVIPModalAction()).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
				gttMenuCard("sc_menu", "", []gttMenuItem{
					{Title: "查看歌曲溯源", Subtitle: "分析歌单与多平台扩散路径", Icon: "chart", IconBG: "bg-[#eef4ff]", IconColor: "text-[#165dff]", Action: gttPiggyback(gttNavAction("song_trace", map[string]interface{}{"song_id": "{{$data.chart_data.song_id | default:$query.song_id}}"}))},
				}),
				gttVIPServiceModal("sc", "申请开通歌推推数据 VIP"),
			},
		},

		// 20. playlist_analysis（歌单详情分析 · 1:1 还原 orig_11：左上爱心+大图封面+已监听绿标+创建者头像蓝名+淡蓝标签+整行绿按钮获取联系方式+简介+核心数据柱状图+淡绿2x2增量网格+高级分析卡+数据导出卡+简洁歌曲列表）
		{
			PageID: "playlist_analysis",
			Title:  "歌单详情分析",
			DataSources: []models.PageDataSource{
				{Key: "pl_stat", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist/detail_analyze", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"playlist_id": "{{$query.playlist_id}}", "q": "{{$query.q}}"}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "export_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist_export/status", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 白底歌单头部主卡（1:1 还原 orig_11）
				S2View(
					"pa_hdr_card",
					"relative flex flex-row items-start gap-[22rpx] bg-white rounded-[20rpx] p-[24rpx] shadow-sm mb-[18rpx]",
					S2View(
						"pa_left_col",
						"flex flex-col items-start gap-[12rpx] shrink-0",
						S2View(
							"pa_fav_btn",
							"w-[48rpx] h-[48rpx] flex items-center justify-center",
							S2Text("pa_fav_ico", "♡", "text-[38rpx] text-[#8e8e93]").
								WithCondTW(&models.ConditionRule{Path: "$state.pa_favorited", Eq: true}, "text-[#ff3b30]").Build(),
						).WithActiveTW("opacity-70").
							WithAction(gttPostAction("/mini_analysis/u/favorite/add", map[string]interface{}{
								"type":      "playlist",
								"target_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id}}",
							}, "", false,
								models.BlockAction{Type: "set_state", Payload: map[string]interface{}{"key": "pa_favorited", "value": true}},
								models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已收藏该歌单"}},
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
							S2Text("pa_creator", "{{$data.pl_stat.creator_name | default:'达人精选'}}", "text-[24rpx] text-[#1677ff] truncate").Build(),
						).Build(),
						S2View(
							"pa_tags_wrap",
							"flex flex-row items-center",
							S2Text("pa_tags", "{{$data.pl_stat.tags_text}}", "px-[12rpx] py-[4rpx] rounded-[6rpx] bg-[#edf4ff] text-[#1677ff] text-[20rpx] truncate").Build(),
						).WithVisibleWhen(map[string]interface{}{"path": "$data.pl_stat.tags_text", "neq": ""}).Build(),
						S2Button("pa_contact_btn", "获取联系方式", "w-full h-[68rpx] rounded-full bg-[#07c160] text-white text-[25rpx] font-semibold flex items-center justify-center mt-[6rpx]").
							WithActiveTW("opacity-85").
							WithAction(gttPostAction("/mini_analysis/u/playlist/contact", map[string]interface{}{
								"playlist_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id}}",
							}, "", false, models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已提交获取联系方式请求"}})).Build(),
					).Build(),
				).Build(),
				// 2. 歌单简介白卡（无多余大标题）
				S2View(
					"pa_desc_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[22rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_desc_v", "{{$data.pl_stat.description}}", "text-[25rpx] text-[#333333] leading-[1.55]").Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.pl_stat.description", "neq": ""}).Build(),
				// 3. 核心数据柱状图白卡
				S2View(
					"pa_core_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_core_t", "核心数据（{{$data.pl_stat.data_date | default:'实时数据'}}）", "text-[30rpx] font-bold text-[#101114] mb-[16rpx]").Build(),
					S2Chart("pa_core_chart", "bar", "w-full mb-[12rpx]").WithProps(map[string]interface{}{
						"height": 180,
						"x_axis": "{{$data.pl_stat.core_x_axis}}",
						"series": "{{$data.pl_stat.core_series}}",
					}).Build(),
					S2View(
						"pa_core_nums",
						"grid grid-cols-4 gap-[8rpx] pt-[8rpx] border-t-[1rpx] border-[#f2f3f5]",
						S2View("pa_cn_1", "flex flex-col items-center", S2Text("pa_cn_1k", "播放", "text-[20rpx] text-[#8e8e93]").Build(), S2Text("pa_cn_1v", "{{$data.pl_stat.play_count | format_wan}}", "text-[24rpx] font-bold text-[#101114]").Build()).Build(),
						S2View("pa_cn_2", "flex flex-col items-center", S2Text("pa_cn_2k", "订阅", "text-[20rpx] text-[#8e8e93]").Build(), S2Text("pa_cn_2v", "{{$data.pl_stat.subscribed_count | format_wan}}", "text-[24rpx] font-bold text-[#101114]").Build()).Build(),
						S2View("pa_cn_3", "flex flex-col items-center", S2Text("pa_cn_3k", "分享", "text-[20rpx] text-[#8e8e93]").Build(), S2Text("pa_cn_3v", "{{$data.pl_stat.share_count | default:'0'}}", "text-[24rpx] font-bold text-[#101114]").Build()).Build(),
						S2View("pa_cn_4", "flex flex-col items-center", S2Text("pa_cn_4k", "曲目", "text-[20rpx] text-[#8e8e93]").Build(), S2Text("pa_cn_4v", "{{$data.pl_stat.track_count | default:'0'}}", "text-[24rpx] font-bold text-[#101114]").Build()).Build(),
					).Build(),
				).Build(),
				// 4. 增量数据（较前一日）2x2 淡绿网格卡（1:1 还原 orig_11）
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
				// 5. 歌单高级分析独立白卡
				S2View(
					"pa_adv_card",
					"flex flex-col bg-white rounded-[20rpx] px-[24rpx] py-[24rpx] shadow-sm mb-[18rpx]",
					S2Text("pa_adv_t", "歌单高级分析", "text-[30rpx] font-bold text-[#101114] mb-[10rpx]").Build(),
					S2Text("pa_adv_desc_vip", "您是VIP用户，可查看任选日期的歌单数据分析和联系方式。", "text-[24rpx] text-[#666666] mb-[18rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
					S2Text("pa_adv_desc_lock", "VIP可查看歌单高级分析能力，包含任选日期的数据和联系方式。", "text-[24rpx] text-[#666666] mb-[18rpx]").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).Build(),
					S2Button("pa_adv_btn_vip", "查看高级分析", "w-full h-[76rpx] rounded-[14rpx] bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).
						WithActiveTW("opacity-85").
						WithAction(gttPiggyback(gttNavAction("playlist_advanced_analysis", map[string]interface{}{"playlist_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id}}"}))).Build(),
					S2Button("pa_adv_btn_lock", "申请开通VIP", "w-full h-[76rpx] rounded-[14rpx] bg-[#07c160] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "neq": true}).
						WithActiveTW("opacity-85").
						WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 6. 歌单数据导出独立白卡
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
							S2Text("pa_exp_q", "剩余 {{$data.export_status.available_export_count | default:'0'}} 次", "px-[12rpx] py-[4rpx] rounded-full bg-[#edf4ff] text-[#1677ff] text-[20rpx] font-semibold").Build(),
						).Build(),
						S2Text("pa_exp_desc", "导出歌单快照、歌曲列表和增量数据", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
					S2Text("pa_exp_go", "进入 ›", "text-[25rpx] text-[#1677ff] font-medium shrink-0").Build(),
				).WithActiveTW("opacity-80").
					WithAction(gttNavAction("playlist_export", map[string]interface{}{"playlist_id": "{{$data.pl_stat.playlist_id | default:$query.playlist_id}}"})).Build(),
				// 7. 简洁歌曲列表白卡（无多余播放量空列）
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
								S2Text("pa_tr_artist", "{{$item.artists}}", "text-[22rpx] text-[#1677ff] truncate").Build(),
							).Build(),
						).WithActiveTW("bg-[#f5f5f7]").WithAction(gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})).Build(),
					).WithProps(map[string]interface{}{"empty_text": "暂无曲目明细"}).Build(),
				).Build(),
				gttVIPServiceModal("pa", "申请开通VIP"),
			},
		},

		// 21. artist_search（歌手数据分析）
		{
			PageID: "artist_search",
			Title:  "歌手数据分析",
			DataSources: []models.PageDataSource{
				{Key: "artists", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist/songs_data", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{
					"artist_id":  "{{$query.artist_id | default:$query.q}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
			},
			Blocks: []models.BlockItem{
				gttSearchPill(
					"as", "artist_kw", "输入歌手 ID 或主页链接", "分析", "bg-[#165dff]",
					gttPiggyback(gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
						"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
						"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
					}, "artists", true)),
				),
				S2View(
					"as_date_row",
					"grid grid-cols-2 gap-[12rpx] mb-[16rpx]",
					S2Picker("as_start_picker", "date", "artist_start_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("as_start_lbl", "起：{{$state.artist_start_date | default:'"+defaultStartDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("as_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
						"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
						"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
					}, "artists", true)).Build(),
					S2Picker("as_end_picker", "date", "artist_end_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("as_end_lbl", "止：{{$state.artist_end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("as_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/artist/songs_data", "GET", map[string]interface{}{
						"artist_id":  "{{$state.artist_kw | default:$query.artist_id | default:$query.q}}",
						"start_date": "{{$state.artist_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.artist_end_date | default:'" + defaultEndDate + "'}}",
					}, "artists", true)).Build(),
				).Build(),
				gttAppleKickerHeader("as", "歌手分析", "{{$data.artists.artist_name | default:'歌手数据概览'}}", "代表作播放表现与热力趋势"),
				gttKPIGrid("as", [][2]string{
					{"收录作品数", "{{$data.artists.song_count | default:'0'}}"},
					{"昨日总播放", "{{$data.artists.yesterday_play | format_wan}}"},
				}),
				S2Button("as_monitor_btn", "🛡️ 监控该歌手数据", "w-full h-[76rpx] rounded-[18rpx] bg-[linear-gradient(135deg,#667eea,#764ba2)] text-white text-[26rpx] font-semibold flex items-center justify-center mb-[16rpx]").
					WithActiveTW("opacity-80").
					WithAction(gttPiggyback(gttNavAction("artist_shield", nil))).Build(),
				S2View(
					"as_chart_card",
					"bg-white rounded-[22rpx] p-[20rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
					S2Text("as_chart_t", "歌手近 7 日播放趋势", "text-[26rpx] font-semibold text-[#101114] mb-[12rpx]").Build(),
					S2Chart("as_chart", "line", "w-full").WithProps(map[string]interface{}{"height": 180, "x_axis": "{{$data.artists.dates | default:$data.artists.x_axis}}", "series": "{{$data.artists.trend}}"}).Build(),
				).Build(),
				gttAnalysisSongList("as_list", "昨日播放", "{{$data.artists.songs}}", "暂无歌手作品数据", gttNavAction("song_trace", map[string]interface{}{"song_id": "$item.song_id"})),
				gttVIPServiceModal("as", "分析配额已用完 · 开通 VIP"),
			},
		},

		// 22. user_search（达人/用户歌单聚合）
		{
			PageID: "user_search",
			Title:  "达人歌单分析",
			DataSources: []models.PageDataSource{
				{Key: "users", Upstream: "gtt_analytics", Path: "/mini_analysis/u/user/playlists_data", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{
					"user_id":    "{{$query.user_id | default:$query.q}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
			},
			Blocks: []models.BlockItem{
				gttSearchPill(
					"us", "user_kw", "输入达人用户 ID 或主页链接", "分析", "bg-[#165dff]",
					gttPiggyback(gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
						"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
						"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
					}, "users", true)),
				),
				S2View(
					"us_date_row",
					"grid grid-cols-2 gap-[12rpx] mb-[16rpx]",
					S2Picker("us_start_picker", "date", "user_start_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("us_start_lbl", "起：{{$state.user_start_date | default:'"+defaultStartDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("us_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
						"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
						"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
					}, "users", true)).Build(),
					S2Picker("us_end_picker", "date", "user_end_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("us_end_lbl", "止：{{$state.user_end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("us_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/user/playlists_data", "GET", map[string]interface{}{
						"user_id":    "{{$state.user_kw | default:$query.user_id | default:$query.q}}",
						"start_date": "{{$state.user_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.user_end_date | default:'" + defaultEndDate + "'}}",
					}, "users", true)).Build(),
				).Build(),
				gttAppleKickerHeader("us", "达人分析", "{{$data.users.nickname | default:'达人歌单矩阵'}}", "名下歌单增量汇总与表现排行"),
				gttKPIGrid("us", [][2]string{
					{"歌单总数", "{{$data.users.playlist_count | default:'0'}}"},
					{"昨日总增量", "{{$data.users.total_increment | format_wan}}"},
				}),
				S2Button("us_monitor_btn", "📊 监控用户全部歌单", "w-full h-[76rpx] rounded-[18rpx] bg-[#165dff] text-white text-[26rpx] font-semibold flex items-center justify-center mb-[16rpx]").
					WithActiveTW("opacity-80").
					WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/user/monitor_all_playlists", map[string]interface{}{
						"user_id": "{{$data.users.user_id | default:$state.user_kw | default:$query.user_id}}",
					}, "", false, models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已开启监控该用户全部歌单"}}))).Build(),
				gttAnalysisPlaylistList("us_list", "昨日增量", "{{$data.users.playlists}}", "暂无达人歌单数据"),
				gttVIPServiceModal("us", "分析配额已用完 · 开通 VIP"),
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
						S2Text("mf_sub_desc2", "持续订阅已开启，可用授权：{{$data.dr_sub.available_auth_count | default:'0'}}次", "text-[22rpx] text-white opacity-90").Build(),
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
				// 2. 4 Tab 切换（歌曲 / 歌单 / 歌手 / 用户歌单），切换时按真实 type 重拉收藏列表
				gttChipRowWithAction("mf_filter", "fav_type", [][2]string{{"song", "歌曲"}, {"playlist", "歌单"}, {"artist", "歌手"}, {"user_playlist", "用户歌单"}}, []models.BlockAction{
					*gttQueryAction("/mini_analysis/u/favorite/list", "GET", map[string]interface{}{"type": "{{$state.fav_type | default:'song'}}"}, "favorites", true),
				}),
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
						"flex flex-col w-full",
						gttSectionTitle("mf_artist_hdr", "收藏歌手监控"),
						gttDataTableCard("mf_artist_list", "{{$data.favorites.artists | default:$data.favorites.items}}", [][2]string{
							{"artist_name", "歌手"},
							{"song_count", "作品数"},
							{"yesterday_play", "昨日播放"},
						}),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_artist_permission", "eq": true}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.fav_type", "eq": "artist"}).Build(),
				// 6. 收藏用户歌单列表（含无权限锁提示）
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
						"flex flex-col w-full",
						gttSectionTitle("mf_user_pl_hdr", "收藏用户歌单"),
						gttAnalysisPlaylistList("mf_user_pl_list", "昨日增量", "{{$data.favorites.user_playlists | default:$data.favorites.items}}", "还没有收藏任何用户歌单哦～"),
					).WithVisibleWhen(map[string]interface{}{"path": "$data.me.has_user_playlist_permission", "eq": true}).Build(),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.fav_type", "eq": "user_playlist"}).Build(),
				gttVIPServiceModal("mf", "申请开通高级收藏监控权限"),
			},
		},

		// 24. daily_report（收藏日报 · 1:1 重构为原版紫蓝渐变头 + 订阅控制卡 + 4类增量概览 + 4组收藏明细）
		{
			PageID: "daily_report",
			Title:  "收藏日报",
			DataSources: []models.PageDataSource{
				{Key: "report", Upstream: "gtt_analytics", Path: "/mini_analysis/u/daily_report/data", Method: "GET", Trigger: "on_load"},
				{Key: "dr_sub", Upstream: "gtt_analytics", Path: "/mini_analysis/u/daily_report/status", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				// 1. 紫蓝渐变头部 + 订阅控制卡（订阅/取消/补充授权/立即发送通知）
				S2View(
					"dr_hero_card",
					"flex flex-col bg-[linear-gradient(135deg,#667eea,#764ba2)] rounded-[24rpx] p-[24rpx] mb-[16rpx] shadow-sm gap-[14rpx]",
					S2View(
						"dr_hero_top",
						"flex flex-row items-center justify-between",
						S2View("dr_hero_titles", "flex flex-col",
							S2Text("dr_hero_t", "📊 收藏日报", "text-[34rpx] font-bold text-white").Build(),
							S2Text("dr_hero_s", "每天 11:00 定时推送 · 可用授权 {{$data.dr_sub.available_auth_count | default:'0'}} 次", "text-[22rpx] text-white opacity-90 mt-[4rpx]").Build(),
						).Build(),
						S2Text("dr_hero_badge", "{{$data.dr_sub.is_subscribed | map_label:'true=已订阅,false=未订阅' | default:'未订阅'}}", "px-[18rpx] py-[6rpx] rounded-full bg-[#34c759] text-white text-[22rpx] font-semibold").
							WithCondTW(&models.ConditionRule{Path: "$data.dr_sub.is_subscribed", Neq: true}, "bg-[rgba(255,255,255,0.22)]").Build(),
					).Build(),
					S2View(
						"dr_ctrl_row",
						"grid grid-cols-2 gap-[12rpx]",
						S2Button("dr_sub_btn", "开启订阅", "h-[70rpx] rounded-[14rpx] bg-white text-[#5b6be1] text-[24rpx] font-semibold flex items-center justify-center").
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
								[]models.BlockAction{{Type: "toast", Payload: map[string]interface{}{"text": "未授权订阅消息"}}},
								nil, false,
							)).Build(),
						S2Button("dr_unsub_btn", "取消订阅", "h-[70rpx] rounded-[14rpx] bg-[rgba(255,255,255,0.22)] text-white text-[24rpx] font-semibold flex items-center justify-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).
							WithActiveTW("opacity-85").
							WithAction(gttPostAction("/mini_analysis/u/daily_report/unsubscribe", nil, "", false,
								*gttQueryAction("/mini_analysis/u/daily_report/status", "GET", nil, "dr_sub", true),
							)).Build(),
						S2Button("dr_add_auth_btn", "补充授权 +1", "h-[70rpx] rounded-[14rpx] bg-[rgba(255,255,255,0.22)] text-white text-[24rpx] font-semibold flex items-center justify-center").
							WithActiveTW("opacity-85").
							WithAction(S2SubscribeAction(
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
						S2Button("dr_send_now_btn", "📨 立即发送通知", "col-span-2 h-[72rpx] rounded-[14rpx] bg-white text-[#07c160] text-[24rpx] font-semibold flex items-center justify-center").
							WithVisibleWhen(map[string]interface{}{"path": "$data.dr_sub.is_subscribed", "eq": true}).
							WithActiveTW("opacity-85").
							WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/daily_report/send_now", nil, "", false,
								models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "已触发立即发送日报，请留意微信通知"}},
							))).Build(),
					).Build(),
				).Build(),
				// 2. 4 类增量数据概览卡（总收藏数 + 昨日总增量 + 歌曲/歌单/歌手/用户增量）
				gttKPIGrid("dr", [][2]string{
					{"总收藏数", "{{$data.report.total_favorites | default:'0'}}"},
					{"昨日总播放", "{{$data.report.total_yesterday_play | default:$data.report.yesterday_play | format_wan}}"},
					{"歌曲播放", "{{$data.report.song_total_play | format_wan}}"},
					{"歌单增量", "{{$data.report.playlist_total_increment | default:$data.report.total_increment | format_wan}}"},
					{"歌手播放", "{{$data.report.artist_total_play | format_wan}}"},
					{"用户歌单增量", "{{$data.report.user_playlist_total_increment | format_wan}}"},
				}),
				// 3. 4 组收藏明细列表（歌曲 / 歌单 / 歌手 / 用户歌单）
				gttSectionTitle("dr_songs_hdr", "收藏歌曲明细"),
				gttAnalysisSongList("dr_songs", "昨日播放", "{{$data.report.songs}}", "暂无收藏歌曲日报数据", gttNavAction("search_result", map[string]interface{}{"song_id": "$item.song_id"})),
				gttSectionTitle("dr_pl_hdr", "收藏歌单明细"),
				gttAnalysisPlaylistList("dr_pl", "昨日增量", "{{$data.report.playlists}}", "暂无收藏歌单日报数据"),
				gttSectionTitle("dr_artists_hdr", "收藏歌手明细"),
				gttDataTableCard("dr_artists_tbl", "{{$data.report.artists}}", [][2]string{
					{"name", "歌手"},
					{"yesterday_play", "昨日播放"},
				}),
				gttSectionTitle("dr_user_pl_hdr", "收藏用户歌单明细"),
				gttAnalysisPlaylistList("dr_user_pl", "昨日增量", "{{$data.report.user_playlists}}", "暂无收藏用户歌单日报数据"),
				S2Button("dr_open_setting", "打开微信订阅设置", "w-full h-[76rpx] rounded-full bg-white text-[#727882] text-[24rpx] font-medium border-[1rpx] border-[#eceef2] flex items-center justify-center").
					WithActiveTW("opacity-80").
					WithAction(&models.BlockAction{Type: "open_setting"}).Build(),
			},
		},

		// 25. playlist_advanced_analysis（歌单高级分析 · 补齐 7 天日期选择器 + 播放/增量趋势图 + 每日快照/排名变化 + 非 VIP 锁屏与客服弹窗）
		{
			PageID: "playlist_advanced_analysis",
			Title:  "歌单高级分析",
			DataSources: []models.PageDataSource{
				{Key: "adv", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist/analyze_advanced", Method: "GET", Trigger: "on_load", Optional: true, When: &models.ConditionRule{Path: "$data.me.is_vip", Eq: true}, Query: map[string]interface{}{
					"id":         "{{$query.playlist_id}}",
					"start_date": "{{$query.start_date | default:'" + defaultStartDate + "'}}",
					"end_date":   "{{$query.end_date | default:'" + defaultEndDate + "'}}",
				}},
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("paa", "高级分析", "{{$data.adv.playlist_name | default:'歌单深度分析'}}", "按日快照趋势与曲目排名变化追踪"),
				S2View(
					"paa_date_row",
					"grid grid-cols-2 gap-[12rpx] mb-[16rpx]",
					S2Picker("paa_start_picker", "date", "paa_start_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("paa_start_lbl", "起：{{$state.paa_start_date | default:'"+defaultStartDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("paa_start_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/playlist/analyze_advanced", "GET", map[string]interface{}{
						"id":         "{{$query.playlist_id}}",
						"start_date": "{{$state.paa_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.paa_end_date | default:'" + defaultEndDate + "'}}",
					}, "adv", true)).Build(),
					S2Picker("paa_end_picker", "date", "paa_end_date", "flex flex-row items-center justify-between bg-white rounded-[16rpx] px-[20rpx] py-[14rpx] border-[1rpx] border-[#eceef2]",
						S2Text("paa_end_lbl", "止：{{$state.paa_end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#333333]").Build(),
						S2Icon("paa_end_ico", "caret-down", "w-[14rpx] h-[14rpx] text-[#8e8e93]").Build(),
					).WithAction(gttQueryAction("/mini_analysis/u/playlist/analyze_advanced", "GET", map[string]interface{}{
						"id":         "{{$query.playlist_id}}",
						"start_date": "{{$state.paa_start_date | default:'" + defaultStartDate + "'}}",
						"end_date":   "{{$state.paa_end_date | default:'" + defaultEndDate + "'}}",
					}, "adv", true)).Build(),
				).Build(),
				// VIP 解锁区：播放/增量趋势图 + 每日快照与排名变化列表
				S2View(
					"paa_ret_unlocked",
					"flex flex-col w-full",
					S2View(
						"paa_chart_card",
						"bg-white rounded-[22rpx] p-[20rpx] border-[1rpx] border-[#eceef2] mb-[16rpx]",
						S2Text("paa_chart_t", "播放与日增量趋势", "text-[26rpx] font-semibold text-[#101114] mb-[12rpx]").Build(),
						S2Chart("paa_chart", "line", "w-full").WithProps(map[string]interface{}{"height": 180, "x_axis": "{{$data.adv.dates | default:$data.adv.x_axis}}", "series": "{{$data.adv.series}}"}).Build(),
					).Build(),
					gttSectionTitle("paa_ret_hdr", "每日快照与曲目排名变化"),
					gttDataTableCard("paa_tbl", "{{$data.adv.snapshots | default:$data.adv.items}}", [][2]string{
						{"date", "日期"},
						{"play_count", "播放量"},
						{"increment", "日增量"},
					}),
				).WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
				// 非 VIP 锁屏卡片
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

		// 26. song_trace（歌曲溯源 · 1:1 对齐原版顶部剩余次数卡 + 开始/结束双日期默认昨天 + 余额不足引导客服 + 历史报告）
		{
			PageID: "song_trace",
			Title:  "歌曲溯源",
			DataSources: []models.PageDataSource{
				{Key: "trace_status", Upstream: "gtt_analytics", Path: "/mini_analysis/u/song_trace_report/status", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"song_id": "{{$query.song_id}}", "work_id": "{{$query.work_id}}"}},
			},
			Blocks: []models.BlockItem{
				// 顶部剩余次数卡片
				S2View(
					"st_quota_card",
					"flex flex-row items-center justify-between bg-[linear-gradient(135deg,#667eea,#764ba2)] rounded-[22rpx] p-[24rpx] mb-[16rpx] shadow-sm",
					S2View("st_quota_l", "flex flex-col",
						S2Text("st_quota_k", "溯源报告剩余次数", "text-[22rpx] text-white opacity-90").Build(),
						S2Text("st_quota_v", "{{$data.trace_status.available_report_count | default:'0'}} 次", "text-[40rpx] font-bold text-white mt-[4rpx]").Build(),
					).Build(),
					S2Button("st_quota_add_btn", "申请增加次数", "px-[26rpx] h-[64rpx] rounded-full bg-white text-[#5b6be1] text-[23rpx] font-semibold flex items-center justify-center shrink-0").
						WithActiveTW("opacity-85").
						WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 创建溯源报告表单（开始 + 结束双日期选择器，默认昨天）
				S2View(
					"st_create_card",
					"flex flex-col bg-white rounded-[22rpx] p-[24rpx] border-[1rpx] border-[#eceef2] mb-[16rpx] gap-[14rpx]",
					S2Input("st_song_input", "trace_song_id", "请输入歌曲 ID 或链接", "h-[76rpx] bg-[#f5f6fa] rounded-[14rpx] px-[20rpx] text-[25rpx] text-[#101114]").Build(),
					S2View(
						"st_date_row",
						"flex flex-row items-center gap-[12rpx]",
						S2Picker("st_start_date", "date", "start_date", "flex-1 flex flex-row items-center justify-between bg-[#f5f6fa] rounded-[14rpx] px-[18rpx] py-[16rpx]",
							S2Text("st_start_lbl", "开始：{{$state.start_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#101114]").Build(),
						).Build(),
						S2Picker("st_end_date", "date", "end_date", "flex-1 flex flex-row items-center justify-between bg-[#f5f6fa] rounded-[14rpx] px-[18rpx] py-[16rpx]",
							S2Text("st_end_lbl", "结束：{{$state.end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#101114]").Build(),
						).Build(),
					).Build(),
					S2Button("st_run_btn", "🚀 创建溯源报告", "w-full h-[80rpx] rounded-full bg-[#165dff] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-80").
						WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/song_trace_report/create", map[string]interface{}{
							"song_id":    "{{$state.trace_song_id | default:$query.song_id | default:$query.work_id}}",
							"start_date": "{{$state.start_date | default:'" + defaultEndDate + "'}}",
							"end_date":   "{{$state.end_date | default:'" + defaultEndDate + "'}}",
						}, "", false,
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "溯源报告任务已创建"}},
							*gttQueryAction("/mini_analysis/u/song_trace_report/status", "GET", map[string]interface{}{"song_id": "{{$state.trace_song_id | default:$query.song_id | default:$query.work_id}}"}, "trace_status", true),
						))).Build(),
				).Build(),
				gttSectionTitle("st_hist_hdr", "近 30 天历史溯源报告"),
				S2For("st_hist_for", "{{$data.trace_status.reports}}", "flex flex-col w-full mb-[16rpx]",
					S2View("st_hist_row", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[22rpx] py-[18rpx] mb-[10rpx] border-[1rpx] border-[#eceef2]",
						S2View("st_hist_l", "flex flex-col flex-1 overflow-hidden",
							S2Text("st_hist_n", "{{$item.song_name | default:'歌曲溯源报告'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
							S2Text("st_hist_t", "{{$item.created_at | default:'-'}} · {{$item.status | default:'已完成'}}", "text-[21rpx] text-[#8e8e93] mt-[4rpx]").Build(),
						).Build(),
						S2Text("st_hist_arr", "详情 ›", "text-[23rpx] text-[#165dff] font-semibold shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("song_trace_report_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
				).WithEmptyNode(
					S2View("st_hist_empty", "bg-white rounded-[18rpx] py-[32rpx] flex items-center justify-center mb-[16rpx] border-[1rpx] border-[#eceef2]",
						S2Text("st_hist_empty_t", "暂无历史溯源报告", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
				gttVIPServiceModal("st", "申请增加溯源报告次数"),
			},
		},

		// 27. song_trace_report_detail（单曲追踪报告详情 · 公开分享页免登录路由）
		{
			PageID: "song_trace_report_detail",
			Title:  "追踪报告详情",
			DataSources: []models.PageDataSource{
				{Key: "trace_detail", Upstream: "gtt_analytics", Path: "/mini_analysis/song_trace_report/detail", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"report_id": "{{$query.report_id}}"}},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("strd", "追踪报告", "{{$data.trace_detail.song_name | default:'单曲追踪报告'}}", "已追踪 {{$data.trace_detail.start_date | date_diff_days}} 天"),
				gttDataTableCard("strd_tbl", "{{$data.trace_detail.records}}", [][2]string{
					{"date", "日期"},
					{"source", "来源歌单/渠道"},
					{"plays", "增量播放"},
				}),
				S2Button("strd_download", "下载报告 Excel", "w-full h-[84rpx] rounded-full bg-[#165dff] text-white text-[28rpx] font-semibold flex items-center justify-center").
					WithActiveTW("opacity-80").
					WithAction(&models.BlockAction{Type: "download_file", Payload: map[string]interface{}{
						"url":      "/api/v1/data/download?upstream=gtt_analytics&path=/mini_analysis/song_trace_report/download&report_id={{$query.report_id}}",
						"filename": "song_trace_report.json",
					}}).Build(),
			},
		},

		// 28. playlist_export（歌单数据导出 · 1:1 对齐原版顶部剩余次数卡 + 客服弹窗 + 默认昨天日期 + 近30天记录）
		{
			PageID: "playlist_export",
			Title:  "歌单数据导出",
			DataSources: []models.PageDataSource{
				{Key: "exports", Upstream: "gtt_analytics", Path: "/mini_analysis/u/playlist_export/status", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"playlist_id": "{{$query.playlist_id}}"}},
			},
			Blocks: []models.BlockItem{
				// 顶部剩余次数卡片
				S2View(
					"pe_quota_card",
					"flex flex-row items-center justify-between bg-[linear-gradient(135deg,#07c160,#059669)] rounded-[22rpx] p-[24rpx] mb-[16rpx] shadow-sm",
					S2View("pe_quota_l", "flex flex-col",
						S2Text("pe_quota_k", "歌单导出剩余次数", "text-[22rpx] text-white opacity-90").Build(),
						S2Text("pe_quota_v", "{{$data.exports.available_export_count | default:'0'}} 次", "text-[40rpx] font-bold text-white mt-[4rpx]").Build(),
					).Build(),
					S2Button("pe_quota_add_btn", "申请增加次数", "px-[26rpx] h-[64rpx] rounded-full bg-white text-[#07c160] text-[23rpx] font-semibold flex items-center justify-center shrink-0").
						WithActiveTW("opacity-85").
						WithAction(gttOpenVIPModalAction()).Build(),
				).Build(),
				// 创建歌单导出表单（默认昨天日期）
				S2View(
					"pe_create_card",
					"flex flex-col bg-white rounded-[22rpx] p-[24rpx] border-[1rpx] border-[#eceef2] mb-[16rpx] gap-[14rpx]",
					S2Input("pe_playlist_input", "export_playlist_id", "请输入歌单 ID 或链接", "h-[76rpx] bg-[#f5f6fa] rounded-[14rpx] px-[20rpx] text-[25rpx] text-[#101114]").Build(),
					S2View(
						"pe_date_row",
						"flex flex-row items-center gap-[12rpx]",
						S2Picker("pe_start_date", "date", "export_start_date", "flex-1 flex flex-row items-center justify-between bg-[#f5f6fa] rounded-[14rpx] px-[18rpx] py-[16rpx]",
							S2Text("pe_start_lbl", "开始：{{$state.export_start_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#101114]").Build(),
						).Build(),
						S2Picker("pe_end_date", "date", "export_end_date", "flex-1 flex flex-row items-center justify-between bg-[#f5f6fa] rounded-[14rpx] px-[18rpx] py-[16rpx]",
							S2Text("pe_end_lbl", "结束：{{$state.export_end_date | default:'"+defaultEndDate+"'}}", "text-[23rpx] text-[#101114]").Build(),
						).Build(),
					).Build(),
					S2Button("pe_export_btn", "📥 创建歌单导出任务", "w-full h-[80rpx] rounded-full bg-[#165dff] text-white text-[26rpx] font-semibold flex items-center justify-center").
						WithActiveTW("opacity-80").
						WithAction(gttPiggyback(gttPostAction("/mini_analysis/u/playlist_export/create", map[string]interface{}{
							"playlist_id": "{{$state.export_playlist_id | default:$query.playlist_id}}",
							"start_date":  "{{$state.export_start_date | default:'" + defaultEndDate + "'}}",
							"end_date":    "{{$state.export_end_date | default:'" + defaultEndDate + "'}}",
						}, "", false,
							models.BlockAction{Type: "toast", Payload: map[string]interface{}{"text": "歌单导出任务已提交"}},
							*gttQueryAction("/mini_analysis/u/playlist_export/status", "GET", map[string]interface{}{"playlist_id": "{{$state.export_playlist_id | default:$query.playlist_id}}"}, "exports", true),
						))).Build(),
				).Build(),
				gttSectionTitle("pe_hist_hdr", "近 30 天导出记录"),
				S2For("pe_hist_for", "{{$data.exports.tasks}}", "flex flex-col w-full mb-[16rpx]",
					S2View("pe_hist_row", "flex flex-row items-center justify-between bg-white rounded-[18rpx] px-[22rpx] py-[18rpx] mb-[10rpx] border-[1rpx] border-[#eceef2]",
						S2View("pe_hist_l", "flex flex-col flex-1 overflow-hidden",
							S2Text("pe_hist_n", "{{$item.task_name | default:$item.playlist_name | default:'歌单导出报告'}}", "text-[26rpx] font-semibold text-[#101114] truncate").Build(),
							S2Text("pe_hist_t", "{{$item.created_at | default:'-'}} · {{$item.status | default:'已完成'}}", "text-[21rpx] text-[#8e8e93] mt-[4rpx]").Build(),
						).Build(),
						S2Text("pe_hist_arr", "详情 ›", "text-[23rpx] text-[#165dff] font-semibold shrink-0").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("playlist_export_detail", map[string]interface{}{"report_id": "$item.report_id"})).Build(),
				).WithEmptyNode(
					S2View("pe_hist_empty", "bg-white rounded-[18rpx] py-[32rpx] flex items-center justify-center mb-[16rpx] border-[1rpx] border-[#eceef2]",
						S2Text("pe_hist_empty_t", "近 30 天暂无歌单导出记录", "text-[23rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
				gttVIPServiceModal("pe", "申请增加歌单导出次数"),
			},
		},

		// 29. playlist_export_detail（歌单导出详情 · 公开分享页免登录路由）
		{
			PageID: "playlist_export_detail",
			Title:  "导出任务详情",
			DataSources: []models.PageDataSource{
				{Key: "export_detail", Upstream: "gtt_analytics", Path: "/mini_analysis/playlist_export/detail", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"report_id": "{{$query.report_id}}"}},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("ped", "导出详情", "{{$data.export_detail.task_name | default:'歌单导出任务'}}", "状态：{{$data.export_detail.status | default:'已完成'}}"),
				S2Button("ped_download", "下载导出文件", "w-full h-[84rpx] rounded-full bg-[#165dff] text-white text-[28rpx] font-semibold flex items-center justify-center").
					WithActiveTW("opacity-80").
					WithAction(&models.BlockAction{Type: "download_file", Payload: map[string]interface{}{
						"url":      "/api/v1/data/download?upstream=gtt_analytics&path=/mini_analysis/playlist_export/download&report_id={{$query.report_id}}",
						"filename": "playlist_export.json",
					}}).Build(),
			},
		},

		// 30. artist_shield（歌手盾监控总览 · 补齐 5 项概览指标与异常状态徽章）
		{
			PageID: "artist_shield",
			Title:  "歌手盾监控",
			DataSources: []models.PageDataSource{
				{Key: "shield_sub", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/subscription_status", Method: "GET", Trigger: "on_load"},
				{Key: "shield", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/summary_report", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("ash", "歌手盾", "歌手盾实时护航", "7×24 小时监测歌手数据异常波动与侵权翻唱"),
				gttKPIGrid("ash", [][2]string{
					{"今日总开播", "{{$data.shield.today_total_play | format_wan}}"},
					{"当前护航状态", "{{$data.shield.status | map_label:'abnormal=存在异常,normal=运行正常' | default:'运行正常'}}"},
					{"保护歌手", "{{$data.shield.artist_count | default:'0'}}"},
					{"总歌曲数", "{{$data.shield.total_songs | default:'0'}}"},
					{"上个小时", "{{$data.shield.last_hour_play | format_wan}}"},
					{"异常歌曲", "{{$data.shield.abnormal_songs_count | default:'0'}}"},
				}),
				// 可点击歌手列表（传 $item.artist_id）
				gttSectionTitle("ash_list_hdr", "监控中歌手列表（点击查看详细报告）"),
				S2For(
					"ash_artist_for",
					"{{$data.shield.artists}}",
					"flex flex-col w-full mb-[16rpx]",
					S2View(
						"ash_artist_row",
						"flex flex-row items-center justify-between bg-white rounded-[20rpx] px-[22rpx] py-[18rpx] mb-[12rpx] border-[1rpx] border-[#eceef2]",
						S2View(
							"ash_artist_meta",
							"flex flex-col flex-1 overflow-hidden",
							S2Text("ash_artist_name", "{{$item.artist_name | default:'未命名歌手'}}", "text-[27rpx] font-semibold text-[#101114] truncate").Build(),
							S2Text("ash_artist_sub", "监控作品：{{$item.songs_count | default:'0'}} · 最近巡检：{{$item.updated_at | default:'刚刚'}}", "text-[22rpx] text-[#8e8e93] mt-[4rpx]").Build(),
						).Build(),
						S2Text("ash_artist_status", "{{$item.status_text | default:'正常'}} ›", "text-[23rpx] font-semibold text-[#165dff] shrink-0 ml-[12rpx]").Build(),
					).WithActiveTW("opacity-80").WithAction(gttNavAction("artist_shield_artist", map[string]interface{}{"artist_id": "$item.artist_id"})).Build(),
				).WithEmptyNode(
					S2View("ash_artist_empty", "py-[32rpx] flex items-center justify-center bg-white rounded-[20rpx] mb-[16rpx]",
						S2Text("ash_artist_empty_txt", "暂无监控中歌手", "text-[24rpx] text-[#8e8e93]").Build(),
					).Build(),
				).Build(),
				gttMenuCard("ash_menu", "护航管理", []gttMenuItem{
					{Title: "配置告警订阅", Subtitle: "开启微信服务通知即时推送", Icon: "shield", IconBG: "bg-[#eefbf3]", IconColor: "text-[#07c160]", Action: gttNavAction("artist_shield_subscribe", nil)},
					{Title: "申请开通歌手盾服务", Subtitle: "联系专属客服开通或扩容保护名额", Icon: "user", IconBG: "bg-[#fff0f3]", IconColor: "text-[#ff2d55]", Action: gttOpenVIPModalAction()},
				}),
				gttVIPServiceModal("ash", "申请开通歌手盾服务"),
			},
		},

		// 31. artist_shield_artist（歌手盾详细报告 · 补齐粉丝增减、今日总开播、3态筛选与歌曲明细字段）
		{
			PageID: "artist_shield_artist",
			Title:  "歌手盾详细报告",
			DataSources: []models.PageDataSource{
				{Key: "shield_artists", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/artist_report", Method: "GET", Trigger: "on_load", Query: map[string]interface{}{"artist_id": "{{$query.artist_id}}"}},
			},
			Blocks: []models.BlockItem{
				gttAppleKickerHeader("asa", "护航报告", "{{$data.shield_artists.artist_name | default:'单歌手护航报告'}}", "实时异常监测与歌曲明细"),
				gttKPIGrid("asa", [][2]string{
					{"今日总开播", "{{$data.shield_artists.today_total_play | default:$data.shield_artists.daily_play | format_wan}}"},
					{"保护歌曲数", "{{$data.shield_artists.song_count | default:'0'}}"},
					{"歌手粉丝（增减）", "{{$data.shield_artists.artist_fans | format_wan}} ({{$data.shield_artists.artist_fans_incr | default:'0'}})"},
					{"用户粉丝（增减）", "{{$data.shield_artists.user_fans | format_wan}} ({{$data.shield_artists.user_fans_incr | default:'0'}})"},
				}),
				gttChipRowWithAction("asa_filter", "asa_status_filter", [][2]string{{"all", "全部"}, {"normal", "正常"}, {"abnormal", "异常"}}, nil),
				// 全部歌曲明细（默认或选中 all）
				S2View(
					"asa_tbl_all_wrap",
					"flex flex-col w-full",
					gttDataTableCard("asa_tbl", "{{$data.shield_artists.items}}", [][2]string{
						{"song_name", "歌曲"},
						{"today_play", "今日总"},
						{"last_hour_play", "上个小时"},
						{"abnormal_score", "异常评分"},
						{"status_text", "状态"},
					}),
				).WithVisibleWhen(map[string]interface{}{
					"and": []interface{}{
						map[string]interface{}{"path": "$state.asa_status_filter", "neq": "normal"},
						map[string]interface{}{"path": "$state.asa_status_filter", "neq": "abnormal"},
					},
				}).Build(),
				// 正常歌曲明细
				S2View(
					"asa_tbl_normal_wrap",
					"flex flex-col w-full",
					gttDataTableCard("asa_tbl_normal", "{{$data.shield_artists.items | filter_eq:status=normal}}", [][2]string{
						{"song_name", "歌曲"},
						{"today_play", "今日总"},
						{"last_hour_play", "上个小时"},
						{"abnormal_score", "异常评分"},
						{"status_text", "状态"},
					}),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.asa_status_filter", "eq": "normal"}).Build(),
				// 异常歌曲明细
				S2View(
					"asa_tbl_abnormal_wrap",
					"flex flex-col w-full",
					gttDataTableCard("asa_tbl_abnormal", "{{$data.shield_artists.items | filter_eq:status=abnormal}}", [][2]string{
						{"song_name", "歌曲"},
						{"today_play", "今日总"},
						{"last_hour_play", "上个小时"},
						{"abnormal_score", "异常评分"},
						{"status_text", "状态"},
					}),
				).WithVisibleWhen(map[string]interface{}{"path": "$state.asa_status_filter", "eq": "abnormal"}).Build(),
			},
		},

		// 32. artist_shield_subscribe（防侵权告警订阅 · 1:1 完美还原原版 pages/artistShield/subscribe.wxml）
		{
			PageID: "artist_shield_subscribe",
			Title:  "告警订阅设置",
			DataSources: []models.PageDataSource{
				{Key: "shield_sub", Upstream: "gtt_analytics", Path: "/mini_analysis/u/artist_shield/subscription_status", Method: "GET", Trigger: "on_load"},
			},
			Blocks: []models.BlockItem{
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
					// 双模板独立/共享授权次数区（仅已订阅态展示）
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
					// 订阅通知（未订阅态） / 取消订阅（已订阅态）互斥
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
					// 测试发送区域（仅已订阅态展示）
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
				// 2. 通知时间段设置卡片（仅已订阅态展示）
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
				// 3. 打开微信订阅设置按钮
				S2Button("ass_open_setting_btn", "打开微信订阅设置", "w-full h-[80rpx] rounded-full bg-white text-[#101114] text-[26rpx] font-semibold border-[1rpx] border-[#eceef2] flex items-center justify-center mb-[16rpx]").
					WithActiveTW("opacity-80").
					WithAction(&models.BlockAction{Type: "open_setting"}).Build(),
				gttVIPServiceModal("ass", "申请开通歌手盾服务"),
			},
		},

		// 33. profile（1:1 苹果极简个人中心：无白框圆形头像 + 3 枚磁贴 + 收藏歌曲 + 我的歌单 + 账户与协议）
		{
			PageID: "profile",
			Title:  "歌推推 · 我的",
			DataSources: []models.PageDataSource{
				{Key: "me", Upstream: "gtt_analytics", Path: "/mini/u/info", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "fav_works", Upstream: "gtt_analytics", Path: "/mini/u/music/favorites", Method: "GET", Trigger: "on_load", Optional: true},
				{Key: "my_playlists", Upstream: "gtt_analytics", Path: "/mini/u/music/playlists/list", Method: "GET", Trigger: "on_load", Optional: true},
			},
			Blocks: []models.BlockItem{
				S2View(
					"pf_root",
					"flex flex-col w-full pb-[160rpx]",
					// 1. 无白框直落灰底：左 104rpx 圆形深黑头像（有图显图，无图显白色首字「林」）+ 右侧昵称/黑底 VIP 徽章/有效期横排居中
					S2View(
						"pf_hdr",
						"flex flex-row items-center gap-[22rpx] py-[16rpx] mb-[16rpx]",
						S2View(
							"pf_avatar_box",
							"relative w-[104rpx] h-[104rpx] rounded-full bg-[#101114] flex items-center justify-center shrink-0 overflow-hidden shadow-sm",
							S2Text("pf_avatar_initial", "林", "text-[42rpx] font-bold text-white").Build(),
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
								S2Text("pf_name", "{{$data.me.nickname | default:'歌推推用户'}}", "text-[34rpx] font-bold text-[#101114] truncate").Build(),
								S2Text("pf_vip_badge", "{{$data.me.is_vip | map_label:'true=VIP,false='}}", "px-[14rpx] py-[4rpx] rounded-full bg-[#101114] text-[#ffd60a] text-[20rpx] font-bold shrink-0").
									WithVisibleWhen(map[string]interface{}{"path": "$data.me.is_vip", "eq": true}).Build(),
							).Build(),
							S2Text("pf_vip_expire", "VIP 有效期：{{$data.me.vip_expire_time | default:'未开通'}}", "text-[22rpx] text-[#8e8e93] mt-[6rpx]").Build(),
						).Build(),
					).Build(),
					// 2. 2 列苹果极简大磁贴（仅保留原版 3 枚磁贴：数据中心 / 激励账本 / 电脑上传，绝不含歌手盾监控）
					S2View(
						"pf_core_tiles",
						"grid grid-cols-2 gap-[14rpx] mb-[20rpx]",
						S2View(
							"pf_tile_analysis",
							"flex flex-col bg-white rounded-[24rpx] p-[22rpx] border-[1rpx] border-[#eceef2] shadow-sm",
							S2View(
								"pf_tile_top_1",
								"flex flex-row items-center justify-between mb-[16rpx]",
								S2View("pf_tile_ico_1", "w-[60rpx] h-[60rpx] rounded-[16rpx] bg-[#111111] flex items-center justify-center",
									S2Icon("pf_ico_1", "chart", "w-[28rpx] h-[28rpx] text-white").Build(),
								).Build(),
								S2Text("pf_tile_arr_1", "›", "text-[30rpx] text-[#c7c7cc]").Build(),
							).Build(),
							S2Text("pf_tile_t1", "数据中心", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("pf_tile_d1", "排行榜与定制榜", "text-[21rpx] text-[#8e8e93] mt-[4rpx] truncate").Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("analysis_home", nil)).Build(),
						S2View(
							"pf_tile_ledger",
							"flex flex-col bg-white rounded-[24rpx] p-[22rpx] border-[1rpx] border-[#eceef2] shadow-sm",
							S2View(
								"pf_tile_top_2",
								"flex flex-row items-center justify-between mb-[16rpx]",
								S2View("pf_tile_ico_2", "w-[60rpx] h-[60rpx] rounded-[16rpx] bg-[#ff2d55] flex items-center justify-center",
									S2Icon("pf_ico_2", "star", "w-[28rpx] h-[28rpx] text-white").Build(),
								).Build(),
								S2Text("pf_tile_arr_2", "›", "text-[30rpx] text-[#c7c7cc]").Build(),
							).Build(),
							S2Text("pf_tile_t2", "激励账本", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("pf_tile_d2", "听歌激励明细", "text-[21rpx] text-[#8e8e93] mt-[4rpx] truncate").Build(),
						).WithActiveTW("opacity-80").WithAction(gttNavAction("music_token_ledger", nil)).Build(),
						S2View(
							"pf_tile_upload",
							"flex flex-col bg-white rounded-[24rpx] p-[22rpx] border-[1rpx] border-[#eceef2] shadow-sm",
							S2View(
								"pf_tile_top_3",
								"flex flex-row items-center justify-between mb-[16rpx]",
								S2View("pf_tile_ico_3", "w-[60rpx] h-[60rpx] rounded-[16rpx] bg-[#2f6fed] flex items-center justify-center",
									S2Icon("pf_ico_3", "upload", "w-[28rpx] h-[28rpx] text-white").Build(),
								).Build(),
								S2Text("pf_tile_arr_3", "›", "text-[30rpx] text-[#c7c7cc]").Build(),
							).Build(),
							S2Text("pf_tile_t3", "电脑上传", "text-[28rpx] font-bold text-[#101114]").Build(),
							S2Text("pf_tile_d3", "导入私密音乐", "text-[21rpx] text-[#8e8e93] mt-[4rpx] truncate").Build(),
						).WithActiveTW("opacity-80").WithAction(gttPostAction("/mini/u/music/upload/session", nil, "upload_session", false, models.BlockAction{
							Type:    "set_state",
							Payload: map[string]interface{}{"key": "show_desktop_upload_modal", "value": true},
						})).Build(),
					).Build(),
					// 3. 我的收藏歌曲
					gttSectionTitle("pf_fav_hdr", "我的收藏歌曲"),
					gttMusicTrackLoop("pf_fav_list", "{{$data.fav_works.works}}", "暂无收藏歌曲"),
					// 4. 我的歌单横向轨
					gttSectionTitle("pf_pl_hdr", "我的歌单"),
					gttPosterScrollRow("pf_pl_rail", "{{$data.my_playlists.playlists}}"),
					// 5. 账户与协议（绑定手机号/登录 / 版权与权益 / 用户服务协议 / 隐私保护政策）
					gttMenuCard("pf_account_menu", "账户与协议", []gttMenuItem{
						{Title: "绑定手机号 / 登录", Subtitle: "同步完整音乐数据、配额与 VIP 权益", Icon: "user", IconBG: "bg-[#eefbf3]", IconColor: "text-[#07c160]", Action: gttNavAction("login", nil)},
						{Title: "版权与权益", Subtitle: "版权资产与发行授权管理", Icon: "shield", IconBG: "bg-[#f3efff]", IconColor: "text-[#5856d6]", Action: gttNavAction("music_rights", nil)},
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

		// 35. service_agreement（用户服务协议 · 完整法律正文）
		{
			PageID: "service_agreement",
			Title:  "用户服务协议",
			Blocks: []models.BlockItem{
				S2View(
					"sa_card",
					"flex flex-col bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] gap-[16rpx]",
					S2Text("sa_title", "歌推推用户服务协议", "text-[34rpx] font-bold text-[#101114]").Build(),
					S2Text("sa_s1", "一、总则与协议生效\n欢迎使用歌推推（以下简称“本平台”）提供的原创音乐播放、音乐数据分析、歌单监控、传播追踪、歌手盾护航及版权权益管理服务。您在注册、登录或实际使用本平台服务前，请仔细阅读本协议全部内容。您点击同意或实际使用本平台服务即视为已充分理解并同意接受本协议全部条款的约束。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s2", "二、账号注册、登录与安全\n1. 您需通过微信授权登录并按页面提示绑定本人真实有效的手机号码，方可同步完整音乐数据、分析配额与 VIP 权益。\n2. 您应妥善保管账号登录态及绑定手机号，因您个人原因导致的账号泄露或配额消耗由您自行承担责任。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s3", "三、服务内容与使用规范\n1. 本平台提供的榜单数据、传播追踪、歌手盾异常监测等分析结果基于公开及合作数据统计生成，仅供音乐宣发与运营决策参考。\n2. 您在使用本平台服务时不得实施任何破坏系统安全、恶意抓取数据、绕过配额限制或侵犯第三方合法权益的行为。\n3. 付费 VIP 服务及配额包一经开通，除法律法规另有规定外，不支持无理由退换。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s4", "四、知识产权与权利声明\n1. 本平台内的界面设计、算法模型、统计图表及软件代码均归本平台及相关权利人所有。\n2. 您通过电脑上传工作台提交的原创音乐及权利证明材料，您保证拥有完整合法的著作权或已获得充分授权，并承担由此产生的一切法律责任。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("sa_s5", "五、免责声明与争议解决\n1. 因不可抗力、第三方平台接口调整或网络故障导致的服务中断或数据延迟，本平台将尽力修复但不承担由此产生的间接损失。\n2. 本协议的订立、执行与解释均适用中华人民共和国法律。如发生争议，双方应友好协商解决；协商不成的，提交本平台运营方所在地有管辖权的人民法院诉讼解决。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
				).Build(),
			},
		},

		// 36. privacy_policy（隐私保护政策 · 完整法律正文）
		{
			PageID: "privacy_policy",
			Title:  "隐私保护政策",
			Blocks: []models.BlockItem{
				S2View(
					"pp_card",
					"flex flex-col bg-white rounded-[24rpx] p-[28rpx] border-[1rpx] border-[#eceef2] gap-[16rpx]",
					S2Text("pp_title", "歌推推隐私保护政策", "text-[34rpx] font-bold text-[#101114]").Build(),
					S2Text("pp_s1", "一、我们如何收集和使用您的个人信息\n我们遵循合法、正当、必要和诚信原则，仅在为您提供歌推推核心业务功能所必需的范围内收集信息：\n1. 账号与身份信息：当您使用微信一键登录及绑定手机号功能时，我们会收集您的微信 OpenID、昵称、头像及授权手机号，用于账号识别、配额同步与安全校验。\n2. 业务操作与偏好数据：当您使用收藏夹、每日战报订阅、歌手盾监控、单曲传播追踪及歌单导出功能时，我们会记录您的收藏列表、订阅消息授权状态及任务参数，以便为您提供持续的数据推送服务。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("pp_s2", "二、我们如何共享、转让与公开披露信息\n我们严格保护您的个人信息安全，不会向任何无关第三方出售、出租或非法提供您的个人数据。仅在获得您的明确同意、履行法律法规义务或为完成微信订阅消息推送等必要技术服务时，在最小必要范围内进行处理。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("pp_s3", "三、信息存储与安全保护\n1. 您的个人信息及业务数据均存储于中华人民共和国境内符合安全标准的服务器，并采用加密传输（HTTPS/XXTEA）与访问控制机制防止数据泄露、篡改或丢失。\n2. 我们仅在实现服务目的所必需的最短期限内保留您的信息，超出期限后将依法进行删除或匿名化处理。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
					S2Text("pp_s4", "四、您的权利与联系方式\n1. 您可随时在「我的」页面查看、管理您的收藏数据与微信订阅消息授权，亦可通过专属客服申请更正信息或注销账号。\n2. 未成年人请在监护人指导下阅读本政策并使用本服务。\n3. 如您对本隐私保护政策有任何疑问或建议，请通过小程序内「联系专属客服」与我们取得联系，我们将在 15 个工作日内予以回复。", "text-[25rpx] text-[#4b5563] leading-[1.7]").Build(),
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
		{"tpl_gtt_game_hub", "game_hub", "歌推推 · 音游大厅", "音游大厅模板，通过纯原语拼装深黑视觉大卡并承载《节奏回响》与《轨道节拍》两款音游 WebView。"},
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
