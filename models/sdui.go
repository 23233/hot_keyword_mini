// Package models sdui.go
package models

import (
	"time"

	"gorm.io/gorm"
)

// ActionConfirm 动作前置二次确认弹窗配置
type ActionConfirm struct {
	// 弹窗标题
	Title string `json:"title,omitempty"`
	// 弹窗提示正文内容
	Message string `json:"message,omitempty"`
	// 弹窗提示正文内容 (兼容 content 别名)
	Content string `json:"content,omitempty"`
	// 确认按钮文本 (默认: 确定)
	ConfirmText string `json:"confirm_text,omitempty"`
	// 取消按钮文本 (默认: 取消)
	CancelText string `json:"cancel_text,omitempty"`
}

// ActionTrack 动作交互数据埋点配置
type ActionTrack struct {
	// 埋点事件名称
	EventName string `json:"event_name,omitempty"`
	// 埋点事件唯一标识
	EventID string `json:"event_id,omitempty"`
	// 附带的业务参数字典
	Params map[string]interface{} `json:"params,omitempty"`
}

// BlockAction 定义原子积木组件被触发时的标准动作行为
type BlockAction struct {
	// 动作类型: copy_text / navigate / redirect / relaunch / back / open_channels_activity / open_mini_program / preview_image / open_webview / request / request_payment / wechat_login / toast / refresh / share / subscribe_message / set_state / toggle_state / reset_state / batch_state / audio_play / audio_pause / audio_toggle / audio_next / audio_prev / audio_resume / audio_stop / audio_seek / audio_queue 等
	Type string `json:"type"`
	// 是否必须登录后方可触发
	RequireAuth bool `json:"require_auth,omitempty"`
	// 动作触发前置条件表达式 (受控操作符: eq, neq, in, exists, and, or 等)
	Condition map[string]interface{} `json:"condition,omitempty"`
	// 交互前置二次确认弹窗配置
	Confirm *ActionConfirm `json:"confirm,omitempty"`
	// 动作执行成功后的链式动作列表
	OnSuccess []BlockAction `json:"on_success,omitempty"`
	// 动作执行失败/异常后的链式动作列表
	OnError []BlockAction `json:"on_error,omitempty"`
	// 订阅消息被用户接受后的链式动作列表
	OnAccept []BlockAction `json:"on_accept,omitempty"`
	// 订阅消息被用户拒绝后的链式动作列表
	OnReject []BlockAction `json:"on_reject,omitempty"`
	// 动作执行完成后的链式动作列表（无论接受/拒绝或成功/失败均触发）
	OnComplete []BlockAction `json:"on_complete,omitempty"`
	// 数据埋点上报配置
	Track *ActionTrack `json:"track,omitempty"`
	// 业务端点名称 (如 game.redeem, query.score，与前端及 Schema 对齐)
	Endpoint string `json:"endpoint,omitempty"`
	// 相对请求地址 (如 /api/v1/action/execute)
	Url string `json:"url,omitempty"`
	// 动作载荷参数字典
	Payload map[string]interface{} `json:"payload,omitempty"`
	// 客户端不支持或执行受限时的降级兜底动作
	FallbackAction *BlockAction `json:"fallback_action,omitempty"`
	// 是否启用严格模式（失败时阻断后续动作链）
	Strict bool `json:"strict,omitempty"`
}

// ConditionRule 定义 SDUI 2.0 受控条件规则表达式，用于 conditional_tw 等动态判断。
type ConditionRule struct {
	// 受控数据路径（如 $state.active_tab / $item.value / $data.total）
	Path string `json:"path,omitempty"`
	// 等于比较值
	Eq interface{} `json:"eq,omitempty"`
	// 不等于比较值
	Neq interface{} `json:"neq,omitempty"`
	// 大于比较值
	Gt interface{} `json:"gt,omitempty"`
	// 大于等于比较值
	Gte interface{} `json:"gte,omitempty"`
	// 小于比较值
	Lt interface{} `json:"lt,omitempty"`
	// 小于等于比较值
	Lte interface{} `json:"lte,omitempty"`
	// 包含于集合列表
	In []interface{} `json:"in,omitempty"`
	// 字段是否存在判断
	Exists *bool `json:"exists,omitempty"`
	// 包含匹配值（字符串子串包含或数组元素包含）
	Contains interface{} `json:"contains,omitempty"`
	// 字符串前缀匹配值
	StartsWith string `json:"starts_with,omitempty"`
	// 字符串后缀匹配值
	EndsWith string `json:"ends_with,omitempty"`
	// 是否为空值判断（nil/空串/空集合）
	Empty *bool `json:"empty,omitempty"`
	// 长度大于阈值（字符串按字符数、集合按元素数）
	LengthGt *int `json:"length_gt,omitempty"`
	// 长度小于等于阈值（字符串按字符数、集合按元素数）
	LengthLte *int `json:"length_lte,omitempty"`
	// 逻辑与子条件列表
	And []ConditionRule `json:"and,omitempty"`
	// 逻辑或子条件列表
	Or []ConditionRule `json:"or,omitempty"`
	// 逻辑非子条件
	Not *ConditionRule `json:"not,omitempty"`
}

