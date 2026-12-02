// Package services capabilities.go
package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// CapabilityDefinition 描述一个可由 SDUI 复用的通用能力包。
type CapabilityDefinition struct {
	// 能力唯一键。
	Key string `json:"key"`
	// 能力协议版本。
	Version string `json:"version"`
	// 依赖的通用 Block。
	Blocks []string `json:"blocks"`
	// 依赖的受控 Action。
	Actions []string `json:"actions"`
	// 依赖的客户端/微信原生能力。
	Native []string `json:"native"`
	// 当前实现状态: ready / partial / planned。
	ImplementationStatus string `json:"implementation_status"`
}

// CapabilityValidationReport 是后台、MCP 和发布流程共用的能力校验结果。
type CapabilityValidationReport struct {
	// 是否允许发布或启用。
	IsValid bool `json:"is_valid"`
	// 页面实际依赖的能力。
	Required []string `json:"required"`
	// 阻断原因。
	Errors []string `json:"errors"`
	// 兼容或迁移提示。
	Warnings []string `json:"warnings"`
}

// AppCapabilityStatus 合并公共能力定义与指定租户的配置状态。
type AppCapabilityStatus struct {
	CapabilityDefinition
	// 当前租户配置；未配置时返回 disabled。
	Config models.CapabilityMatrixEntry `json:"config"`
}

var capabilityByKey = func() map[string]CapabilityDefinition {
	result := make(map[string]CapabilityDefinition, len(registryCapabilities))
	for _, definition := range registryCapabilities {
		result[definition.Key] = definition
	}
	return result
}()

// ListCapabilityDefinitions 返回公共能力注册表的副本，供后台和 MCP 使用。
func ListCapabilityDefinitions() []CapabilityDefinition {
	result := make([]CapabilityDefinition, len(registryCapabilities))
	copy(result, registryCapabilities)
	return result
}

// RequiredCapabilitiesForBlocks 从页面 Block 树和动作链提取能力依赖。
func RequiredCapabilitiesForBlocks(blocks []models.BlockItem) []string {
	set := map[string]bool{}
	_ = WalkBlocks(blocks, func(block *models.BlockItem) error {
		if capability := BlockCapabilityKey(block.Type); capability != "" {
			set[capability] = true
		}
		return nil
	})
	_ = WalkActions(blocks, func(action *models.BlockAction) error {
		for _, capability := range actionCapabilities(*action) {
			set[capability] = true
		}
		return nil
	})
	result := make([]string, 0, len(set))
	for capability := range set {
		result = append(result, capability)
	}
	sort.Strings(result)
	return result
}

func actionCapabilities(action models.BlockAction) []string {
	result := []string{}
	if capability := ActionCapabilityKey(action.Type); capability != "" {
		result = append(result, capability)
	}
	if action.Type == "request" {
		endpoint := ""
		reqURL := strings.TrimSpace(action.Url)
		if action.Payload != nil {
			endpoint, _ = action.Payload["endpoint"].(string)
			if payloadURL, _ := action.Payload["url"].(string); strings.TrimSpace(payloadURL) != "" {
				reqURL = strings.TrimSpace(payloadURL)
			}
		}
		if strings.TrimSpace(endpoint) == "upstream.call" || reqURL == "/api/v1/data/query" {
			result = append(result, "upstream")
		}
	}
	return result
}

// CapabilityMatrixForApp 读取租户能力矩阵；空矩阵用于兼容尚未迁移的旧租户。
func CapabilityMatrixForApp(app *models.MiniApp) (map[string]models.CapabilityMatrixEntry, error) {
	if app == nil || strings.TrimSpace(app.CapabilityMatrix) == "" {
		return map[string]models.CapabilityMatrixEntry{}, nil
	}
	result := map[string]models.CapabilityMatrixEntry{}
	if err := json.Unmarshal([]byte(app.CapabilityMatrix), &result); err != nil {
		return nil, fmt.Errorf("租户能力矩阵 JSON 无效: %w", err)
	}
	return result, nil
}

// ValidatePageCapabilities 校验页面依赖的能力是否已在租户矩阵中启用。
func ValidatePageCapabilities(appID string, blocks []models.BlockItem, dataSources ...string) (CapabilityValidationReport, error) {
	if strings.TrimSpace(appID) == "" || db.DB == nil {
		return ValidatePageCapabilitiesForMatrix(blocks, nil, false, dataSources...), nil
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return CapabilityValidationReport{}, fmt.Errorf("读取租户能力矩阵失败: %w", err)
	}
	matrix, err := CapabilityMatrixForApp(&app)
	if err != nil {
		return CapabilityValidationReport{}, err
	}
	return ValidatePageCapabilitiesForMatrix(blocks, matrix, len(matrix) > 0, dataSources...), nil
}

