<!-- SDUI-2.0-架构与协议设计.md -->
# SDUI 2.0 架构与协议设计

本文档是本项目的唯一权威技术设计基线，旨在彻底解决传统 SDUI 演进中“前端写死业务 CSS / 特化积木，每次改样式或上新项目都要重新提审”的根本痛点。全栈仅支持纯 **SDUI 2.0** 协议（请求头 `X-SDUI-Version: 2.0`，信封 `"protocol_version": "2.0"`），不包含任何 1.1 历史兼容代码。

---

## 一、核心目标与技术选型结论

### 1. 第一性原理
- **绝不在前端沉淀业务 CSS 或业务特化组件**（彻底抛弃臃肿的业务样式表、`.u-*` 伪工具类与业务特化组件）。
- **小程序前端 = 极简运行时壳**：一次提审发版，预埋「运行时样式编译器 + 27 个无样式原子原语 + 全量微信原生能力映射 + `<RootPortal>` 隐私合规闭环」，后续视觉调整、功能编排与新业务上线 100% 由服务端 JSON 热驱动。

### 2. 为什么主页面不采用 PixiJS / GPU 自绘 UI（CanvasKit / Yoga）？
针对 2025–2026 微信小程序生态调研结论如下：

| 对比维度 | PixiJS v8 + Yoga / CanvasKit (GPU 自绘) | 微信原生节点（WXML / Skyline）+ 运行时 Tailwind JIT |
|---|---|---|
| **样式自由度 / 免提审** | 100% 动态化，免提审 | **100% 动态化，免提审**（JSON 实时编译为原生 `style`） |
| **中文排版与长列表** | 无排版引擎，中文需反复 2D 光栅化转 GPU 纹理，长榜单易掉帧或低端安卓 OOM | 原生字体锐利、自动换行截断、内存占用极低 |
| **输入法与原生表单** | 无原生 `<input>`/`<picker>`，需透明节点叠坐标同步，IME/键盘顶起问题多 | 原生输入、日期/下拉选择器、复制粘贴 100% 丝滑 |
| **原生滚动与微信能力** | 需手写手势惯性滚动；`<button open-type>`、`<web-view>` 无法入画布 | 原生 `<scroll-view>` / Skyline 丝滑回弹；全量微信能力直连 |
| **微信审核风险** | 常规业务页全站 Canvas 绘 UI 易因体验规范被驳回 | **绝对合规**，官方推荐的合规动态化路径 |

**最终选型**：主界面全面采用 **「微信原生节点 + 运行时 Mini-Tailwind JIT + 27 个无样式原子原语 + 全量微信能力映射」**；同时内置 `canvas` 原语，仅在音游、可视化特效等真正需要局部自绘的场景按需使用。

---

## 二、运行时 Mini-Tailwind JIT 引擎（`twToStyle`）

小程序不支持运行时动态生成 WXSS，也不应靠维护固定白名单 CSS 限制灵活性。前端内置零外部依赖的纯函数 `twToStyle(tw: string): CSSProperties`（带 LRU 缓存，单次解析 < 0.02ms），直接将服务端下发的 Tailwind 类名实时编译为微信原生内联 `style` 对象。

