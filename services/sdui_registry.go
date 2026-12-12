// Package services sdui_registry.go
package services

import (
	"sort"
	"strings"
)

// BlockRegistryMeta 描述单个 SDUI 2.0 原语的注册元数据。
type BlockRegistryMeta struct {
	// 原语类型唯一标识。
	Type string `json:"type"`
	// 原语分类（layout/content/interactive/data/media）。
	Category string `json:"category"`
	// 依赖的租户能力键（为空表示不依赖特定能力）。
	Capability string `json:"capability,omitempty"`
}

// ActionRegistryMeta 描述单个 SDUI 2.0 动作的注册元数据。
type ActionRegistryMeta struct {
	// 动作类型唯一标识。
	Type string `json:"type"`
	// 依赖的租户能力键（为空表示不依赖特定能力）。
	Capability string `json:"capability,omitempty"`
}

// RegistrySnapshot 供管理后台与 MCP 导出的 SDUI 2.0 协议单一事实源快照。
type RegistrySnapshot struct {
	// 协议版本（锁死 "2.0"）。
	ProtocolVersion string `json:"protocol_version"`
	// 已注册的原语类型列表（按字典序排列）。
	Blocks []string `json:"blocks"`
	// 原语元数据明细。
	BlockMetas []BlockRegistryMeta `json:"block_metas"`
	// 已注册的动作类型列表（按字典序排列）。
	Actions []string `json:"actions"`
	// 动作元数据明细。
	ActionMetas []ActionRegistryMeta `json:"action_metas"`
	// 已注册的公共能力定义列表。
	Capabilities []CapabilityDefinition `json:"capabilities"`
}

// registryBlocks 为全系统唯一合法的 SDUI 2.0 27 个纯原语白名单（SSOT）。
// 原语只做「无样式原子能力」，业务外观一律由 tw / active_tw / conditional_tw 下发，
// 因此新增原语不需要小程序重新提审，服务端发布即可生效。
var registryBlocks = []BlockRegistryMeta{
	// 布局原语
	{Type: "view", Category: "layout"},
	{Type: "scroll", Category: "layout"},
	{Type: "swiper", Category: "layout"},
	{Type: "for", Category: "layout"},
	// for_virtual 为 for 的虚拟滚动增强变体：仅新壳申报该能力，旧壳经服务端能力协商降级为 fallback 分页版
	{Type: "for_virtual", Category: "layout"},
	// masonry 为不等高多列瀑布流：客户端按协议给出的估算高度贪心装列，渲染期零测量
	{Type: "masonry", Category: "layout"},
	// sticky_group 为分组吸顶容器：组头 position:sticky，支持整页滚动与容器内滚动两种模式
	{Type: "sticky_group", Category: "layout"},
	// field 为表单字段包装器：负责标签、必填标记与错误文案，控件本身仍由 children 组合
	{Type: "field", Category: "layout"},
	// 内容原语
	{Type: "text", Category: "content"},
	{Type: "image", Category: "content"},
	{Type: "icon", Category: "content"},
	{Type: "webview", Category: "content", Capability: "webview"},
	// markdown 为富文本混排：把 Markdown 编译为 RichText 节点树，支持标题/列表/引用/代码块/强调/链接/图片
	{Type: "markdown", Category: "content"},
	// progress 为原生进度条：百分比、配色与圆角全部由协议控制
	{Type: "progress", Category: "content"},
	// 交互与表单原语
	{Type: "button", Category: "interactive"},
	{Type: "input", Category: "interactive"},
	{Type: "textarea", Category: "interactive"},
	{Type: "picker", Category: "interactive"},
	{Type: "switch", Category: "interactive"},
	{Type: "slider", Category: "interactive"},
	{Type: "modal", Category: "interactive"},
	// form 为表单容器：读取 $state 模型执行校验，写回错误字典并派发提交/失败链式动作
	{Type: "form", Category: "interactive"},
	// date_range 为日期区间选择：起止互斥限位并原子写回 $state，杜绝非法区间
	{Type: "date_range", Category: "interactive"},
	// sortable 为长按拖拽排序：位移换算目标下标，结果交回 reorder_list 动作，保持单一数据源
	{Type: "sortable", Category: "interactive"},
	// 媒体与数据可视化原语
	{Type: "video", Category: "media"},
	{Type: "canvas_stage", Category: "media"},
	{Type: "chart", Category: "data", Capability: "charts"},
}

