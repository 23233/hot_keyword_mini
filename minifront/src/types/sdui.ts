// minifront/src/types/sdui.ts
/**
 * SDUI 2.0 服务端驱动动态组件协议类型定义
 * 严格与 Golang 后端 models/sdui.go 双端对齐
 */

// SDUI 2.0 标准原子动作类型枚举
export type BlockActionType =
  | 'navigate'               // 小程序内部页面路由跳转
  | 'navigate_back'          // 返回上一页
  | 'redirect'               // 重定向到目标页面
  | 'relaunch'               // 关闭所有页面并打开目标页面
  | 'copy_text'              // 复制文本至剪贴板
  | 'open_miniprogram'       // 跨小程序矩阵跳转
  | 'preview_image'          // 全屏预览大图
  | 'save_image'             // 保存图片至系统相册
  | 'open_webview'           // 网页 H5 容器打开
  | 'open_location'          // 打开腾讯地图导航
  | 'open_customer_service'  // 打开微信内置客服
  | 'open_setting'           // 打开微信小程序设置页（含订阅消息管理）
  | 'open_policy'            // 打开隐私政策或合规入口
  | 'request'                // 业务接口数据请求
  | 'upstream'               // 上游数据源手动触发请求
  | 'request_payment'        // 创建订单并调起微信支付
  | 'wechat_login'           // 微信登录授权
  | 'bind_phone'             // 提交微信手机号授权 code 至受控端点
  | 'toast'                  // 纯文字气泡提示
  | 'show_loading'           // 显示全局加载指示器
  | 'hide_loading'           // 隐藏全局加载指示器
  | 'refresh'                // 刷新当前页面或指定块
  | 'share'                  // 唤起微信分享面板
  | 'subscribe_message'      // 微信订阅消息授权
  | 'set_state'              // 页面响应式状态设置
  | 'toggle_state'           // 页面响应式状态反转切换
  | 'reset_state'            // 页面响应式状态重置
  | 'set_app_state'          // 写入跨页全局白名单状态 ($app)
  | 'append_list'            // 向列表状态尾部追加元素
  | 'prepend_list'           // 向列表状态头部插入元素
  | 'remove_list_item'       // 从列表状态移除元素
  | 'update_list_item'       // 更新列表状态中指定元素
  | 'reorder_list'           // 按 from/to 下标重排列表状态（拖拽排序）
  | 'form_submit'            // 校验表单模型并按结果派发成功/失败链式动作
  | 'storage_set'            // 写入本地受控缓存 ($storage)
  | 'storage_get'            // 读取本地受控缓存 ($storage)
  | 'storage_remove'         // 删除本地受控缓存 ($storage)
  | 'show_error_state'       // 切换目标积木为错误状态
  | 'show_empty_state'       // 切换目标积木为空状态
  | 'show_loading_state'     // 切换目标积木为加载中状态
  | 'reset_block_state'      // 重置目标积木为正常状态
  | 'choose_media'           // 选择图片或视频
  | 'upload_file'            // 使用预签名地址上传媒体
  | 'download_file'          // 下载并打开受控文档或降级复制链接
  | 'audio_play'             // 播放指定音频作品
  | 'audio_control'          // 控制全局音频播放器 (play/pause/toggle/stop/seek/next/prev)
  | 'audio_queue'            // 将音频作品加入全局播放队列
  | 'page_scroll_to'         // 页面滚动到指定位置或锚点
  | 'set_navigation_bar'     // 动态修改导航栏标题或样式
  | 'delay'                  // 延时等待后再执行后续链式动作
  | 'vibrate'                // 触发触觉振动反馈
  | 'make_phone_call'        // 拨打电话
  | 'scan_code'              // 调起微信扫码

// 交互前置确认弹窗配置
export interface ActionConfirm {
  // 弹窗标题
  title?: string
  // 弹窗提示正文
  message?: string
  content?: string
  // 确认按钮文字
  confirm_text?: string
  // 取消按钮文字
  cancel_text?: string
}

// 动作交互数据埋点配置
export interface ActionTrack {
  event_name?: string
  event_id?: string
  params?: Record<string, any>
}

// 受控条件规则表达式（与 utils/condition.ts 评估器对齐）
export type ConditionRule = Record<string, any>