// ConditionalTW 定义 SDUI 2.0 条件叠加样式规则，当条件满足时叠加对应 Tailwind 类名。
type ConditionalTW struct {
	// 触发条件规则表达式
	When *ConditionRule `json:"when,omitempty"`
	// 条件满足时叠加的 Mini-Tailwind 样式类名
	TW string `json:"tw,omitempty"`
}

// Bool 返回布尔指针，便于构造需要区分未设置与显式 false 的协议样式。
func Bool(value bool) *bool { return &value }

// BlockItem 定义原子积木组件核心结构
type BlockItem struct {
	// 积木唯一ID (如 block_hero_101)
	ID string `json:"id"`
	// 积木类型 (SDUI 2.0 纯原语: view, text, image, button, input, scroll_view, swiper, modal, icon, for, audio_player, canvas, chart, picker, switch, slider, textarea, progress)
	Type string `json:"type"`
	// 组件属性字典
	Props map[string]interface{} `json:"props,omitempty"`
	// SDUI 2.0 常态 Mini-Tailwind 原子样式类名
	TW string `json:"tw,omitempty"`
	// SDUI 2.0 点击按下态 Mini-Tailwind 原子样式类名
	ActiveTW string `json:"active_tw,omitempty"`
	// SDUI 2.0 条件叠加 Mini-Tailwind 样式规则列表
	ConditionalTW []ConditionalTW `json:"conditional_tw,omitempty"`
	// SDUI 2.0 声明式循环（for 原语）单项模板子树
	Template *BlockItem `json:"template,omitempty"`
	// SDUI 2.0 声明式循环（for 原语）空列表占位节点
	EmptyNode *BlockItem `json:"empty_node,omitempty"`
	// 绑定的单一交互动作 (兼容简易场景)
	Action *BlockAction `json:"action,omitempty"`
	// 绑定的多事件流动作列表 (如 tap: [Action1, Action2])
	Events map[string][]BlockAction `json:"events,omitempty"`
	// 显示条件表达式 (受控操作符: eq, neq, in, exists, gt, gte, lt, lte, and, or, not)
	VisibleWhen map[string]interface{} `json:"visible_when,omitempty"`
	// 块级加载中状态组件或配置
	Loading *BlockItem `json:"loading,omitempty"`
	// 块级空态组件或配置 (覆盖库存不足、无数据等)
	Empty *BlockItem `json:"empty,omitempty"`
	// 块级错误态组件或配置 (覆盖过期、离线、网络异常、能力不足等)
	Error *BlockItem `json:"error,omitempty"`
	// 兜底降级组件
	Fallback *BlockItem `json:"fallback,omitempty"`
	// 嵌套子积木列表（供容器与布局块递归组合使用）
	Children []BlockItem `json:"children,omitempty"`
	// 具名插槽子积木映射（如 header / footer / actions 等插槽）
	Slots map[string][]BlockItem `json:"slots,omitempty"`
}

// PageDataSource 定义页面级声明式数据源配置，供服务端或客户端按触发时机拉取外部/内部数据。
type PageDataSource struct {
	// 数据源唯一键名，供模板表达式引用（如 $ds.feed）
	Key string `json:"key"`
	// 关联的租户上游标识（对应 MiniApp.APIUpstreams 中的键名，留空表示内置服务）
	Upstream string `json:"upstream,omitempty"`
	// 请求路径（相对路径或受控端点路径）
	Path string `json:"path"`
	// HTTP 请求方法（默认 GET）
	Method string `json:"method,omitempty"`
	// 查询参数字典
	Query map[string]interface{} `json:"query,omitempty"`
	// 请求体参数字典
	Body map[string]interface{} `json:"body,omitempty"`
	// 触发时机（如 on_load / on_show / on_pull_down / manual）
	Trigger string `json:"trigger,omitempty"`
	// 数据更新后关联刷新的目标积木 ID 列表
	TargetBlocks []string `json:"target_blocks,omitempty"`
	// 是否为可选数据源（失败时不阻断页面主渲染）
	Optional bool `json:"optional,omitempty"`
	// 前置条件规则：不满足时跳过请求（用于权限/VIP 门控接口，避免无权限用户触发 403）
	When *ConditionRule `json:"when,omitempty"`
	// 是否必须登录后才发起请求
	RequireAuth bool `json:"require_auth,omitempty"`
	// 响应数据提取路径（如 data.items）
	ResponsePath string `json:"response_path,omitempty"`
}

