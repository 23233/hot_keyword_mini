// Package services sdui_registry_test.go
package services

import (
	"encoding/json"
	"hot_keyword/models"
	"strings"
	"testing"
)

func TestSDUIRegistrySSOTAndSnapshot(t *testing.T) {
	v2Blocks := []string{
		"view", "text", "image", "scroll", "for", "for_virtual", "input", "textarea", "switch", "slider",
		"swiper", "video", "picker", "button", "icon", "modal", "chart", "webview", "canvas_stage",
		"markdown", "form", "field", "masonry", "sticky_group", "date_range", "sortable", "progress",
	}
	if len(registryBlocks) != 27 {
		t.Fatalf("纯 SDUI 2.0 原语数量应为 27，实际为 %d", len(registryBlocks))
	}
	for _, b := range v2Blocks {
		if !IsAllowedBlockType(b) {
			t.Fatalf("SDUI 2.0 原语 %q 必须在 SSOT 注册表中", b)
		}
	}

	v2Actions := []string{
		"navigate", "request", "wechat_login", "set_app_state", "download_file", "bind_phone",
		"audio_play", "audio_pause", "audio_toggle", "audio_next", "audio_prev", "audio_resume", "audio_stop", "audio_seek", "audio_queue",
		"reorder_list", "form_submit",
	}
	for _, a := range v2Actions {
		if !IsAllowedActionType(a) {
			t.Fatalf("SDUI 2.0 动作 %q 必须在 SSOT 注册表中", a)
		}
	}

	snap := ExportRegistrySnapshot()
	if snap.ProtocolVersion != "2.0" {
		t.Fatalf("期望 protocol_version=2.0，实际为 %q", snap.ProtocolVersion)
	}
	if len(snap.Blocks) != len(allowedBlockTypes) {
		t.Fatalf("Snapshot.Blocks 数量 %d 与 allowedBlockTypes %d 不一致", len(snap.Blocks), len(allowedBlockTypes))
	}
	if len(snap.Actions) != len(allowedActionTypes) {
		t.Fatalf("Snapshot.Actions 数量 %d 与 allowedActionTypes %d 不一致", len(snap.Actions), len(allowedActionTypes))
	}

	capSet := map[string]bool{}
	for _, c := range snap.Capabilities {
		capSet[c.Key] = true
	}
	for _, wantCap := range []string{"upstream", "charts", "audio"} {
		if !capSet[wantCap] {
			t.Fatalf("能力 %q 必须在 ExportRegistrySnapshot().Capabilities 中", wantCap)
		}
	}
}

func TestWalkBlocksAndCapabilitiesFirstClassChildrenSlots(t *testing.T) {
	blocks := []models.BlockItem{
		{
			ID:   "root",
			Type: "view",
			Children: []models.BlockItem{
				{ID: "c1", Type: "chart", Props: map[string]interface{}{"chart_type": "line"}},
			},
			Slots: map[string][]models.BlockItem{
				"footer": {
					{
						ID:     "s1",
						Type:   "button",
						Props:  map[string]interface{}{"label": "播放音频"},
						Action: &models.BlockAction{Type: "audio_play", Payload: map[string]interface{}{"src": "https://cdn.example.com/a.mp3"}},
					},
				},
			},
		},
	}

	visited := map[string]bool{}
	if err := WalkBlocks(blocks, func(b *models.BlockItem) error {
		visited[b.ID] = true
		return nil
	}); err != nil {
		t.Fatalf("WalkBlocks 失败: %v", err)
	}
	for _, id := range []string{"root", "c1", "s1"} {
		if !visited[id] {
			t.Fatalf("WalkBlocks 未遍历到节点 %q", id)
		}
	}

	caps := RequiredCapabilitiesForBlocks(blocks)
	capMap := map[string]bool{}
	for _, c := range caps {
		capMap[c] = true
	}
	if !capMap["charts"] || !capMap["audio"] {
		t.Fatalf("期望提取 charts 与 audio 能力，实际: %v", caps)
	}
}

func TestPersonalizedBusinessTypeRegistry(t *testing.T) {
	if !IsPersonalizedBusinessType("ai_breakthrough") || !IsPersonalizedBusinessType("ai_article") {
		t.Fatalf("ai_breakthrough 与 ai_article 应已注册为个性化业务类型")
	}
	if IsPersonalizedBusinessType("custom") {
		t.Fatalf("custom 不应为个性化业务类型")
	}
}

func TestValidatePageDataSourcesAndWebViewQuery(t *testing.T) {
	validBlocks, _ := json.Marshal([]models.BlockItem{
		{
			ID:    "btn_wv",
			Type:  "button",
			Props: map[string]interface{}{"text": "打开"},
			Action: &models.BlockAction{
				Type: "open_webview",
				Payload: map[string]interface{}{
					"url_key": "help_center",
					"query":   map[string]interface{}{"tab": "faq", "page": 1},
				},
			},
		},
	})
	page := &models.DynamicPage{
		AppID:        "wx_test",
		PageID:       "dashboard",
		Title:        "数据看板",
		BusinessType: "analytics_v2",
		Status:       "draft",
		Theme:        "light_clean",
		Blocks:       string(validBlocks),
		DataSources:  `[{"key":"summary","upstream":"gtt","path":"/api/summary","method":"GET"}]`,
	}
	report := ValidateDynamicPage(page)
	if !report.IsValid {
		t.Fatalf("合法页面与 data_sources/open_webview.query 不应报错: %v", report.Errors)
	}

	// 非法 data_sources：路径穿越、非法 method、重复 key
	badPage := *page
	badPage.DataSources = `[{"key":"k1","path":"/../secret","method":"DELETE"},{"key":"k1","path":"https://evil.com/a","method":"GET"}]`
	badReport := ValidateDynamicPage(&badPage)
	if badReport.IsValid {
		t.Fatalf("非法 data_sources 应阻断校验")
	}
	joined := strings.Join(badReport.Errors, " | ")
	if !strings.Contains(joined, "..") || !strings.Contains(joined, "DELETE") || !strings.Contains(joined, "重复") {
		t.Fatalf("缺少预期的 data_sources 错误提示: %s", joined)
	}

	// 非法 open_webview.query：包含敏感键 token
	badWVBlocks, _ := json.Marshal([]models.BlockItem{
		{
			ID:    "btn_wv_bad",
			Type:  "button",
			Props: map[string]interface{}{"text": "打开"},
			Action: &models.BlockAction{
				Type: "open_webview",
				Payload: map[string]interface{}{
					"url_key": "help_center",
					"query":   map[string]interface{}{"token": "secret-jwt"},
				},
			},
		},
	})
	badWVPage := *page
	badWVPage.Blocks = string(badWVBlocks)
	badWVReport := ValidateDynamicPage(&badWVPage)
	if badWVReport.IsValid {
		t.Fatalf("open_webview.query 包含敏感键 token 应阻断校验")
	}
}
