// Package services protocol_validator.go
package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"math"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// ValidationReport 协议强校验机器可读诊断报告
type ValidationReport struct {
	// 协议是否整体合法有效 (为 true 且无致命错误方可发布)
	IsValid bool `json:"is_valid"`
	// 致命错误列表 (阻断发布)
	Errors []string `json:"errors"`
	// 潜在问题警告 (不阻断发布，但建议优化)
	Warnings []string `json:"warnings"`
	// 机器可读自动修复建议
	Suggestions []string `json:"suggestions"`
	// 积木组件总数
	BlockCount int `json:"block_count"`
	// 租户能力矩阵校验结果；发布校验时返回。
	Capability *CapabilityValidationReport `json:"capability,omitempty"`
}

// ValidateDynamicPageForRelease 执行协议与租户能力矩阵的一致发布校验。
func ValidateDynamicPageForRelease(page *models.DynamicPage) ValidationReport {
	return validateDynamicPageForRelease(page, true)
}

// validateDynamicPageForRelease 可选跳过导航目标存在性检查，供系统初始化互链页面族使用。
func validateDynamicPageForRelease(page *models.DynamicPage, checkNavigationTargets bool) ValidationReport {
	report := ValidateDynamicPage(page)
	if page == nil || !report.IsValid {
		return report
	}
	var blocks []models.BlockItem
	if err := json.Unmarshal([]byte(page.Blocks), &blocks); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, "页面能力依赖解析失败: "+err.Error())
		return report
	}
	capabilityReport, err := ValidatePageCapabilities(page.AppID, blocks, page.DataSources)
	if err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, err.Error())
		return report
	}
	report.Capability = &capabilityReport
	if !capabilityReport.IsValid {
		report.IsValid = false
		report.Errors = append(report.Errors, capabilityReport.Errors...)
	}
	if err := validateWebViewKeysForRelease(page.AppID, blocks); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, err.Error())
	}
	if err := validateDataSourcesForRelease(page); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, err.Error())
	}
	if err := validateActionTargetsForRelease(page, blocks, checkNavigationTargets); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, err.Error())
	}
	return report
}

