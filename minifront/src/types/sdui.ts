// minifront/src/types/sdui.ts
/**
 * SDUI 服务端驱动动态组件协议类型定义
 * 严格与 Golang 后端 models/sdui.go 双端对齐
 */

// 标准原子动作类型枚举
export type BlockActionType =
  | 'copy_text'              // 复制文本至剪贴板
  | 'navigate_page'          // 小程序内部页面路由跳转
  | 'open_channels_activity' // 直达微信视频号原生动态
  | 'open_mini_program'      // 跨小程序矩阵跳转
  | 'preview_image'          // 全屏预览大图
  | 'open_webview'           // 网页 H5 容器打开
  | 'request_data'           // 业务接口数据请求
  | 'request'                // 业务接口请求别名 (与 request_data 等价)
  | 'request_payment'        // 创建订单并调起微信支付
  | 'require_auth'           // 强制登录拦截
  | 'toast'                  // 纯文字气泡提示
  | 'refresh'                // 刷新当前页面或指定块
  | 'share'                  // 唤起微信分享面板
  | 'subscribe_message'      // 微信订阅消息授权
  | 'set_state'              // 页面响应式状态设置
  | 'toggle_state'           // 页面响应式状态反转切换
  | 'reset_state'            // 页面响应式状态重置
  | 'show_error_state'       // 切换目标积木为错误状态
  | 'show_empty_state'       // 切换目标积木为空状态
  | 'show_loading_state'     // 切换目标积木为加载中状态
  | 'reset_block_state'      // 重置目标积木为正常状态
  | 'choose_media'           // 选择图片或视频
  | 'upload_file'            // 使用预签名地址上传媒体
  | 'delete_media'           // 通过受控端点删除媒体
  | 'request_location'       // 获取当前定位
  | 'choose_location'        // 打开位置选择器
  | 'open_map'               // 打开腾讯地图导航
  | 'open_wechat_service'    // 打开微信内置客服
  | 'save_qr'                // 保存客服二维码
  | 'open_internal_chat'     // 打开小程序内客服页
  | 'send_message'           // 发送聊天消息
  | 'mark_read'              // 标记消息已读
  | 'poll_messages'          // 轮询聊天消息
  | 'connect_message'        // 建立实时消息连接
  | 'upload_chat_media'      // 上传聊天媒体
  | 'create_order'           // 创建业务订单
  | 'confirm_order'          // 确认订单
  | 'cancel_order'           // 取消订单
  | 'confirm_receipt'        // 确认收货
  | 'refresh_logistics'      // 刷新物流轨迹
  | 'apply_after_sale'       // 申请售后
  | 'upload_evidence'        // 上传售后证据
  | 'accept_task'            // 接受服务任务
  | 'reject_task'            // 拒绝服务任务
  | 'submit_quote'           // 提交服务报价
  | 'update_service_status'  // 更新服务状态
  | 'open_membership'        // 打开会员能力
  | 'load_ad'                // 加载广告位
  | 'refresh_wallet'         // 刷新钱包
  | 'request_withdraw'       // 申请提现
  | 'check_capability'       // 检查租户能力是否启用
  | 'open_policy'            // 打开隐私政策或合规入口
  | 'add_to_cart'            // 加入本地购物车
  | 'update_cart_quantity'   // 更新购物车数量
  | 'remove_from_cart'       // 移出购物车
  | 'clear_cart'             // 清空购物车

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

// 原子动作协议结构
export interface BlockAction {
  // 动作类型
  type: BlockActionType
  // 是否必须要求已登录态才可执行
  require_auth?: boolean
  // 动作触发前置条件表达式 (受控操作符: eq, neq, in, exists, and, or 等)
  condition?: Record<string, any>
  // 交互前置二次确认配置
  confirm?: ActionConfirm
  // 动作执行成功后的链式动作列表
  on_success?: BlockAction[]
  // 动作执行失败/异常后的链式动作列表
  on_error?: BlockAction[]
  // 数据埋点上报配置
  track?: ActionTrack
  // 动作目标端点标识 (如 query.score, game.redeem)
  endpoint?: string
  // 动作相对请求地址
  url?: string
  // 动作参数载荷字典
  payload?: Record<string, any>
}

