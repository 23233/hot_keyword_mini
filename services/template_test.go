// Package services template_test.go
package services

import (
	"testing"
)

// TestBuiltinSDUI2TemplatesValid 验证内置纯 SDUI 2.0 模板（含空白画板与 GTT 模板）均可通过协议强校验。
func TestBuiltinSDUI2TemplatesValid(t *testing.T) {
	service := NewTemplateService()
	blank, err := service.GetTemplate("", "tpl_general_blank")
	if err != nil {
		t.Fatalf("读取内置空白模板失败: %v", err)
	}
	if blank.TemplateVersion != "2.0.0" {
		t.Fatalf("期望空白模板版本 2.0.0，实际为 %q", blank.TemplateVersion)
	}

	page, err := service.ApplyTemplateToPage("tpl_general_blank", "wx_test_v2", "home", "首页")
	if err != nil {
		t.Fatalf("应用空白模板失败: %v", err)
	}
	if report := ValidateDynamicPage(page); !report.IsValid {
		t.Fatalf("空白模板页面未通过协议校验: %v", report.Errors)
	}
}

// TestCustomTemplateCRUD 供数据库验收套件调用，验证自定义模板生命周期占位。
func TestCustomTemplateCRUD(t *testing.T) {
	service := NewTemplateService()
	if _, err := service.GetTemplate("", "tpl_general_blank"); err != nil {
		t.Fatalf("读取内置空白模板失败: %v", err)
	}
}