### 1. 支持语法清单
- **布局与定位**：`flex`、`flex-col`、`flex-row`、`flex-wrap`、`flex-1`、`shrink-0`、`grid`、`grid-cols-2`、`grid-cols-3`、`grid-cols-[108rpx_1fr_104rpx]`、`items-center`、`items-start`、`items-end`、`justify-between`、`justify-center`、`justify-end`、`relative`、`absolute`、`fixed`、`inset-0`、`left-[0]`、`right-[0]`、`top-[50%]`、`bottom-[0]`、`-translate-y-1/2`、`z-[10]`
- **尺寸与间距**（标准档位 + 任意值 `[...]`）：`w-full`、`h-full`、`w-[104rpx]`、`h-[64rpx]`、`min-h-[52rpx]`、`p-4`、`px-[20rpx]`、`py-[8rpx]`、`m-0`、`mt-[8rpx]`、`mb-[10rpx]`、`mx-auto`、`gap-[12rpx]`
- **色彩、背景与渐变**：`bg-white`、`bg-transparent`、`bg-[#f5f5f7]`、`bg-[linear-gradient(135deg,#667eea,#764ba2)]`、`text-[#1d1d1f]`、`border-[#eceff5]`、`opacity-80`
- **边框、圆角与阴影**：`border`、`border-0`、`border-[1rpx]`、`border-b-[4rpx]`、`border-transparent`、`rounded-none`、`rounded-lg`、`rounded-xl`、`rounded-full`、`rounded-[32rpx]`、`shadow-none`、`shadow-sm`、`shadow-md`、`overflow-hidden`、`overflow-visible`
- **排版**：`text-xs` ~ `text-2xl`、`text-[22rpx]`、`font-normal`、`font-medium`、`font-semibold`、`font-bold`、`font-extrabold`、`leading-[1.25]`、`text-left`、`text-center`、`text-right`、`truncate`、`line-clamp-2`、`whitespace-nowrap`

### 2. 三态动态样式
任意原语节点均支持：
- `tw`：常态样式；
- `active_tw`：点击按下态样式；
- `conditional_tw`：条件叠加样式列表（如 `[{ when: { path: "$state.active_tab", eq: "rankings" }, tw: "text-[#07c160] font-bold border-b-[#07c160]" }]`），让 Tab 选中态、筛选高亮、状态徽章等 100% 由 JSON 控制。

### 3. 安全与编译红线
- **双端同构校验**：后端保存 JSONB 时校验 `tw` token 合法性，严格拦截 `url(...)`、`expression(...)`、`@import`、`javascript:`、`;`、`{`、`}` 等非法字符。
- **WXSS 零通配符红线**：前端基础骨架 CSS 严禁出现任何 `*` 通配符选择器，必须通过微信官方 `compile_wxss` 零报错校验。

---

## 三、27 个无样式原子原语（Primitives）

前端彻底移除全部业务组件与默认外框，仅保留以下 **27 个纯 SDUI 2.0 通用无样式原语**，所有业务 UI 均由服务端 JSON 组合拼装。白名单的唯一事实源为 `services/sdui_registry.go`，校验器、Schema、MCP 契约与管理台均从该注册表派生，新增原语无需小程序重新提审。