// validateDataSourcesForRelease 发布门禁：校验页面声明的所有 data_sources 是否命中租户已配置的上游白名单。
func validateDataSourcesForRelease(page *models.DynamicPage) error {
	if page == nil || db.DB == nil {
		return nil
	}
	raw := strings.TrimSpace(page.DataSources)
	if raw == "" || raw == "[]" {
		return nil
	}
	var dataSources []models.PageDataSource
	if err := json.Unmarshal([]byte(raw), &dataSources); err != nil {
		return fmt.Errorf("data_sources 解析失败: %w", err)
	}
	var problems []string
	for idx, ds := range dataSources {
		method := strings.ToUpper(strings.TrimSpace(ds.Method))
		if method == "" {
			method = "GET"
		}
		if err := ValidateUpstreamTarget(page.AppID, ds.Upstream, method, ds.Path); err != nil {
			problems = append(problems, fmt.Sprintf("data_sources[%d](key:%s) 上游校验失败: %v", idx, ds.Key, err))
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// validateWebViewKeysForRelease 校验发布页面引用的 WebView 入口属于当前租户且处于启用状态。
func validateWebViewKeysForRelease(appID string, blocks []models.BlockItem) error {
	if db.DB == nil {
		return nil
	}
	var entries []WebViewEntry
	loaded := false
	loadEntries := func() error {
		if loaded {
			return nil
		}
		var err error
		entries, err = ListWebViews(appID)
		if err != nil {
			return fmt.Errorf("WebView 登记表校验失败: %w", err)
		}
		loaded = true
		return nil
	}
	if err := WalkBlocks(blocks, func(block *models.BlockItem) error {
		if block == nil || block.Type != "webview" {
			return nil
		}
		urlKey, _ := block.Props["url_key"].(string)
		if strings.TrimSpace(urlKey) == "" {
			return fmt.Errorf("webview 原语 %q 缺少 props.url_key", block.ID)
		}
		if err := loadEntries(); err != nil {
			return err
		}
		if _, err := findWebViewEntry(entries, urlKey); err != nil {
			return fmt.Errorf("webview 原语 url_key %q 不可用: %w", urlKey, err)
		}
		return nil
	}); err != nil {
		return err
	}
	return WalkActions(blocks, func(action *models.BlockAction) error {
		if action == nil {
			return nil
		}
		if action.Type == "open_webview" || action.Type == "open_policy" {
			urlKey, _ := action.Payload["url_key"].(string)
			// open_policy 无 url_key 时走微信原生隐私协议，不依赖 WebView 登记表。
			if action.Type == "open_webview" || strings.TrimSpace(urlKey) != "" {
				if err := loadEntries(); err != nil {
					return err
				}
				if _, err := findWebViewEntry(entries, urlKey); err != nil {
					return fmt.Errorf("WebView url_key %q 不可用: %w", urlKey, err)
				}
			}
		}
		return nil
	})
}

// 发布门禁使用的同源相对路径白名单，必须与 minifront/src/utils/action.ts 保持一致。
var releaseAllowedRelativePrefixes = []string{
	"/api/v1/page/",
	"/api/v1/action/execute",
	"/api/v1/data/query",
	"/api/v1/auth/bind-phone",
	"/api/v1/drama/",
	"/api/v1/share/card",
	"/api/v1/articles",
	"/api/v1/article-categories",
	"/api/v1/comments",
	"/api/v1/membership/plans",
	"/api/v1/membership/orders",
}

// 无论白名单如何演化都禁止命中的敏感内部路由前缀。
var releaseDeniedRelativePrefixes = []string{
	"/api/v1/admin",
	"/api/v1/mcp",
	"/api/v1/payment/notify",
	"/api/v1/payment/sandbox",
	"/api/v1/webview/ticket",
	"/api/v1/content-audit",
	"/api/v1/code",
}

// validateActionTargetsForRelease 校验发布页面的动作目标在运行时确实可执行。
// draft 允许引用尚未发布的页面；只有正式发布才执行这些强校验。
// checkNavigationTargets=false 时仍校验端点、URL 和 SKU，只跳过导航目标页存在性检查。
func validateActionTargetsForRelease(page *models.DynamicPage, blocks []models.BlockItem, checkNavigationTargets bool) error {
	if page == nil {
		return nil
	}
	var problems []string
	checkNavPageID := func(pageID, path string) {
		pageID = strings.TrimSpace(pageID)
		if pageID == "" {
			problems = append(problems, fmt.Sprintf("%s 缺少目标 page_id", path))
			return
		}
		if strings.Contains(pageID, "$") || strings.Contains(pageID, "{{") {
			problems = append(problems, fmt.Sprintf("%s 的导航目标必须是字面量 page_id", path))
			return
		}
		// 系统初始化页面族允许互链尚未发布的页面；对外发布必须校验目标状态。
		if !checkNavigationTargets || db.DB == nil || pageID == page.PageID {
			return
		}
		var target models.DynamicPage
		if err := db.DB.Where("app_id = ? AND page_id = ?", page.AppID, pageID).First(&target).Error; err != nil {
			problems = append(problems, fmt.Sprintf("%s 的导航目标页面 %q 不存在", path, pageID))
		} else if target.Status != "published" || target.Hidden {
			problems = append(problems, fmt.Sprintf("%s 的导航目标页面 %q 未发布或已隐藏", path, pageID))
		}
	}

	var walkAction func(*models.BlockAction, string, int)
	walkAction = func(action *models.BlockAction, path string, depth int) {
		if action == nil {
			return
		}
		if depth > maxActionChainDepth {
			problems = append(problems, fmt.Sprintf("%s 动作级联链嵌套超过上限 %d", path, maxActionChainDepth))
			return
		}
		payload := action.Payload
		if payload == nil {
			payload = map[string]interface{}{}
		}
		switch action.Type {
		case "request":
			endpoint, _ := payload["endpoint"].(string)
			endpoint = strings.TrimSpace(endpoint)
			if endpoint == "" {
				endpoint = strings.TrimSpace(action.Endpoint)
			}
			rawURL, _ := payload["url"].(string)
			rawURL = strings.TrimSpace(rawURL)
			if rawURL == "" {
				rawURL = strings.TrimSpace(action.Url)
			}
			if endpoint != "" {
				if strings.Contains(endpoint, "$") || strings.Contains(endpoint, "{{") {
					problems = append(problems, fmt.Sprintf("%s 的 endpoint 必须是字面量，禁止动态拼接", path))
				} else if !IsRegisteredActionEndpoint(endpoint) {
					problems = append(problems, fmt.Sprintf("%s 使用了未登记的受控端点 %q", path, endpoint))
				} else if endpoint == "upstream.call" {
					upstreamName, _ := payload["upstream"].(string)
					upstreamMethod, _ := payload["method"].(string)
					if strings.TrimSpace(upstreamMethod) == "" {
						upstreamMethod = "GET"
					}
					upstreamPath, _ := payload["path"].(string)
					if hasPathTraversal(upstreamPath) {
						problems = append(problems, fmt.Sprintf("%s 的 upstream.call 路径包含非法穿越字符", path))
					} else if db.DB != nil {
						if err := ValidateUpstreamTarget(page.AppID, upstreamName, upstreamMethod, upstreamPath); err != nil {
							problems = append(problems, fmt.Sprintf("%s 的 upstream.call 目标不合法: %v", path, err))
						}
					}
				}
			} else if rawURL != "" {
				if strings.Contains(rawURL, "$") || strings.Contains(rawURL, "{{") {
					problems = append(problems, fmt.Sprintf("%s 的同源 url 必须是字面量，禁止动态拼接", path))
				} else if !isAllowedReleaseRelativeURL(rawURL) {
					problems = append(problems, fmt.Sprintf("%s 的同源 url %q 不在发布白名单内", path, rawURL))
				} else if rawURL == "/api/v1/data/query" {
					queryBody, _ := payload["body"].(map[string]interface{})
					if queryBody == nil {
						queryBody, _ = payload["data"].(map[string]interface{})
					}
					if queryBody == nil {
						queryBody = payload
					}
					upstreamName, _ := queryBody["upstream"].(string)
					upstreamMethod, _ := queryBody["method"].(string)
					if strings.TrimSpace(upstreamMethod) == "" {
						upstreamMethod = "GET"
					}
					upstreamPath, _ := queryBody["path"].(string)
					if hasPathTraversal(upstreamPath) {
						problems = append(problems, fmt.Sprintf("%s 的 /api/v1/data/query 路径包含非法穿越字符", path))
					} else if db.DB != nil {
						if err := ValidateUpstreamTarget(page.AppID, upstreamName, upstreamMethod, upstreamPath); err != nil {
							problems = append(problems, fmt.Sprintf("%s 的 /api/v1/data/query 目标不合法: %v", path, err))
						}
					}
				}
			} else {
				problems = append(problems, fmt.Sprintf("%s 必须声明受控 endpoint 或同源相对 url", path))
			}
		case "navigate", "redirect", "relaunch":
			if routeMap, ok := payload["route_map"].(map[string]interface{}); ok && len(routeMap) > 0 {
				for routeKey, targetRaw := range routeMap {
					if targetPageID, ok := targetRaw.(string); ok {
						checkNavPageID(targetPageID, fmt.Sprintf("%s.route_map.%s", path, routeKey))
					}
				}
			}
			pageID, _ := payload["page_id"].(string)
			if strings.TrimSpace(pageID) == "" {
				pageID, _ = payload["id"].(string)
			}
			if strings.TrimSpace(pageID) != "" || payload["route_map"] == nil {
				checkNavPageID(pageID, path)
			}
		case "request_payment":
			if !isValidRequestPaymentPayload(payload) {
				problems = append(problems, fmt.Sprintf("%s 的支付动作缺少 SKU 或购物车明细", path))
			}
		}
		if action.FallbackAction != nil {
			walkAction(action.FallbackAction, path+".fallback_action", depth+1)
		}
		for index := range action.OnSuccess {
			walkAction(&action.OnSuccess[index], fmt.Sprintf("%s.on_success[%d]", path, index), depth+1)
		}
		for index := range action.OnError {
			walkAction(&action.OnError[index], fmt.Sprintf("%s.on_error[%d]", path, index), depth+1)
		}
		for index := range action.OnAccept {
			walkAction(&action.OnAccept[index], fmt.Sprintf("%s.on_accept[%d]", path, index), depth+1)
		}
		for index := range action.OnReject {
			walkAction(&action.OnReject[index], fmt.Sprintf("%s.on_reject[%d]", path, index), depth+1)
		}
		for index := range action.OnComplete {
			walkAction(&action.OnComplete[index], fmt.Sprintf("%s.on_complete[%d]", path, index), depth+1)
		}
	}

	var walkAny func(interface{}, string, int)
	var walkBlock func(models.BlockItem, string, int)
	walkBlock = func(block models.BlockItem, path string, depth int) {
		if depth > maxNestedBlockDepth {
			problems = append(problems, fmt.Sprintf("%s 积木嵌套层级超过上限 %d", path, maxNestedBlockDepth))
			return
		}
		walkAction(block.Action, path+".action", 0)
		for eventName, actions := range block.Events {
			for index := range actions {
				walkAction(&actions[index], fmt.Sprintf("%s.events.%s[%d]", path, eventName, index), 0)
			}
		}
		for index := range block.Children {
			walkBlock(block.Children[index], fmt.Sprintf("%s.children[%d]", path, index), depth+1)
		}
		for slotName, slotBlocks := range block.Slots {
			for index := range slotBlocks {
				walkBlock(slotBlocks[index], fmt.Sprintf("%s.slots.%s[%d]", path, slotName, index), depth+1)
			}
		}
		for name, state := range map[string]*models.BlockItem{
			"loading": block.Loading, "empty": block.Empty, "error": block.Error, "fallback": block.Fallback,
			"template": block.Template, "empty_node": block.EmptyNode,
		} {
			if state != nil {
				walkBlock(*state, path+"."+name, depth+1)
			}
		}
		if block.Props != nil {
			walkAny(block.Props, path+".props", 0)
		}
	}
	walkAny = func(value interface{}, path string, depth int) {
		if depth > maxRawJSONDepth {
			problems = append(problems, fmt.Sprintf("%s 属性嵌套深度超过上限 %d", path, maxRawJSONDepth))
			return
		}
		switch node := value.(type) {
		case []interface{}:
			for index, item := range node {
				walkAny(item, fmt.Sprintf("%s[%d]", path, index), depth+1)
			}
		case map[string]interface{}:
			// props 中嵌入的动作（action / confirm_action / change_action / on_success / on_fail 等）全部纳入发布门禁。
			if actionType, ok := node["type"].(string); ok && actionType != "" {
				if _, hasID := node["id"]; !hasID {
					if _, hasPayload := node["payload"]; hasPayload || IsAllowedActionType(actionType) {
						encoded, _ := json.Marshal(node)
						var embedded models.BlockAction
						if json.Unmarshal(encoded, &embedded) == nil && embedded.Type != "" {
							walkAction(&embedded, path, 0)
							return
						}
					}
				}
			}
			for key, item := range node {
				walkAny(item, path+"."+key, depth+1)
			}
		}
	}
	for index := range blocks {
		walkBlock(blocks[index], fmt.Sprintf("blocks[%d]", index), 0)
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// isAllowedReleaseRelativeURL 判断动作 URL 是否命中发布同源白名单，并阻断路径穿越与编码绕过。
func isAllowedReleaseRelativeURL(value string) bool {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
		return false
	}
	rawPath := value
	if index := strings.IndexAny(rawPath, "?#"); index >= 0 {
		rawPath = rawPath[:index]
	}
	lowerRaw := strings.ToLower(rawPath)
	if strings.Contains(lowerRaw, "..") || strings.Contains(lowerRaw, "\\") ||
		strings.Contains(lowerRaw, "%2e") || strings.Contains(lowerRaw, "%2f") || strings.Contains(lowerRaw, "%5c") {
		return false
	}
	unescaped, err := url.PathUnescape(rawPath)
	if err != nil {
		return false
	}
	if strings.Contains(unescaped, "..") || strings.Contains(unescaped, "\\") {
		return false
	}
	cleanPath := path.Clean(unescaped)
	if !strings.HasPrefix(cleanPath, "/") || strings.HasPrefix(cleanPath, "//") {
		return false
	}
	for _, prefix := range releaseDeniedRelativePrefixes {
		if matchesPathPrefix(rawPath, prefix) || matchesPathPrefix(cleanPath, prefix) {
			return false
		}
	}
	for _, prefix := range releaseAllowedRelativePrefixes {
		if matchesPathPrefix(cleanPath, prefix) {
			return true
		}
	}
	return false
}

// matchesPathPrefix 按路径边界匹配前缀，避免 /api/v1/articles 误匹配 /api/v1/articlesXYZ。
func matchesPathPrefix(path, prefix string) bool {
	prefix = strings.TrimSuffix(prefix, "/")
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// hasPathTraversal 判断上游路径是否包含路径穿越字符。
func hasPathTraversal(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.Contains(lower, "..") || strings.Contains(lower, "\\") ||
		strings.Contains(lower, "%2e") || strings.Contains(lower, "%5c")
}

// 以下白名单镜像表由 sdui_registry.go 中的 SSOT 自动派生，禁止在此手工维护副本。
var (
	allowedBlockTypes  = buildAllowedBlockTypesFromRegistry()
	allowedActionTypes = buildAllowedActionTypesFromRegistry()
)

func buildAllowedBlockTypesFromRegistry() map[string]bool {
	result := make(map[string]bool, len(registryBlocks))
	for _, meta := range registryBlocks {
		result[meta.Type] = true
	}
	return result
}

func buildAllowedActionTypesFromRegistry() map[string]bool {
	result := make(map[string]bool, len(registryActions))
	for _, meta := range registryActions {
		result[meta.Type] = true
	}
	return result
}

var actionEndpointPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
var dynamicPageIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
var businessTypePattern = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// 嵌套 Block 最大递归深度，防止超深结构拖垮后端校验与前端渲染
const maxNestedBlockDepth = 24

// 动作级联链 (on_success/on_error/events) 最大递归深度，防止无界递归
const maxActionChainDepth = 16

// 原始 JSON 与嵌入属性递归遍历最大深度
const maxRawJSONDepth = 64

const (
	// maxBlocksPerPage 单页顶层积木数量上限，防止超大页面拖垮信封与真机渲染。
	maxBlocksPerPage = 500
	// maxPageProtocolBytes 单页 Blocks JSON 字节上限 (1MB)。
	maxPageProtocolBytes = 1024 * 1024
	// maxRepeatItemsPerBlock 单块 repeat.items 默认上限，防止非虚拟循环展开爆炸。
	maxRepeatItemsPerBlock = 200
	// maxVirtualForItemsPerBlock 虚拟滚动模式（virtual=true）允许的最大条数上限。
	maxVirtualForItemsPerBlock = 10000
	// maxNonVirtualForItemsPerBlock 非虚拟模式显式配置 max_items 时允许的最大条数上限。
	maxNonVirtualForItemsPerBlock = 1000
)

// ValidateDynamicPage 对传入的动态页面协议执行严格结构化校验与安全审计
func ValidateDynamicPage(page *models.DynamicPage) ValidationReport {
	report := ValidationReport{
		IsValid:     true,
		Errors:      make([]string, 0),
		Warnings:    make([]string, 0),
		Suggestions: make([]string, 0),
	}

	if page == nil {
		report.IsValid = false
		report.Errors = append(report.Errors, "DynamicPage 实体不能为空")
		return report
	}

	// 1. 校验元信息必填项
	if strings.TrimSpace(page.AppID) == "" {
		report.IsValid = false
		report.Errors = append(report.Errors, "缺少所属租户 app_id")
		report.Suggestions = append(report.Suggestions, "请为页面指定归属的小程序 AppID")
	}

	if strings.TrimSpace(page.PageID) == "" {
		report.IsValid = false
		report.Errors = append(report.Errors, "缺少页面唯一标识 page_id")
		report.Suggestions = append(report.Suggestions, "请指定合法的 page_id，如 home 或 drama_detail")
	}

	if strings.TrimSpace(page.Title) == "" {
		report.Warnings = append(report.Warnings, "页面主标题为空，将采用默认占位标题")
		report.Suggestions = append(report.Suggestions, "建议配置醒目的页面主标题以提高转化率")
	}

	// 分享访问策略：只允许 public/auth/membership/owner，避免拼写错误导致策略静默失效。
	if strings.TrimSpace(page.ShareConfig) != "" && strings.TrimSpace(page.ShareConfig) != "{}" {
		var shareConfig models.PageShareConfig
		if err := json.Unmarshal([]byte(page.ShareConfig), &shareConfig); err != nil {
			report.IsValid = false
			report.Errors = append(report.Errors, "share_config JSON 解析失败: "+err.Error())
		} else if shareConfig.Access != nil {
			mode := strings.ToLower(strings.TrimSpace(shareConfig.Access.Mode))
			allowed := map[string]bool{"": true, "public": true, "auth": true, "membership": true, "owner": true}
			if !allowed[mode] {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("share_config.access.mode 不支持: %s", shareConfig.Access.Mode))
				report.Suggestions = append(report.Suggestions, "mode 只能是 public、auth、membership 或 owner")
			}
		}
	}

	// 布局配置：越界或字段拼写错误直接阻断发布，避免客户端静默回退到默认值。
	if layoutErrors := ValidatePageLayoutConfigRaw(page.LayoutConfig); len(layoutErrors) > 0 {
		report.IsValid = false
		report.Errors = append(report.Errors, layoutErrors...)
		report.Suggestions = append(report.Suggestions, "布局配置支持 content_padding、content_max_width 与 navbar 三组字段")
	}

	// 页面级数据源：校验 key 唯一、path 安全与 method 仅限 GET/POST。
	validatePageDataSources(page.DataSources, &report)

	// 2. 校验 Blocks 积木树
	if strings.TrimSpace(page.Blocks) == "" || page.Blocks == "[]" {
		report.Warnings = append(report.Warnings, "页面当前积木组件列表为空")
		report.Suggestions = append(report.Suggestions, "可使用套用行业模板快速填充初始积木树")
		report.BlockCount = 0
		return report
	}

	if len(page.Blocks) > maxPageProtocolBytes {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("页面 Blocks JSON 大小 %d 字节超过上限 %d 字节", len(page.Blocks), maxPageProtocolBytes))
		report.Suggestions = append(report.Suggestions, "请拆分页面、压缩文本或移除超长内联数据")
		return report
	}

	var blocks []models.BlockItem
	if err := json.Unmarshal([]byte(page.Blocks), &blocks); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("Blocks JSON 序列化解析失败: %v", err))
		return report
	}

	if len(blocks) > maxBlocksPerPage {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("页面顶层积木数量 %d 超过上限 %d", len(blocks), maxBlocksPerPage))
		report.Suggestions = append(report.Suggestions, "请拆分页面或合并重复积木")
		return report
	}

	report.BlockCount = len(blocks)
	idMap := make(map[string]int)

	// 3. 逐个积木深度语法与动作审计
	for idx, block := range blocks {
		pathPrefix := fmt.Sprintf("blocks[%d](id:%s)", idx, block.ID)

		if strings.TrimSpace(block.ID) == "" {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s 缺少唯一标识 ID", pathPrefix))
		} else {
			if prevIdx, exists := idMap[block.ID]; exists {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("积木 ID 冲突重复: '%s' (出现在索引 %d 与 %d)", block.ID, prevIdx, idx))
				report.Suggestions = append(report.Suggestions, fmt.Sprintf("请重命名积木 %s 的 ID 保持页面内全局唯一", block.ID))
			} else {
				idMap[block.ID] = idx
			}
		}

		// 检查积木类型是否在受控白名单：未知原语无 fallback 直接阻断
		if !allowedBlockTypes[block.Type] && block.Fallback == nil {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 使用了未知原语类型 '%s' 且未配置 fallback", pathPrefix, block.Type))
		}

		// 检查积木绑定的交互动作合法性
		if block.Action != nil && block.Action.Type != "" {
			actType := block.Action.Type
			if !allowedActionTypes[actType] {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s 绑定了未知的交互动作类型 '%s'", pathPrefix, actType))
				report.Suggestions = append(report.Suggestions, fmt.Sprintf("请将动作类型修正为合法动作，如 copy_text, open_channels_activity, request"))
			}

			payload := block.Action.Payload
			if payload == nil {
				payload = make(map[string]interface{})
			}

			// 针对关键原生动作进行参数完备性强校验
			switch actType {
			case "open_channels_activity":
				feedID, _ := payload["feed_id"].(string)
				finderName, _ := payload["finder_user_name"].(string)
				if feedID == "" || finderName == "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s 视频号跳转缺少必填参数 feed_id 或 finder_user_name", pathPrefix))
					report.Suggestions = append(report.Suggestions, "请在动作 payload 中补充有效的视频号动态 feed_id 与 finder_user_name")
				}
			case "open_mini_program", "open_miniprogram":
				targetAppID, _ := payload["target_app_id"].(string)
				if targetAppID == "" {
					targetAppID, _ = payload["app_id"].(string)
				}
				if strings.TrimSpace(targetAppID) == "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s 跨小程序跳转缺少目标 target_app_id 或 app_id", pathPrefix))
					report.Suggestions = append(report.Suggestions, "请配置跳转目标小程序的 AppID")
				}
			case "open_location", "save_image", "open_customer_service":
				validateNativeActionPayload(actType, payload, pathPrefix, &report)
			case "open_webview":
				urlKey, _ := payload["url_key"].(string)
				if strings.TrimSpace(urlKey) == "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s WebView 动作缺少 payload.url_key", pathPrefix))
					report.Suggestions = append(report.Suggestions, "请使用已登记的 WebView url_key，不要直接下发网页地址")
				}
				if customURL, _ := payload["url"].(string); strings.TrimSpace(customURL) != "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s WebView 动作不得直接配置 payload.url", pathPrefix))
				}
				if customURL, _ := payload["web_url"].(string); strings.TrimSpace(customURL) != "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s WebView 动作不得直接配置 payload.web_url", pathPrefix))
				}
				if rawQuery, exists := payload["query"]; exists && rawQuery != nil {
					validateWebViewQuery(rawQuery, pathPrefix, &report)
				}
			case "open_policy":
				// 未配置 url_key 时打开微信原生隐私协议；配置时必须引用已登记入口。
				if customURL, _ := payload["url"].(string); strings.TrimSpace(customURL) != "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s 隐私政策动作不得直接配置 payload.url", pathPrefix))
				}
				if customURL, _ := payload["web_url"].(string); strings.TrimSpace(customURL) != "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s 隐私政策动作不得直接配置 payload.web_url", pathPrefix))
				}
			case "check_capability":
				capability, _ := payload["capability"].(string)
				if strings.TrimSpace(capability) == "" {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s 能力检查动作缺少 payload.capability", pathPrefix))
					report.Suggestions = append(report.Suggestions, "请填写公共能力注册表中的能力键，如 payment、membership、location")
				}
			case "request_data", "request":
				endpoint, _ := payload["endpoint"].(string)
				customURL, _ := payload["url"].(string)
				if strings.TrimSpace(customURL) == "" {
					customURL = block.Action.Url
				}
				if endpoint == "" && customURL == "" {
					report.Warnings = append(report.Warnings, fmt.Sprintf("%s request_data 未声明已登记的 endpoint，将尝试默认端点", pathPrefix))
				}
				// 严密安全审计: 若配置了自定义 url，严禁配置任意外部第三方未知地址，防止开放代理与凭据泄漏
				if customURL != "" && (strings.HasPrefix(customURL, "http://") || strings.HasPrefix(customURL, "https://") || strings.HasPrefix(customURL, "//")) {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s request_data 包含非同源绝对 URL '%s'，违反安全白名单要求", pathPrefix, customURL))
					report.Suggestions = append(report.Suggestions, "请改用已登记的受控 endpoint (如 game.redeem) 或使用同源相对路径 (以 / 开头)")
				}
				validateDataQueryActionPayload(customURL, payload, pathPrefix, &report)
			case "download_file":
				validateDownloadFileActionPayload(payload, pathPrefix, &report)
			}
		}

		// 检查积木绑定的多事件流动作列表 (events: { tap: [...] })
		if block.Events != nil {
			for eventName, actions := range block.Events {
				for eIdx, evAct := range actions {
					evPrefix := fmt.Sprintf("%s.events.%s[%d]", pathPrefix, eventName, eIdx)
					if evAct.Type != "" && !allowedActionTypes[evAct.Type] {
						report.IsValid = false
						report.Errors = append(report.Errors, fmt.Sprintf("%s 绑定了未知的交互动作类型 '%s'", evPrefix, evAct.Type))
					}
				}
			}
		}
	}
	// 4. 递归审计所有嵌套 block、状态分支、fallback 与事件链，避免子树绕过发布校验。
	for idx := range blocks {
		validateNestedBlockContracts(&blocks[idx], fmt.Sprintf("blocks[%d]", idx), idMap, &report, 0)
	}

	if len(report.Errors) > 0 {
		report.IsValid = false
	}

	return report
}

