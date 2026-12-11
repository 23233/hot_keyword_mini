// Package services protocol_validator_test.go
package services

import (
	"hot_keyword/models"
	"strconv"
	"testing"
)

// TestProtocolValidation_Valid 测试合规协议校验通过
func TestProtocolValidation_Valid(t *testing.T) {
	page := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "绝地突围",
		BusinessType: "game",
		Blocks: `[
			{
				"id": "hero_1",
				"type": "view",
				"props": { "title": "热播精选" },
				"action": {
					"type": "open_channels_activity",
					"payload": {
						"feed_id": "export/123",
						"finder_user_name": "sph_official"
					}
				}
			}
		]`,
	}

	report := ValidateDynamicPage(page)
	if !report.IsValid {
		t.Fatalf("合规协议应当校验通过，但报错误: %v", report.Errors)
	}
	if report.BlockCount != 1 {
		t.Fatalf("积木数量应为 1，实际为 %d", report.BlockCount)
	}
}

// TestProtocolValidation_InvalidIDConflict 测试积木 ID 重复冲突拦截
func TestProtocolValidation_InvalidIDConflict(t *testing.T) {
	page := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "重复ID测试",
		BusinessType: "drama",
		Blocks: `[
			{ "id": "dup_block", "type": "notice" },
			{ "id": "dup_block", "type": "button" }
		]`,
	}

	report := ValidateDynamicPage(page)
	if report.IsValid {
		t.Fatalf("重复积木 ID 应当被校验器拦截判定为非法")
	}
	if len(report.Errors) == 0 {
		t.Fatalf("应当包含明确的错误描述")
	}
}

// TestProtocolValidation_MissingActionParam 测试动作关键入参缺失拦截
func TestProtocolValidation_MissingActionParam(t *testing.T) {
	page := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "动作参数缺失测试",
		BusinessType: "drama",
		Blocks: `[
			{
				"id": "block_1",
				"type": "button",
				"action": {
					"type": "open_channels_activity",
					"payload": {}
				}
			}
		]`,
	}

	report := ValidateDynamicPage(page)
	if report.IsValid {
		t.Fatalf("缺失 feed_id 的视频号跳转应当被判定为非法")
	}
}

// TestProtocolPatch 测试 JSON Patch 打补丁操作
func TestProtocolPatch(t *testing.T) {
	ops := []PatchOp{
		{
			Op:    "replace",
			Path:  "/title",
			Value: "打补丁后的新标题",
		},
		{
			Op:   "add_block",
			Path: "/blocks",
			Value: map[string]interface{}{
				"id":   "patched_block_1",
				"type": "text",
				"props": map[string]interface{}{
					"text": "补丁插入的公告",
				},
			},
		},
	}

	patchedPage, err := PatchDynamicPage("wx516563cfe994bbc6", "home", ops)
	if err != nil {
		t.Fatalf("应用补丁失败: %v", err)
	}

	if patchedPage.Title != "打补丁后的新标题" {
		t.Fatalf("补丁未能成功替换标题")
	}
}