| 分类 | 原语 `type` | 职责与核心 Props |
|---|---|---|
| **布局容器（8）** | `view` | 万能容器（`<View>`），支持 `children`、`tw`、`active_tw`、`conditional_tw`、`action` |
| | `scroll` | 横向 / 纵向滚动容器（`<ScrollView>`），支持 `direction: "x" \| "y"` 与 `children` |
| | `swiper` | 微信原生轮播容器（`<Swiper>`），支持 `children`、`autoplay`、`circular`、`interval`、`indicator_dots` |
| | `for` | **声明式循环渲染**：接收 `items: "{{$data.list}}"`、`template` 与 `empty_node` 一等字段，自动注入 `$item` 与 `$index` |
| | `for_virtual` | `for` 的虚拟滚动增强变体，支持固定/变高行与前缀和二分定位，仅由能力协商放行 |
| | `masonry` | 不等高多列瀑布流：按 `item_heights` 估算高度贪心装列，渲染期零测量 |
| | `sticky_group` | 分组吸顶容器：组头 `position: sticky`，支持页面滚动与容器内滚动两种模式 |
| | `field` | 表单字段包装器：负责标签、必填标记与错误文案，控件本身由 `children` 组合 |
| **内容展示（6）** | `text` | 文本节点（`<Text>`），支持 `content`/`text` 模板绑定、Safe Pipes 与多行截断 |
| | `image` | 图片节点（`<Image>`），统一使用 `src`、`mode`、`lazy_load`、`preview` |
| | `icon` | 内置 40+ 通用矢量/纯 CSS 几何图标（`home`/`back`/`search`/`caret-down`/`play`/`pause`/`star`/`shield`/`upload`/`chart`/`user`/`heart`/`close`/`check` 等），大小颜色由 `tw` 控制 |
| | `webview` | 内嵌网页容器（需租户 `webview` 能力），URL 与样式由协议下发 |
| | `markdown` | 富文本混排：把 Markdown 编译为 `RichText` 节点树，支持标题/列表/引用/代码块/强调/链接/图片 |
| | `progress` | 微信原生进度条（`<Progress>`），支持 `percent`、`stroke_width`、`active_color`、`border_radius` |
| **交互与表单（10）** | `button` | 微信原生按钮（`<Button>`），承载 `label`、`open_type`（`share` / `contact` / `getPhoneNumber`）与普通点击 |
| | `input` | 微信原生单行输入框（`<Input>`），绑定 `state_key`、`placeholder`、`input_type`、`confirm_action` |
| | `textarea` | 微信原生多行文本域（`<Textarea>`），绑定 `state_key`、`placeholder`、`maxlength`、`auto_height`、`show_count` |
| | `picker` | 微信原生选择器（`<Picker>`），支持 `mode: "selector" \| "date" \| "region"`、`range`、`state_key`、`change_action` |
| | `switch` | 微信原生开关（`<Switch>`），绑定 `state_key`、`checked`、`color`、`disabled`、`change_action` |
| | `slider` | 微信原生滑块（`<Slider>`），绑定 `state_key`、`min`、`max`、`step`、`value`、`change_action` |
| | `modal` | 居中弹窗 / 底部抽屉（基于 `<RootPortal>`），由 `visible_key` 控制显隐，内容由 `children` 拼装 |
| | `form` | 表单容器：读取 `$state` 模型执行校验，写回错误字典并派发 `form_submit` 的 `on_valid` / `on_invalid` 链 |
| | `date_range` | 日期区间选择：起止互斥限位并原子写回 `$state`，杜绝 `start > end` 非法区间 |
| | `sortable` | 长按拖拽排序：位移换算目标下标，结果交回 `reorder_list` 动作，保持单一数据源 |
| **媒体与数据可视化（3）** | `video` | 微信原生视频播放器，播放/控制栏/封面全由协议配置 |
| | `canvas_stage` | 受控 Canvas 2D 画布原语，用于局部高性能图形与互动可视化渲染 |
| | `chart` | 通用 Canvas 数据图表（折线/柱状/面积/饼图/环形图），数据与配色全由 JSON 驱动，需 `charts` 能力 |

### 客户端内置能力（一次提审，长期由后端协议驱动）

以下能力**无法通过纯后端或协议调优获得**，必须在客户端内置。内置后，后端只需发布新协议即可生效，不再需要前端提审。

#### 1. `for_virtual` 变高行虚拟列表与锚点保持

固定行高无法表达「横幅 + 普通行 + 空行」这类同模板多行型列表。`for_virtual` 支持用前缀和 + 二分查找做变高虚拟化，1 万条下滚动仍为 `O(log n)`：

```json
{
  "type": "for_virtual",
  "props": {
    "items": "{{$data.rank_list}}",
    "height": "70vh",
    "item_height": "120rpx",
    "item_heights": {
      "default": "120rpx",
      "by_index": ["220rpx", "120rpx"],
      "by_field": {
        "field": "row_type",
        "map": { "banner": "220rpx", "song": "120rpx", "divider": "40rpx" },
        "default": "120rpx"
      }
    },
    "keep_position": "anchor"
  }
}
```

- 行高优先级：`by_index` > `by_field` > `default` > `item_height` > 客户端默认值。
- `keep_position: "anchor"` 时，头部插入、行高变化都钉住当前视口顶部那一行；缺省 `reset`（列表变短自动回顶，兼容切榜）。
- 行高必须与模板实际渲染高度一致，否则会出现占位缝隙或遮挡。