// 积木组件视觉渲染样式，优先使用可组合的受控原子令牌。
export interface BlockStyle {
  // 受控原子样式令牌，仅允许服务端白名单中的组合项，不执行任意 CSS。
  utilities?: string[]
  // 是否启用苹果毛玻璃磨砂特效 (backdrop-filter: blur)
  glass_blur?: boolean
}

// 原子积木组件核心数据结构
export interface BlockItem {
  // 积木唯一标识
  id: string
  // 积木类型 (如 custom, custom_block, media_hero, image, text, video, action_button, container, stack 等)
  type: string
  // 组件业务属性
  props?: Record<string, any>
  // 视觉样式
  style?: BlockStyle
  // 单一交互动作
  action?: BlockAction
  // 多事件流绑定 (如 tap: [Action1, Action2])
  events?: Record<string, BlockAction[]>
  // 受控显示条件
  visible_when?: Record<string, any>
  // 列表循环配置
  repeat?: Record<string, any>
  // 块级加载中状态组件或配置
  loading?: BlockItem
  // 块级空态组件或配置 (覆盖库存不足、无数据等)
  empty?: BlockItem
  // 块级错误态组件或配置 (覆盖过期、离线、网络异常、能力不足等)
  error?: BlockItem
  // 兜底降级组件
  fallback?: BlockItem
}

// 租户通用能力状态。
export type CapabilityState = 'disabled' | 'configured' | 'enabled' | 'blocked' | 'degraded'

// 单个 AppID 的能力矩阵配置。
export interface CapabilityMatrixEntry {
  state: CapabilityState
  protocol_version?: string
  minimum_client_version?: string
  review_status?: string
  domain_keys?: string[]
  reason?: string
}

// 公共能力注册定义，所有小程序运行时共享。
export interface CapabilityDefinition {
  key: string
  version: string
  blocks: string[]
  actions: string[]
  native: string[]
  implementation_status: 'ready' | 'partial' | 'planned'
}

// 通用自由图文卡片组件属性定义 (custom / custom_block)
export interface CustomBlockProps {
  title?: string
  subtitle?: string
  badge?: string
  image_url?: string
  cover_url?: string
  content?: string
  desc?: string
  btn_text?: string
}

// 受控查询输入表单组件属性定义 (form)
export interface FormBlockProps {
  title?: string
  input_label?: string
  placeholder?: string
  btn_text?: string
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
  // 内容区最大宽度，单位 rpx；0 表示不限制
  content_max_width?: number
  // 自定义导航栏参数
  navbar?: PageNavbarLayout
}

// 动态页面实体传输对象
export interface DynamicPageDTO {
  // 页面唯一标识 (如 home / drama_detail)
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
  // 原子积木列表
  blocks: BlockItem[]
}

// 渲染边界框 (像素级绝对与相对渲染边界框)
export interface BoundingBox {
  x: number
  y: number
  width: number
  height: number
}

// 同构布局计算节点
export interface BlockLayoutNode {
  id: string
  type: string
  props?: Record<string, any>
  bounding_box: BoundingBox
  visible: boolean
  margin_y: number
  padding: number
  border_radius: number
  glass_blur: boolean
  accent_color: string
  text_summary: string
  action_type?: string
  action?: BlockAction
  events?: Record<string, BlockAction[]>
  children?: BlockLayoutNode[]
  loading?: BlockItem
  empty?: BlockItem
  error?: BlockItem
  fallback?: BlockItem
  native_stub?: string
}

// 同构中间表示 (PageLayoutIR)
export interface PageLayoutIR {
  protocol_version: string
  schema_version: number
  revision: number
  device: {
    name: string
    width: number
    height: number
    dpr: number
  }
  theme: string
  locale: string
  state_fixture: string
  total_height: number
  nodes: BlockLayoutNode[]
  native_stubs: string[]
  warnings: string[]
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
  // 协议版本 (如 "1.1")
  protocol_version: string
  // Schema 结构版本 (如 3)
  schema_version: number
  // 请求追踪 ID
  request_id: string
  // 动态页面主体
  page: DynamicPageDTO
  // 受控附加实体数据
  data: Record<string, any>
  // 服务端计算生成的统一同构布局中间表示 (IR)
  layout_ir?: PageLayoutIR
  // 渲染所需的客户端核心能力
  capabilities_required: string[]
  // 缓存控制
  cache: EnvelopeCache
  // 访问者登录、会员和租户能力摘要；不包含任何凭证
  viewer?: Record<string, any>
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
