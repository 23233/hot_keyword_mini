// Package system gtt_seed.go
package system

import (
	"encoding/json"
	"errors"
	"strings"

	"hot_keyword/db"
	"hot_keyword/models"
	"hot_keyword/services"

	"gorm.io/gorm"
)

// EnsureGTTTenantSeed 按需初始化歌推推租户配置与全量 34 个 SDUI 页面，幂等执行且不破坏既有默认租户。
func EnsureGTTTenantSeed(appID, gttBaseURL string) error {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return errors.New("appID 不能为空")
	}
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}

	preset := services.BuildGTTTenantPreset(appID, gttBaseURL)
	capJSON, err := json.Marshal(preset.CapabilityMatrix)
	if err != nil {
		return err
	}
	upstreamsJSON, err := json.Marshal(preset.APIUpstreams)
	if err != nil {
		return err
	}
	themeJSON, err := json.Marshal(preset.ThemeTokens)
	if err != nil {
		return err
	}
	interceptorsJSON, err := json.Marshal(preset.ResponseInterceptors)
	if err != nil {
		return err
	}
	webviewJSON, err := json.Marshal(preset.WebViewRegistry)
	if err != nil {
		return err
	}

	return db.DB.Transaction(func(tx *gorm.DB) error {
		var existing models.MiniApp
		err := tx.Where("app_id = ?", appID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			app := models.MiniApp{
				AppID:                appID,
				AppSecret:            "gtt_placeholder_secret",
				AppName:              preset.AppName,
				CurrentPage:          preset.CurrentPage,
				ReleaseMode:          "normal",
				FallbackPageID:       preset.FallbackPageID,
				CapabilityMatrix:     string(capJSON),
				WebViewRegistry:      string(webviewJSON),
				APIUpstreams:         string(upstreamsJSON),
				ThemeTokens:          string(themeJSON),
				ResponseInterceptors: string(interceptorsJSON),
			}
			if err := tx.Create(&app).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			// 仅对空字段补齐默认配置，绝不覆写已有的 api_upstreams 等运营配置
			isEmptyJSON := func(raw string) bool {
				t := strings.TrimSpace(raw)
				return t == "" || t == "{}" || t == "[]"
			}
			updates := map[string]interface{}{}
			if isEmptyJSON(existing.CapabilityMatrix) {
				updates["capability_matrix"] = string(capJSON)
			}
			if isEmptyJSON(existing.WebViewRegistry) {
				updates["webview_registry"] = string(webviewJSON)
			}
			if isEmptyJSON(existing.APIUpstreams) {
				updates["api_upstreams"] = string(upstreamsJSON)
			}
			if isEmptyJSON(existing.ThemeTokens) {
				updates["theme_tokens"] = string(themeJSON)
			}
			if isEmptyJSON(existing.ResponseInterceptors) {
				updates["response_interceptors"] = string(interceptorsJSON)
			}
			if len(updates) > 0 {
				if err := tx.Model(&models.MiniApp{}).Where("app_id = ?", appID).Updates(updates).Error; err != nil {
					return err
				}
			}
		}

		// 幂等写入全量 34 个 SDUI 页面，已存在则跳过以保护运营修改。
		pages := services.BuildGTTAllPages(appID)
		for _, page := range pages {
			var count int64
			if err := tx.Model(&models.DynamicPage{}).
				Where("app_id = ? AND page_id = ?", appID, page.PageID).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			if err := tx.Create(page).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