#### 2. `chart.render_mode`

Canvas 2D 自基础库 2.9.0 起支持同层渲染，图表默认直绘，不再把位图经 `setData` 下发给视图层（单 key 曾达 90KB）：

- `"render_mode": "canvas"`（默认）：同层直绘，桥接零位图流量，热区浮层可正常覆盖。
- `"render_mode": "image"`：旧版位图兜底，仅在极老基础库下使用。
- 画布物理像素自动收敛到 1365×1365 以内，规避部分安卓机型 Canvas 过大崩溃。

#### 3. 页面级状态占位 `page.states`

骨架屏、错误态、空态不再硬编码在客户端，可由协议声明：

```json
{
  "states": {
    "loading": [{ "type": "view", "tw": "h-[180px] bg-white/60 rounded-xl" }],
    "error": [{ "type": "text", "props": { "content": "加载失败，请重试" } }],
    "empty": [{ "type": "text", "props": { "content": "暂无内容" } }]
  }
}
```

未声明某个状态时回落到客户端内置占位。错误态积木内可挂标准 `action`（如 `retry`）完成重试。

#### 4. setData 桥接性能遥测

小程序没有 setData 面板，客户端内置采样探针，按页面采样率上报 `sdui_perf_page` / `sdui_perf_data` / `sdui_perf_setdata`：
统计每次提交的 **key 数**、**近似字节数**、**单次峰值**与**同步耗时**。切榜卡顿的根因（key 太多 vs 单个值太大）可直接从线上实时日志区分。

#### 5. 增强原语的运行时契约

新增原语全部是「无样式原子能力」，外观仍由 `tw` / `active_tw` / `conditional_tw` 决定；客户端只固化交互语义，因此服务端可自由重组业务表单、瀑布流与分组列表。

- **`markdown`**：`content`（别名 `text` / `source`）经受控解析器编译为 `RichText` 节点，支持标题、有序/无序列表、引用、代码块、粗斜体、删除线与链接/图片；`allow_images`、`allow_links` 默认开启，可单独关闭；超长文本硬截断 5 万字符，避免异常协议阻塞渲染线程。
- **`form` + `field`**：`form.props.state_key` 指向表单模型（支持 `a.b` 嵌套路径），`rules` 为字段规则数组（`required` / `min` / `max` / `min_length` / `max_length` / `pattern` / `type`）；校验结果写回 `errors_key`（缺省 `<state>_errors`）与 `valid_key`（缺省 `<state>_valid`），字段通过 `field.props.error_key` 自动读取错误文案。`validate_on` 支持 `change` / `blur` / `submit`（默认 `submit`）。
- **`form_submit` 动作**：读取表单模型并逐字段校验；失败时写回错误字典并派发 `on_invalid`，成功时派发 `on_valid`，两条链同样支持 `condition`、`confirm` 与递归深度守卫。
- **`masonry`**：`items` + `template`，`columns`（默认 2）+ `gap` + `item_height` 给出装列参数；条目可用 `height_field` 指定自身高度字段，客户端按估算高度贪心装列，渲染期零测量，列高误差不触发二次布局。
- **`sticky_group`**：`groups`（或 `items`）+ `header_template` + `item_template`，组头默认 `position: sticky`，`sticky_top` 控制吸顶偏移；`scroll: true` 时切换为容器内滚动（`height` 生效），否则跟随整页滚动。
- **`date_range`**：`start_key` / `end_key` 双状态键，`min` / `max` 限定可选范围；起止互斥限位并原子写回，起点晚于终点时自动顺延另一端，保证 `start <= end` 恒成立；变更后派发 `change_action`，事件载荷携带 `{ start, end, role, value }`。
- **`sortable`**：`items` + `template`，`item_height` + `item_gap` 换算目标下标，`long_press_ms`（默认 300ms）进入拖拽；拖拽结束派发 `reorder_list`，`auto_reorder: true` 且给出 `state_key` 时直接就地重排状态。拖拽/手势结束后的短窗口内屏蔽子模板点击，避免「拖完误触跳转」。
- **`progress`**：`percent` / `show_info` / `stroke_width` / `active_color` / `background_color` / `border_radius`，百分比自动收敛到 `0–100`。