// TestProtocolValidation_CopyTextVariants 测试 copy_text 动作的多形态合规校验 (支持 text/content/path/对象绑定)
func TestProtocolValidation_CopyTextVariants(t *testing.T) {
	// 1. 使用 path 字段动态绑定 (如官方游戏模板中的 $result.code)
	pageWithPath := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "复制测试-Path",
		BusinessType: "game",
		Blocks: `[
			{
				"id": "btn_copy_path",
				"type": "button",
				"props": { "text": "复制" },
				"action": {
					"type": "copy_text",
					"payload": {
						"path": "$result.code",
						"toast": "兑换码已复制"
					}
				}
			}
		]`,
	}
	report := ValidateDynamicPage(pageWithPath)
	if !report.IsValid {
		t.Fatalf("copy_text 携带 path 载荷应当校验通过，但报错误: %v", report.Errors)
	}

	// 2. 使用 content 字段
	pageWithContent := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "复制测试-Content",
		BusinessType: "drama",
		Blocks: `[
			{
				"id": "btn_copy_content",
				"type": "button",
				"props": { "text": "复制网盘" },
				"action": {
					"type": "copy_text",
					"payload": {
						"content": "https://pan.quark.cn/s/test 提取码: 8888"
					}
				}
			}
		]`,
	}
	report = ValidateDynamicPage(pageWithContent)
	if !report.IsValid {
		t.Fatalf("copy_text 携带 content 载荷应当校验通过，但报错误: %v", report.Errors)
	}

	// 3. 使用 text 为对象形式绑定 { "path": "$item.code" }
	pageWithObj := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "复制测试-Object",
		BusinessType: "game",
		Blocks: `[
			{
				"id": "btn_copy_obj",
				"type": "button",
				"props": { "text": "复制对象" },
				"action": {
					"type": "copy_text",
					"payload": {
						"text": { "path": "$item.code" }
					}
				}
			}
		]`,
	}
	report = ValidateDynamicPage(pageWithObj)
	if !report.IsValid {
		t.Fatalf("copy_text 携带对象形式 text 应当校验通过，但报错误: %v", report.Errors)
	}

	// 4. 完全缺失复制文本/路径应当拦截
	pageEmpty := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "复制测试-空",
		BusinessType: "game",
		Blocks: `[
			{
				"id": "btn_copy_empty",
				"type": "button",
				"props": { "text": "复制空" },
				"action": {
					"type": "copy_text",
					"payload": {}
				}
			}
		]`,
	}
	report = ValidateDynamicPage(pageEmpty)
	if report.IsValid {
		t.Fatalf("空 payload 的 copy_text 动作应当被校验拦截判定为非法")
	}
}

// TestProtocolValidation_RequestPayment 测试 request_payment 动作合规与缺少 sku 拦截
func TestProtocolValidation_RequestPayment(t *testing.T) {
	// 1. 合规支付动作配置
	validPaymentPage := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "支付测试",
		BusinessType: "drama",
		Blocks: `[
			{
				"id": "btn_pay_1",
				"type": "button",
				"props": { "text": "立即开通" },
				"action": {
					"type": "request_payment",
					"payload": {
						"sku": "vip_monthly_001"
					}
				}
			}
		]`,
	}
	report := ValidateDynamicPage(validPaymentPage)
	if !report.IsValid {
		t.Fatalf("合规 request_payment 应当校验通过，但报错误: %v", report.Errors)
	}

	// 2. 缺失 sku 应当拦截
	invalidPaymentPage := &models.DynamicPage{
		AppID:        "wx516563cfe994bbc6",
		PageID:       "home",
		Title:        "支付缺失SKU测试",
		BusinessType: "drama",
		Blocks: `[
			{
				"id": "btn_pay_2",
				"type": "button",
				"props": { "text": "立即开通" },
				"action": {
					"type": "request_payment",
					"payload": {}
				}
			}
		]`,
	}
	report = ValidateDynamicPage(invalidPaymentPage)
	if report.IsValid {
		t.Fatalf("缺失 sku 的 request_payment 应当被拦截判定为非法")
	}
}

// TestProtocolValidation_NestedDepthLimit 测试超深嵌套积木树被校验器熔断拒绝
func TestProtocolValidation_NestedDepthLimit(t *testing.T) {
	// 构造一个超过 maxNestedBlockDepth 的深层 container 嵌套树
	deep := `{"id":"leaf","type":"text","props":{"text":"底"}}`
	for i := 0; i < maxNestedBlockDepth+5; i++ {
		deep = `{"id":"nest_` + strconv.Itoa(i) + `","type":"view","props":{"children":[` + deep + `]}}`
	}
	page := &models.DynamicPage{
		AppID: "wx516563cfe994bbc6", PageID: "home", Title: "超深嵌套测试", BusinessType: "view",
		Blocks: "[" + deep + "]",
	}
	report := ValidateDynamicPage(page)
	if report.IsValid {
		t.Fatalf("超过嵌套深度上限的积木树应当被拒绝发布")
	}
}