// ValidatePageCapabilitiesForMatrix 是不依赖数据库的公共发布门禁核心。
func ValidatePageCapabilitiesForMatrix(blocks []models.BlockItem, matrix map[string]models.CapabilityMatrixEntry, strict bool, dataSources ...string) CapabilityValidationReport {
	required := RequiredCapabilitiesForBlocks(blocks)
	if hasConfiguredDataSources(dataSources...) {
		hasUpstream := false
		for _, capKey := range required {
			if capKey == "upstream" {
				hasUpstream = true
				break
			}
		}
		if !hasUpstream {
			required = append(required, "upstream")
			sort.Strings(required)
		}
	}
	report := CapabilityValidationReport{IsValid: true, Required: required, Errors: []string{}, Warnings: []string{}}
	if !strict {
		report.Warnings = append(report.Warnings, "租户尚未配置能力矩阵，当前按兼容模式校验")
		return report
	}
	for _, capability := range report.Required {
		definition := capabilityByKey[capability]
		if definition.ImplementationStatus != "ready" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("页面依赖能力 %q，但实现状态为 %q，尚未通过完整验收", capability, definition.ImplementationStatus))
			continue
		}
		entry, ok := matrix[capability]
		if !ok {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("页面依赖能力 %q，但租户能力矩阵未配置", capability))
			continue
		}
		if entry.State != "enabled" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("页面依赖能力 %q，但当前状态为 %q", capability, entry.State))
		}
	}
	return report
}

// hasConfiguredDataSources 判断页面声明的 data_sources 是否非空。
func hasConfiguredDataSources(dataSources ...string) bool {
	for _, raw := range dataSources {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == "{}" || trimmed == "[]" || trimmed == "null" {
			continue
		}
		var obj map[string]interface{}
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			if len(obj) > 0 {
				return true
			}
			continue
		}
		var arr []interface{}
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			if len(arr) > 0 {
				return true
			}
			continue
		}
		return true
	}
	return false
}

// ValidateCapabilityKey 确保后台/MCP 只操作公共注册表中的能力。
func ValidateCapabilityKey(key string) error {
	if _, ok := capabilityByKey[key]; !ok {
		return errors.New("未知 SDUI 能力: " + key)
	}
	return nil
}

// ValidateCapabilityMatrix 校验租户能力矩阵的能力键与状态。
func ValidateCapabilityMatrix(matrix map[string]models.CapabilityMatrixEntry) error {
	validStates := map[string]bool{"disabled": true, "configured": true, "enabled": true, "blocked": true, "degraded": true}
	for key, entry := range matrix {
		if err := ValidateCapabilityKey(key); err != nil {
			return err
		}
		if !validStates[entry.State] {
			return fmt.Errorf("能力 %q 的状态 %q 无效", key, entry.State)
		}
	}
	return nil
}

// BuildCapabilityMatrix 构造包含全部公共能力的租户矩阵 JSON。
func BuildCapabilityMatrix(states map[string]string) (string, error) {
	matrix := make(map[string]models.CapabilityMatrixEntry, len(registryCapabilities))
	for _, definition := range registryCapabilities {
		state := "disabled"
		if configured := strings.TrimSpace(states[definition.Key]); configured != "" {
			state = configured
		}
		matrix[definition.Key] = models.CapabilityMatrixEntry{
			State: state, ProtocolVersion: definition.Version, ReviewStatus: "local_development",
		}
	}
	if err := ValidateCapabilityMatrix(matrix); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(matrix)
	return string(encoded), err
}

// BuildReadyCapabilityMatrix 为本地验收租户生成全部已实现能力的启用矩阵。
func BuildReadyCapabilityMatrix() (string, error) {
	states := make(map[string]string, len(registryCapabilities))
	for _, definition := range registryCapabilities {
		if definition.ImplementationStatus == "ready" {
			states[definition.Key] = "enabled"
		}
	}
	return BuildCapabilityMatrix(states)
}

// ListAppCapabilities 返回指定租户的完整能力矩阵，未配置项显式标记为 disabled。
func ListAppCapabilities(appID string) ([]AppCapabilityStatus, error) {
	if strings.TrimSpace(appID) == "" {
		return nil, errors.New("AppID 不能为空")
	}
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, fmt.Errorf("读取小程序失败: %w", err)
	}
	matrix, err := CapabilityMatrixForApp(&app)
	if err != nil {
		return nil, err
	}
	result := make([]AppCapabilityStatus, 0, len(registryCapabilities))
	for _, definition := range registryCapabilities {
		entry, ok := matrix[definition.Key]
		if !ok {
			entry = models.CapabilityMatrixEntry{State: "disabled", ProtocolVersion: definition.Version, ReviewStatus: "not_submitted"}
		}
		result = append(result, AppCapabilityStatus{CapabilityDefinition: definition, Config: entry})
	}
	return result, nil
}