// registryActions 为全系统唯一合法的 SDUI 2.0 动作类型白名单（SSOT）。
var registryActions = []ActionRegistryMeta{
	// 路由与导航
	{Type: "navigate"},
	{Type: "redirect"},
	{Type: "relaunch"},
	{Type: "back"},
	{Type: "page_scroll_to"},
	{Type: "set_navigation_bar"},
	// 状态与列表操作
	{Type: "set_state"},
	{Type: "toggle_state"},
	{Type: "reset_state"},
	{Type: "set_app_state"},
	{Type: "batch_state"},
	{Type: "append_list"},
	{Type: "prepend_list"},
	{Type: "update_list_item"},
	{Type: "remove_list_item"},
	// reorder_list 按 from/to 下标重排列表状态，供拖拽排序与手写排序共用
	{Type: "reorder_list"},
	// form_submit 校验表单模型并按结果派发 on_valid / on_invalid 链式动作
	{Type: "form_submit"},
	// 本地存储
	{Type: "storage_set"},
	{Type: "storage_get"},
	{Type: "storage_remove"},
	// 网络与认证
	{Type: "request"},
	{Type: "refresh"},
	{Type: "wechat_login"},
	{Type: "bind_phone", Capability: "bind_phone"},
	{Type: "download_file"},
	// 交互反馈
	{Type: "toast"},
	{Type: "confirm"},
	{Type: "action_sheet"},
	{Type: "show_loading"},
	{Type: "hide_loading"},
	{Type: "delay"},
	{Type: "vibrate"},
	// 音频控制
	{Type: "audio_play", Capability: "audio"},
	{Type: "audio_pause", Capability: "audio"},
	{Type: "audio_toggle", Capability: "audio"},
	{Type: "audio_next", Capability: "audio"},
	{Type: "audio_prev", Capability: "audio"},
	{Type: "audio_resume", Capability: "audio"},
	{Type: "audio_stop", Capability: "audio"},
	{Type: "audio_seek", Capability: "audio"},
	{Type: "audio_queue", Capability: "audio"},
	// 微信原生与能力扩展
	{Type: "copy_text", Capability: "clipboard"},
	{Type: "preview_image"},
	{Type: "share"},
	{Type: "scan_code"},
	{Type: "make_phone_call"},
	{Type: "open_setting"},
	{Type: "open_mini_program"},
	{Type: "open_miniprogram"},
	{Type: "open_webview", Capability: "webview"},
	{Type: "open_channels_activity", Capability: "video"},
	{Type: "request_payment", Capability: "payment"},
	{Type: "subscribe_message", Capability: "subscribe_message"},
	{Type: "choose_media", Capability: "media_upload"},
	{Type: "upload_file", Capability: "media_upload"},
	{Type: "delete_media", Capability: "media_upload"},
	{Type: "save_image", Capability: "media_upload"},
	{Type: "request_location", Capability: "location"},
	{Type: "choose_location", Capability: "location"},
	{Type: "open_map", Capability: "location"},
	{Type: "open_location", Capability: "location"},
	{Type: "open_customer_service", Capability: "wechat_customer_service"},
}