// TestProtocolValidation_ActionChainDepthLimit 测试超深 on_success 级联链被校验器熔断拒绝
func TestProtocolValidation_ActionChainDepthLimit(t *testing.T) {
	// 构造超过 maxActionChainDepth 的 on_success 链
	deep := `{"type":"toast","payload":{"text":"链尾"}}`
	for i := 0; i < maxActionChainDepth+5; i++ {
		deep = `{"type":"toast","payload":{"text":"层` + strconv.Itoa(i) + `"},"on_success":[` + deep + `]}`
	}
	page := &models.DynamicPage{
		AppID: "wx516563cfe994bbc6", PageID: "home", Title: "超深级联测试", BusinessType: "view",
		Blocks: `[{"id":"btn_1","type":"button","props":{"text":"触发"},"action":` + deep + `}]`,
	}
	report := ValidateDynamicPage(page)
	if report.IsValid {
		t.Fatalf("超过级联链深度上限的页面应当被拒绝发布")
	}
}

// TestProtocolValidation_DataQueryBodyExtraction 验证 /api/v1/data/query 发布门禁从 payload.body 提取 path/upstream 并拦截穿越。
func TestProtocolValidation_DataQueryBodyExtraction(t *testing.T) {
	badPage := &models.DynamicPage{
		AppID: "wx65fe7dea9481f691", PageID: "test_q", Title: "路径穿越拦截测试", BusinessType: "custom",
		Blocks: `[{"id":"b1","type":"button","props":{"label":"查"},"action":{"type":"request","payload":{"url":"/api/v1/data/query","method":"POST","body":{"upstream":"gtt_analytics","path":"/mini/../admin","method":"GET"}}}}]`,
	}
	if rep := ValidateDynamicPageForRelease(badPage); rep.IsValid {
		t.Fatalf("payload.body.path 包含 .. 路径穿越时应被发布门禁拦截")
	}

	okPage := &models.DynamicPage{
		AppID: "wx65fe7dea9481f691", PageID: "test_q2", Title: "正常查询放行测试", BusinessType: "custom",
		Blocks: `[{"id":"b1","type":"button","props":{"label":"查"},"action":{"type":"request","payload":{"url":"/api/v1/data/query","method":"POST","body":{"upstream":"gtt_analytics","path":"/mini/music/home","method":"GET"}}}}]`,
	}
	if rep := ValidateDynamicPageForRelease(okPage); !rep.IsValid {
		t.Fatalf("合法 payload.body 查询应通过发布门禁，实际错误: %+v", rep.Errors)
	}
}

// TestProtocolValidation_VirtualForProps 验证 for 原语虚拟滚动参数与 load_more_action 校验门禁。
func TestProtocolValidation_VirtualForProps(t *testing.T) {
	okPage := &models.DynamicPage{
		AppID: "wx65fe7dea9481f691", PageID: "test_vfor_ok", Title: "虚拟滚动合法测试", BusinessType: "custom",
		Blocks: `[{"id":"vf_1","type":"for","props":{"items":"{{$data.list.items}}","virtual":true,"item_height":148,"overscan":6,"max_items":5000,"has_more":"{{$data.list.has_more}}","load_more_threshold":8,"load_more_action":{"type":"request","payload":{"url":"/api/v1/data/query","method":"POST","silent":true,"silent_busy":true,"body":{"upstream":"gtt_analytics","path":"/mini_analysis/u/custom_playlist_ranks/data","method":"GET"},"response":{"save_to_data":"list","append":true,"append_field":"items","dedupe_key":"playlist_id"}}}},"template":{"id":"vf_row","type":"view","children":[{"id":"vf_txt","type":"text","props":{"content":"{{$item.name}}"}}]}}]`,
	}
	if rep := ValidateDynamicPageForRelease(okPage); !rep.IsValid {
		t.Fatalf("合法虚拟滚动 for 原语应通过发布校验，实际错误: %+v", rep.Errors)
	}

	badMaxPage := &models.DynamicPage{
		AppID: "wx65fe7dea9481f691", PageID: "test_vfor_bad_max", Title: "虚拟滚动越界测试", BusinessType: "custom",
		Blocks: `[{"id":"vf_2","type":"for","props":{"items":"{{$data.list.items}}","virtual":true,"item_height":-10,"max_items":20000,"overscan":99},"template":{"id":"vf_row2","type":"view"}}]`,
	}
	if rep := ValidateDynamicPage(badMaxPage); rep.IsValid {
		t.Fatalf("非法 item_height / max_items / overscan 应被协议校验拦截")
	}
}