// validateRawNestedBlocks 校验原始嵌套节点，避免非法子节点在模型反序列化时被静默跳过；带递归深度熔断。
func validateRawNestedBlocks(raw, path string, report *ValidationReport) {
	var value interface{}
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return
	}
	var walk func(interface{}, string, int)
	walk = func(current interface{}, currentPath string, depth int) {
		// 深度熔断：超深 JSON 结构直接判非法，避免递归栈溢出
		if depth > maxRawJSONDepth {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 嵌套深度超过上限 %d，已停止递归校验", currentPath, maxRawJSONDepth))
			return
		}
		switch node := current.(type) {
		case []interface{}:
			for index, item := range node {
				walk(item, fmt.Sprintf("%s[%d]", currentPath, index), depth+1)
			}
		case map[string]interface{}:
			if _, hasType := node["type"]; hasType {
				encoded, _ := json.Marshal(node)
				var block models.BlockItem
				if err := json.Unmarshal(encoded, &block); err != nil {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("Schema 契约校验失败: %s 嵌套 Block 无法解析: %v", currentPath, err))
				}
			}
			for key, item := range node {
				walk(item, currentPath+"."+key, depth+1)
			}
		}
	}
	walk(value, path, 0)
}

// validateNestedBlockContracts 递归检查嵌套 block 的 ID、类型、动作和状态分支；带递归深度熔断。
func validateNestedBlockContracts(block *models.BlockItem, path string, idMap map[string]int, report *ValidationReport, depth int) {
	if block == nil {
		return
	}
	// 深度熔断：超深嵌套积木树直接判非法，阻断校验与渲染层的无界递归
	if depth > maxNestedBlockDepth {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s 嵌套层级超过上限 %d", path, maxNestedBlockDepth))
		return
	}
	// SDUI 2.0 校验常态、按下态与条件叠加 Mini-Tailwind 样式安全性
	if err := ValidateTWString(block.TW); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s.tw %v", path, err))
	}
	if err := ValidateTWString(block.ActiveTW); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s.active_tw %v", path, err))
	}
	for cIdx, condTW := range block.ConditionalTW {
		condPath := fmt.Sprintf("%s.conditional_tw[%d]", path, cIdx)
		if err := ValidateTWString(condTW.TW); err != nil {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.tw %v", condPath, err))
		}
		if condTW.When != nil {
			validateConditionRule(condTW.When, condPath+".when", report)
		}
	}
	validateVisibleWhen(block.VisibleWhen, path, report)
	// 校验当前 block 自身绑定的单一动作
	validateNestedActionContracts(block.Action, path+".action", report, 0, map[*models.BlockAction]bool{})
	// 校验当前 block 绑定的多事件流动作列表
	if block.Events != nil {
		for eventName, actions := range block.Events {
			for idx := range actions {
				validateNestedActionContracts(&actions[idx], fmt.Sprintf("%s.events.%s[%d]", path, eventName, idx), report, 0, map[*models.BlockAction]bool{})
			}
		}
	}
	// 校验 props 中嵌入的节点动作 (如 timeline 节点 action、item_grid 单元格 action、for.load_more_action)
	validateEmbeddedActions(block.Props, path+".props", report, 0)
	// 校验 for / for_virtual 原语虚拟滚动与条数上限参数
	if (block.Type == "for" || block.Type == "for_virtual") && block.Props != nil {
		validateForBlockProps(block.Type, block.Props, path+".props", report)
	}
	for _, state := range []*models.BlockItem{block.Loading, block.Empty, block.Error, block.Fallback} {
		if state == nil {
			continue
		}
		statePath := path + ".state"
		if strings.TrimSpace(state.ID) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.id 必填且不能为空", statePath))
		} else if _, exists := idMap[state.ID]; exists {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("积木 ID 冲突重复: '%s'（状态分支 %s）", state.ID, statePath))
		} else {
			idMap[state.ID] = len(idMap)
		}
		validateNestedBlockContracts(state, statePath, idMap, report, depth+1)
	}
	// SDUI 2.0 for 原语模板节点与空态占位节点递归校验
	for _, namedChild := range []struct {
		name string
		node *models.BlockItem
	}{
		{name: "template", node: block.Template},
		{name: "empty_node", node: block.EmptyNode},
	} {
		if namedChild.node == nil {
			continue
		}
		subPath := path + "." + namedChild.name
		if strings.TrimSpace(namedChild.node.ID) != "" {
			if _, exists := idMap[namedChild.node.ID]; exists {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("积木 ID 冲突重复: '%s'（嵌套路径 %s）", namedChild.node.ID, subPath))
			} else {
				idMap[namedChild.node.ID] = len(idMap)
			}
		}
		if strings.TrimSpace(namedChild.node.Type) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.type 必填且不能为空", subPath))
		} else if !IsAllowedBlockType(namedChild.node.Type) && namedChild.node.Fallback == nil {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 使用了未知原语类型 '%s' 且未配置 fallback", subPath, namedChild.node.Type))
		}
		validateNestedBlockContracts(namedChild.node, subPath, idMap, report, depth+1)
	}
	// 一等公民 Children 递归校验
	for idx := range block.Children {
		child := &block.Children[idx]
		childPath := fmt.Sprintf("%s.children[%d](id:%s)", path, idx, child.ID)
		if strings.TrimSpace(child.ID) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.id 必填且不能为空", childPath))
		} else if _, exists := idMap[child.ID]; exists {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("积木 ID 冲突重复: '%s'（嵌套路径 %s）", child.ID, childPath))
		} else {
			idMap[child.ID] = len(idMap)
		}
		if strings.TrimSpace(child.Type) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.type 必填且不能为空", childPath))
		} else if !IsAllowedBlockType(child.Type) && child.Fallback == nil {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 使用了未知原语类型 '%s' 且未配置 fallback", childPath, child.Type))
		}
		validateNestedBlockContracts(child, childPath, idMap, report, depth+1)
	}
	// 一等公民 Slots 递归校验
	for slotName, slotBlocks := range block.Slots {
		for idx := range slotBlocks {
			child := &slotBlocks[idx]
			childPath := fmt.Sprintf("%s.slots.%s[%d](id:%s)", path, slotName, idx, child.ID)
			if strings.TrimSpace(child.ID) == "" {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s.id 必填且不能为空", childPath))
			} else if _, exists := idMap[child.ID]; exists {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("积木 ID 冲突重复: '%s'（嵌套路径 %s）", child.ID, childPath))
			} else {
				idMap[child.ID] = len(idMap)
			}
			if strings.TrimSpace(child.Type) == "" {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s.type 必填且不能为空", childPath))
			} else if !IsAllowedBlockType(child.Type) && child.Fallback == nil {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s 使用了未知原语类型 '%s' 且未配置 fallback", childPath, child.Type))
			}
			validateNestedBlockContracts(child, childPath, idMap, report, depth+1)
		}
	}
}