// ResponseInterceptor 定义全局或页面级响应错误码拦截器，命中错误码时执行受控动作。
type ResponseInterceptor struct {
	// 匹配的业务错误码（如 UNAUTHENTICATED / MEMBERSHIP_REQUIRED）
	ErrorCode string `json:"error_code"`
	// 命中错误码后执行的受控客户端动作
	Action BlockAction `json:"action"`
}

// ShareItem 微信分享单一配置 (朋友或朋友圈)
type ShareItem struct {
	// 是否开启该分享渠道
	Enabled bool `json:"enabled"`
	// 分享标题
	Title string `json:"title,omitempty"`
	// 分享目标路径 (仅分享给朋友生效)
	Path string `json:"path,omitempty"`
	// 分享查询参数 (分享到朋友圈时生效)
	Query string `json:"query,omitempty"`
	// 分享卡片海报图
	ImageUrl string `json:"image_url,omitempty"`
}

// ShareAccess 分享落地页的访问策略；分享者打开不受限，接收者按此策略展示提示。
type ShareAccess struct {
	// 访问模式：public、auth、membership、owner。
	Mode string `json:"mode,omitempty"`
	// 拦截提示标题，留空使用默认文案。
	Title string `json:"title,omitempty"`
	// 拦截提示正文。
	Message string `json:"message,omitempty"`
	// 主按钮文案，留空按模式使用默认值。
	ActionText string `json:"action_text,omitempty"`
	// 会员页 page_id，membership 模式使用，默认 membership。
	MembershipPageID string `json:"membership_page_id,omitempty"`
}

// PageShareConfig 页面级微信分享整体配置
type PageShareConfig struct {
	// 默认兜底分享图片
	DefaultImageUrl string `json:"default_image_url,omitempty"`
	// 分享给朋友配置
	Friend *ShareItem `json:"friend,omitempty"`
	// 分享到朋友圈配置
	Timeline *ShareItem `json:"timeline,omitempty"`
	// 分享落地页访问策略
	Access *ShareAccess `json:"access,omitempty"`
}

// PageLayoutInsets 页面内容区四周内边距，单位 rpx；未配置的边使用默认值。
type PageLayoutInsets struct {
	// 顶部内边距
	Top *int `json:"top,omitempty"`
	// 右侧内边距
	Right *int `json:"right,omitempty"`
	// 底部内边距
	Bottom *int `json:"bottom,omitempty"`
	// 左侧内边距
	Left *int `json:"left,omitempty"`
}

// PageNavbarLayout 自定义导航栏布局参数。
type PageNavbarLayout struct {
	// 胶囊行下方额外留白，单位 px
	BottomGap *int `json:"bottom_gap,omitempty"`
	// 导航栏副标题
	Subtitle *string `json:"subtitle,omitempty"`
	// 左侧导航按钮模式：auto(默认按页面栈) / show(始终显示) / hide(始终隐藏)
	BackMode *string `json:"back_mode,omitempty"`
}

// PageLayoutConfig 页面级布局配置；为空或未配置的字段使用服务端默认值。
type PageLayoutConfig struct {
	// 内容区四周内边距
	ContentPadding *PageLayoutInsets `json:"content_padding,omitempty"`
	// 内容区最大宽度，单位 rpx；0 表示不限制
	ContentMaxWidth *int `json:"content_max_width,omitempty"`
	// 自定义导航栏参数
	Navbar *PageNavbarLayout `json:"navbar,omitempty"`
}

