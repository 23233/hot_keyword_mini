// Package services template.go
package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/models"
	"sort"
	"time"
)

// SDUITemplate 定义 SDUI 行业模板包元数据
type SDUITemplate struct {
	// 数据库主键，内置模板固定为 0
	ID int64 `json:"id,omitempty"`
	// 模板全局唯一标识 (如 tpl_drama_standard / tpl_game_redeem)
	TemplateID string `json:"template_id"`
	// 用户模板所属小程序 AppID；内置模板为空
	AppID string `json:"app_id,omitempty"`
	// 是否为内置只读模板
	Builtin bool `json:"builtin"`
	// 模板版本号 (如 1.0.0)
	TemplateVersion string `json:"template_version"`
	// 模板修订版本，用户模板的更新与删除使用此字段进行乐观锁校验
	Revision int `json:"revision,omitempty"`
	// 模板展示名称
	Name string `json:"name"`
	// 适用业务类型 (drama / game / query / download / custom)
	BusinessType string `json:"business_type"`
	// 适用搜索意图 (watch / redeem / query / download)
	Intent string `json:"intent"`
	// 模板使用场景说明
	Description string `json:"description"`
	// 默认主题风格 (dark_glass / light_clean / cyber_neon)
	DefaultTheme string `json:"default_theme"`
	// 默认高光强调色
	DefaultAccentColor string `json:"default_accent_color"`
	// 默认原子积木组件列表
	DefaultBlocks []models.BlockItem `json:"default_blocks"`
	// 默认分享配置
	DefaultShare *models.PageShareConfig `json:"default_share,omitempty"`
	// 默认页面级声明式数据源 JSON
	DataSources string `json:"data_sources,omitempty"`
}

// TemplateRegistry 行业模板注册中心
type TemplateRegistry struct {
	templates map[string]*SDUITemplate
}

var globalRegistry *TemplateRegistry

func init() {
	globalRegistry = &TemplateRegistry{
		templates: make(map[string]*SDUITemplate),
	}
	initDefaultTemplates(globalRegistry)
}

// GetGlobalTemplateRegistry 获取全局模板注册中心实例
func GetGlobalTemplateRegistry() *TemplateRegistry {
	return globalRegistry
}

// ListTemplates 获取指定业务类型或全部模板列表
func (r *TemplateRegistry) ListTemplates(businessType string) []*SDUITemplate {
	var list []*SDUITemplate
	for _, tpl := range r.templates {
		if businessType == "" || tpl.BusinessType == businessType {
			cloned := cloneSDUITemplate(tpl)
			cloned.Builtin = true
			list = append(list, cloned)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].TemplateID < list[j].TemplateID })
	return list
}

// GetTemplate 根据 TemplateID 查询特定模板
func (r *TemplateRegistry) GetTemplate(templateID string) (*SDUITemplate, error) {
	tpl, ok := r.templates[templateID]
	if !ok {
		return nil, fmt.Errorf("未找到行业模板: %s", templateID)
	}
	cloned := cloneSDUITemplate(tpl)
	cloned.Builtin = true
	return cloned, nil
}

// cloneSDUITemplate 深拷贝模板协议，避免调用方修改内置模板引起跨请求状态污染。
func cloneSDUITemplate(template *SDUITemplate) *SDUITemplate {
	if template == nil {
		return nil
	}
	raw, err := json.Marshal(template)
	if err != nil {
		return &SDUITemplate{}
	}
	var cloned SDUITemplate
	if err := json.Unmarshal(raw, &cloned); err != nil {
		return &SDUITemplate{}
	}
	return &cloned
}

// ApplyTemplateToPage 从模板一键派生为标准 DynamicPage 实体 (不产生模板专属私有协议)
func (r *TemplateRegistry) ApplyTemplateToPage(templateID, appID, pageID, title string) (*models.DynamicPage, error) {
	tpl, err := r.GetTemplate(templateID)
	if err != nil {
		return nil, err
	}
	return applySDUITemplateToPage(tpl, appID, pageID, title)
}

// applySDUITemplateToPage 将统一模板 DTO 派生为标准 DynamicPage，供内置与用户模板共同复用。
func applySDUITemplateToPage(tpl *SDUITemplate, appID, pageID, title string) (*models.DynamicPage, error) {
	if tpl == nil {
		return nil, errors.New("模板不能为空")
	}
	if appID == "" || pageID == "" {
		return nil, errors.New("appID 与 pageID 不能为空")
	}

	if title == "" {
		title = tpl.Name
	}

	blocksJSON, _ := json.Marshal(tpl.DefaultBlocks)
	shareJSON, _ := json.Marshal(tpl.DefaultShare)

	page := &models.DynamicPage{
		AppID:        appID,
		PageID:       pageID,
		Revision:     1,
		Status:       "published",
		Title:        title,
		BusinessType: tpl.BusinessType,
		Intent:       tpl.Intent,
		Theme:        tpl.DefaultTheme,
		AccentColor:  tpl.DefaultAccentColor,
		RequireAuth:  false,
		ShareConfig:  string(shareJSON),
		DataSources:  tpl.DataSources,
		Blocks:       string(blocksJSON),
		Keyword:      title,
		Source:       "wechat_search",
		CampaignID:   "template_derived",
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	return page, nil
}

// initDefaultTemplates 初始化四大核心行业爆款模板包
func initDefaultTemplates(r *TemplateRegistry) {
	// 1. 纯净空白画板（SDUI 2.0）
	r.templates["tpl_general_blank"] = &SDUITemplate{
		TemplateID:         "tpl_general_blank",
		TemplateVersion:    "2.0.0",
		Name:               "纯净空白画板",
		BusinessType:       "custom",
		Intent:             "watch",
		Description:        "零初始积木纯净画板，使用 SDUI 2.0 18 个纯原语从零拼搭",
		DefaultTheme:       "dark_glass",
		DefaultAccentColor: "#FF9F0A",
		DefaultBlocks:      []models.BlockItem{},
	}

	// 2. 歌推推音乐与数据分析行业模板（纯 SDUI 2.0）
	registerGTTTemplates(r)
}