// validateVisibleWhen 校验任意层级 Block 的受控条件作用域。
func validateVisibleWhen(condition map[string]interface{}, path string, report *ValidationReport) {
	if condition == nil {
		return
	}
	for key, raw := range condition {
		switch child := raw.(type) {
		case map[string]interface{}:
			validateVisibleWhen(child, path+"."+key, report)
		case []interface{}:
			for index, item := range child {
				if nested, ok := item.(map[string]interface{}); ok {
					validateVisibleWhen(nested, fmt.Sprintf("%s.%s[%d]", path, key, index), report)
				}
			}
		}
	}
	value, _ := condition["path"].(string)
	if value == "" {
		return
	}
	trimmed := strings.TrimPrefix(strings.TrimSpace(value), "$")
	root := strings.Split(trimmed, ".")[0]
	allowed := map[string]bool{
		"entity": true, "query": true, "item": true, "index": true,
		"state": true, "data": true, "app": true,
		"result": true, "page": true, "session": true, "tenant": true, "props": true,
		"env": true, "storage": true,
	}
	if !allowed[root] {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s.visible_when.path '%s' 不属于受控作用域", path, value))
	}
}

// twTokenSafePattern 匹配合法的 Mini-Tailwind 原子类名与安全任意值 [...] 令牌。
var twTokenSafePattern = regexp.MustCompile(`^[a-zA-Z0-9_\-\[\]#%.,()/:\+]+$`)