// 原子动作协议结构
export interface BlockAction {
  // 动作类型
  type: BlockActionType
  // 是否必须要求已登录态才可执行
  require_auth?: boolean
  // 动作触发前置条件表达式 (SDUI 2.0 推荐字段)
  when?: ConditionRule
  // 动作触发前置条件表达式 (与 when 等价)
  condition?: ConditionRule
  // 交互前置二次确认配置
  confirm?: ActionConfirm
  // 动作执行成功后的链式动作列表
  on_success?: BlockAction[]
  // 动作执行失败/异常后的链式动作列表
  on_error?: BlockAction[]
  // 订阅消息用户接受后的链式动作列表
  on_accept?: BlockAction[]
  // 订阅消息用户拒绝后的链式动作列表
  on_reject?: BlockAction[]
  // 订阅消息无论接受、拒绝或报错后均执行的兜底/主业务链式动作列表
  on_complete?: BlockAction[]
  // 数据埋点上报配置
  track?: ActionTrack
  // 动作目标端点标识 (如 query.score, game.redeem)
  endpoint?: string
  // 动作相对请求地址
  url?: string
  // 动作参数载荷字典
  payload?: Record<string, any>
}

// 条件叠加 Tailwind 样式项
export interface ConditionalTW {
  // 触发条件表达式
  when: ConditionRule
  // 命中时叠加的 Mini-Tailwind 类名
  tw: string
}

// 原子积木组件核心数据结构（纯 SDUI 2.0）
export interface BlockItem {
  // 积木唯一标识
  id: string
  // 积木类型 (view, text, image, scroll, for, input, textarea, switch, slider, swiper, video, picker, button, icon, modal, chart, webview, canvas_stage)
  type: string
  // 组件业务属性
  props?: Record<string, any>
  // 常态 Mini-Tailwind 类名（SDUI 2.0）
  tw?: string
  // 点击按下态 Mini-Tailwind 类名（SDUI 2.0）
  active_tw?: string
  // 条件叠加 Mini-Tailwind 类名列表（SDUI 2.0）
  conditional_tw?: ConditionalTW[]
  // 单一交互动作
  action?: BlockAction
  // 多事件流绑定 (如 tap: [Action1, Action2])
  events?: Record<string, BlockAction[]>
  // 受控显示条件
  visible_when?: ConditionRule
  // for 循环原语模板子树（SDUI 2.0）
  template?: BlockItem
  // for 循环原语空态兜底节点（SDUI 2.0）
  empty_node?: BlockItem
  // 块级加载中状态组件或配置
  loading?: BlockItem
  // 块级空态组件或配置 (覆盖库存不足、无数据等)
  empty?: BlockItem
  // 块级错误态组件或配置 (覆盖过期、离线、网络异常、能力不足等)
  error?: BlockItem
  // 兜底降级组件
  fallback?: BlockItem
  // 子积木列表
  children?: BlockItem[]
  // 具名插槽子积木映射 (如 header / footer / actions)
  slots?: Record<string, BlockItem[]>
}

// 微信分享配置项
export interface ShareItem {
  // 是否启用该渠道
  enabled: boolean
  // 分享标题
  title?: string
  // 分享好友目标路径
  path?: string
  // 分享朋友圈查询参数
  query?: string
  // 分享卡片海报图
  image_url?: string
}

// 分享落地页访问策略
export interface ShareAccess {
  // 访问模式：public、auth、membership、owner
  mode?: 'public' | 'auth' | 'membership' | 'owner'
  // 拦截提示标题
  title?: string
  // 拦截提示正文
  message?: string
  // 主按钮文案
  action_text?: string
  // 会员页 page_id
  membership_page_id?: string
}

// 页面级微信分享整体配置
export interface PageShareConfig {
  // 默认分享兜底图
  default_image_url?: string
  // 分享给微信好友配置
  friend?: ShareItem
  // 分享到朋友圈配置
  timeline?: ShareItem
  // 分享落地页访问策略
  access?: ShareAccess
}

// 页面内容区内边距，单位 rpx
export interface PageLayoutInsets {
  top?: number
  right?: number
  bottom?: number
  left?: number
}

// 自定义导航栏布局参数
export interface PageNavbarLayout {
  // 胶囊行下方额外留白，单位 px
  bottom_gap?: number
  // 导航栏副标题
  subtitle?: string
  // 左侧导航按钮模式
  back_mode?: 'auto' | 'show' | 'hide'
}

// 页面级布局配置；服务端已补齐默认值，客户端可直接消费
export interface PageLayoutConfig {
  // 内容区四周内边距
  content_padding?: PageLayoutInsets
  // 内容区最大宽度，单位 px；0 表示不限制
  content_max_width?: number
  // 自定义导航栏参数
  navbar?: PageNavbarLayout
}