// DynamicPage 表示服务端驱动的动态页面配置实体 (多租户物理隔离)
type DynamicPage struct {
	// 自增ID
	ID int64 `gorm:"column:id;primaryKey;autoIncrement;comment:自增ID" json:"id"`
	// 所属小程序AppID (多租户物理隔离)
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_app_page;comment:小程序AppID" json:"app_id"`
	// 页面唯一ID (如 home / drama_detail / game_redeem)
	PageID string `gorm:"column:page_id;size:64;not null;uniqueIndex:idx_app_page;comment:页面唯一ID" json:"page_id"`
	// 修订版本号
	Revision int `gorm:"column:revision;default:1;comment:修订版本号" json:"revision"`
	// 状态: published(已发布) / draft(草稿) / archived(归档)
	Status string `gorm:"column:status;size:32;default:'published';comment:页面状态" json:"status"`
	// 是否从公开路由、导航与首页目标中隐藏。
	Hidden bool `gorm:"column:hidden;default:false;index;comment:页面是否隐藏" json:"hidden"`
	// 页面标题 (如: 猴王下山 - 精选剧场)
	Title string `gorm:"column:title;size:128;not null;comment:页面标题" json:"title"`
	// 业务领域类型: drama(短剧) / game(游戏) / query(查询) / download(资源下载) / custom(自定义)
	BusinessType string `gorm:"column:business_type;size:64;default:'drama';comment:业务类型" json:"business_type"`
	// 用户搜索意图: watch(观看) / redeem(领兑换码) / query(查询) / download(下载)
	Intent string `gorm:"column:intent;size:64;default:'watch';comment:用户搜索意图" json:"intent"`
	// 主题风格: dark_glass(深黑磨砂) / light_clean(极简冷白) / cyber_neon(赛博霓虹)
	Theme string `gorm:"column:theme;size:64;default:'dark_glass';comment:主题基调" json:"theme"`
	// 主题高光强调色 (如 #FF9F0A)
	AccentColor string `gorm:"column:accent_color;size:32;default:'#FF9F0A';comment:强调色" json:"accent_color"`
	// 页面级强制登录拦截
	RequireAuth bool `gorm:"column:require_auth;default:false;comment:是否需要强制登录" json:"require_auth"`
	// 分享协议 (PostgreSQL 原生 JSONB)
	ShareConfig string `gorm:"column:share_config;type:jsonb;default:'{}';comment:页面分享配置JSON" json:"share_config"`
	// 页面布局配置 (PostgreSQL 原生 JSONB)：内容内边距、最大宽度与导航栏参数
	LayoutConfig string `gorm:"column:layout_config;type:jsonb;default:'{}';comment:页面布局配置JSON" json:"layout_config"`
	// 原子积木组件树列表 (PostgreSQL 原生 JSONB)
	Blocks string `gorm:"column:blocks;type:jsonb;default:'[]';comment:积木树JSON" json:"blocks"`
	// 页面声明式数据源配置列表 (PostgreSQL 原生 JSONB)
	DataSources string `gorm:"column:data_sources;type:jsonb;default:'[]';comment:页面数据源配置JSON" json:"data_sources,omitempty"`
	// 当前蹭的上升指数词
	Keyword string `gorm:"column:keyword;size:128;comment:蹭的热门关键词" json:"keyword"`
	// 流量来源渠道标识
	Source string `gorm:"column:source;size:64;comment:渠道来源" json:"source"`
	// 营销归因活动ID
	CampaignID string `gorm:"column:campaign_id;size:64;comment:活动ID" json:"campaign_id"`
	// 页面/活动到期时间
	ExpiresAt *time.Time `gorm:"column:expires_at;comment:过期时间" json:"expires_at"`
	// 创建时间
	CreatedAt time.Time `gorm:"column:created_at;comment:创建时间" json:"created_at"`
	// 更新时间
	UpdatedAt time.Time `gorm:"column:updated_at;comment:更新时间" json:"updated_at"`
}

// TableName 自定义 DynamicPage 模型的表名
func (p *DynamicPage) TableName() string {
	return "dynamic_pages"
}

// BeforeSave 在保存 DynamicPage 前归一化所有 JSONB 字段，防止空串触发 PostgreSQL 22P02 错误。
func (p *DynamicPage) BeforeSave(_ *gorm.DB) error {
	p.ShareConfig = NormalizeJSONBObject(p.ShareConfig)
	p.LayoutConfig = NormalizeJSONBObject(p.LayoutConfig)
	p.Blocks = NormalizeJSONBArray(p.Blocks)
	p.DataSources = NormalizeJSONBArray(p.DataSources)
	return nil
}

