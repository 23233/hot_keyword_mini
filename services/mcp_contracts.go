// Package services mcp_contracts.go
package services

// mcpBlockContracts 返回 AI 编排纯 SDUI 2.0 页面时可直接消费的 27 个原子原语契约。
func mcpBlockContracts() map[string]interface{} {
	contracts := map[string]interface{}{}
	add := func(name, purpose string, props []string, example map[string]interface{}) {
		contracts[name] = map[string]interface{}{
			"purpose": purpose,
			"props":   props,
			"example": example,
		}
	}

	// 基础布局与展示原语
	add("view", "SDUI 2.0 万能无样式容器原语；通过 tw/active_tw/conditional_tw 声明布局与视觉样式", []string{"children: BlockItem[]", "tw", "active_tw", "conditional_tw"}, map[string]interface{}{"tw": "flex flex-col gap-[16rpx] p-[24rpx]", "children": []interface{}{}})
	add("text", "SDUI 2.0 文本原语；支持模板绑定、Safe Pipes 管道格式化与多行截断", []string{"content|text", "selectable?", "number_of_lines?"}, map[string]interface{}{"content": "{{$data.title | default:暂无标题}}"})
	add("image", "SDUI 2.0 图片原语；使用 src 字段，支持裁剪模式、懒加载与点击预览", []string{"src", "mode?", "lazy_load?", "preview?", "fallback_url?"}, map[string]interface{}{"src": "https://cdn.example.com/cover.jpg", "mode": "aspectFill", "lazy_load": true})
	add("button", "SDUI 2.0 微信原生按钮原语；支持 label 与 open_type（share/contact/getPhoneNumber）开放能力", []string{"label|text", "open_type?", "disabled?", "loading?"}, map[string]interface{}{"label": "立即提交"})
	add("icon", "SDUI 2.0 内置 40+ 矢量/几何图标原语；尺寸与颜色由 tw 控制", []string{"name", "size?", "color?"}, map[string]interface{}{"name": "chevron-right"})
	add("scroll", "SDUI 2.0 横向或纵向原生滚动容器原语", []string{"direction: x|y", "children: BlockItem[]", "scroll_with_animation?", "enable_flex?"}, map[string]interface{}{"direction": "y", "children": []interface{}{}})
	add("swiper", "SDUI 2.0 微信原生轮播容器原语；支持自动播放、循环与指示点", []string{"children: BlockItem[]", "autoplay?", "circular?", "interval?", "indicator_dots?", "vertical?"}, map[string]interface{}{"autoplay": true, "circular": true, "indicator_dots": true})
	add("modal", "SDUI 2.0 居中弹窗或底部抽屉原语（基于 RootPortal）；由 visible_key 控制显隐", []string{"visible_key", "placement?: center|bottom", "mask_closable?", "show_close?", "children: BlockItem[]"}, map[string]interface{}{"visible_key": "show_modal", "placement": "center"})
	add("for", "SDUI 2.0 声明式循环渲染原语；结合 template 与 empty_node 展开列表并注入 $item/$index", []string{"items", "item_key?", "template: BlockItem", "empty_node?: BlockItem"}, map[string]interface{}{"items": "{{$data.list}}"})
	add("for_virtual", "SDUI 2.0 虚拟滚动循环渲染原语；固定行高按需切片 + 触底自动加载，仅在客户端申报 for_virtual 能力时下发，未申报由 fallback 优雅降级", []string{"items", "template: BlockItem", "item_height?", "overscan?", "max_items?", "has_more?", "load_more_threshold?", "load_more_action?", "show_footer?", "loading_text?", "end_text?", "empty_node?: BlockItem", "fallback?: BlockItem"}, map[string]interface{}{"items": "{{$data.list.items}}", "item_height": "128rpx", "has_more": "{{$data.list.has_more}}", "max_items": 5000})

	// 表单与交互控件原语
	add("input", "SDUI 2.0 微信原生单行输入框原语；绑定 state_key 实时同步输入值", []string{"state_key", "placeholder?", "input_type?", "maxlength?", "confirm_type?", "confirm_action?"}, map[string]interface{}{"state_key": "keyword", "placeholder": "请输入关键词", "input_type": "text"})
	add("textarea", "SDUI 2.0 微信原生多行文本域原语；绑定 state_key 实时同步输入值", []string{"state_key", "placeholder?", "maxlength?", "auto_height?", "show_count?"}, map[string]interface{}{"state_key": "remark", "placeholder": "请输入详细说明", "maxlength": 200})
	add("picker", "SDUI 2.0 微信原生选择器原语；支持 selector/date/region 模式与变更动作", []string{"mode: selector|date|region", "state_key", "range?", "range_key?", "value?", "change_action?", "children?: BlockItem[]"}, map[string]interface{}{"mode": "date", "state_key": "selected_date"})
	add("switch", "SDUI 2.0 微信原生开关原语；绑定 state_key 切换布尔状态", []string{"state_key", "checked?", "color?", "disabled?", "change_action?"}, map[string]interface{}{"state_key": "is_enabled", "checked": true})
	add("slider", "SDUI 2.0 微信原生滑块原语；绑定 state_key 调整数值", []string{"state_key", "min?", "max?", "step?", "value?", "show_value?", "active_color?", "change_action?"}, map[string]interface{}{"state_key": "volume", "min": 0, "max": 100, "value": 50})
	add("webview", "SDUI 2.0 受控嵌入式 WebView 原语；用于承载已登记的 HTTPS H5 入口", []string{"url_key", "src?", "title?"}, map[string]interface{}{"url_key": "music_web_upload"})

	// 媒体、图表与画布原语
	add("video", "SDUI 2.0 微信原生视频播放原语；支持封面、控件、静音与循环播放", []string{"src", "poster?", "controls?", "autoplay?", "loop?", "muted?"}, map[string]interface{}{"src": "https://cdn.example.com/demo.mp4", "controls": true})
	add("chart", "SDUI 2.0 通用 Canvas 数据图表原语；支持折线、柱状、面积、饼图与环形图", []string{"chart_type: line|bar|area|pie|ring", "title?", "x_axis", "series", "height?", "unit?", "palette?"}, map[string]interface{}{"chart_type": "bar", "title": "流量分布", "height": "360rpx"})
	add("canvas_stage", "SDUI 2.0 受控 Canvas 2D 画布原语；用于局部高性能图形与互动渲染", []string{"canvas_id?", "width?", "height?", "scene?"}, map[string]interface{}{"canvas_id": "stage_main", "height": "320rpx"})

	// 富文本、表单、瀑布流、吸顶、日期区间、拖拽排序与进度条原语
	add("markdown", "SDUI 2.0 Markdown 富文本混排原语；把 Markdown 编译为 RichText 节点树，支持标题/列表/引用/代码块/强调/链接/图片", []string{"content|text|source", "allow_images?", "allow_links?", "user_select?", "space?", "mode?"}, map[string]interface{}{"content": "## 本周热榜\n\n1. **歌手 A** — 播放量 1.2 亿\n2. 歌手 B\n\n> 数据更新于 {{$data.updated_at}}", "allow_images": true, "allow_links": true})
	add("form", "SDUI 2.0 表单容器原语；读取 $state 模型执行校验，写回错误字典并派发提交/失败链式动作，字段控件仍由 input/textarea/picker 组合", []string{"state_key?", "rules?", "errors_key?", "valid_key?", "validate_on?: submit|change|blur", "submit_action?", "invalid_action?", "reset_action?", "defaults?", "disabled?", "children: BlockItem[]", "slots.footer?: BlockItem[]"}, map[string]interface{}{"state_key": "form", "rules": []interface{}{map[string]interface{}{"key": "name", "label": "姓名", "required": true, "min_length": 2}, map[string]interface{}{"key": "phone", "label": "手机号", "pattern": "^1[3-9]\\d{9}$"}}, "validate_on": "blur", "submit_action": map[string]interface{}{"type": "form_submit", "payload": map[string]interface{}{"state_key": "form"}}})
	add("field", "SDUI 2.0 表单字段包装器原语；负责标签、必填标记与错误/提示文案，控件本身由 children 组合", []string{"label|title", "required?", "error_key?", "error?", "hint?", "label_tw?", "error_tw?", "hint_tw?", "children: BlockItem[]"}, map[string]interface{}{"label": "手机号", "required": true, "error_key": "phone", "hint": "用于接收服务通知"})
	add("masonry", "SDUI 2.0 不等高多列瀑布流原语；客户端按协议给出的估算高度贪心装列，渲染期零测量", []string{"items", "template: BlockItem", "columns?|column_count?", "gap?", "height_field?", "item_height?", "heights?", "max_items?", "empty_node?: BlockItem", "fallback?: BlockItem"}, map[string]interface{}{"items": "{{$data.feed.items}}", "columns": 2, "gap": "12rpx", "height_field": "cover_height"})
	add("sticky_group", "SDUI 2.0 分组吸顶原语；组头 position:sticky，支持整页滚动与容器内滚动两种模式", []string{"groups", "items_field?", "slots.header?: BlockItem[]", "slots.item?: BlockItem[]|template: BlockItem", "sticky?", "sticky_top?", "scroll?", "height?", "item_gap?", "group_gap?", "empty_node?: BlockItem"}, map[string]interface{}{"groups": "{{$data.rank_groups}}", "sticky": true, "sticky_top": "0", "items_field": "items"})
	add("date_range", "SDUI 2.0 日期区间选择原语；起止互斥限位并原子写回 $state，杜绝非法区间", []string{"start_key?", "end_key?", "min?", "max?", "start_placeholder?", "end_placeholder?", "separator?", "start_template?: BlockItem", "end_template?: BlockItem", "change_action?", "disabled?"}, map[string]interface{}{"start_key": "filters.start_date", "end_key": "filters.end_date", "separator": "至", "change_action": map[string]interface{}{"type": "request", "payload": map[string]interface{}{"endpoint": "query.ranking"}}})
	add("sortable", "SDUI 2.0 长按拖拽排序原语；位移换算目标下标，结果交回 reorder_list 动作，保持单一数据源", []string{"items", "template: BlockItem", "state_key?", "item_height?", "item_gap?", "long_press_ms?", "auto_reorder?", "sort_action?", "disabled?", "max_items?", "empty_node?: BlockItem"}, map[string]interface{}{"items": "{{$state.playlist}}", "state_key": "playlist", "auto_reorder": true, "item_height": "96rpx", "long_press_ms": 300})
	add("progress", "SDUI 2.0 微信原生进度条原语；百分比、配色与圆角全部由协议控制", []string{"percent|value", "show_info?", "stroke_width?", "active_color?", "background_color?", "border_radius?", "font_size?", "active?", "active_mode?", "duration?"}, map[string]interface{}{"percent": 62, "show_info": true, "active_color": "#007aff", "stroke_width": 8})

	return contracts
}