// twExprPlaceholderPattern 匹配合法的 Mustache 表达式 {{...}}，允许在 tw 字符串中动态插值。
var twExprPlaceholderPattern = regexp.MustCompile(`\{\{[^{};<>\\]+\}\}`)

// ValidateTWString 执行 SDUI 2.0 双端同构 Mini-Tailwind 样式字符串安全校验。
// 允许合法 {{...}} 表达式与安全 [...] 任意值，严格拦截 url(、image-set(、expression(、@import、javascript:、\、; 等注入向量。
func ValidateTWString(tw string) error {
	trimmed := strings.TrimSpace(tw)
	if trimmed == "" {
		return nil
	}
	if len(trimmed) > 2048 {
		return fmt.Errorf("样式字符串长度超过上限 2048 字符")
	}
	if strings.ContainsAny(trimmed, ";\\<>\n\r") {
		return fmt.Errorf("包含非法危险字符（禁止 ; \\ < > 或换行符）")
	}
	lower := strings.ToLower(trimmed)
	for _, forbidden := range []string{"url(", "image-set(", "expression(", "@import", "javascript:"} {
		if strings.Contains(lower, forbidden) {
			return fmt.Errorf("包含禁止的危险表达式 '%s'", forbidden)
		}
	}
	// 先将合法的 {{...}} 表达式替换为占位符，若仍残留 { 或 } 则判定为非法
	stripped := twExprPlaceholderPattern.ReplaceAllString(trimmed, "expr")
	if strings.ContainsAny(stripped, "{}") {
		return fmt.Errorf("包含非法花括号（仅允许成对合法的 {{...}} 表达式）")
	}
	for _, token := range strings.Fields(stripped) {
		if !twTokenSafePattern.MatchString(token) {
			return fmt.Errorf("包含非法样式令牌 '%s'", token)
		}
		// 校验方括号 [...] 必须成对闭合且不嵌套
		depth := 0
		for _, ch := range token {
			if ch == '[' {
				depth++
				if depth > 1 {
					return fmt.Errorf("样式令牌 '%s' 包含非法嵌套方括号", token)
				}
			} else if ch == ']' {
				depth--
				if depth < 0 {
					return fmt.Errorf("样式令牌 '%s' 包含未配对的右方括号", token)
				}
			}
		}
		if depth != 0 {
			return fmt.Errorf("样式令牌 '%s' 包含未闭合的左方括号", token)
		}
	}
	return nil
}

// validateConditionRule 递归校验 SDUI 2.0 ConditionRule 中的受控数据作用域。
func validateConditionRule(rule *models.ConditionRule, path string, report *ValidationReport) {
	if rule == nil {
		return
	}
	if strings.TrimSpace(rule.Path) != "" {
		trimmed := strings.TrimPrefix(strings.TrimSpace(rule.Path), "$")
		root := strings.Split(trimmed, ".")[0]
		allowed := map[string]bool{
			"entity": true, "query": true, "item": true, "index": true, "rank": true,
			"state": true, "data": true, "app": true,
			"result": true, "page": true, "session": true, "tenant": true, "props": true,
			"env": true, "storage": true,
		}
		if !allowed[root] {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.path '%s' 不属于受控作用域", path, rule.Path))
		}
	}
	for idx := range rule.And {
		validateConditionRule(&rule.And[idx], fmt.Sprintf("%s.and[%d]", path, idx), report)
	}
	for idx := range rule.Or {
		validateConditionRule(&rule.Or[idx], fmt.Sprintf("%s.or[%d]", path, idx), report)
	}
	if rule.Not != nil {
		validateConditionRule(rule.Not, path+".not", report)
	}
}