// DynamicPageDraft 表示服务端驱动的动态页面草稿实体 (草稿与线上发布版本物理独立存储)
type DynamicPageDraft struct {
	// 自增ID
	ID int64 `gorm:"column:id;primaryKey;autoIncrement;comment:自增ID" json:"id"`
	// 所属小程序AppID (多租户物理隔离)
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_app_page_draft;comment:小程序AppID" json:"app_id"`
	// 页面唯一ID (如 home / drama_detail / game_redeem)
	PageID string `gorm:"column:page_id;size:64;not null;uniqueIndex:idx_app_page_draft;comment:页面唯一ID" json:"page_id"`
	// 草稿修订版本号
	Revision int `gorm:"column:revision;default:1;comment:草稿修订版本号" json:"revision"`
	// 草稿状态: draft(草稿) / reviewing(待发布审查)
	Status string `gorm:"column:status;size:32;default:'draft';comment:草稿状态" json:"status"`
	// 发布后是否从公开路由、导航与首页目标中隐藏。
	Hidden bool `gorm:"column:hidden;default:false;comment:页面是否隐藏" json:"hidden"`
	// 页面标题
	Title string `gorm:"column:title;size:128;not null;comment:页面标题" json:"title"`
	// 业务领域类型: drama(短剧) / game(游戏) / query(查询) / download(资源下载) / custom(自定义)
	BusinessType string `gorm:"column:business_type;size:64;default:'drama';comment:业务类型" json:"business_type"`
	// 用户搜索意图: watch(观看) / redeem(领兑换码) / query(查询) / download(下载)
	Intent string `gorm:"column:intent;size:64;default:'watch';comment:用户搜索意图" json:"intent"`
	// 主题风格: dark_glass(深黑磨砂) / light_clean(极简冷白) / cyber_neon(赛博霓虹)
	Theme string `gorm:"column:theme;size:64;default:'dark_glass';comment:主题基调" json:"theme"`
	// 主题高光强调色
	AccentColor string `gorm:"column:accent_color;size:32;default:'#FF9F0A';comment:强调色" json:"accent_color"`
	// 页面级强制登录拦截
	RequireAuth bool `gorm:"column:require_auth;default:false;comment:是否需要强制登录" json:"require_auth"`
	// 分享协议 (PostgreSQL 原生 JSONB)
	ShareConfig string `gorm:"column:share_config;type:jsonb;default:'{}';comment:页面分享配置JSON" json:"share_config"`
	// 页面布局配置 (PostgreSQL 原生 JSONB)：内容内边距、最大宽度与导航栏参数
	LayoutConfig string `gorm:"column:layout_config;type:jsonb;default:'{}';comment:页面布局配置JSON" json:"layout_config"`
	// 原子积木组件树列表 (PostgreSQL 原生 JSONB)
	Blocks string `gorm:"column:blocks;type:jsonb;default:'[]';comment:积木树JSON" json:"blocks"`
	// 页面声明式数据源配置列表 (PostgreSQL 原生 JSONB)
	DataSources string `gorm:"column:data_sources;type:jsonb;default:'[]';comment:页面数据源配置JSON" json:"data_sources,omitempty"`
	// 当前蹭的上升指数词
	Keyword string `gorm:"column:keyword;size:128;comment:蹭的热门关键词" json:"keyword"`
	// 流量来源渠道标识
	Source string `gorm:"column:source;size:64;comment:渠道来源" json:"source"`
	// 营销归因活动ID
	CampaignID string `gorm:"column:campaign_id;size:64;comment:活动ID" json:"campaign_id"`
	// 页面/活动到期时间
	ExpiresAt *time.Time `gorm:"column:expires_at;comment:过期时间" json:"expires_at"`
	// 最后编辑操作人
	UpdatedBy string `gorm:"column:updated_by;size:64;default:'admin';comment:最后编辑人" json:"updated_by"`
	// 创建时间
	CreatedAt time.Time `gorm:"column:created_at;comment:创建时间" json:"created_at"`
	// 更新时间
	UpdatedAt time.Time `gorm:"column:updated_at;comment:更新时间" json:"updated_at"`
}

// TableName 自定义 DynamicPageDraft 模型的表名
func (d *DynamicPageDraft) TableName() string {
	return "dynamic_page_drafts"
}

// BeforeSave 在保存 DynamicPageDraft 前归一化所有 JSONB 字段，防止空串触发 PostgreSQL 22P02 错误。
func (d *DynamicPageDraft) BeforeSave(_ *gorm.DB) error {
	d.ShareConfig = NormalizeJSONBObject(d.ShareConfig)
	d.LayoutConfig = NormalizeJSONBObject(d.LayoutConfig)
	d.Blocks = NormalizeJSONBArray(d.Blocks)
	d.DataSources = NormalizeJSONBArray(d.DataSources)
	return nil
}