// registryCapabilities 为全系统公共能力定义表（SSOT）。
var registryCapabilities = []CapabilityDefinition{
	{Key: "video", Version: "2.0", Blocks: []string{}, Actions: []string{"open_channels_activity"}, Native: []string{"wx.video", "wx.channels"}, ImplementationStatus: "ready"},
	{Key: "clipboard", Version: "2.0", Blocks: []string{}, Actions: []string{"copy_text"}, Native: []string{"wx.setClipboardData"}, ImplementationStatus: "ready"},
	{Key: "payment", Version: "2.0", Blocks: []string{}, Actions: []string{"request_payment"}, Native: []string{"wx.requestPayment", "payment.sandbox"}, ImplementationStatus: "ready"},
	{Key: "media_upload", Version: "2.0", Blocks: []string{}, Actions: []string{"choose_media", "upload_file", "delete_media", "save_image"}, Native: []string{"wx.chooseMedia", "cos.presigned_upload"}, ImplementationStatus: "ready"},
	{Key: "location", Version: "2.0", Blocks: []string{}, Actions: []string{"request_location", "choose_location", "open_map", "open_location"}, Native: []string{"wx.getLocation", "wx.chooseLocation", "tencent.map"}, ImplementationStatus: "ready"},
	{Key: "wechat_customer_service", Version: "2.0", Blocks: []string{}, Actions: []string{"open_customer_service"}, Native: []string{"wx.openCustomerServiceChat", "wx.open-type.contact"}, ImplementationStatus: "ready"},
	{Key: "webview", Version: "2.0", Blocks: []string{"webview"}, Actions: []string{"open_webview"}, Native: []string{"wx.web_view"}, ImplementationStatus: "ready"},
	{Key: "subscribe_message", Version: "2.0", Blocks: []string{}, Actions: []string{"subscribe_message"}, Native: []string{"wx.requestSubscribeMessage"}, ImplementationStatus: "ready"},
	{Key: "upstream", Version: "2.0", Blocks: []string{}, Actions: []string{"request"}, Native: []string{"bff.upstream_proxy"}, ImplementationStatus: "ready"},
	{Key: "charts", Version: "2.0", Blocks: []string{"chart"}, Actions: []string{}, Native: []string{"sdui.canvas_chart"}, ImplementationStatus: "ready"},
	{Key: "audio", Version: "2.0", Blocks: []string{}, Actions: []string{"audio_play", "audio_pause", "audio_toggle", "audio_next", "audio_prev", "audio_resume", "audio_stop", "audio_seek", "audio_queue"}, Native: []string{"wx.getBackgroundAudioManager"}, ImplementationStatus: "ready"},
	{Key: "bind_phone", Version: "2.0", Blocks: []string{}, Actions: []string{"bind_phone"}, Native: []string{"wx.getPhoneNumber"}, ImplementationStatus: "ready"},
}

var (
	registryBlockMap  map[string]BlockRegistryMeta
	registryActionMap map[string]ActionRegistryMeta
)

func init() {
	registryBlockMap = make(map[string]BlockRegistryMeta, len(registryBlocks))
	for _, meta := range registryBlocks {
		registryBlockMap[meta.Type] = meta
	}
	registryActionMap = make(map[string]ActionRegistryMeta, len(registryActions))
	for _, meta := range registryActions {
		registryActionMap[meta.Type] = meta
	}
}

// IsSupportedSDUIVersion 判断客户端申报的 X-SDUI-Version 是否受服务端支持（仅放行空值与 "2.0"）。
func IsSupportedSDUIVersion(v string) bool {
	switch strings.TrimSpace(v) {
	case "", "2.0":
		return true
	default:
		return false
	}
}

// IsAllowedBlockType 判断指定原语类型是否在 SSOT 注册表白名单内。
func IsAllowedBlockType(blockType string) bool {
	_, ok := registryBlockMap[blockType]
	return ok
}

// IsAllowedActionType 判断指定动作类型是否在 SSOT 注册表白名单内。
func IsAllowedActionType(actionType string) bool {
	_, ok := registryActionMap[actionType]
	return ok
}

// BlockCapabilityKey 返回指定原语类型依赖的租户能力键，无依赖返回空字符串。
func BlockCapabilityKey(blockType string) string {
	return registryBlockMap[blockType].Capability
}

// ActionCapabilityKey 返回指定动作类型依赖的租户能力键，无依赖返回空字符串。
func ActionCapabilityKey(actionType string) string {
	return registryActionMap[actionType].Capability
}

// ExportRegistrySnapshot 导出完整的 SDUI 2.0 注册表只读快照，供管理后台 /api/v1/admin/registry 与 MCP 消费。
func ExportRegistrySnapshot() RegistrySnapshot {
	blocks := make([]string, 0, len(registryBlocks))
	blockMetas := make([]BlockRegistryMeta, len(registryBlocks))
	copy(blockMetas, registryBlocks)
	for _, meta := range registryBlocks {
		blocks = append(blocks, meta.Type)
	}
	sort.Strings(blocks)

	actions := make([]string, 0, len(registryActions))
	actionMetas := make([]ActionRegistryMeta, len(registryActions))
	copy(actionMetas, registryActions)
	for _, meta := range registryActions {
		actions = append(actions, meta.Type)
	}
	sort.Strings(actions)

	caps := make([]CapabilityDefinition, len(registryCapabilities))
	copy(caps, registryCapabilities)

	return RegistrySnapshot{
		ProtocolVersion: "2.0",
		Blocks:          blocks,
		BlockMetas:      blockMetas,
		Actions:         actions,
		ActionMetas:     actionMetas,
		Capabilities:    caps,
	}
}