// validateNestedActionContracts 校验嵌套动作及其成功/失败链的动作类型和关键参数；带深度熔断与循环引用检测。
func validateNestedActionContracts(action *models.BlockAction, path string, report *ValidationReport, depth int, visited map[*models.BlockAction]bool) {
	if action == nil {
		return
	}
	// 深度熔断：级联链超深直接判非法，杜绝客户端无界递归执行
	if depth > maxActionChainDepth {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s 动作级联链嵌套超过上限 %d", path, maxActionChainDepth))
		return
	}
	// 循环引用检测：同一动作对象重复出现说明链路成环，必须拒绝发布
	if visited[action] {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s 动作级联链存在循环引用", path))
		return
	}
	visited[action] = true
	if strings.TrimSpace(action.Type) == "" {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s.type 必填且不能为空", path))
	} else if !allowedActionTypes[action.Type] {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s.type '%s' 不在动作枚举定义中", path, action.Type))
	}
	if action.Type == "open_channels_activity" {
		feedID, _ := action.Payload["feed_id"].(string)
		finder, _ := action.Payload["finder_user_name"].(string)
		if strings.TrimSpace(feedID) == "" || strings.TrimSpace(finder) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 缺少 feed_id 或 finder_user_name", path))
		}
	}
	if action.Type == "open_mini_program" || action.Type == "open_miniprogram" {
		target, _ := action.Payload["target_app_id"].(string)
		if target == "" {
			target, _ = action.Payload["app_id"].(string)
		}
		if strings.TrimSpace(target) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 缺少 target_app_id 或 app_id", path))
		}
	}
	if action.Type == "open_policy" {
		if customURL, _ := action.Payload["url"].(string); strings.TrimSpace(customURL) != "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 隐私政策动作不得直接配置 payload.url", path))
		}
		if customURL, _ := action.Payload["web_url"].(string); strings.TrimSpace(customURL) != "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 隐私政策动作不得直接配置 payload.web_url", path))
		}
	}
	if action.Type == "open_webview" {
		urlKey, _ := action.Payload["url_key"].(string)
		if strings.TrimSpace(urlKey) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 缺少 payload.url_key", path))
		}
		if customURL, _ := action.Payload["url"].(string); strings.TrimSpace(customURL) != "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 不得直接配置 payload.url", path))
		}
		if customURL, _ := action.Payload["web_url"].(string); strings.TrimSpace(customURL) != "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 不得直接配置 payload.web_url", path))
		}
		if rawQuery, exists := action.Payload["query"]; exists && rawQuery != nil {
			validateWebViewQuery(rawQuery, path, report)
		}
	}
	if action.Type == "copy_text" {
		if !isValidCopyTextPayload(action.Payload) {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s copy_text 动作缺少有效的 text、content 或 path 载荷", path))
		}
	}
	if action.Type == "request_payment" {
		if !isValidRequestPaymentPayload(action.Payload) {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s request_payment 动作缺少有效的商品 sku 标识", path))
		}
	}
	if action.Type == "upload_file" {
		filePath := action.Payload["file_path"]
		if filePath == nil {
			filePath = action.Payload["temp_file_path"]
		}
		uploadURLStr, _ := action.Payload["url"].(string)
		hasValidUploadTarget := isHTTPSActionValue(action.Payload["presigned_url"]) ||
			isBindingActionValue(action.Payload["url"]) ||
			isSafeSameOriginRelativeURL(uploadURLStr)
		if !isNonEmptyActionValue(filePath) || !hasValidUploadTarget {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s upload_file 缺少有效文件路径、HTTPS 预签名地址或合法同源相对 url", path))
		}
	}
	if action.Type == "open_location" || action.Type == "save_image" || action.Type == "open_customer_service" {
		validateNativeActionPayload(action.Type, action.Payload, path, report)
	}
	if action.Type == "delete_media" {
		endpoint, _ := action.Payload["endpoint"].(string)
		if !actionEndpointPattern.MatchString(endpoint) {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s delete_media 缺少合法的受控 endpoint", path))
		}
	}
	if action.Type == "open_map" {
		latitudeOK := isCoordinateActionValue(action.Payload["latitude"], -90, 90)
		longitudeOK := isCoordinateActionValue(action.Payload["longitude"], -180, 180)
		scaleOK := action.Payload["scale"] == nil || isCoordinateActionValue(action.Payload["scale"], 3, 20)
		if !latitudeOK || !longitudeOK || !scaleOK {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s open_map 经纬度或缩放级别无效", path))
		}
	}
	if action.Type == "open_wechat_service" {
		corpID := action.Payload["corp_id"]
		extURL := action.Payload["url"]
		if extInfo, ok := action.Payload["ext_info"].(map[string]interface{}); ok {
			extURL = extInfo["url"]
		}
		if !isNonEmptyActionValue(corpID) || !isHTTPSActionValue(extURL) {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s open_wechat_service 缺少 corp_id 或 HTTPS 客服地址", path))
		}
	}
	if action.Type == "save_qr" {
		imageURL := action.Payload["url"]
		if imageURL == nil {
			imageURL = action.Payload["image_url"]
		}
		if !isHTTPSActionValue(imageURL) {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s save_qr 缺少有效的 HTTPS 图片地址", path))
		}
	}
	if action.Type == "open_internal_chat" {
		if pageID := action.Payload["page_id"]; pageID != nil && !isBindingActionValue(pageID) {
			value, ok := pageID.(string)
			if !ok || !dynamicPageIDPattern.MatchString(value) {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s open_internal_chat 页面标识无效", path))
			}
		}
	}
	if action.Type == "subscribe_message" {
		_, hasTemplate := action.Payload["template_id"]
		_, hasTmplID := action.Payload["tmpl_id"]
		_, hasTemplates := action.Payload["tmpl_ids"]
		_, hasTmplIDsCamel := action.Payload["tmplIds"]
		_, hasTemplateIDs := action.Payload["template_ids"]
		if !hasTemplate && !hasTmplID && !hasTemplates && !hasTmplIDsCamel && !hasTemplateIDs {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 缺少 template_id 或 tmpl_ids", path))
		}
	}
	if action.Type == "request_data" || action.Type == "request" {
		customURL, _ := action.Payload["url"].(string)
		if strings.TrimSpace(customURL) == "" {
			customURL = action.Url
		}
		lowerURL := strings.ToLower(strings.TrimSpace(customURL))
		if strings.HasPrefix(lowerURL, "http://") || strings.HasPrefix(lowerURL, "https://") || strings.HasPrefix(lowerURL, "//") {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s 包含非同源绝对 URL", path))
		}
		validateDataQueryActionPayload(customURL, action.Payload, path, report)
	}
	if action.Type == "download_file" {
		validateDownloadFileActionPayload(action.Payload, path, report)
	}
	if action.Type == "set_state" || action.Type == "toggle_state" {
		if !hasActionTarget(action.Payload, "key", "name", "target") {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s %s 动作缺少 payload.key、payload.name 或 payload.target", path, action.Type))
		}
	}
	if action.Type == "show_error_state" || action.Type == "show_empty_state" || action.Type == "show_loading_state" || action.Type == "reset_block_state" {
		if !hasActionTarget(action.Payload, "target") {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s %s 动作缺少 payload.target", path, action.Type))
		}
	}
	if action.FallbackAction != nil {
		validateNestedActionContracts(action.FallbackAction, path+".fallback_action", report, depth+1, visited)
	}
	for idx := range action.OnSuccess {
		validateNestedActionContracts(&action.OnSuccess[idx], fmt.Sprintf("%s.on_success[%d]", path, idx), report, depth+1, visited)
	}
	for idx := range action.OnError {
		validateNestedActionContracts(&action.OnError[idx], fmt.Sprintf("%s.on_error[%d]", path, idx), report, depth+1, visited)
	}
	for idx := range action.OnAccept {
		validateNestedActionContracts(&action.OnAccept[idx], fmt.Sprintf("%s.on_accept[%d]", path, idx), report, depth+1, visited)
	}
	for idx := range action.OnReject {
		validateNestedActionContracts(&action.OnReject[idx], fmt.Sprintf("%s.on_reject[%d]", path, idx), report, depth+1, visited)
	}
	for idx := range action.OnComplete {
		validateNestedActionContracts(&action.OnComplete[idx], fmt.Sprintf("%s.on_complete[%d]", path, idx), report, depth+1, visited)
	}
	// 兼容校验 payload 中的级联动作链 (支持 []interface{} 与 []map[string]interface{} 双向兼容)
	if action.Payload != nil {
		for _, chainKey := range []string{"on_success", "on_fail", "on_error", "on_accept", "on_reject", "on_complete", "fallback_action"} {
			rawChain, ok := action.Payload[chainKey]
			if !ok {
				continue
			}
			var chainList []interface{}
			switch typed := rawChain.(type) {
			case []interface{}:
				chainList = typed
			case []map[string]interface{}:
				for _, m := range typed {
					chainList = append(chainList, m)
				}
			case map[string]interface{}:
				chainList = append(chainList, typed)
			}
			for idx, item := range chainList {
				if subActBytes, err := json.Marshal(item); err == nil {
					var subAct models.BlockAction
					if json.Unmarshal(subActBytes, &subAct) == nil {
						validateNestedActionContracts(&subAct, fmt.Sprintf("%s.payload.%s[%d]", path, chainKey, idx), report, depth+1, visited)
					}
				}
			}
		}
	}
}