// ConfigureAppCapability 原子更新单项能力配置并写入审计记录。
func ConfigureAppCapability(appID, capability string, entry models.CapabilityMatrixEntry, operator string) error {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(operator) == "" {
		return errors.New("AppID 与操作人不能为空")
	}
	if err := ValidateCapabilityKey(capability); err != nil {
		return err
	}
	definition := capabilityByKey[capability]
	if entry.State == "enabled" && definition.ImplementationStatus != "ready" {
		return fmt.Errorf("能力 %q 当前实现状态为 %q，未通过完整验收前不能启用", capability, definition.ImplementationStatus)
	}
	if err := ValidateCapabilityMatrix(map[string]models.CapabilityMatrixEntry{capability: entry}); err != nil {
		return err
	}
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	return db.DB.Transaction(func(tx *gorm.DB) error {
		var app models.MiniApp
		if err := tx.Where("app_id = ?", appID).First(&app).Error; err != nil {
			return fmt.Errorf("读取小程序失败: %w", err)
		}
		matrix, err := CapabilityMatrixForApp(&app)
		if err != nil {
			return err
		}
		previousState := "disabled"
		if previous, ok := matrix[capability]; ok && previous.State != "" {
			previousState = previous.State
		}
		matrix[capability] = entry
		encodedMatrix, err := json.Marshal(matrix)
		if err != nil {
			return err
		}
		if err := tx.Model(&app).Updates(map[string]interface{}{"capability_matrix": string(encodedMatrix), "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		snapshot, _ := json.Marshal(entry)
		return tx.Create(&models.CapabilityChangeLog{
			AppID: appID, Capability: capability, PreviousState: previousState, NewState: entry.State,
			ConfigSnapshot: string(snapshot), CreatedBy: operator, CreatedAt: time.Now(),
		}).Error
	})
}

// CapabilityKeysForEndpoint 返回执行受控端点至少需要启用其中一项的能力键。
// 返回空切片表示该端点不依赖租户能力矩阵。
func CapabilityKeysForEndpoint(endpoint string, payload map[string]interface{}) []string {
	switch {
	case strings.HasPrefix(endpoint, "chat."):
		return []string{"internal_chat", "realtime_chat"}
	case strings.HasPrefix(endpoint, "media."):
		return []string{"media_upload"}
	case strings.HasPrefix(endpoint, "order."), strings.HasPrefix(endpoint, "invoice."):
		return []string{"orders"}
	case strings.HasPrefix(endpoint, "after_sale."):
		return []string{"after_sale"}
	case endpoint == "logistics.refresh":
		return []string{"logistics"}
	case strings.HasPrefix(endpoint, "service."):
		return []string{"service_orders"}
	case endpoint == "membership.open":
		return []string{"membership"}
	case endpoint == "ads.load":
		return []string{"ads"}
	case strings.HasPrefix(endpoint, "wallet."):
		return []string{"wallet"}
	case strings.HasPrefix(endpoint, "address."):
		return []string{"location"}
	case endpoint == "upstream.call":
		return []string{"upstream"}
	case endpoint == "user.bind_phone":
		if upstream, _ := payload["upstream"].(string); strings.TrimSpace(upstream) != "" {
			return []string{"upstream"}
		}
		return nil
	case endpoint == "domain.list":
		kind, _ := payload["kind"].(string)
		switch kind {
		case "order", "invoice":
			return []string{"orders"}
		case "after_sale":
			return []string{"after_sale"}
		case "service_profile", "task":
			return []string{"service_orders"}
		case "thread":
			return []string{"internal_chat", "realtime_chat"}
		case "withdraw":
			return []string{"wallet"}
		case "media":
			return []string{"media_upload"}
		case "address":
			return []string{"location"}
		}
	}
	return nil
}

// EnsureAppCapability 检查租户是否启用所需能力中的至少一项。
// 未配置能力矩阵的旧租户按兼容模式放行，与发布门禁保持一致；数据库不可用时也放行。
func EnsureAppCapability(appID string, required []string) (bool, error) {
	if len(required) == 0 || db.DB == nil || strings.TrimSpace(appID) == "" {
		return true, nil
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	matrix, err := CapabilityMatrixForApp(&app)
	if err != nil {
		return false, err
	}
	if len(matrix) == 0 {
		return true, nil
	}
	for _, key := range required {
		if entry, ok := matrix[key]; ok && entry.State == "enabled" {
			return true, nil
		}
	}
	return false, nil
}