// DynamicPageRevision 动态页面版本历史快照模型 (用于原子回滚与审计)
type DynamicPageRevision struct {
	// 自增主键ID
	ID int64 `gorm:"column:id;primaryKey;autoIncrement;comment:快照ID" json:"id"`
	// 所属小程序 AppID
	AppID string `gorm:"column:app_id;size:64;not null;index:idx_app_page_rev;comment:小程序AppID" json:"app_id"`
	// 页面唯一ID
	PageID string `gorm:"column:page_id;size:64;not null;index:idx_app_page_rev;comment:页面唯一ID" json:"page_id"`
	// 修订版本号
	Revision int `gorm:"column:revision;not null;index:idx_app_page_rev;comment:修订版本号" json:"revision"`
	// 页面标题
	Title string `gorm:"column:title;size:128;comment:页面标题" json:"title"`
	// 页面隐藏状态快照。
	Hidden bool `gorm:"column:hidden;default:false;comment:页面是否隐藏" json:"hidden"`
	// 业务类型
	BusinessType string `gorm:"column:business_type;size:64;comment:业务类型" json:"business_type"`
	// 搜索意图
	Intent string `gorm:"column:intent;size:64;default:'watch';comment:用户搜索意图" json:"intent"`
	// 主题风格
	Theme string `gorm:"column:theme;size:64;comment:主题基调" json:"theme"`
	// 强调色
	AccentColor string `gorm:"column:accent_color;size:32;comment:强调色" json:"accent_color"`
	// 是否需要强制微信登录拦截
	RequireAuth bool `gorm:"column:require_auth;default:false;comment:是否需要强制登录" json:"require_auth"`
	// 原子积木组件树列表快照 (PostgreSQL 原生 JSONB)
	Blocks string `gorm:"column:blocks;type:jsonb;default:'[]';comment:积木树快照JSON" json:"blocks"`
	// 分享协议快照 (PostgreSQL 原生 JSONB)
	ShareConfig string `gorm:"column:share_config;type:jsonb;default:'{}';comment:分享协议快照JSON" json:"share_config"`
	// 页面布局配置快照 (PostgreSQL 原生 JSONB)
	LayoutConfig string `gorm:"column:layout_config;type:jsonb;default:'{}';comment:页面布局配置快照JSON" json:"layout_config"`
	// 页面数据源配置快照 (PostgreSQL 原生 JSONB)
	DataSources string `gorm:"column:data_sources;type:jsonb;default:'[]';comment:页面数据源快照JSON" json:"data_sources,omitempty"`
	// 热搜关键词快照
	Keyword string `gorm:"column:keyword;size:128;comment:蹭的热门关键词" json:"keyword"`
	// 流量来源渠道标识快照
	Source string `gorm:"column:source;size:64;comment:渠道来源" json:"source"`
	// 营销归因活动ID快照
	CampaignID string `gorm:"column:campaign_id;size:64;comment:活动ID" json:"campaign_id"`
	// 页面过期时间快照
	ExpiresAt *time.Time `gorm:"column:expires_at;comment:过期时间" json:"expires_at"`
	// 发布变更备注
	Remark string `gorm:"column:remark;size:255;comment:发布备注" json:"remark"`
	// 操作人
	CreatedBy string `gorm:"column:created_by;size:64;default:'admin';comment:操作人" json:"created_by"`
	// 快照创建时间
	CreatedAt time.Time `gorm:"column:created_at;comment:创建时间" json:"created_at"`
}

// TableName 自定义 DynamicPageRevision 模型的表名
func (r *DynamicPageRevision) TableName() string {
	return "dynamic_page_revisions"
}

// BeforeSave 在保存 DynamicPageRevision 前归一化所有 JSONB 字段，防止空串触发 PostgreSQL 22P02 错误。
func (r *DynamicPageRevision) BeforeSave(_ *gorm.DB) error {
	r.Blocks = NormalizeJSONBArray(r.Blocks)
	r.ShareConfig = NormalizeJSONBObject(r.ShareConfig)
	r.LayoutConfig = NormalizeJSONBObject(r.LayoutConfig)
	r.DataSources = NormalizeJSONBArray(r.DataSources)
	return nil
}

// DynamicPageTemplate 表示可由管理员创建、编辑和复用的 SDUI 页面模板。
// 内置行业模板不写入该表，避免部署升级覆盖用户自定义内容。
type DynamicPageTemplate struct {
	// 自增主键
	ID int64 `gorm:"column:id;primaryKey;autoIncrement;comment:自增ID" json:"id"`
	// 所属小程序 AppID，用户模板仅可在同一租户内复用
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_app_template;comment:小程序AppID" json:"app_id"`
	// 模板唯一标识，同一小程序内唯一
	TemplateID string `gorm:"column:template_id;size:96;not null;uniqueIndex:idx_app_template;comment:模板唯一标识" json:"template_id"`
	// 模板修订版本，供编辑与删除时进行乐观锁校验
	Revision int `gorm:"column:revision;not null;default:1;comment:模板修订版本" json:"revision"`
	// 模板展示名称
	Name string `gorm:"column:name;size:128;not null;comment:模板名称" json:"name"`
	// 适用业务类型
	BusinessType string `gorm:"column:business_type;size:64;not null;default:'custom';comment:业务类型" json:"business_type"`
	// 适用用户意图
	Intent string `gorm:"column:intent;size:64;not null;default:'watch';comment:用户意图" json:"intent"`
	// 模板使用说明
	Description string `gorm:"column:description;size:500;comment:模板说明" json:"description"`
	// 默认主题风格
	Theme string `gorm:"column:theme;size:64;not null;default:'dark_glass';comment:主题风格" json:"theme"`
	// 默认高光色
	AccentColor string `gorm:"column:accent_color;size:32;not null;default:'#FF9F0A';comment:强调色" json:"accent_color"`
	// 原子积木组件树 JSON (PostgreSQL 原生 JSONB)
	Blocks string `gorm:"column:blocks;type:jsonb;default:'[]';not null;comment:积木树JSON" json:"blocks"`
	// 页面分享配置 JSON (PostgreSQL 原生 JSONB)
	ShareConfig string `gorm:"column:share_config;type:jsonb;default:'{}';comment:分享配置JSON" json:"share_config"`
	// 页面布局配置 JSON (PostgreSQL 原生 JSONB)
	LayoutConfig string `gorm:"column:layout_config;type:jsonb;default:'{}';comment:布局配置JSON" json:"layout_config,omitempty"`
	// 页面数据源配置 JSON (PostgreSQL 原生 JSONB)
	DataSources string `gorm:"column:data_sources;type:jsonb;default:'[]';comment:页面数据源配置JSON" json:"data_sources,omitempty"`
	// 最后编辑操作人
	UpdatedBy string `gorm:"column:updated_by;size:64;default:'admin';comment:最后编辑人" json:"updated_by"`
	// 创建时间
	CreatedAt time.Time `gorm:"column:created_at;comment:创建时间" json:"created_at"`
	// 更新时间
	UpdatedAt time.Time `gorm:"column:updated_at;comment:更新时间" json:"updated_at"`
}

