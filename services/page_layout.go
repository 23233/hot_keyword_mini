// Package services page_layout.go
package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"hot_keyword/models"
)

// 页面布局默认值；未在 layout_config 中显式配置时使用，保证历史页面视觉不变。
const (
	defaultContentPaddingTop    = 24
	defaultContentPaddingRight  = 32
	defaultContentPaddingBottom = 24
	defaultContentPaddingLeft   = 32
	defaultContentMaxWidth      = 0
	defaultNavbarBottomGap      = 8
	defaultNavbarBackMode       = "auto"
	maxContentPadding           = 200
	// content_max_width 使用逻辑像素 px，避免 rpx 随屏幕宽度缩放导致无法形成固定最大宽度。
	maxContentMaxWidth     = 1200
	maxNavbarBottomGap     = 40
	maxNavbarSubtitleRunes = 64
)

func layoutIntPtr(value int) *int          { return &value }
func layoutStringPtr(value string) *string { return &value }

// DefaultPageLayoutConfig 返回已补齐默认值的完整布局配置。
func DefaultPageLayoutConfig() *models.PageLayoutConfig {
	return &models.PageLayoutConfig{
		ContentPadding: &models.PageLayoutInsets{
			Top:    layoutIntPtr(defaultContentPaddingTop),
			Right:  layoutIntPtr(defaultContentPaddingRight),
			Bottom: layoutIntPtr(defaultContentPaddingBottom),
			Left:   layoutIntPtr(defaultContentPaddingLeft),
		},
		ContentMaxWidth: layoutIntPtr(defaultContentMaxWidth),
		Navbar: &models.PageNavbarLayout{
			BottomGap: layoutIntPtr(defaultNavbarBottomGap),
			Subtitle:  layoutStringPtr(""),
			BackMode:  layoutStringPtr(defaultNavbarBackMode),
		},
	}
}

// ParsePageLayoutConfig 严格解析并校验原始布局配置；空值表示未配置，返回空结构。
func ParsePageLayoutConfig(raw string) (*models.PageLayoutConfig, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return &models.PageLayoutConfig{}, nil
	}
	decoder := json.NewDecoder(bytes.NewBufferString(trimmed))
	decoder.DisallowUnknownFields()
	var config models.PageLayoutConfig
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("布局配置格式无效: %w", err)
	}
	// 只允许单个 JSON 对象，拒绝对象之后拼接的尾随内容。
	var trailing interface{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, errors.New("布局配置只能包含一个 JSON 对象")
	}
	if err := validatePageLayoutConfig(&config); err != nil {
		return nil, err
	}
	return &config, nil
}

// ResolvePageLayoutConfig 返回补齐默认值的布局配置；存量脏数据回退默认值，避免整页渲染失败。
func ResolvePageLayoutConfig(raw string) *models.PageLayoutConfig {
	parsed, err := ParsePageLayoutConfig(raw)
	if err != nil {
		return DefaultPageLayoutConfig()
	}
	return mergePageLayoutDefaults(parsed)
}

// NormalizePageLayoutConfigValue 接受 JSON 字符串或对象，返回规范 JSON；写库前必须先经过此方法。
func NormalizePageLayoutConfigValue(value interface{}) (string, error) {
	if value == nil {
		return "{}", nil
	}
	raw := ""
	switch typed := value.(type) {
	case string:
		raw = typed
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", fmt.Errorf("布局配置格式无效: %w", err)
		}
		raw = string(encoded)
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "{}", nil
	}
	parsed, err := ParsePageLayoutConfig(raw)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(parsed)
	if err != nil {
		return "", fmt.Errorf("布局配置序列化失败: %w", err)
	}
	return string(encoded), nil
}

// ValidatePageLayoutConfigRaw 供页面校验器收集布局配置错误。
func ValidatePageLayoutConfigRaw(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	if _, err := ParsePageLayoutConfig(raw); err != nil {
		return []string{err.Error()}
	}
	return nil
}

func validatePageLayoutConfig(config *models.PageLayoutConfig) error {
	if config == nil {
		return nil
	}
	if padding := config.ContentPadding; padding != nil {
		items := []struct {
			name  string
			value *int
		}{
			{"top", padding.Top},
			{"right", padding.Right},
			{"bottom", padding.Bottom},
			{"left", padding.Left},
		}
		for _, item := range items {
			if item.value != nil && (*item.value < 0 || *item.value > maxContentPadding) {
				return fmt.Errorf("布局配置 content_padding.%s 必须在 0-%d 之间", item.name, maxContentPadding)
			}
		}
	}
	if config.ContentMaxWidth != nil && (*config.ContentMaxWidth < 0 || *config.ContentMaxWidth > maxContentMaxWidth) {
		return fmt.Errorf("布局配置 content_max_width 必须在 0-%d 之间（单位 px）", maxContentMaxWidth)
	}
	if navbar := config.Navbar; navbar != nil {
		if navbar.BottomGap != nil && (*navbar.BottomGap < 0 || *navbar.BottomGap > maxNavbarBottomGap) {
			return fmt.Errorf("布局配置 navbar.bottom_gap 必须在 0-%d 之间", maxNavbarBottomGap)
		}
		if navbar.BackMode != nil {
			mode := strings.ToLower(strings.TrimSpace(*navbar.BackMode))
			if mode != "" && mode != "auto" && mode != "show" && mode != "hide" {
				return errors.New("布局配置 navbar.back_mode 只能是 auto、show 或 hide")
			}
		}
		if navbar.Subtitle != nil && utf8.RuneCountInString(*navbar.Subtitle) > maxNavbarSubtitleRunes {
			return fmt.Errorf("布局配置 navbar.subtitle 不能超过 %d 个字符", maxNavbarSubtitleRunes)
		}
	}
	return nil
}

// mergePageLayoutDefaults 逐字段补齐默认值，用户显式配置的 0 值不会被覆盖。
func mergePageLayoutDefaults(config *models.PageLayoutConfig) *models.PageLayoutConfig {
	result := DefaultPageLayoutConfig()
	if config == nil {
		return result
	}
	if padding := config.ContentPadding; padding != nil {
		if padding.Top != nil {
			result.ContentPadding.Top = layoutIntPtr(*padding.Top)
		}
		if padding.Right != nil {
			result.ContentPadding.Right = layoutIntPtr(*padding.Right)
		}
		if padding.Bottom != nil {
			result.ContentPadding.Bottom = layoutIntPtr(*padding.Bottom)
		}
		if padding.Left != nil {
			result.ContentPadding.Left = layoutIntPtr(*padding.Left)
		}
	}
	if config.ContentMaxWidth != nil {
		result.ContentMaxWidth = layoutIntPtr(*config.ContentMaxWidth)
	}
	if navbar := config.Navbar; navbar != nil {
		if navbar.BottomGap != nil {
			result.Navbar.BottomGap = layoutIntPtr(*navbar.BottomGap)
		}
		if navbar.Subtitle != nil {
			result.Navbar.Subtitle = layoutStringPtr(strings.TrimSpace(*navbar.Subtitle))
		}
		if navbar.BackMode != nil {
			mode := strings.ToLower(strings.TrimSpace(*navbar.BackMode))
			if mode == "" {
				mode = defaultNavbarBackMode
			}
			result.Navbar.BackMode = layoutStringPtr(mode)
		}
	}
	return result
}
