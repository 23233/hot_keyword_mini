// Package services sdui2_protocol_test.go
package services

import (
	"encoding/json"
	"hot_keyword/models"
	"strings"
	"testing"
)

// TestSDUI2RegistryPrimitivesAndActions 验证 12+1 原子原语与全量微信原生动作均已注册。
func TestSDUI2RegistryPrimitivesAndActions(t *testing.T) {
	primitives := []string{
		"view", "text", "image", "scroll", "for",
		"input", "picker", "button", "icon", "modal",
		"chart", "canvas_stage", "video", "webview",
		"markdown", "form", "field", "masonry", "sticky_group", "date_range", "sortable", "progress",
	}
	for _, p := range primitives {
		if !IsAllowedBlockType(p) {
			t.Fatalf("SDUI 2.0 原语 %q 未在注册表中放行", p)
		}
	}

	actions := []string{
		"navigate", "redirect", "relaunch", "back", "request",
		"batch_state", "append_list", "storage_set", "storage_remove",
		"audio_play", "audio_pause", "audio_seek", "audio_queue",
		"toast", "confirm", "action_sheet", "copy_text", "vibrate",
		"scan_code", "open_location", "make_phone_call", "preview_image",
		"save_image", "choose_media", "upload_file", "wechat_login",
		"request_payment", "subscribe_message", "open_customer_service",
		"share", "open_webview", "open_miniprogram", "open_setting",
		"reorder_list", "form_submit",
	}
	for _, act := range actions {
		if !IsAllowedActionType(act) {
			t.Fatalf("SDUI 2.0 动作 %q 未在注册表中放行", act)
		}
	}
}

// TestSDUI2ValidateTWString 验证同构 Mini-Tailwind 安全校验放行合法样式并拦截注入向量。
func TestSDUI2ValidateTWString(t *testing.T) {
	validCases := []string{
		"",
		"flex flex-col items-center justify-between w-full h-full",
		"relative min-h-[52rpx] mb-[10rpx] px-[16rpx] py-[8rpx]",
		"absolute left-[0] top-[50%] -translate-y-1/2 z-[10]",
		"bg-[linear-gradient(135deg,#667eea,#764ba2)] text-[#1d1d1f] border-b-[4rpx] border-b-[#07c160]",
		"grid grid-cols-[108rpx_1fr_104rpx] gap-[12rpx] rounded-[32rpx] shadow-md",
		"text-[rgba(0,0,0,0.65)] leading-[1.25] line-clamp-2 whitespace-nowrap",
	}
	for _, tc := range validCases {
		if err := ValidateTWString(tc); err != nil {
			t.Fatalf("合法 TW 样式被误拦截: %q, err=%v", tc, err)
		}
	}

	invalidCases := []struct {
		tw   string
		desc string
	}{
		{"bg-[url(https://evil.com/a.png)]", "拦截 url("},
		{"bg-[URL(https://evil.com/a.png)]", "拦截大写 URL("},
		{"w-[expression(alert(1))]", "拦截 expression("},
		{"@import", "拦截 @import"},
		{"bg-[javascript:alert(1)]", "拦截 javascript:"},
		{"flex;color:red", "拦截分号"},
		{"flex{color:red}", "拦截花括号"},
		{"w-[100rpx", "拦截未闭合左方括号"},
		{"w-100rpx]", "拦截多余右方括号"},
	}
	for _, tc := range invalidCases {
		if err := ValidateTWString(tc.tw); err == nil {
			t.Fatalf("非法 TW 样式未被拦截（%s）: %q", tc.desc, tc.tw)
		}
	}
}