// TableName 自定义 DynamicPageTemplate 模型的表名。
func (t *DynamicPageTemplate) TableName() string {
	return "dynamic_page_templates"
}

// BeforeSave 在保存 DynamicPageTemplate 前归一化所有 JSONB 字段，防止空串触发 PostgreSQL 22P02 错误。
func (t *DynamicPageTemplate) BeforeSave(_ *gorm.DB) error {
	t.Blocks = NormalizeJSONBArray(t.Blocks)
	t.ShareConfig = NormalizeJSONBObject(t.ShareConfig)
	t.LayoutConfig = NormalizeJSONBObject(t.LayoutConfig)
	t.DataSources = NormalizeJSONBArray(t.DataSources)
	return nil
}

// EnvelopeCache 响应信封中的缓存策略
type EnvelopeCache struct {
	// 实体标签ETag (用于条件请求比对)
	ETag string `json:"etag"`
	// 客户端缓存最大有效期(秒)
	MaxAge int `json:"max_age"`
}

// EnvelopeFallback 响应信封中的降级配置
type EnvelopeFallback struct {
	// 兜底页面ID
	PageID string `json:"page_id"`
	// 兜底模式 (如 static_safe)
	Mode string `json:"mode"`
}

// DynamicPageDTO 传输到前端的页面对象结构
type DynamicPageDTO struct {
	// 页面ID
	PageID string `json:"page_id"`
	// 修订版本号
	Revision int `json:"revision"`
	// 页面状态
	Status string `json:"status"`
	// 页面是否隐藏。
	Hidden bool `json:"hidden"`
	// 页面标题
	Title string `json:"title"`
	// 业务领域类型
	BusinessType string `json:"business_type"`
	// 搜索意图
	Intent string `json:"intent"`
	// 主题基调
	Theme string `json:"theme"`
	// 强调色
	AccentColor string `json:"accent_color"`
	// 是否强制鉴权
	RequireAuth bool `json:"require_auth"`
	// 分享配置
	ShareConfig *PageShareConfig `json:"share_config,omitempty"`
	// 页面布局配置；服务端已补齐默认值，客户端可直接消费
	LayoutConfig *PageLayoutConfig `json:"layout_config,omitempty"`
	// 积木组件列表
	Blocks []BlockItem `json:"blocks"`
	// 页面声明式数据源配置列表
	DataSources []PageDataSource `json:"data_sources,omitempty"`
}

// PageResponseEnvelope 服务端下发 SDUI 页面的统一响应信封
type PageResponseEnvelope struct {
	// 协议主版本号 ("2.0")
	ProtocolVersion string `json:"protocol_version"`
	// 模式Schema版本号 (如 3)
	SchemaVersion int `json:"schema_version"`
	// 请求追踪ID
	RequestID string `json:"request_id"`
	// 动态页面主体
	Page DynamicPageDTO `json:"page"`
	// 受控附加数据
	Data map[string]interface{} `json:"data"`
	// 服务端计算生成的统一布局中间表示 (IR)，用于后端截图、结构对照与验收；小程序运行时消费 page.blocks
	LayoutIR *PageLayoutIR `json:"layout_ir,omitempty"`
	// 渲染此页必需的客户端能力声明 (如 ["video", "clipboard"])
	CapabilitiesRequired []string `json:"capabilities_required"`
	// 缓存控制元数据
	Cache EnvelopeCache `json:"cache"`
	// 异常时的降级路由方案
	Fallback EnvelopeFallback `json:"fallback"`
	// 当前访问者登录和会员权益摘要；不包含任何敏感凭证。
	Viewer map[string]interface{} `json:"viewer,omitempty"`
	// 租户或页面级主题设计令牌覆盖字典（如 color.primary -> #0A84FF）
	ThemeTokens map[string]string `json:"theme_tokens,omitempty"`
	// 全局响应拦截器列表（按业务错误码触发统一受控动作）
	ResponseInterceptors []ResponseInterceptor `json:"response_interceptors,omitempty"`
	// 租户腾讯云 COS 自定义加速域名（已去除末尾斜杠）
	CosCdnURL string `json:"cos_cdn_url,omitempty"`
}