// 页面级声明式外部数据源配置 (SDUI 2.0)
export interface PageDataSource {
  // 写入 $data.<key> 的唯一数据键
  key: string
  // 后端登记的上游服务标识
  upstream: string
  // 上游相对请求路径
  path: string
  // HTTP 方法 (默认 GET)
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE' | string
  // 查询参数字典
  query?: Record<string, any>
  // 请求体载荷
  body?: Record<string, any>
  // 触发时机：on_load (默认，随页面加载并行拉取) 或 manual (由交互动作手动触发)
  trigger?: 'on_load' | 'manual' | string
  // 关联状态切换的目标积木 ID 列表 (自动维护 loading/normal/error)
  target_blocks?: string[]
  // 是否允许失败降级而不阻断页面
  optional?: boolean
  // 前置条件规则：不满足时跳过请求（用于权限/VIP 门控接口）
  when?: any
  // 是否要求登录态才发起请求
  require_auth?: boolean
  // 响应数据提取路径 (如 data.items)
  response_path?: string
}

// 声明式全局业务错误码拦截器 (SDUI 2.0)
export interface ResponseInterceptor {
  // 命中的后端 error_code
  error_code: string
  // 命中后自动派发的声明式动作
  action: BlockAction
}

// 页面级状态占位：加载中 / 加载失败 / 空态。
// 由后端协议声明后，这些占位的内容与样式无需再改前端代码；未声明时回落到客户端内置占位。
export interface PageStatusStates {
  // 加载中占位积木
  loading?: BlockItem[]
  // 加载失败占位积木（可内含重试按钮，走标准 action 派发）
  error?: BlockItem[]
  // 空态占位积木
  empty?: BlockItem[]
}

// 动态页面实体传输对象
export interface DynamicPageDTO {
  // 页面唯一标识 (如 home / detail)
  page_id: string
  // 修订版本号
  revision: number
  // 页面发布状态 (published / draft)
  status: string
  // 页面是否从公开路由、导航和首页目标中隐藏
  hidden: boolean
  // 页面主标题
  title: string
  // 业务领域标签 (Tag/Category，仅作为业务分类与数据归因元数据，所有页面平权由通用积木编排)
  business_type: string
  // 用户搜索意图 (watch / redeem / query / download / buy / book / join)
  intent: string
  // 主题基调 (dark_glass / light_clean / cyber_neon)
  theme: string
  // 主题强调色
  accent_color: string
  // 是否全页强制登录
  require_auth: boolean
  // 微信分享配置
  share_config?: PageShareConfig
  // 页面布局配置
  layout_config?: PageLayoutConfig
  // 页面声明式外部数据源列表
  data_sources?: PageDataSource[]
  // 原子积木列表
  blocks: BlockItem[]
  // 页面级状态占位（加载中 / 失败 / 空态），缺省时使用客户端内置占位
  states?: PageStatusStates
}

// 缓存控制元数据
export interface EnvelopeCache {
  // ETag 实体标识
  etag: string
  // 客户端缓存最大有效期(秒)
  max_age: number
}

// 降级兜底方案
export interface EnvelopeFallback {
  // 兜底页面标识
  page_id: string
  // 兜底模式
  mode: string
}

// 服务端驱动统一响应信封
export interface PageResponseEnvelope {
  // 协议版本 (如 "2.0")
  protocol_version: string
  // Schema 结构版本 (如 3)
  schema_version: number
  // 请求追踪 ID
  request_id: string
  // 动态页面主体
  page: DynamicPageDTO
  // 受控附加实体数据
  data: Record<string, any>
  // 渲染所需的客户端核心能力
  capabilities_required: string[]
  // 缓存控制
  cache: EnvelopeCache
  // 访问者登录、会员和租户能力摘要；不包含任何凭证
  viewer?: Record<string, any>
  // 受控主题设计令牌（仅允许 --sdui-* 前缀）
  theme_tokens?: Record<string, string>
  // 声明式错误码拦截器列表
  response_interceptors?: ResponseInterceptor[]
  // 异常降级
  fallback: EnvelopeFallback
}

// 本地登录会话状态实体
export interface UserSessionState {
  access_token: string
  access_expires_at: string
  refresh_token: string
  refresh_expires_at: string
  session_id: string
  user: {
    id: number
    app_id?: string
    nick_name: string
    avatar_url?: string
    wechat_open_id?: string
  }
}