// hasActionTarget 校验动作目标字段为非空字符串，避免客户端静默忽略无效状态动作。
func hasActionTarget(payload map[string]interface{}, keys ...string) bool {
	for _, key := range keys {
		if value, ok := payload[key].(string); ok && strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// collectNestedBlocks 从任意 props 结构递归提取所有带 type 的子 block。
func collectNestedBlocks(value interface{}) []models.BlockItem {
	result := make([]models.BlockItem, 0)
	var walk func(interface{})
	walk = func(current interface{}) {
		switch v := current.(type) {
		case map[string]interface{}:
			if _, ok := v["type"]; ok {
				// props 中的动作对象同样包含 type，但通过 payload/endpoint/url 可识别，不应当按积木校验。
				if _, isAction := v["payload"]; isAction {
					return
				}
				// form.fields 等数据对象也可能带 type；只有同时具备 id 才是 BlockItem。
				if _, hasID := v["id"]; hasID {
					if raw, err := json.Marshal(v); err == nil {
						var child models.BlockItem
						if json.Unmarshal(raw, &child) == nil && child.Type != "" && child.ID != "" {
							result = append(result, child)
							return
						}
					}
				}
			}
			for _, item := range v {
				walk(item)
			}
		case []interface{}:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(value)
	return result
}

// ValidatePageAgainstSchema 委托给 ValidateDynamicPage 执行纯 SDUI 2.0 内存契约校验（不再重复读取磁盘 schema 文件）。
func ValidatePageAgainstSchema(page *models.DynamicPage) ValidationReport {
	return ValidateDynamicPage(page)
}

// ValidateSDUIStyleJSON 在请求入口校验原始样式，阻断已废弃的 1.1 style 对象并校验 2.0 tw 字段。
func ValidateSDUIStyleJSON(raw []byte) error {
	var value interface{}
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	report := ValidationReport{IsValid: true}
	var walk func(interface{}, string, int)
	walk = func(current interface{}, path string, depth int) {
		if depth > maxRawJSONDepth {
			return
		}
		switch node := current.(type) {
		case []interface{}:
			for index, item := range node {
				walk(item, fmt.Sprintf("%s[%d]", path, index), depth+1)
			}
		case map[string]interface{}:
			_, isBlock := node["type"].(string)
			if isBlock && node["id"] != nil {
				if _, hasStyle := node["style"].(map[string]interface{}); hasStyle {
					report.IsValid = false
					report.Errors = append(report.Errors, fmt.Sprintf("%s.style 已在 SDUI 2.0 废弃，请改用 tw/active_tw/conditional_tw", path))
				}
				if tw, ok := node["tw"].(string); ok {
					if err := ValidateTWString(tw); err != nil {
						report.IsValid = false
						report.Errors = append(report.Errors, fmt.Sprintf("%s.tw %v", path, err))
					}
				}
				if activeTW, ok := node["active_tw"].(string); ok {
					if err := ValidateTWString(activeTW); err != nil {
						report.IsValid = false
						report.Errors = append(report.Errors, fmt.Sprintf("%s.active_tw %v", path, err))
					}
				}
			}
			for key, item := range node {
				walk(item, path+"."+key, depth+1)
			}
		}
	}
	walk(value, "page.blocks", 0)
	if !report.IsValid {
		return fmt.Errorf("样式不合规: %s", strings.Join(report.Errors, "; "))
	}
	return nil
}

// isValidCopyTextPayload 检查 copy_text 动作的载荷是否满足合规要求
// 严格对齐架构设计文档 3.1 节与 3.7 节：支持 text(非空字符串或 path 结构)、content(非空字符串或 path 结构)与 path(非空受控路径)
func isValidCopyTextPayload(payload map[string]interface{}) bool {
	if payload == nil {
		return false
	}
	// 1. 检查 text 字段 (直接字符串或受控 path 对象)
	if textVal, ok := payload["text"]; ok && textVal != nil {
		if s, ok := textVal.(string); ok && strings.TrimSpace(s) != "" {
			return true
		}
		if m, ok := textVal.(map[string]interface{}); ok {
			if p, ok := m["path"].(string); ok && strings.TrimSpace(p) != "" {
				return true
			}
		}
	}
	// 2. 检查 content 别名字段 (直接字符串或受控 path 对象)
	if contentVal, ok := payload["content"]; ok && contentVal != nil {
		if s, ok := contentVal.(string); ok && strings.TrimSpace(s) != "" {
			return true
		}
		if m, ok := contentVal.(map[string]interface{}); ok {
			if p, ok := m["path"].(string); ok && strings.TrimSpace(p) != "" {
				return true
			}
		}
	}
	// 3. 检查直接挂载于 payload 的受控 path 字段 (如 $result.code / $result.copy_text)
	if pathVal, ok := payload["path"]; ok && pathVal != nil {
		if s, ok := pathVal.(string); ok && strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

// isValidRequestPaymentPayload 检查 request_payment 动作的载荷是否满足合规要求
// 严格对齐架构设计文档 3.1 节：必须显式提交商品 sku 或 product_sku，金额始终由服务端查询保障安全
func isValidRequestPaymentPayload(payload map[string]interface{}) bool {
	if payload == nil {
		return false
	}
	if sku, ok := payload["sku"].(string); ok && strings.TrimSpace(sku) != "" {
		return true
	}
	if psku, ok := payload["product_sku"].(string); ok && strings.TrimSpace(psku) != "" {
		return true
	}
	// 兼容受控路径绑定的情况 (如 { "sku": { "path": "$item.sku" } })
	if m, ok := payload["sku"].(map[string]interface{}); ok {
		if p, ok := m["path"].(string); ok && strings.TrimSpace(p) != "" {
			return true
		}
	}
	// 购物车支付：items 可直接为数组，也可绑定到运行时数组 (如 $props.items)。
	if m, ok := payload["items"].(map[string]interface{}); ok && isBindingActionValue(m) {
		return true
	}
	items, ok := payload["items"].([]interface{})
	if !ok || len(items) == 0 || len(items) > 20 {
		return false
	}
	for _, raw := range items {
		item, ok := raw.(map[string]interface{})
		if !ok {
			return false
		}
		if !isNonEmptyActionValue(item["sku"]) && !isBindingActionValue(item["sku"]) {
			return false
		}
		if !isCartQuantityActionValue(item["quantity"]) {
			return false
		}
	}
	return true
}

// isCartQuantityActionValue 判断购物车数量是否为 1-99 的整数或受控绑定。
func isCartQuantityActionValue(value interface{}) bool {
	if isBindingActionValue(value) {
		return true
	}
	switch quantity := value.(type) {
	case float64:
		return quantity == math.Trunc(quantity) && quantity >= 1 && quantity <= 99
	case int:
		return quantity >= 1 && quantity <= 99
	case int64:
		return quantity >= 1 && quantity <= 99
	}
	return false
}

// isBindingActionValue 判断动作参数是否为运行时受控绑定。
func isBindingActionValue(value interface{}) bool {
	if text, ok := value.(string); ok {
		text = strings.TrimSpace(text)
		return strings.HasPrefix(text, "$") || (strings.HasPrefix(text, "{{") && strings.HasSuffix(text, "}}"))
	}
	if binding, ok := value.(map[string]interface{}); ok {
		path, _ := binding["path"].(string)
		return strings.TrimSpace(path) != ""
	}
	return false
}

// isNonEmptyActionValue 校验非空静态值或受控绑定。
func isNonEmptyActionValue(value interface{}) bool {
	if isBindingActionValue(value) {
		return true
	}
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) != ""
}

// validateNativeActionPayload 统一校验 open_location / save_image / open_customer_service 原生动作载荷（覆盖顶层与嵌套块）。
func validateNativeActionPayload(actionType string, payload map[string]interface{}, pathPrefix string, report *ValidationReport) {
	if report == nil {
		return
	}
	if payload == nil {
		payload = map[string]interface{}{}
	}
	switch actionType {
	case "open_location":
		if _, hasLat := payload["latitude"]; !hasLat {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s open_location 缺少 payload.latitude", pathPrefix))
		}
		if _, hasLng := payload["longitude"]; !hasLng {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s open_location 缺少 payload.longitude", pathPrefix))
		}
	case "save_image":
		imgURL, _ := payload["url"].(string)
		if strings.TrimSpace(imgURL) == "" {
			imgURL, _ = payload["image_url"].(string)
		}
		if strings.TrimSpace(imgURL) == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s save_image 缺少 payload.url 或 payload.image_url", pathPrefix))
		}
	case "open_customer_service":
		if csURL, _ := payload["url"].(string); strings.TrimSpace(csURL) != "" && !strings.HasPrefix(strings.TrimSpace(csURL), "https://") {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s open_customer_service 的 payload.url 必须为 https://", pathPrefix))
		}
	}
}

// isSafeSameOriginRelativeURL 判断路径是否为合法同源相对 URL（以 / 开头、非 //、无路径穿越且未命中禁用管理前缀）。
func isSafeSameOriginRelativeURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return false
	}
	if strings.Contains(trimmed, "..") || strings.ContainsAny(trimmed, "\\\r\n") {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, denied := range releaseDeniedRelativePrefixes {
		if strings.HasPrefix(lower, denied) {
			return false
		}
	}
	return true
}

// isHTTPSActionValue 校验静态 HTTPS URL 或受控绑定。
func isHTTPSActionValue(value interface{}) bool {
	if isBindingActionValue(value) {
		return true
	}
	text, ok := value.(string)
	if !ok {
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(text))
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

// isCoordinateActionValue 校验坐标、缩放值或运行时受控绑定。
func isCoordinateActionValue(value interface{}, min, max float64) bool {
	if isBindingActionValue(value) {
		return true
	}
	number, ok := toFloatStrict(value)
	return ok && !math.IsNaN(number) && !math.IsInf(number, 0) && number >= min && number <= max
}

// validateEmbeddedActions 递归审计 Props 中嵌入的所有动作对象（含 *_action / on_success / on_fail 等）；带递归深度熔断。
func validateEmbeddedActions(value interface{}, path string, report *ValidationReport, depth int) {
	if value == nil {
		return
	}
	// 深度熔断：超深嵌入属性结构停止递归
	if depth > maxRawJSONDepth {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s 嵌入属性嵌套深度超过上限 %d", path, maxRawJSONDepth))
		return
	}
	switch v := value.(type) {
	case map[string]interface{}:
		for k, sub := range v {
			if sub == nil {
				continue
			}
			if embeddedActionPropKeys[k] || strings.HasSuffix(k, "_action") {
				switch typed := sub.(type) {
				case map[string]interface{}:
					if raw, err := json.Marshal(typed); err == nil {
						var act models.BlockAction
						if json.Unmarshal(raw, &act) == nil && act.Type != "" {
							validateNestedActionContracts(&act, fmt.Sprintf("%s.%s", path, k), report, 0, map[*models.BlockAction]bool{})
						}
					}
				case []interface{}:
					for idx, item := range typed {
						if actMap, ok := item.(map[string]interface{}); ok {
							if raw, err := json.Marshal(actMap); err == nil {
								var act models.BlockAction
								if json.Unmarshal(raw, &act) == nil && act.Type != "" {
									validateNestedActionContracts(&act, fmt.Sprintf("%s.%s[%d]", path, k, idx), report, 0, map[*models.BlockAction]bool{})
								}
							}
						}
					}
				}
				continue
			}
			validateEmbeddedActions(sub, fmt.Sprintf("%s.%s", path, k), report, depth+1)
		}
	case []interface{}:
		for idx, sub := range v {
			validateEmbeddedActions(sub, fmt.Sprintf("%s[%d]", path, idx), report, depth+1)
		}
	}
}

// validatePageDataSources 校验页面声明的 data_sources（key 唯一、path 安全、method 仅限 GET/POST）。
func validatePageDataSources(raw string, report *ValidationReport) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return
	}
	var dataSources []models.PageDataSource
	if err := json.Unmarshal([]byte(trimmed), &dataSources); err != nil {
		report.IsValid = false
		report.Errors = append(report.Errors, "data_sources JSON 解析失败: "+err.Error())
		return
	}
	seenKeys := make(map[string]int, len(dataSources))
	for idx, ds := range dataSources {
		dsPath := fmt.Sprintf("data_sources[%d]", idx)
		key := strings.TrimSpace(ds.Key)
		if key == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.key 不能为空", dsPath))
		} else if prevIdx, exists := seenKeys[key]; exists {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("data_sources key 重复: '%s'（索引 %d 与 %d）", key, prevIdx, idx))
		} else {
			seenKeys[key] = idx
		}

		p := strings.TrimSpace(ds.Path)
		lowerP := strings.ToLower(p)
		if p == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.path 不能为空", dsPath))
		} else if strings.HasPrefix(lowerP, "http://") || strings.HasPrefix(lowerP, "https://") || strings.HasPrefix(p, "//") {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.path 不允许绝对 URL: %q", dsPath, p))
		} else if strings.Contains(p, "..") {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.path 禁止包含路径穿越 '..': %q", dsPath, p))
		}

		method := strings.ToUpper(strings.TrimSpace(ds.Method))
		if method != "" && method != "GET" && method != "POST" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.method 仅允许 GET 或 POST，当前为 %q", dsPath, ds.Method))
		}
	}
}