// BoundingBox 像素级绝对与相对渲染边界框
type BoundingBox struct {
	// 距离视口左侧像素偏移
	X int `json:"x"`
	// 距离视口顶部像素偏移
	Y int `json:"y"`
	// 积木块渲染宽度
	Width int `json:"width"`
	// 积木块渲染高度
	Height int `json:"height"`
}

// DeviceParams 目标物理与渲染设备参数
type DeviceParams struct {
	// 设备名称标识 (如 iPhone 12/13 Pro)
	Name string `json:"name"`
	// 设备逻辑点阵宽度 (如 390)
	Width int `json:"width"`
	// 设备逻辑点阵高度 (如 844)
	Height int `json:"height"`
	// 设备物理像素比 (如 3.0)
	DPR float64 `json:"dpr"`
}

// DefaultDeviceParams 返回微信开发者工具默认的 iPhone 12/13 Pro 设备参数
func DefaultDeviceParams() DeviceParams {
	return DeviceParams{
		Name:   "iPhone 12/13 Pro",
		Width:  390,
		Height: 844,
		DPR:    3.0,
	}
}

// BlockLayoutNode 积木块在服务端布局中的视觉计算节点 (供截图、结构对照与验收使用)
type BlockLayoutNode struct {
	// 积木唯一ID
	ID string `json:"id"`
	// 积木类型 (SDUI 2.0 纯原语: view, text, image, button, input 等)
	Type string `json:"type"`
	// 经过数据绑定解析后的组件业务属性字典
	Props map[string]interface{} `json:"props,omitempty"`
	// 像素级真实渲染边界框
	BoundingBox BoundingBox `json:"bounding_box"`
	// 是否在当前状态与条件计算下可见
	Visible bool `json:"visible"`
	// 受控条件可见性求值表达式 (保留至客户端用于状态响应式动态显隐)
	VisibleWhen interface{} `json:"visible_when,omitempty"`
	// 垂直外边距(像素)
	MarginY int `json:"margin_y"`
	// 内边距(像素)
	Padding int `json:"padding"`
	// 圆角半径(像素)
	BorderRadius int `json:"border_radius"`
	// 是否应用高斯毛玻璃
	GlassBlur bool `json:"glass_blur"`
	// 强调高光色
	AccentColor string `json:"accent_color"`
	// 节点文字摘要提取
	TextSummary string `json:"text_summary"`
	// 交互动作类型
	ActionType string `json:"action_type,omitempty"`
	// 完整的单一动作对象
	Action *BlockAction `json:"action,omitempty"`
	// 绑定的多事件流动作列表
	Events map[string][]BlockAction `json:"events,omitempty"`
	// 递归子节点，布局块通过该字段保留服务端结构对照树
	Children []BlockLayoutNode `json:"children,omitempty"`
	// 块级加载态占位节点，供截图和结构验收记录
	Loading *BlockItem `json:"loading,omitempty"`
	// 块级空态占位节点，供截图和结构验收记录
	Empty *BlockItem `json:"empty,omitempty"`
	// 块级错误态占位节点，供截图和结构验收记录
	Error *BlockItem `json:"error,omitempty"`
	// 块级降级兜底节点，供截图和结构验收记录
	Fallback *BlockItem `json:"fallback,omitempty"`
	// 原生能力替身描述 (若涉及微信端独有能力，标注确定性替身说明)
	NativeStub string `json:"native_stub,omitempty"`
}

// PageLayoutIR 统一的动态页面布局中间表示 (IR)
// 该基线供后端视觉截图、结构对照与验收使用，小程序运行时不消费坐标 IR
type PageLayoutIR struct {
	// 协议主版本号
	ProtocolVersion string `json:"protocol_version"`
	// Schema 模式版本号
	SchemaVersion int `json:"schema_version"`
	// 页面修订版本号
	Revision int `json:"revision"`
	// 目标渲染设备配置
	Device DeviceParams `json:"device"`
	// 主题风格 (dark_glass / light_clean / cyber_neon)
	Theme string `json:"theme"`
	// 语言环境
	Locale string `json:"locale"`
	// 状态 Fixture (normal / loading / empty / error / offline / expired / unauthenticated)
	StateFixture string `json:"state_fixture"`
	// 页面内容排版总高度(像素)
	TotalHeight int `json:"total_height"`
	// 规范化布局节点列表
	Nodes []BlockLayoutNode `json:"nodes"`
	// 原生能力替身清单 (提供确定性占位，防范AI将替身误判为缺陷)
	NativeStubs []string `json:"native_stubs"`
	// 布局评估告警
	Warnings []string `json:"warnings"`
}