### 典型拼装示例（居中三 Tab + 左侧日期，0 前端 CSS）
```json
{
  "id": "rank_header",
  "type": "view",
  "tw": "relative flex items-center justify-center min-h-[52rpx] mb-[10rpx]",
  "children": [
    {
      "id": "rank_date_picker",
      "type": "picker",
      "props": { "mode": "date", "state_key": "rank_date" },
      "tw": "absolute left-[0] top-[50%] -translate-y-1/2 flex items-center gap-[4rpx] z-[2]",
      "children": [
        { "id": "rank_date_txt", "type": "text", "props": { "content": "{{$state.rank_date}}" }, "tw": "text-[23rpx] text-[#333333]" },
        { "id": "rank_date_icon", "type": "icon", "props": { "name": "caret-down" }, "tw": "w-[12rpx] h-[12rpx] text-[#666666]" }
      ]
    },
    {
      "id": "rank_tabs_for",
      "type": "for",
      "props": { "items": "{{$state.main_tabs}}" },
      "tw": "w-full flex items-center justify-center",
      "template": {
        "id": "rank_tab_item",
        "type": "view",
        "tw": "px-[16rpx] py-[8rpx] border-b-[4rpx] border-transparent",
        "conditional_tw": [
          { "when": { "path": "$state.active_tab", "eq": "$item.value" }, "tw": "border-b-[#07c160]" }
        ],
        "action": { "type": "set_state", "payload": { "key": "active_tab", "value": "$item.value" } },
        "children": [
          {
            "id": "rank_tab_label",
            "type": "text",
            "props": { "content": "{{$item.label}}" },
            "tw": "text-[27rpx] text-[#666666] font-medium",
            "conditional_tw": [
              { "when": { "path": "$state.active_tab", "eq": "$item.value" }, "tw": "text-[#07c160] font-bold" }
            ]
          }
        ]
      }
    }
  ]
}
```

---

## 四、数据绑定、26 Safe Pipes、17 条件操作符与动作桥接

### 1. 声明式作用域（必须带 `$` 前缀）
- `$data.*`：页面级声明式数据源（`page.data_sources`）拉取结果；
- `$state.*`：页面局部交互状态；
- `$app.*`：跨页面全局状态（如背景音频播放进度、当前曲目、队列）；
- `$query.*`：路由查询参数；
- `$item` / `$index` / `$rank`：`for` 循环项、索引与排名；
- `$env.*`：运行时环境信息（平台、屏幕尺寸、安全区、客户端版本等）；
- `$storage.*`：按租户（`app_id`）隔离的本地持久化缓存实时快照（由 `storage_set` / `storage_remove` 自动同步更新）。

### 2. 26 个受控只读 Safe Pipes（无 `eval`，双端同构）
| 分类 | 管道清单 |
|---|---|
| **数值与货币（5）** | `format_wan`、`format_number`、`format_currency`、`format_duration`、`date_diff_days` |
| **日期与时间（2）** | `format_date`、`relative_time` |
| **文本处理（5）** | `mask_phone`、`trim`、`upper`、`lower`、`replace` |
| **四则运算（4）** | `add`、`sub`、`mul`、`div` |
| **集合与对象（10）** | `sort_by`、`length`、`count`、`join`、`join_field`、`default`、`map_label`、`pick_key`、`slice`、`filter_eq` |

### 3. 17 个受控条件操作符（`visible_when` / `conditional_tw` / `action.condition`）
- **逻辑组合（3）**：`and`、`or`、`not`
- **值比较（7）**：`eq`、`neq`、`in`、`exists`、`gt`、`gte`、`lt`、`lte`（共 8 个比较符 + 3 个逻辑符 = 11 个基础符）
- **字符串与集合（6）**：`contains`、`starts_with`、`ends_with`、`empty`、`length_gt`、`length_lte`