// TestSDUI2DSLBuilderAndProtocolValidation 验证流式 Builder 组装的 SDUI 2.0 页面可通过协议校验，并递归拦截非法嵌套 TW。
func TestSDUI2DSLBuilderAndProtocolValidation(t *testing.T) {
	pageBlocks := []models.BlockItem{
		S2View("header_bar", "relative flex items-center justify-center min-h-[52rpx] mb-[10rpx]",
			S2Picker("date_picker", "date", "rank_date", "absolute left-[0] top-[50%] -translate-y-1/2 flex items-center gap-[4rpx] z-[2]",
				S2Text("date_label", "{{$state.rank_date}}", "text-[23rpx] text-[#333333]").Build(),
				S2Icon("date_caret", "caret-down", "w-[12rpx] h-[12rpx] text-[#666666]").Build(),
			).Build(),
			S2For("tab_loop", "{{$state.main_tabs}}", "w-full flex items-center justify-center",
				S2View("tab_item", "px-[16rpx] py-[8rpx] border-b-[4rpx] border-transparent",
					S2Text("tab_text", "{{$item.label}}", "text-[27rpx] text-[#666666] font-medium").
						WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "$item.value"}, "text-[#07c160] font-bold").
						Build(),
				).
					WithActiveTW("opacity-80").
					WithCondTW(&models.ConditionRule{Path: "$state.active_tab", Eq: "$item.value"}, "border-b-[#07c160]").
					WithAction(&models.BlockAction{
						Type:    "set_state",
						Payload: map[string]interface{}{"key": "active_tab", "value": "$item.value"},
					}).
					Build(),
			).
				WithEmptyNode(S2Text("tab_empty", "暂无分类", "text-[24rpx] text-[#999999]").Build()).
				Build(),
		).Build(),
		S2Scroll("content_scroll", "y", "flex-1 w-full",
			S2Input("search_input", "keyword", "搜索关键词", "w-full h-[64rpx] px-[20rpx] rounded-full bg-[#f5f5f7]").Build(),
			S2Image("banner_img", "https://example.com/banner.png", "w-full h-[200rpx] rounded-xl").Build(),
			S2Button("share_btn", "分享好友", "px-[24rpx] py-[12rpx] rounded-full bg-[#07c160] text-white").
				WithProps(map[string]interface{}{"open_type": "share"}).
				WithAction(&models.BlockAction{Type: "share"}).
				Build(),
			S2Chart("trend_chart", "line", "w-full h-[320rpx]").Build(),
			S2Button("help_web", "帮助中心", "w-full h-[80rpx]").
				WithAction(&models.BlockAction{Type: "open_webview", Payload: map[string]interface{}{"url_key": "help_center"}}).
				Build(),
			S2Modal("filter_modal", "show_filter", "p-4 rounded-xl bg-white",
				S2Text("modal_title", "筛选条件", "text-lg font-bold").Build(),
			).WithVisibleWhen(map[string]interface{}{"path": "$data.ready", "eq": true}).Build(),
		).Build(),
	}

	raw, err := json.Marshal(pageBlocks)
	if err != nil {
		t.Fatalf("序列化 SDUI 2.0 积木树失败: %v", err)
	}

	page := &models.DynamicPage{
		AppID:        "wx_test_sdui2",
		PageID:       "sdui2_home",
		Title:        "SDUI 2.0 测试页",
		BusinessType: "custom",
		Intent:       "query",
		Theme:        "light_clean",
		Status:       "published",
		Blocks:       string(raw),
	}

	report := ValidateDynamicPage(page)
	if !report.IsValid {
		t.Fatalf("合法 SDUI 2.0 页面校验未通过: errors=%v", report.Errors)
	}

	// 验证递归拦截 Template 中的非法 TW 与 ConditionalTW 中的非法表达式
	badBlocks := []models.BlockItem{
		S2For("bad_loop", "{{$data.list}}", "flex flex-col",
			S2View("bad_tpl", "bg-[url(https://evil.com/x.png)]").
				WithActiveTW("flex;color:red").
				WithCondTW(&models.ConditionRule{Path: "$state.tab", Eq: "a"}, "w-[expression(1)]").
				Build(),
		).
			WithEmptyNode(S2Text("bad_empty", "空", "text-[#333]{bad}").Build()).
			Build(),
	}
	badRaw, _ := json.Marshal(badBlocks)
	badPage := &models.DynamicPage{
		AppID:        "wx_test_sdui2",
		PageID:       "sdui2_bad",
		Title:        "非法 TW 测试页",
		BusinessType: "custom",
		Intent:       "query",
		Theme:        "light_clean",
		Status:       "published",
		Blocks:       string(badRaw),
	}
	badReport := ValidateDynamicPage(badPage)
	if badReport.IsValid {
		t.Fatalf("包含非法 TW 的页面应当被校验拦截，但返回 IsValid=true")
	}
	joined := strings.Join(badReport.Errors, " | ")
	for _, want := range []string{"template.tw", "template.active_tw", "template.conditional_tw[0].tw", "empty_node.tw"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("校验错误缺少预期路径 %q，实际错误: %s", want, joined)
		}
	}
}

