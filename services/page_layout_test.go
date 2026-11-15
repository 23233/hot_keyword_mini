// Package services page_layout_test.go
package services

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestResolvePageLayoutConfigDefaults(t *testing.T) {
	for _, raw := range []string{"", "{}", "null"} {
		config := ResolvePageLayoutConfig(raw)
		if config == nil || config.ContentPadding == nil || config.Navbar == nil {
			t.Fatalf("空配置 %q 必须返回完整默认结构", raw)
		}
		if got := *config.ContentPadding.Top; got != defaultContentPaddingTop {
			t.Fatalf("默认 top = %d, want %d", got, defaultContentPaddingTop)
		}
		if got := *config.ContentPadding.Right; got != defaultContentPaddingRight {
			t.Fatalf("默认 right = %d, want %d", got, defaultContentPaddingRight)
		}
		if got := *config.ContentPadding.Bottom; got != defaultContentPaddingBottom {
			t.Fatalf("默认 bottom = %d, want %d", got, defaultContentPaddingBottom)
		}
		if got := *config.ContentPadding.Left; got != defaultContentPaddingLeft {
			t.Fatalf("默认 left = %d, want %d", got, defaultContentPaddingLeft)
		}
		if got := *config.ContentMaxWidth; got != defaultContentMaxWidth {
			t.Fatalf("默认 content_max_width = %d, want %d", got, defaultContentMaxWidth)
		}
		if got := *config.Navbar.BottomGap; got != defaultNavbarBottomGap {
			t.Fatalf("默认 bottom_gap = %d, want %d", got, defaultNavbarBottomGap)
		}
		if got := *config.Navbar.BackMode; got != defaultNavbarBackMode {
			t.Fatalf("默认 back_mode = %s, want %s", got, defaultNavbarBackMode)
		}
	}
}

func TestResolvePageLayoutConfigPartial(t *testing.T) {
	raw := `{"content_padding":{"top":8},"content_max_width":1200,"navbar":{"bottom_gap":12,"subtitle":" 今日精选 ","back_mode":"hide"}}`
	config := ResolvePageLayoutConfig(raw)
	if got := *config.ContentPadding.Top; got != 8 {
		t.Fatalf("top = %d, want 8", got)
	}
	if got := *config.ContentPadding.Right; got != defaultContentPaddingRight {
		t.Fatalf("right 未配置时应保留默认值，got %d", got)
	}
	if got := *config.ContentMaxWidth; got != 1200 {
		t.Fatalf("content_max_width = %d, want 1200", got)
	}
	if got := *config.Navbar.BottomGap; got != 12 {
		t.Fatalf("bottom_gap = %d, want 12", got)
	}
	if got := *config.Navbar.Subtitle; got != "今日精选" {
		t.Fatalf("subtitle = %q, want 今日精选", got)
	}
	if got := *config.Navbar.BackMode; got != "hide" {
		t.Fatalf("back_mode = %s, want hide", got)
	}
}

func TestResolvePageLayoutConfigExplicitZero(t *testing.T) {
	config := ResolvePageLayoutConfig(`{"content_padding":{"top":0,"bottom":0},"navbar":{"bottom_gap":0}}`)
	if got := *config.ContentPadding.Top; got != 0 {
		t.Fatalf("显式 0 不应被默认值覆盖，got %d", got)
	}
	if got := *config.ContentPadding.Bottom; got != 0 {
		t.Fatalf("显式 0 不应被默认值覆盖，got %d", got)
	}
	if got := *config.Navbar.BottomGap; got != 0 {
		t.Fatalf("显式 0 不应被默认值覆盖，got %d", got)
	}
}

func TestParsePageLayoutConfigRejectsInvalidValues(t *testing.T) {
	cases := []string{
		`{"content_padding":{"top":-1}}`,
		`{"content_padding":{"right":201}}`,
		`{"content_max_width":1201}`,
		`{"navbar":{"bottom_gap":41}}`,
		`{"navbar":{"back_mode":"always"}}`,
		`{"navbar":{"subtitle":"` + strings.Repeat("字", 65) + `"}}`,
		`{"unknown_field":1}`,
		`{"content_padding":{"top":8}} trailing`,
	}
	for _, raw := range cases {
		if _, err := ParsePageLayoutConfig(raw); err == nil {
			t.Fatalf("非法配置 %s 应被拒绝", raw)
		}
	}
}

func TestNormalizePageLayoutConfigValue(t *testing.T) {
	normalized, err := NormalizePageLayoutConfigValue(map[string]interface{}{
		"content_padding": map[string]interface{}{"top": 8},
		"navbar":          map[string]interface{}{"back_mode": "show"},
	})
	if err != nil {
		t.Fatalf("规范化合法对象失败: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal([]byte(normalized), &decoded); err != nil {
		t.Fatalf("规范化结果不是合法 JSON: %v", err)
	}
	if _, ok := decoded["unknown_field"]; ok {
		t.Fatal("规范化不应保留未知字段")
	}
	if normalized == "" || normalized == "null" {
		t.Fatalf("规范化结果为空: %q", normalized)
	}

	empty, err := NormalizePageLayoutConfigValue(nil)
	if err != nil || empty != "{}" {
		t.Fatalf("nil 应规范化为 {}，got %q err=%v", empty, err)
	}
}

func TestValidatePageLayoutConfigRaw(t *testing.T) {
	if errs := ValidatePageLayoutConfigRaw(""); len(errs) != 0 {
		t.Fatalf("空配置不应报错: %v", errs)
	}
	if errs := ValidatePageLayoutConfigRaw(`{"navbar":{"back_mode":"bad"}}`); len(errs) == 0 {
		t.Fatal("非法 back_mode 应返回错误")
	}
}

func TestDecodeMCPPageAcceptsLayoutConfigObject(t *testing.T) {
	page, err := decodeMCPPage(map[string]interface{}{
		"app_id":  "wx_test",
		"page_id": "layout_probe",
		"title":   "布局探针",
		"status":  "draft",
		"blocks":  []interface{}{map[string]interface{}{"id": "probe", "type": "text", "props": map[string]interface{}{"content": "hello"}}},
		"layout_config": map[string]interface{}{
			"content_max_width": 600,
			"navbar":            map[string]interface{}{"bottom_gap": 12, "back_mode": "auto"},
		},
	})
	if err != nil {
		t.Fatalf("decodeMCPPage 应兼容 layout_config 对象: %v", err)
	}
	if page.LayoutConfig == "" {
		t.Fatal("layout_config 对象应被序列化为字符串")
	}
	resolved := ResolvePageLayoutConfig(page.LayoutConfig)
	if got := *resolved.ContentMaxWidth; got != 600 {
		t.Fatalf("content_max_width = %d, want 600", got)
	}
	if got := *resolved.Navbar.BottomGap; got != 12 {
		t.Fatalf("bottom_gap = %d, want 12", got)
	}
}