### 4. 纯 SDUI 2.0 微信原生能力映射表（Action Bridge）
所有动作均支持 `condition`、`confirm`、`require_auth` 与链式回调 `on_success` / `on_error` / `on_accept` / `on_reject` / `on_complete`（带最大递归深度守卫防止自环）：

| 能力域 | 纯 2.0 标准 Action 类型 |
|---|---|
| **路由导航** | `navigate`（支持 `route_map` 条件分流）、`redirect`、`relaunch`、`back`、`open_webview`、`open_miniprogram`、`refresh` |
| **状态与列表** | `set_state`、`toggle_state`、`reset_state`、`batch_state`、`set_app_state`、`append_list`、`prepend_list`、`update_list_item`、`remove_list_item`、`reorder_list`、`form_submit`、`show_error_state`、`show_empty_state`、`show_loading_state`、`reset_block_state` |
| **本地缓存** | `storage_set`、`storage_get`、`storage_remove`（租户隔离，自动同步 `$storage`） |
| **网络与文件** | `request`（走 BFF 代理 + 上游加解密/JWT + 请求头安全过滤）、`choose_media`、`upload_file`、`download_file`、`preview_image`、`save_image` |
| **背景音频** | `audio_play`、`audio_pause`、`audio_resume`、`audio_stop`、`audio_toggle`、`audio_next`、`audio_prev`、`audio_seek`、`audio_queue`、`audio_control` |
| **系统与交互** | `toast`、`confirm`、`action_sheet`、`show_loading`、`hide_loading`、`delay`、`copy_text`、`vibrate`、`scan_code`、`open_location`、`make_phone_call`、`page_scroll_to`、`set_navigation_bar`、`open_setting`、`open_policy` |
| **商业与微信** | `wechat_login`、`bind_phone`、`request_payment`、`subscribe_message`（保留同步手势栈）、`open_customer_service`、`share` |

---

## 五、系统壳层、隐私合规闭环与交付门禁标准

1. **自定义导航栏（`AppleNavbar`）**：
   - 基于 `wx.getMenuButtonBoundingClientRect()` 精确读取 `menu.top` 与 `menu.height`，保证左侧胶囊、标题与右侧微信原生胶囊共享同一水平中线。
   - **一级首页 / 底部 Tab 根页**：无左侧胶囊；**直达非首页（无返回栈）**：等高单 `⌂` Home 图标胶囊；**二级有返回栈页**：等高 `< | ⌂` 双图标胶囊。
2. **微信隐私保护弹窗 `<RootPortal>` 闭环**：
   - `app.config.ts` 默认开启 `"__usePrivacyCheck__": true`；
   - 运行时监听 `wx.onNeedPrivacyAuthorization`，通过 `<RootPortal>` 渲染全局隐私授权弹窗，挂载 `<Button openType="agreePrivacyAuthorization">`，确保剪贴板、相册保存、手机号等隐私接口在首次触发时完成合规授权闭环并自动续跑原操作。
3. **协议版本协商与轻量化能力头**：
   - 所有小程序请求统一携带 `X-SDUI-Version: 2.0` 与精简后的纯 2.0 `X-Client-Capabilities`。
4. **强制验收门禁**：
   - 后端：`go test -count=1 ./...`、`go build ./...` 与 `go build -tags pro ./...` 全部通过；
   - 前端：`pnpm --dir minifront run type-check`、`test:sdui`、双模式 `build:weapp` 零报错；
   - 微信官方编译器：`wechatide -c Antigravity compile_wxss --project <minifront/dist> --file-path common.wxss` 必须 `success: true`（0 报错）；
   - 真机验收：注入有效业务会话实拍核心页面，逐张核对满数据、对齐、首屏密度与交互链路。