// mcpActionContracts 返回 AI 编排纯 SDUI 2.0 动作时可直接消费的标准载荷契约。
func mcpActionContracts() map[string]interface{} {
	return map[string]interface{}{
		// 路由导航
		"navigate":         map[string]interface{}{"purpose": "跳转到目标 SDUI 页面（支持 route_map 条件分流）", "payload": []string{"page_id", "query?", "route_map?"}},
		"redirect":         map[string]interface{}{"purpose": "重定向替换当前 SDUI 页面", "payload": []string{"page_id", "query?"}},
		"relaunch":         map[string]interface{}{"purpose": "关闭所有页面并重新打开目标 SDUI 页面", "payload": []string{"page_id", "query?"}},
		"back":             map[string]interface{}{"purpose": "返回上一级页面", "payload": []string{"delta?"}},
		"open_webview":     map[string]interface{}{"purpose": "打开当前 AppID 已登记且启用的受控 HTTPS H5 入口", "payload": []string{"url_key", "title?", "query?"}},
		"open_miniprogram": map[string]interface{}{"purpose": "跳转到其他微信小程序", "payload": []string{"app_id|target_app_id", "path?", "extra_data?", "env_version?"}},
		"refresh":          map[string]interface{}{"purpose": "重新加载当前页面及数据源", "payload": []string{}},

		// 状态与列表操作
		"set_state":          map[string]interface{}{"purpose": "写入页面局部状态（$state）", "payload": []string{"key", "value"}},
		"toggle_state":       map[string]interface{}{"purpose": "切换页面局部布尔状态", "payload": []string{"key"}},
		"reset_state":        map[string]interface{}{"purpose": "重置页面局部状态", "payload": []string{"key?"}},
		"batch_state":        map[string]interface{}{"purpose": "批量写入多个页面局部状态键值", "payload": []string{"states|values"}},
		"set_app_state":      map[string]interface{}{"purpose": "写入跨页面共享的应用级全局状态（$app）", "payload": []string{"path|key", "value"}},
		"append_list":        map[string]interface{}{"purpose": "向页面状态数组末尾追加数据项（常用于分页加载）", "payload": []string{"key", "items"}},
		"prepend_list":       map[string]interface{}{"purpose": "向页面状态数组头部插入数据项", "payload": []string{"key", "items|item"}},
		"update_list_item":   map[string]interface{}{"purpose": "按索引或匹配键局部更新页面状态数组中的元素", "payload": []string{"key", "index|match_field?", "match_value?", "patch"}},
		"remove_list_item":   map[string]interface{}{"purpose": "按索引或匹配键从页面状态数组中移除元素", "payload": []string{"key", "index|match_field?", "match_value?"}},
		"reorder_list":       map[string]interface{}{"purpose": "按 from/to 下标重排页面状态数组，供拖拽排序与手写排序共用", "payload": []string{"key", "from", "to"}},
		"form_submit":        map[string]interface{}{"purpose": "校验表单模型并按结果派发 on_valid / on_invalid 链式动作", "payload": []string{"state_key", "rules?", "errors_key?", "valid_key?", "on_valid?", "on_invalid?"}},
		"show_error_state":   map[string]interface{}{"purpose": "将目标原语切换为 error 分支", "payload": []string{"target"}},
		"show_empty_state":   map[string]interface{}{"purpose": "将目标原语切换为 empty 分支", "payload": []string{"target"}},
		"show_loading_state": map[string]interface{}{"purpose": "将目标原语切换为 loading 分支", "payload": []string{"target"}},
		"reset_block_state":  map[string]interface{}{"purpose": "将目标原语恢复 normal 分支", "payload": []string{"target"}},

		// 本地持久化缓存（$storage）
		"storage_set":    map[string]interface{}{"purpose": "写入租户隔离的小程序本地缓存并同步 $storage", "payload": []string{"key", "value"}},
		"storage_get":    map[string]interface{}{"purpose": "读取租户隔离的小程序本地缓存并写入状态", "payload": []string{"key", "save_as?"}},
		"storage_remove": map[string]interface{}{"purpose": "移除租户隔离的小程序本地缓存键并同步 $storage", "payload": []string{"key"}},

		// 网络请求与媒体文件
		"request":       map[string]interface{}{"purpose": "调用已登记端点或同源相对路径接口并按 response.save_as 保存结果", "payload": []string{"endpoint 或同源 url", "method?", "path_params?", "query?", "body?", "idempotency_key?", "timeout_ms?", "response?: {data_path?,save_as?}"}},
		"choose_media":  map[string]interface{}{"purpose": "调用微信媒体选择器", "payload": []string{"count?", "media_type?", "source_type?"}},
		"upload_file":   map[string]interface{}{"purpose": "使用后端返回的 HTTPS 预签名地址或同源接口上传文件", "payload": []string{"file_path|temp_file_path", "presigned_url|url", "upload_headers?", "final_url?"}},
		"download_file": map[string]interface{}{"purpose": "下载受控 HTTPS 文件并打开预览或保存", "payload": []string{"url", "file_name?", "file_type?"}},
		"preview_image": map[string]interface{}{"purpose": "调用微信原生图片预览", "payload": []string{"current|url", "urls?"}},
		"save_image":    map[string]interface{}{"purpose": "保存图片到本地相册", "payload": []string{"url"}},

		// 背景音频控制
		"audio_play":    map[string]interface{}{"purpose": "播放指定音频并更新全局 $app 音频状态", "payload": []string{"src", "title", "subtitle?", "cover_url?", "id?"}},
		"audio_pause":   map[string]interface{}{"purpose": "暂停当前背景音频播放", "payload": []string{}},
		"audio_resume":  map[string]interface{}{"purpose": "恢复当前暂停的背景音频播放", "payload": []string{}},
		"audio_stop":    map[string]interface{}{"purpose": "停止当前背景音频播放并重置进度", "payload": []string{}},
		"audio_toggle":  map[string]interface{}{"purpose": "切换当前背景音频播放/暂停状态", "payload": []string{}},
		"audio_next":    map[string]interface{}{"purpose": "切换到播放队列下一首曲目", "payload": []string{}},
		"audio_prev":    map[string]interface{}{"purpose": "切换到播放队列上一首曲目", "payload": []string{}},
		"audio_seek":    map[string]interface{}{"purpose": "跳转当前背景音频播放进度（秒）", "payload": []string{"seconds|time|position"}},
		"audio_queue":   map[string]interface{}{"purpose": "设置或追加音频播放队列", "payload": []string{"items|track", "play_now?"}},
		"audio_control": map[string]interface{}{"purpose": "通用音频控制指令（pause/resume/stop/seek/speed/next/prev/toggle）", "payload": []string{"command", "seconds|time|position?", "rate?"}},

		// 交互反馈与系统能力
		"toast":              map[string]interface{}{"purpose": "显示轻提示", "payload": []string{"text|message|title", "icon?", "duration?"}},
		"confirm":            map[string]interface{}{"purpose": "弹出原生二次确认框并按结果触发 on_accept/on_reject", "payload": []string{"title?", "content|message", "confirm_text?", "cancel_text?"}},
		"action_sheet":       map[string]interface{}{"purpose": "弹出微信原生底部操作菜单", "payload": []string{"items"}},
		"show_loading":       map[string]interface{}{"purpose": "显示微信原生全局加载提示框（支持引用计数防并发误杀）", "payload": []string{"title|text?", "mask?"}},
		"hide_loading":       map[string]interface{}{"purpose": "隐藏微信原生全局加载提示框", "payload": []string{}},
		"delay":              map[string]interface{}{"purpose": "延迟指定毫秒后继续执行后续动作链", "payload": []string{"ms|duration"}},
		"copy_text":          map[string]interface{}{"purpose": "复制文本到系统剪贴板", "payload": []string{"text|content", "toast?"}},
		"vibrate":            map[string]interface{}{"purpose": "触发设备短震动反馈", "payload": []string{"type?: light|medium|heavy"}},
		"scan_code":          map[string]interface{}{"purpose": "调用微信扫码并将结果写入后续动作上下文", "payload": []string{"only_from_camera?", "scan_type?"}},
		"open_location":      map[string]interface{}{"purpose": "使用微信内置地图查看指定经纬度位置", "payload": []string{"latitude", "longitude", "name?", "address?", "scale?"}},
		"make_phone_call":    map[string]interface{}{"purpose": "调起系统拨号盘拨打指定电话号码", "payload": []string{"phone_number"}},
		"page_scroll_to":     map[string]interface{}{"purpose": "平滑滚动页面到指定像素位置或节点选择器", "payload": []string{"scroll_top?", "selector?", "duration?"}},
		"set_navigation_bar": map[string]interface{}{"purpose": "动态设置当前页面导航栏标题与配色", "payload": []string{"title?", "front_color?", "background_color?"}},
		"open_setting":       map[string]interface{}{"purpose": "打开微信授权设置页（常用于订阅消息被拒后的引导开启）", "payload": []string{"with_subscriptions?"}},
		"open_policy":        map[string]interface{}{"purpose": "打开微信原生隐私协议或已登记 url_key 的受控 WebView", "payload": []string{"url_key?"}},

		// 商业与微信开放能力
		"wechat_login":          map[string]interface{}{"purpose": "触发微信静默登录并刷新会话态", "payload": []string{}},
		"bind_phone":            map[string]interface{}{"purpose": "触发微信手机号快捷绑定流程", "payload": []string{"endpoint?", "on_success?", "on_error?"}},
		"request_payment":       map[string]interface{}{"purpose": "按后端商品 SKU 创建订单并调起微信支付", "payload": []string{"sku|product_sku", "coupon_id?", "idempotency_key?"}},
		"subscribe_message":     map[string]interface{}{"purpose": "请求微信订阅消息授权（保留同步点击手势栈）", "payload": []string{"tmpl_ids|template_ids|template_id|tmpl_id"}},
		"open_customer_service": map[string]interface{}{"purpose": "打开微信原生客服会话", "payload": []string{"corp_id?", "url?"}},
		"share":                 map[string]interface{}{"purpose": "触发微信分享菜单提示", "payload": []string{"title?", "toast?"}},
	}
}