// webViewDeniedQueryKeys 禁止在 open_webview.payload.query 中透传的敏感键名（小写匹配）。
var webViewDeniedQueryKeys = map[string]bool{
	"token": true, "access_token": true, "refresh_token": true, "id_token": true,
	"secret": true, "app_secret": true, "api_key": true, "apikey": true,
	"authorization": true, "auth": true, "cookie": true, "password": true, "passwd": true, "session": true,
}

// validateWebViewQuery 校验 open_webview 可选 query 对象：仅允许非敏感浅层键值。
func validateWebViewQuery(rawQuery interface{}, pathPrefix string, report *ValidationReport) {
	queryMap, ok := rawQuery.(map[string]interface{})
	if !ok {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s WebView 动作 payload.query 必须为浅层键值对象", pathPrefix))
		return
	}
	for k, v := range queryMap {
		lowerKey := strings.ToLower(strings.TrimSpace(k))
		if lowerKey == "" {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s WebView 动作 payload.query 包含空键名", pathPrefix))
			continue
		}
		if webViewDeniedQueryKeys[lowerKey] || strings.Contains(lowerKey, "token") || strings.Contains(lowerKey, "secret") || strings.Contains(lowerKey, "password") {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s WebView 动作 payload.query 禁止传递敏感参数 %q", pathPrefix, k))
			continue
		}
		switch v.(type) {
		case string, float64, int, int64, bool, nil:
			// 允许浅层标量值
		default:
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s WebView 动作 payload.query.%s 仅允许浅层标量值，禁止嵌套对象或数组", pathPrefix, k))
		}
	}
}

// validateDataQueryActionPayload 校验 request_data(url="/api/v1/data/query") 的上游路由入参。
func validateDataQueryActionPayload(customURL string, payload map[string]interface{}, pathPrefix string, report *ValidationReport) {
	if strings.TrimSpace(customURL) != "/api/v1/data/query" {
		return
	}
	var body map[string]interface{}
	if payload != nil {
		if b, ok := payload["body"].(map[string]interface{}); ok {
			body = b
		} else if d, ok := payload["data"].(map[string]interface{}); ok {
			body = d
		}
	}
	if body == nil {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s request_data(/api/v1/data/query) 缺少有效的 payload.body 对象", pathPrefix))
		return
	}
	upstream, _ := body["upstream"].(string)
	if strings.TrimSpace(upstream) == "" {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s request_data(/api/v1/data/query) 缺少必填参数 body.upstream", pathPrefix))
	}
	reqPath, _ := body["path"].(string)
	trimmedPath := strings.TrimSpace(reqPath)
	if trimmedPath == "" || !strings.HasPrefix(trimmedPath, "/") || strings.HasPrefix(trimmedPath, "//") {
		report.IsValid = false
		report.Errors = append(report.Errors, fmt.Sprintf("%s request_data(/api/v1/data/query) 的 body.path 必须为以单斜杠 / 开头的相对路径", pathPrefix))
	}
}

// validateDownloadFileActionPayload 校验 download_file 动作的 payload.url，仅放行受控下载代理与受控 HTTPS 地址。
func validateDownloadFileActionPayload(payload map[string]interface{}, pathPrefix string, report *ValidationReport) {
	rawURL := ""
	if payload != nil {
		rawURL, _ = payload["url"].(string)
	}
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("%s download_file 动作未配置 payload.url", pathPrefix))
		return
	}
	// 允许运行时模板绑定表达式
	if isBindingActionValue(trimmed) {
		return
	}
	// 放行受控下载代理路径 /api/v1/data/download（可带查询参数）
	if trimmed == "/api/v1/data/download" || strings.HasPrefix(trimmed, "/api/v1/data/download?") {
		return
	}
	// 放行受控 HTTPS 地址
	if isHTTPSActionValue(trimmed) {
		return
	}
	report.IsValid = false
	report.Errors = append(report.Errors, fmt.Sprintf("%s download_file 动作 payload.url '%s' 必须为 /api/v1/data/download 或受控 https:// 地址", pathPrefix, trimmed))
}

// validateForBlockProps 校验 for / for_virtual 原语的虚拟滚动与条数上限配置，防止负数、非法行高或越界 max_items。
func validateForBlockProps(blockType string, props map[string]interface{}, pathPrefix string, report *ValidationReport) {
	// for_virtual 类型天然即虚拟滚动语义，无需再依赖 props.virtual 开关
	isVirtual := blockType == "for_virtual"
	if !isVirtual {
		isVirtual, _ = props["virtual"].(bool)
	}
	if rawMax, exists := props["max_items"]; exists && rawMax != nil {
		limit := maxNonVirtualForItemsPerBlock
		if isVirtual {
			limit = maxVirtualForItemsPerBlock
		}
		val, ok := gttToInt(rawMax)
		if !ok || val <= 0 || val > limit {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.max_items 必须为 1~%d 的正整数", pathPrefix, limit))
		}
	}
	if !isVirtual {
		return
	}
	if rawH, exists := props["item_height"]; exists && rawH != nil {
		switch v := rawH.(type) {
		case float64:
			if v <= 0 {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s.item_height 必须大于 0", pathPrefix))
			}
		case int:
			if v <= 0 {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s.item_height 必须大于 0", pathPrefix))
			}
		case string:
			if strings.TrimSpace(v) == "" {
				report.IsValid = false
				report.Errors = append(report.Errors, fmt.Sprintf("%s.item_height 不能为空字符串", pathPrefix))
			}
		default:
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.item_height 必须为正数或长度字符串（如 148 / 148rpx / 74px）", pathPrefix))
		}
	}
	if rawOverscan, exists := props["overscan"]; exists && rawOverscan != nil {
		val, ok := gttToInt(rawOverscan)
		if !ok || val < 0 || val > 30 {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.overscan 必须为 0~30 的整数", pathPrefix))
		}
	}
	if rawThreshold, exists := props["load_more_threshold"]; exists && rawThreshold != nil {
		val, ok := gttToInt(rawThreshold)
		if !ok || val <= 0 || val > 50 {
			report.IsValid = false
			report.Errors = append(report.Errors, fmt.Sprintf("%s.load_more_threshold 必须为 1~50 的正整数", pathPrefix))
		}
	}
}