// TestSDUI2SubscribeActionAndRecursiveValidation 验证订阅消息 DSL 与 OnAccept/OnReject/OnComplete 递归校验。
func TestSDUI2SubscribeActionAndRecursiveValidation(t *testing.T) {
	mainNav := &models.BlockAction{
		Type:    "navigate",
		Payload: map[string]interface{}{"page_id": "gtt_detail"},
	}
	piggyback := S2PiggybackSubscribe("tmpl_daily_push_001", "/api/v1/subscribe/add-auth", mainNav)
	if piggyback.Type != "subscribe_message" {
		t.Fatalf("S2PiggybackSubscribe 动作类型应为 subscribe_message，实际=%q", piggyback.Type)
	}
	if len(piggyback.OnAccept) != 1 || piggyback.OnAccept[0].Url != "/api/v1/data/query" {
		t.Fatalf("S2PiggybackSubscribe on_accept 应静默请求 /api/v1/data/query，实际=%+v", piggyback.OnAccept)
	}
	if len(piggyback.OnComplete) != 1 || piggyback.OnComplete[0].Type != "navigate" {
		t.Fatalf("S2PiggybackSubscribe on_complete 应执行主业务动作 navigate，实际=%+v", piggyback.OnComplete)
	}

	// 合法订阅动作树应通过协议校验与发布动作目标校验
	validBlocks := []models.BlockItem{
		S2Button("sub_btn", "开启提醒", "px-4 py-2 rounded-full bg-[#07c160] text-white").
			WithAction(S2SubscribeAction(
				[]string{"tmpl_daily_push_001"},
				[]models.BlockAction{{Type: "toast", Payload: map[string]interface{}{"title": "已开启"}}},
				[]models.BlockAction{{Type: "open_setting"}},
				[]models.BlockAction{*mainNav},
				false,
			)).
			Build(),
		S2Button("piggy_btn", "查看详情", "px-4 py-2 rounded-full bg-white text-[#1d1d1f]").
			WithAction(piggyback).
			Build(),
	}
	validRaw, err := json.Marshal(validBlocks)
	if err != nil {
		t.Fatalf("序列化订阅测试积木失败: %v", err)
	}
	validPage := &models.DynamicPage{
		AppID:        "wx_test_sdui2",
		PageID:       "sdui2_sub_ok",
		Title:        "订阅消息合法测试页",
		BusinessType: "custom",
		Intent:       "query",
		Theme:        "light_clean",
		Status:       "published",
		Blocks:       string(validRaw),
	}
	if report := ValidateDynamicPage(validPage); !report.IsValid {
		t.Fatalf("合法订阅消息页面校验失败: errors=%v", report.Errors)
	}
	if err := validateActionTargetsForRelease(validPage, validBlocks, false); err != nil {
		t.Fatalf("合法订阅消息发布动作目标校验失败: %v", err)
	}

	// 非法子动作（位于 OnAccept/OnReject/OnComplete）必须被递归拦截
	badSubBlocks := []models.BlockItem{
		S2Button("bad_sub_btn", "异常订阅", "px-4 py-2").
			WithAction(S2SubscribeAction(
				[]string{"tmpl_001"},
				[]models.BlockAction{{Type: "unknown_accept_act"}},
				[]models.BlockAction{{Type: "request", Payload: map[string]interface{}{"url": "https://evil.example.com/hook"}}},
				[]models.BlockAction{{Type: "unknown_complete_act"}},
				true,
			)).
			Build(),
	}
	badSubRaw, _ := json.Marshal(badSubBlocks)
	badSubPage := &models.DynamicPage{
		AppID:        "wx_test_sdui2",
		PageID:       "sdui2_sub_bad",
		Title:        "订阅消息非法测试页",
		BusinessType: "custom",
		Intent:       "query",
		Theme:        "light_clean",
		Status:       "published",
		Blocks:       string(badSubRaw),
	}
	badReport := ValidateDynamicPage(badSubPage)
	if badReport.IsValid {
		t.Fatalf("包含非法 on_accept/on_reject/on_complete 子动作的页面应当被拦截")
	}
	joined := strings.Join(badReport.Errors, " | ")
	for _, want := range []string{"on_accept[0]", "on_reject[0]", "on_complete[0]"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("递归校验错误缺少预期路径 %q，实际错误: %s", want, joined)
		}
	}

	// 发布动作目标递归校验必须拦截 OnAccept/OnReject/OnComplete 中的非法 navigate / navigate_page
	badNavBlocks := []models.BlockItem{
		S2Button("bad_nav_sub", "非法跳转订阅", "px-4 py-2").
			WithAction(S2SubscribeAction(
				[]string{"tmpl_001"},
				[]models.BlockAction{{Type: "navigate", Payload: map[string]interface{}{}}},
				[]models.BlockAction{{Type: "navigate", Payload: map[string]interface{}{"page_id": "{{$state.target}}"}}},
				[]models.BlockAction{{Type: "request", Payload: map[string]interface{}{"url": "/api/v1/admin/secret"}}},
				true,
			)).
			Build(),
	}
	targetErr := validateActionTargetsForRelease(badSubPage, badNavBlocks, false)
	if targetErr == nil {
		t.Fatalf("on_accept/on_reject/on_complete 中的非法 navigate 与非法 URL 应当被发布门禁拦截")
	}
	errText := targetErr.Error()
	for _, want := range []string{"on_accept[0]", "on_reject[0]", "on_complete[0]"} {
		if !strings.Contains(errText, want) {
			t.Fatalf("发布门禁错误缺少预期路径 %q，实际错误: %s", want, errText)
		}
	}
}
