# 歌推推（GTT）数据中心 18 页前后端全量盘点规格书

> 本文档严格依据原版前端 `C:\Users\Admin\Desktop\projects\gtt\gtt` 与原版后端 `C:\Users\Admin\Desktop\projects\gtt\gtt_bk` 源码逐行盘点生成，覆盖全部 18 个数据中心页面及全局安全通信基线。严禁包含任何管理员 Token 或明文密钥。

---

## 0. 全局通信协议、安全门禁与公共约定

### 0.1 传输加密与请求头约定（`utils/request.js` + `routers/secure_payload_middleware.go`）
- **加密方式**：所有 `/mini/*` 与 `/mini_analysis/*` 接口均强制走 XXTEA 加密信封（`SecureMiniPayloadMiddleware`）。
- **请求方法转换**：前端调用 `method: 'GET'` 时，实际 HTTP 传输方法自动转为 `POST`，并附加请求头 `X-GTT-Method: GET` 与 `X-GTT-Encrypted: 1`；请求参数通过 `securePayload.encryptObject(data, cryptoKey)` 加密后置于 Request Body。
- **鉴权头**：已登录态携带 `Authorization: Bearer <jwt_token>`；后端 `/mini_analysis/u/*` 路由组挂载 `jwtToken.SidAndJwtMiddleware` + `jwtToken.TokenToUserUidMiddleware`。
- **响应解密**：响应体必须满足 `{ encrypted: true, payload: "<base64>" }`，前端调用 `securePayload.decryptEnvelope` 解密；若解密失败或缺少信封则提示 `请求异常，请稍后重试`。
- **安全下载链接**：文件下载使用 `wx.downloadFile`，URL 形如 `<baseUrl><path>?secure_payload=<encodeURIComponent(JSON.stringify(encryptedPayload))>`。

### 0.2 全局业务错误码与门禁拦截
- **`code === 1101`（未绑定手机号）**：弹窗提示「需要绑定手机号」，确认后跳转 `/pages/loginPage/index?bindPhone=1`。
- **`code === 1001`（分析次数已用完）**：弹窗提示「今日分析次数已用完，升级VIP可享受无限次分析」，确认后触发 `app.showCustomerServiceModal()`。
- **HTTP `401`**：清除本地 `token`，尝试调用 `app.ensureMusicLogin()` 静默重登并自动重试一次（`retryOnUnauthorized: false`）。
- **前端准入工具（`utils/analysisAccess.js`）**：`ensureDataAnalysisAccess(page, onAllowed)` 检查 `app.globalData.userInfo.tel_phone` 是否非空；未绑定则 Toast `请先绑定手机号` 并跳转 `/pages/loginPage/index?bindPhone=1`。

### 0.3 公共订阅消息模板 ID
- **长任务完成提醒模板 ID**：`G-RAhH9DoKyAXS8X92w0j9EcCFzMR2-CBpmTBNi6dfU`（通过 `POST /mini_analysis/u/task_complete/add_auth` 上报授权）。

---

## 1. `pages/index/index`（数据分析首页）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/index/index`
- **导航栏标题**：`歌推推`
- **入参 Query**：
  - `tab`（可选）：传入 `custom_ranks` 时自动切至「定制榜」主 Tab。
  - `rank_id`（可选）：URL 编码的定制榜 ID，进入后自动定位并加载该定制榜。

### (2) 区域布局与视觉组件
1. **顶部搜索栏（`.search-bar.card`）**：左侧搜索类型选择器（下拉箭头）+ 中间输入框（`placeholder="请输入 ID 或粘贴歌曲链接"` + 清除按钮 `✕`）+ 右侧「分析」按钮；点击类型选择器弹出模态面板 `.search-type-modal`。
2. **歌手盾入口卡片（`.artist-shield-card`）**：左侧 `🛡️ 歌手盾 / 实时监控保护歌手数据`，右侧状态徽章（`正常`/`异常`）+ 箭头 `›`。
3. **数据更新提示条（`.tips`）**：`数据{{rankingUpdateTime}}更新, 数据来源于系统预测, 仅供参考`（默认 `每日10点`）。
4. **快捷入口栏（`.quick-access`）**：3 等分图标入口：「我的收藏」、「溯源报告」、「我的数据服务」。
5. **主 Tab 栏（`.tab-wrap`）**：左侧日期选择器（仅 `activeTab === 'rankings'` 显示）+ 右侧主 Tab（`排行榜`、`歌单`、`定制榜`）。
6. **排行榜内容区（`activeTab === 'rankings'`）**：
   - 横向滚动子榜单 Tab（`scroll-view`）。
   - 歌曲列表卡片（`.ranking-list.card`）：表头「预估昨日/整天播放量」、歌曲行（排名、歌名、歌手、预估播放量）、超过 20 条时底部「显示全部 ▼ / 收起 ▲」。
   - 流量分布柱状图卡片（`ec-canvas#traffic-chart`）或非 VIP 锁屏提示卡片（`.vip-tip.card`）。
7. **歌单内容区（`activeTab === 'playlists'`）**：
   - 达人/非达人筛选条（`达人 N` / `非达人 M`）。
   - 歌单列表卡片：表头「昨日播放量增量」、歌单行（封面、歌单名、创建者、前 3 个标签、增量）。
8. **定制榜内容区（`activeTab === 'custom_ranks'`）**：
   - 横向滚动定制榜子 Tab。
   - 定制榜元信息卡片（`.custom-rank-meta.card`）：名称、历史日期选择器（或静态数据日期）、条件摘要、总数/已加载数/上限、有效期。
   - 分页分片渲染的歌单列表（`customRankPages` 二维数组）+ 底部「加载更多」/「已展示全部」。
9. **公共组件**：`ec-canvas`、`customer-service-modal`（标题 `申请开通VIP`）。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **主 Tab（`activeTab`）**：默认 `'rankings'`；可选 `'rankings'`（排行榜）、`'playlists'`（歌单）、`'custom_ranks'`（定制榜，仅 `customRanks.length > 0` 显示）。
- **搜索类型（`searchType`）**：默认 `'歌曲'`；基础选项 `['歌曲', '歌单']`，按权限动态追加 `'歌手'`、`'用户歌单'`。
- **排行榜日期选择器（`selectedDate`）**：默认当天（若当前小时 `< rankingUpdateHour` 默认 10 点，则默认且最大可选为昨天）；`end="{{currentDate}}"`；切换日期触发 `fetchRankingData(selectedDate)`。
- **排行榜子 Tab（`activeRankingTab`）**：默认优先选中 `'飙升榜'`，否则取第一个榜单；列表默认展示前 20 条（`showAll: false`）。
- **歌单分类筛选（`playlistRankType`）**：默认 `'unofficial'`（达人），可切换 `'official'`（非达人）；依据 `util.isPlatformOwnedPlaylistName(create_user_name)` 归类。
- **定制榜子 Tab & 日期**：默认选中 `pendingCustomRankId` 或 `customRanks[0]`；每页 `page_size=50`，触底（`onReachBottom`）或点击按钮分页加载；仅 `activeCustomRank.allow_date_switch === true` 时允许通过 `picker` 切换历史日期（`end="{{customRankLatestDate}}"`）。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **搜索「分析」按钮**：校验非空后跳转：
  - `歌曲` → `/pages/searchResultPage/index?query=<encodeURIComponent(query)>`
  - `歌单` → `/pages/playlistPage/index?query=<encodeURIComponent(query)>`
  - `歌手` → 先调用 `wx.requestSubscribeMessage([TASK_COMPLETE_TEMPLATE_ID])`（用户同意则 `POST /mini_analysis/u/task_complete/add_auth`），再跳转 `/pages/artistSearchPage/index?query=<encodeURIComponent(query)>`
  - `用户歌单` → 同上先请求订阅授权，再跳转 `/pages/userSearchPage/index?query=<encodeURIComponent(query)>`
- **快捷入口**：
  - `我的收藏` → `/pages/myFavorites/index`
  - `溯源报告` → `/pages/songTracePage/index`
  - `我的数据服务` → 校验 `ensureDataAnalysisAccess` 后跳转 `/pages/analysisProfile/index`
- **歌手盾卡片** → `/pages/artistShield/index`
- **排行榜歌曲行** → `/pages/searchResultPage/index?query=<song_id>`
- **歌单/定制榜行** → `/pages/playlistPage/index?id=<playlist_id>`
- **非 VIP「申请开通VIP」** → 打开 `customer-service-modal`。
- **分享**：`onShareAppMessage` 路径 `/pages/index/index`，标题 `歌推推 - 专业的音乐推广数据分析平台`。

### (5) 权限门禁与显隐条件
- **页面准入**：`onLoad` / `onShow` 均调用 `analysisAccess.ensureDataAnalysisAccess`，未绑定手机号强制跳转绑定页。
- **搜索类型动态权限**：遍历 `userInfo.access_list`（未过期且已生效）：
  - `artist_data_analysis` → 解锁「歌手」搜索类型。
  - `user_playlist_data_analysis` → 解锁「用户歌单」搜索类型。
- **歌手盾卡片**：`hasArtistShield` 为 `access_list` 中存在有效 `artist_shield` 权限时显示。
- **流量分布图表**：`trafficDistributionData[activeRankingTab] && isVip` 显示柱状图；否则显示非 VIP 锁屏卡片。
- **定制榜主 Tab**：`customRanks.length > 0` 时显示；若刷新后变为空且当前正在定制榜 Tab，自动回退至 `rankings`。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/rank_list`（XXTEA，公开）：
   - 入参：`date`（可选，`YYYY-MM-DD`）。
   - 返回：`rank_list`（Map：`榜单名 -> [{ song_id, song_name, artist_names: [{ name }], data: { total, top_list, search, alg, auto, playlist, other } }]`）、`traffic_distribution`（Map：`榜单名 -> { top_list, search, alg, auto, playlist, other, total }`）。
   - 格式化：`artist_names` 用 `' / '` 拼接；`data.total` 用 `util.wanFormat()` 格式化，无值显示 `'N/A'`。
2. `GET /mini_analysis/playlist/top_increment`（XXTEA，公开）：
   - 返回：`data: [{ playlist_id, name, avatar, increment, create_user_name, tags }]`。
   - 格式化：`increment` 用 `util.wanFormat()`；`tags` 取前 3 个 `' / '` 拼接；平台官方创建者显示 `'平台歌单'`，其余脱敏外部平台名。
3. `GET /mini_analysis/u/custom_playlist_ranks`（XXTEA + JWT）：
   - 入参：`include_all`（本页传空/false，仅取有效榜）。
   - 返回：`ranks: [{ rank_id, name, description, condition_summary, metric_label, allow_date_switch, max_limit, expire_time, condition: { sort_by } }]`、`active_count`、`latest_date`。
   - 格式化：`description`/`condition_summary` 将外部平台词替换为 `'平台'`。
4. `GET /mini_analysis/u/custom_playlist_ranks/data`（XXTEA + JWT）：
   - 入参：`rank_id`、`page`、`page_size`（50）、`date`（仅 `allow_date_switch` 时携带）。
   - 返回：`items: [{ rank, playlist_id, name, avatar, create_user_name, tags, metric_value, increment, subscribed_increment, yesterday_play_count }]`、`total`、`page`、`has_more`、`data_date`、`latest_date`、`metric_label`。
   - 格式化：主指标 `metric_value` 用 `util.wanFormat()`；副指标按 `sort_by` 分别显示 `日增 X`（`play_count`/`subscribed_count`）或 `总播 X`（默认）。
5. `GET /mini_analysis/u/artist_shield/summary_report`（XXTEA + JWT + `artist_shield`）：仅拉取 `is_abnormal` 驱动徽章状态。
6. `POST /mini_analysis/u/task_complete/add_auth`（XXTEA + JWT）：上报长任务订阅授权。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载数据...`、`正在加载定制榜数据...`、`正在加载更多...`；切换排行榜日期时显示 `wx.showLoading('加载中...')`。
- **空态**：歌单全空 `暂无歌单数据`；分类筛选空 `当前分类暂无歌单数据`；定制榜空 `当前条件下暂无歌单数据`。
- **错误提示**：`榜单加载失败`、`歌单加载失败`、`定制榜加载失败`（或后端 `detail`/`message`）；搜索为空提示 `请输入搜索内容`。

### (8) 对应最终态截图槽位
- `01-datacenter-index-rankings.png`（数据分析首页-排行榜与流量分布）
- `01-datacenter-index-playlists.png`（数据分析首页-歌单增量榜）
- `01-datacenter-index-custom-ranks.png`（数据分析首页-定制榜）

---

## 2. `pages/analysisProfile/index`（我的数据服务）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/analysisProfile/index`
- **导航栏标题**：`数据服务`
- **入参 Query**：无。

### (2) 区域布局与视觉组件
1. **用户信息卡片（`.user-card`）**：头像（默认 `/images/profile.png`）+ 用户名（`display_name || nick_name || tel_phone || '已登录'`，未登录显示 `未登录`）。
2. **服务状态总览卡片（`.service-status-card`）**：标题「服务状态」+ 右上角「专属客服 ›」+ 7 项服务清单（VIP、歌手盾、歌手数据分析、用户歌单分析、定制歌单榜、溯源报告、歌单数据导出），每项含名称、状态标签、说明、右侧操作文案（`申请开通`/`联系客服`/`联系客服配置`/`申请增加次数`）。
3. **VIP 会员卡片（`.vip-card`）**：状态徽章（`VIP有效`/`未开通`），有效时展示开始/结束时间，否则显示 `暂无VIP权限`。
4. **我的权限卡片（`.access-card`）**：遍历 `accessList`，每项展示中文权限名、状态（`有效`/`已过期`）、开始/结束时间。
5. **我的定制歌单榜卡片（`.custom-rank-card`）**：有效数徽章 + 定制榜列表（名称、状态、条件摘要、「支持历史日期切换」标签、起止时间、有效项底部「进入该定制榜 ›」）。
6. **溯源报告卡片（`.trace-report-card`）**：剩余次数徽章 + 最近 5 条报告（歌名、日期与命中歌单数、过期时间、状态标签、可下载时显示「下载」按钮）。
7. **歌单数据导出卡片（`.playlist-export-card`）**：剩余次数徽章 + 最近 5 条导出（名称、日期与歌曲条数、过期时间、状态标签、可下载时显示「下载」按钮）。
8. **未登录遮罩（`.global-mock-mask`）与底部「立即登录」按钮**：`!isLoggedIn` 时覆盖权限区域，提示「这是模拟信息 / 登录后查看真实权限」。
9. **公共组件**：`customer-service-modal`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- 无 Tab/筛选器；溯源报告与歌单导出列表均截取最近 5 条（`slice(0, 5)`）。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **「专属客服」/ 7 项服务行**：已登录时打开 `customer-service-modal`（标题动态取 `item.contactTitle` 或 `专属客服`）；未登录跳转 `/pages/loginPage/index?bindPhone=1`。
- **定制榜行点击**：若 `isValid` 为真，优先复用页面栈中的 `pages/index/index` 调用 `openCustomRankFromProfile(rankId)` 并 `wx.navigateBack`，否则 `wx.navigateTo('/pages/index/index?tab=custom_ranks&rank_id=...')`；失效项提示 `该定制榜当前未生效或已过期`。
- **溯源报告行点击**：`canDownload`（`status === 'ready'`）时跳转 `/pages/songTraceReportDetail/index?report_id=<report_id>`；否则 Toast 提示状态或 `error_msg`。
- **溯源报告「下载」按钮**：调用 `api.downloadSongTraceReport(report_id)` 并 `wx.openDocument({ filePath, fileType: 'json' })`。
- **歌单导出行点击**：`canDownload` 时跳转 `/pages/playlistExportDetail/index?report_id=<report_id>`。
- **歌单导出「下载」按钮**：调用 `api.downloadPlaylistExportReport(report_id)` 并 `wx.openDocument({ filePath, fileType: 'json' })`。
- **未登录遮罩 / 登录按钮**：跳转 `/pages/loginPage/index?bindPhone=1`。

### (5) 权限门禁与显隐条件
- **页面准入**：`onLoad`/`onShow` 调用 `analysisAccess.ensureDataAnalysisAccess`。
- **VIP 有效判定**：`userInfo.is_vip && userInfo.vip_expire_time && now < new Date(vip_expire_time)`。
- **权限名称映射**：`artist_data_analysis -> 歌手数据分析`、`user_playlist_data_analysis -> 用户歌单数据分析`、`song_source_analysis -> 歌曲溯源`、`artist_shield -> 歌手盾`。
- **定制榜状态映射**：`valid -> 有效`、`not_started -> 未生效`、`expired -> 已过期`、`disabled -> 已停用`。
- **报告状态映射**：`ready -> 已生成(canDownload: true)`、`running -> 生成中`、`failed -> 生成失败`。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini/u/info`（经 `app.requireLogin` 调用，XXTEA + JWT）：返回 `avatar_url`、`display_name`、`nick_name`、`tel_phone`、`is_vip`、`vip_start_time`、`vip_expire_time`、`access_list: [{ name, start_time, expire_time }]`。
2. `GET /mini_analysis/u/song_trace_report/status`（XXTEA + JWT）：返回 `available_report_count`、`reports: [{ report_id, song_id, song_name, date, dates, playlist_source_count, status, error_msg, created_at, expire_time }]`。
3. `GET /mini_analysis/u/playlist_export/status`（XXTEA + JWT）：返回 `available_export_count`、`reports: [{ report_id, playlist_id, name, date, dates, item_count, status, error_msg, created_at, expire_time }]`。
4. `GET /mini_analysis/u/custom_playlist_ranks?include_all=1`（XXTEA + JWT）：返回 `ranks`（含未生效/已过期/已停用）、`active_count`、`latest_date`。
5. `GET /mini_analysis/u/song_trace_report/download` & `GET /mini_analysis/u/playlist_export/download`（安全下载链接 + JWT）。
6. `POST /mini/kf_info`（XXTEA，公开）：返回客服二维码与微信号。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **空态**：`暂无VIP权限`、`暂无权限`、`暂无定制歌单榜`、`近30天暂无溯源报告`、`近30天暂无歌单数据导出`。
- **错误提示**：打开 JSON 失败提示 `文件已下载，当前微信版本不支持直接打开`。

### (8) 对应最终态截图槽位
- `02-analysis-profile.png`（我的数据服务页）

---

## 3. `pages/promotionPage/index`（热歌推广）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/promotionPage/index`
- **导航栏标题**：继承全局 `歌推推`
- **入参 Query**：无。

### (2) 区域布局与视觉组件
1. **横向滚动 Tab 栏（`.tabs-scroll`）**：展示各推广渠道 Tab。
2. **图文混排内容卡片（`.content-panel.card`）**：标题 `tabsData[activeTab].title` + 遍历 `content_items`，支持 `type === 'text'` 文本段落与 `type === 'image'` 自适应宽度图片（支持长按菜单与懒加载）。
3. **联系专属客服卡片（`.customer-service-panel.card`）**：仅 `customerServiceInfo.img || customerServiceInfo.wx` 时显示，含客服二维码图片（支持长按识别）与可点击复制的微信号。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **Tab（`activeTab`）**：默认 `0`；后端返回按 `order` 升序排列的激活 Tab 列表；兜底默认 6 个 Tab：`["抖音", "快手", "音乐平台", "QQ音乐", "汽水音乐", "酷狗音乐"]`。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **微信号点击（`copyWechatId`）**：调用 `wx.setClipboardData` 复制 `customerServiceInfo.wx`，成功 Toast `复制成功`，失败 Toast `复制失败`。
- **分享**：`onShareAppMessage` 路径 `/pages/promotionPage/index`，标题 `歌推推-专业的音乐推广数据分析平台`；支持 `onShareTimeline`。

### (5) 权限门禁与显隐条件
- 无登录/手机号/VIP 门禁，公开可访问。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini/promotion/config`（XXTEA，公开）：
   - 返回：`{ code: 0, msg: "success", data: { tabs: [{ tab_name, title, content_items: [{ type, content, url }], order, is_active }] } }`。
2. `POST /mini/kf_info`（XXTEA，公开）：
   - 返回：`{ img, wx }`（二维码地址/Base64 与微信号）。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`加载中...`（`.loading-container`）。
- **容错兜底**：接口异常或非 `code === 0` 时自动降级使用前端硬编码 `useDefaultConfig()`。

### (8) 对应最终态截图槽位
- `03-promotion-page.png`（热歌推广页）

---

## 4. `pages/searchResultPage/index`（单曲分析结果）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/searchResultPage/index`
- **导航栏标题**：继承全局 `歌推推`
- **入参 Query**：
  - `query`（必填）：歌曲 ID、分享链接或含 ID 的分享文本，进入后经 `util.parseNetEaseId(decodeURIComponent(query))` 解析出 `song_id`。

### (2) 区域布局与视觉组件
1. **未登录提示条（`loginTipBar`）**：`showMockData === true` 时吸顶展示。
2. **歌曲主卡片（`.song-card.card`）**：右上角收藏图标（`favorited.png`/`favorite.png`）、歌名、可点击歌手名列表（` / ` 分隔）、`{{dayLabel}}预估播放量`（`今日`/`昨日`/`上次`）与数值。
3. **数据来源卡片（`.source-list.card`）**：6 项来源明细（榜单、搜索、算法、主动、歌单、其他）；未登录时覆盖 `dataMask` 模糊遮罩。
4. **高级数据分析卡片（`.chart-section.card`）**：图表预览图 `echarts.png` + VIP/非 VIP 提示文案 + 双按钮（「查看详细图表」或「申请开通VIP」+「分享给好友」）。
5. **歌曲溯源卡片（`.trace-section.card`）**：`hasTraceAccess` 为真时展示，含「查看歌曲溯源」按钮。
6. **公共组件**：`customer-service-modal`（标题 `申请开通VIP`）、`loginTipBar`、`dataMask`、`loginBottomButton`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- 无 Tab/筛选器；`dayLabel` 根据 `data.dt` 自动判定为 `'今日'`、`'昨日'` 或 `'上次'`。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **收藏按钮（`toggleFavorite`）**：调用 `addFavorite('song', song_id)` / `removeFavorite('song', song_id)`。
- **歌手名点击（`navigateToArtist`）**：若有 `artist_data_analysis` 权限则先请求 `TASK_COMPLETE_TEMPLATE_ID` 订阅授权，再通过 `util.navigateToArtistSearch(artistId, this)` 跳转 `/pages/artistSearchPage/index`。
- **「查看详细图表」（`navigateToChartPage`）**：VIP 用户先请求 `TASK_COMPLETE_TEMPLATE_ID` 订阅授权，再跳转 `/pages/searchChartPage/index?id=<song_id>`；非 VIP 打开客服弹窗。
- **「查看歌曲溯源」（`navigateToTracePage`）**：跳转 `/pages/songTracePage/index?song_id=<song_id>`。
- **「分享给好友」**：`open-type="share"`，`onShareAppMessage` 路径 `/pages/searchResultPage/index?query=<query>`。

### (5) 权限门禁与显隐条件
- **页面准入**：`onLoad` 调用 `analysisAccess.ensureDataAnalysisAccess`。
- **未登录降级**：无 `token` 时加载 `mockData.getMockSongDetail()`，显示 `loginTipBar`、`dataMask`、`loginBottomButton`；登录态恢复后 `onShow` 自动拉取真实数据。
- **VIP 门禁**：`isVip` 控制「查看详细图表」与「申请开通VIP」切换。
- **溯源入口**：登录后 `handleAuthSuccess` 中将 `hasTraceAccess` 置为 `true`（所有已登录用户可见，实际次数在溯源页校验）。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/analyze_song`（XXTEA + JWT + `AnalysisLimitMiddleware` 次数限制）：
   - 入参：`query`（歌曲 ID）。
   - 返回：`song_id`、`song_name`、`artist_names: [{ id, name }]`、`data: { dt, total, top_list, search, alg, auto, playlist, other }`。
   - 格式化：`data.total` 保留 1 位小数（`toFixed(1)`）；6 项来源值用 `util.wanFormat()` 格式化。
2. `GET /mini_analysis/u/favorite/is`、`POST /mini_analysis/u/favorite/add`、`POST /mini_analysis/u/favorite/remove`（`type: 'song'`）。
3. `POST /mini_analysis/u/task_complete/add_auth`。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载歌曲详情...`。
- **空态 / 错误态**：缺参 `参数错误` / `缺少查询参数`；无数据 `未找到相关歌曲信息。请检查歌曲ID是否正确。`；接口失败 Toast `分析失败，请检查输入`。

### (8) 对应最终态截图槽位
- `04-search-result-page.png`（单曲分析结果页）

---

## 5. `pages/searchChartPage/index`（单曲趋势图表）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/searchChartPage/index`
- **导航栏标题**：`高级数据分析`
- **入参 Query**：
  - `id`（必填）：歌曲 ID（`song_id`）。

### (2) 区域布局与视觉组件
1. **歌曲信息卡片（`.song-card.card`）**：歌名 + 可点击歌手名列表。
2. **日期区间选择卡片（`.date-picker-card.card`）**：开始时间 `picker` + 「至」+ 结束时间 `picker`。
3. **数据统计卡片（`.statistics-card.card`）**：总播放量（独占一行）+ 2x2 宫格（总到账、到账率、平均播放量、平均到账率）。
4. **播放量增量趋势折线图（`ec-canvas#line-chart`）**：平滑绿色面积折线图（`#07c160`）。
5. **歌曲趋势明细卡片（`.trend-wrapper.card`）**：仅 `trendList.length > 0` 显示；按日展示日期、健康分等级、健康分、6 项指标（播放、收藏、分享、粉丝播放、完播率、复播率）、标签列表、趋势解读文案（`interpret`）。
6. **播放来源分布柱状图（`ec-canvas#bar-chart`）**：汇总区间内 6 项来源（榜单、搜索、算法、主动、歌单、其他）的柱状图（`#5470c6`）。
7. **非 VIP 拦截卡片（`.vip-prompt-card.card`）**：展示 `echarts.png` 与「申请开通VIP」按钮。
8. **公共组件**：`ec-canvas`、`customer-service-modal`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **日期区间默认值**：`endDate = 昨天`、`startDate = 7天前`、`maxDate = 昨天`。
- **日期校验规则**：开始不能晚于结束、结束不能早于开始、跨度不能超过 365 天；变更后立即重新请求 `getSongDetail`。
- **图表排序**：后端返回 `data` 为 `dt` 降序，折线图渲染前执行 `slice().reverse()` 转为升序；X 轴截取 `MM-DD`。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **歌手名点击（`navigateToArtist`）**：有 `artist_data_analysis` 权限时先请求 `TASK_COMPLETE_TEMPLATE_ID` 订阅授权，再跳转歌手分析页。
- **「申请开通VIP」**：打开 `customer-service-modal`；非 VIP 进页 2 秒后亦自动弹出客服弹窗。
- **分享**：`onShareAppMessage` 路径 `/pages/searchChartPage/index?id=<query>`。

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess` + `app.requireLogin`。
- **VIP 强门禁**：`canViewSongDetail = isVip`；非 VIP 隐藏全部图表与统计卡片，显示 VIP 提示卡片并 Toast `该功能需要开通权限`。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/song_detail`（XXTEA + JWT）：
   - 入参：`song_id`、`start_date`、`end_date`。
   - 返回：`song_id`、`song_name`、`artist_names: [{ id, name }]`、`data: [{ dt, total, total_eff, top_list, search, alg, auto, playlist, other, trend?: { dt, play_cnt, collect_cnt, share_cnt, fans_play_cnt, full_play_cnt_rate, repeat_play_unt_rate, health_score, health_score_level, interpret, tags } }]`。
   - 格式化：总播放/总到账/平均播放及趋势计数均用 `util.wanFormat()`；到账率 `(total_eff/total*100).toFixed(2)+'%'`；完播率/复播率 `<=1` 时乘 100 保留 1 位小数加 `%`。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在检查权限...` / `正在加载歌曲数据...`。
- **空态**：`无法加载歌曲数据或该时段无数据。`；区间无数据时 Toast `该时段无数据` 并清空图表。
- **错误提示**：`缺少歌曲ID`、`数据加载失败`、`开始时间不能晚于结束时间`、`结束时间不能早于开始时间`、`时间范围不能超过一年`。

### (8) 对应最终态截图槽位
- `05-search-chart-page.png`（单曲趋势图表页）

---

## 6. `pages/playlistPage/index`（歌单分析）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/playlistPage/index`
- **导航栏标题**：`歌单详情分析`
- **入参 Query**：
  - `id`（可选）：歌单 ID。
  - `query`（可选）：歌单链接/分享文本，经 `util.parseNetEaseId` 解析出 `playlistId`。

### (2) 区域布局与视觉组件
1. **未登录提示条（`loginTipBar`）**与**底部登录按钮（`loginBottomButton`）**。
2. **歌单头部卡片（`.playlist-header.card`）**：右上角收藏图标、歌单封面、歌单名称、监听状态徽章（`已监听`/`未监听`，仅登录态显示）、创建者头像与昵称（可点击跳转用户歌单分析）、标签文本、按钮「获取联系方式」。
3. **歌单简介卡片（`.desc-wrap.card`）**：`play_list_desc` 非空时显示。
4. **核心数据柱状图卡片（`ec-canvas#data-chart`）**：标题 `核心数据（YYYY-MM-DD）` 或 `核心数据（实时数据）`，对数坐标（`yAxis.type = 'log'`）展示总播放量、订阅数、分享数、评论数；未登录覆盖 `dataMask`。
5. **增量数据卡片（`.incr-data-card`）**：`hasIncr` 为真时显示 2x2 网格（播放量增长、订阅数增长、分享数增长、评论数增长）。
6. **歌单高级分析入口卡片（`.advanced-analysis-entry.card`）**：VIP 显示「查看高级分析」，非 VIP 显示「申请开通VIP」。
7. **歌单数据导出入口卡片（`.playlist-export-entry.card`）**：仅 `isLoggedIn && !showMockData` 显示，展示 `剩余 {{playlistExportCount}} 次` 与「进入 ›」。
8. **歌曲列表卡片（`.playlist-songs.card`）**：遍历 `playlistInfo.track_items`，展示序号、可点击歌名、可点击歌手列表。
9. **公共组件**：`ec-canvas`、`customer-service-modal`、`loginTipBar`、`dataMask`、`loginBottomButton`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- 无 Tab/筛选器；优先展示 `snapshot`（有快照时），否则降级展示 `real_info`。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **「获取联系方式」（`getContact`）**：调用 `POST /mini_analysis/u/playlist/contact`，成功后弹窗 `wx.showModal({ title: '已发送需求' })`。
- **「查看高级分析」**：VIP 先请求 `TASK_COMPLETE_TEMPLATE_ID` 订阅授权，再跳转 `/pages/playlistAdvancedAnalysis/index?id=<playlistId>`；非 VIP 打开客服弹窗。
- **「歌单数据导出」卡片**：校验 `ensureDataAnalysisAccess` 后跳转 `/pages/playlistExportPage/index?playlist_id=<playlistId>`。
- **创建者点击**：跳转用户歌单分析页（`/pages/userSearchPage/index`）。
- **歌曲名点击**：跳转 `/pages/searchResultPage/index?query=<song_id>`；**歌手名点击**：跳转歌手分析页。
- **收藏按钮**：`addFavorite('playlist', playlistId)` / `removeFavorite('playlist', playlistId)`。

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`。
- **未登录降级**：展示 `mockData.getMockPlaylistDetail()` 与遮罩，隐藏监听徽章与歌单导出入口。
- **VIP 门禁**：控制「查看高级分析」与「申请开通VIP」。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/playlist/detail_analyze`（XXTEA + JWT + `AnalysisLimitMiddleware`）：
   - 入参：`playlist_id`、`date`（可选）。
   - 返回：`real_info`、`snapshot`（含 `playlist_id, play_list_name, play_list_avatar, play_list_desc, create_user_id, create_user_name, create_user_avatar, tags, data_date, play_count, subscribed_count, share_count, comment_count, track_items: [{ id, name, creates: [{ id, name }] }]`）、`incr: { play_count, subscribed_count, share_count, comment_count }`。
2. `GET /mini_analysis/u/playlist/check_monitored`（入参 `playlist_id`）：返回监听状态布尔值。
3. `POST /mini_analysis/u/playlist/contact`（入参 `id`）：提交联系方式需求。
4. `GET /mini_analysis/u/playlist_export/status`：获取 `available_export_count`。
5. `GET /mini_analysis/u/favorite/is`、`POST /mini_analysis/u/favorite/add`、`POST /mini_analysis/u/favorite/remove`（`type: 'playlist'`）。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载数据...`。
- **空态**：`未找到歌单信息或数据为空。`。
- **错误提示**：`缺少歌单ID`、`歌单数据加载失败`。

### (8) 对应最终态截图槽位
- `06-playlist-page.png`（歌单分析页）

---

## 7. `pages/artistSearchPage/index`（歌手搜索/分析）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/artistSearchPage/index`
- **导航栏标题**：`歌手高级分析`
- **入参 Query**：
  - `query`（必填）：歌手 ID 或分享链接，经 `util.parseNetEaseId(decodeURIComponent(query))` 解析。

### (2) 区域布局与视觉组件
1. **未登录提示条（`loginTipBar`）**、**底部登录按钮（`loginBottomButton`）**、**悬浮回到顶部按钮（`.back-to-top`）**。
2. **数据时间范围卡片（`.date-card.card`）**：开始日期 `picker` + 结束日期 `picker` + 提示「最多可选择30天的数据范围」。
3. **歌手基本信息卡片（`.info-card.card`）**：头像、歌手名、收藏星标按钮（`★`/`☆`）、歌手简介。
4. **数据统计卡片（`.chart-card.card`）**：总播放量、总有效播放、有效播放率（`%`）。
5. **5 张 ECharts 图表卡片**：
   - 总播放量趋势（`ec-canvas#total-chart`，未登录覆盖 `dataMask`）
   - 按天增量趋势（`ec-canvas#daily-increment-chart`）
   - 渠道分析（`ec-canvas#channels-chart`）
   - 有效播放率趋势（`ec-canvas#efficiency-chart`）
   - TOP 歌曲播放量贡献（`ec-canvas#song-contribution-chart`，超过 10 首显示前 50，否则全部）
6. **歌手热门歌曲列表卡片（`.songs-card.card`）**：标题 `全部歌曲{{total_songs}}首 当前计算最热门的{{available_songs}}首`，内嵌 `scroll-view` 分页懒加载（每页 10 条），每行展示排名、歌名、专辑/歌手、播放量、日均、贡献占比。
7. **公共组件**：`ec-canvas`、`customer-service-modal`（标题 `申请开通歌手数据分析`）。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **日期区间**：默认最近 7 天（`endDate = 今天`、`startDate = 7天前`、`maxDate = 今天`）；跨度上限 30 天（变更开始日期若超 30 天则自动回缩结束日期；变更结束日期超 30 天则 Toast 拦截）。
- **歌曲列表排序与分页**：按 `total_play` 降序排列，前端 `songsPageSize = 10` 触底懒加载。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **收藏按钮（`toggleFavorite`）**：`addFavorite('artist', artistId)` / `removeFavorite('artist', artistId)`。
- **歌曲行点击（`gotoSongDetail`）**：跳转 `/pages/searchResultPage/index?query=<song_id>`。
- **回到顶部按钮（`backToTop`）**：页面滚动后显示，点击平滑回顶。

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`。
- **未登录降级**：展示 `mockData.getMockArtistData()`，日期选择器 `disabled="{{showMockData}}"`。
- **专项权限门禁**：校验 `userInfo.access_list` 中 `artist_data_analysis`（未过期，VIP 不豁免）；无权限时展示 `error = '该服务需申请开通后使用'`，Toast `可联系客服申请开通`，2 秒后自动弹出客服弹窗。后端同路由挂 `AccessControlWithLimitMiddleware("artist_data_analysis")`（500 次/天限流）。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/artist/songs_data`（XXTEA + JWT + `artist_data_analysis` 500次/天）：
   - 入参：`artist_id`、`start_date`、`end_date`。
   - 返回：`artist_name`、`artist_avatar`、`artist_desc`、`total_songs`、`available_songs`、`songs: [{ song_id, song_name, ars: [{ name }], total_play, total_eff, percentage }]`、`aggregated_data: [{ dt, total, total_eff, top_list, search, alg, auto, playlist, other }]`。
   - 格式化：`total_play`、`avg_daily_increment` 用 `util.wanFormat(..., 1)`；`percentage` / `overallEfficiencyRate` 保留 1 位小数。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载数据 初次加载时间较长 请耐心等待...`；列表底部 `加载中...` / `已加载全部`。
- **错误提示**：`参数错误`、`缺少查询参数`、`最多只能选择30天`、`该服务需申请开通后使用`。

### (8) 对应最终态截图槽位
- `07-artist-search-page.png`（歌手搜索/分析页）

---

## 8. `pages/userSearchPage/index`（用户歌单搜索/分析）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/userSearchPage/index`
- **导航栏标题**：`用户歌单分析`
- **入参 Query**：
  - `query`（必填）：用户 ID 或分享链接，经 `util.parseNetEaseId` 解析。

### (2) 区域布局与视觉组件
1. **用户信息卡片（`.user-info-card.card`）**：头像、用户名、用户 ID、收藏星标（`★`/`☆`，登录态显示）、个人简介。
2. **数据时间范围卡片（`.date-card.card`）**：开始/结束日期 `picker`（最多 30 天）。
3. **歌单统计卡片（`.stats-card.card`）**：3 列指标（总歌单数、已监听歌单、未监听歌单）。
4. **一键监听操作卡片（`.action-card.card`）**：仅 `!showMockData` 显示，含「一键监听所有歌单」与「刷新状态」双按钮，以及提示「只监听播放量超过1000的歌单 / 已监听的歌单会每日自动更新数据」。
5. **已监听歌单周期数据汇总区**：
   - 汇总指标卡片：4 项总量（总播放量、总收藏数、总分享数、总评论数）+ 4 项增量（播放增量、收藏增量、分享增量、评论增量）。
   - 2 张 ECharts 图表：播放增量时间趋势图（`ec-canvas#trend-chart`）、TOP10 歌单播放增量图（`ec-canvas#total-increment-chart`）。
6. **已监听歌单列表卡片**：按日均增量降序排列，前端每页 10 条懒加载；每行含排名、封面、`已监听`角标、歌单名、创建者、4 项指标（总播放、增量、日均、贡献%）。
7. **未监听歌单列表卡片**：网格布局展示播放量 `< 50000` 的未监听歌单，前端每页 10 条懒加载；当 `userData.enable_add_todo === true` 时卡片右上角显示 `+` 强制加入稳定库按钮。
8. **公共组件**：`ec-canvas`、`customer-service-modal`（标题 `申请开通用户歌单分析`）、`loginTipBar`、`loginBottomButton`、回到顶部按钮。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **日期区间**：默认最近 7 天，跨度上限 30 天。
- **排序**：已监听歌单按 `avg_daily_play_incr` 降序；未监听歌单按 `play_count` 降序。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **「一键监听所有歌单」（`onMonitorAllPlaylists`）**：调用 `POST /mini_analysis/u/user/monitor_all_playlists`。
- **「刷新状态」（`onRefreshMonitorStatus`）**：批量调用 `POST /mini_analysis/u/playlist/check_monitored_batch`。
- **未监听歌单 `+` 按钮（`forceAddToStable`）**：调用 `POST /mini_analysis/u/playlist/force_add_stable`。
- **已监听歌单行点击**：跳转 `/pages/playlistAdvancedAnalysis/index?id=<playlist_id>`。
- **未监听歌单卡片点击**：跳转 `/pages/playlistPage/index?id=<playlist_id>`。
- **收藏按钮**：`addFavorite('user_playlist', userId)` / `removeFavorite('user_playlist', userId)`。

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`。
- **专项权限门禁**：校验 `userInfo.access_list` 中 `user_playlist_data_analysis`（未过期）；无权限提示并 2 秒后弹出客服弹窗。后端挂 `AccessControlWithLimitMiddleware("user_playlist_data_analysis")`（500 次/天）。
- **强制加入稳定库按钮**：由后端返回字段 `enable_add_todo` 控制显隐。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/user/playlists_data`（XXTEA + JWT + `user_playlist_data_analysis`）：
   - 入参：`user_id`、`start_date`、`end_date`。
   - 返回：`user_id`、`user_name`、`user_desc`、`user_avatar`、`start_date`、`end_date`、`total_playlists`、`qualified_count`、`enable_add_todo`、`all_playlists`（Map）、`playlists_data: [{ playlist_id, name, cover_img_url, create_user_name, create_user_avatar, total_play, total_play_incr, avg_daily_play_incr, total_subscribed, total_subscribed_incr, total_share, total_share_incr, total_comment, total_comment_incr }]`。
2. `POST /mini_analysis/u/user/monitor_all_playlists`（入参 `user_id`）。
3. `POST /mini_analysis/u/playlist/force_add_stable`（入参 `playlist_id`）。
4. `POST /mini_analysis/u/playlist/check_monitored_batch`（入参 `playlist_ids`）。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载数据 初次加载时间较长 请耐心等待...`；按钮 `处理中...`。
- **错误提示**：`参数错误`、`最多只能选择30天`、`该服务需申请开通后使用`。

### (8) 对应最终态截图槽位
- `08-user-search-page.png`（用户歌单搜索/分析页）

---

## 9. `pages/myFavorites/index`（我的收藏）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/myFavorites/index`
- **导航栏标题**：`我的收藏`
- **入参 Query**：无。

### (2) 区域布局与视觉组件
1. **收藏日报订阅卡片（`.subscribe-section.card`）**：仅登录态（`!showMockData`）显示；含标题「📊 收藏日报」、状态徽章（`已订阅`/`未订阅`）、已订阅提示（`每天11点推送收藏数据报告` + `持续订阅已开启，可用授权：N次`）、操作按钮组（「查看日报」+「订阅」/「取消订阅」）。
2. **4 分类主 Tab 栏（`.main-tabs`）**：`歌曲`、`歌单`、`歌手`（无权限带锁图标 `🔒`）、`用户歌单`（无权限带锁图标 `🔒`）。
3. **收藏列表卡片（`.favorite-list.card`）**：
   - 歌曲：歌名、可点击歌手列表、昨日播放、收藏时间。
   - 歌单：封面、歌单名、昨日增量、收藏时间。
   - 歌手：头像、歌手名、昨日增量、收藏时间。
   - 用户歌单：头像、用户名、昨日歌单增量、收藏时间。
4. **公共组件**：`customer-service-modal`、`loginTipBar`、`loginBottomButton`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **主 Tab（`activeTab`）**：默认 `'songs'`；切换带 500ms 防抖；若已订阅日报且 `checkFlag === true`，每次切换 Tab 时静默调用 `wx.requestSubscribeMessage([TEMPLATE_ID])` 补充授权次数。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **收藏日报订阅消息模板 ID**：`EzjsLtsyQKZomO9QW-l0rRaTuAI8Wa4XLwrrB-3TTVE`。
- **「查看日报」**：校验 `userInfo.is_vip`，非 VIP 弹窗提示联系客服；VIP 跳转 `/pages/dailyReport/index`。
- **「订阅」**：校验 VIP → 请求 `TEMPLATE_ID` 订阅授权 → `POST /mini_analysis/u/daily_report/subscribe { check_flag: true }`；拒绝授权时引导 `wx.openSetting({ withSubscriptions: true })`。
- **「取消订阅」**：二次确认弹窗 → `POST /mini_analysis/u/daily_report/unsubscribe`。
- **列表项跳转**：歌曲 → `/pages/searchResultPage/index?query=<song_id>`；歌单 → `/pages/playlistPage/index?id=<playlist_id>`；歌手 → 申请长任务授权后跳转歌手分析页；用户歌单 → 申请长任务授权后跳转用户歌单分析页。

### (5) 权限门禁与显隐条件
- **未登录降级**：加载 `mockData.getMockFavorites()`，隐藏收藏日报卡片。
- **Tab 权限门禁**：`hasArtistPermission`（`artist_data_analysis` 未过期）、`hasUserPlaylistPermission`（`user_playlist_data_analysis` 未过期）；无权限点击 Tab 时弹出客服弹窗（标题分别为 `申请开通歌手数据分析` / `申请开通用户歌单分析`）。
- **日报 VIP 门禁**：订阅与查看日报均要求 `userInfo.is_vip === true`。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/favorite/list`（XXTEA + JWT）：
   - 入参：`type`（`song` / `playlist` / `artist` / `user_playlist`）。
   - 返回：`data` 数组；`favorite_time` 经 `util.formatUTCTime` 格式化；歌曲 `data.total` 取整、歌手 `yesterday_increment` 取整。
2. `GET /mini_analysis/u/daily_report/status`：返回 `is_enabled`、`check_flag`、`available_auth_count`。
3. `POST /mini_analysis/u/daily_report/subscribe`（`{ check_flag: true }`）、`POST /mini_analysis/u/daily_report/add_auth`、`POST /mini_analysis/u/daily_report/unsubscribe`。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载...`、`订阅中...`、`取消中...`。
- **空态**：`还没有收藏任何歌曲哦～` / `还没有收藏任何歌单哦～` / `还没有收藏任何歌手哦～` / `还没有收藏任何用户歌单哦～`。

### (8) 对应最终态截图槽位
- `09-my-favorites.png`（我的收藏页）

---

## 10. `pages/dailyReport/index`（每日战报/收藏日报）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/dailyReport/index`
- **导航栏标题**：`收藏日报`（导航栏背景 `#667eea`，文字 `white`）
- **入参 Query**：无。

### (2) 区域布局与视觉组件
1. **页面头部（`.page-header`）**：标题「我的收藏日报」+ 副标题「每日11点推送」。
2. **订阅控制卡片（`.subscribe-card.card`）**：状态徽章（`已订阅`/`未订阅`）、已订阅详情（持续订阅状态、可用授权次数、提示「点击页面任意位置可刷新授权，可积累多次」）、主操作按钮（「订阅日报」/「取消订阅」）、已订阅专属「📨 立即发送通知」按钮（提示「消耗1次授权，立即收到日报消息」）。
3. **数据概览卡片（`.summary-card.card`）**：总收藏数、昨日总增量 + 4 类分类增量统计（🎵 歌曲、📀 歌单、👤 歌手、👥 用户，均通过 `filter.wxs` 的 `wanFormat(..., 1)` 格式化）。
4. **4 组收藏明细区**：歌曲收藏、歌单收藏、歌手收藏、用户歌单收藏（仅对应数组非空时展示），每项展示名称/封面/头像与昨日增量。
5. **底部隐私说明（`.footer-note`）**：「📌 此页面仅您自己可见，不支持分享」与「📊 数据为昨日日播增量统计」。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- 无 Tab/筛选器；根容器绑定 `bindtap="onPageClick"`（1 秒防抖），已订阅用户点击页面任意位置静默触发 `wx.requestSubscribeMessage([TEMPLATE_ID])` 累加授权次数。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **禁用分享**：`onLoad` 主动调用 `wx.hideShareMenu({ menus: ['shareAppMessage', 'shareTimeline'] })`。
- **订阅消息模板 ID**：日报通知 `EzjsLtsyQKZomO9QW-l0rRaTuAI8Wa4XLwrrB-3TTVE`；长任务提醒 `G-RAhH9DoKyAXS8X92w0j9EcCFzMR2-CBpmTBNi6dfU`。
- **「立即发送通知」（`sendReportNow`）**：`availableAuthCount === 0` 时弹窗拦截；否则二次确认后调用 `POST /mini_analysis/u/daily_report/send_now`。
- **列表项跳转**：
  - 歌曲 → `/pages/searchResultPage/index?query=<song_id>`
  - 歌单 → VIP 请求长任务授权后跳转 `/pages/playlistAdvancedAnalysis/index?id=<playlist_id>`
  - 歌手 → 有权限时请求长任务授权后跳转 `/pages/artistSearchPage/index?query=<artist_id>`
  - 用户 → 跳转 `/pages/userSearchPage/index?query=<user_id>`

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`。
- **隐私门禁**：禁用微信转发与朋友圈分享。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/daily_report/data`（XXTEA + JWT）：
   - 返回：`summary: { total_favorites, total_yesterday_play, song_total_play, playlist_total_increment, artist_total_increment, user_playlist_total_increment }`、`songs`、`playlists`、`artists`、`user_playlists`。
2. `GET /mini_analysis/u/daily_report/status`：返回 `is_enabled`、`check_flag`、`available_auth_count`、`last_sent_time`。
3. `POST /mini_analysis/u/daily_report/subscribe`、`POST /mini_analysis/u/daily_report/add_auth`、`POST /mini_analysis/u/daily_report/unsubscribe`、`POST /mini_analysis/u/daily_report/send_now`。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载数据...`、`订阅中...`、`取消中...`、`发送中...`。
- **错误提示**：`获取日报数据失败`、`没有可用授权，请先授权订阅消息`。

### (8) 对应最终态截图槽位
- `10-daily-report.png`（每日战报/收藏日报页）

---

## 11. `pages/playlistAdvancedAnalysis/index`（歌单高级分析）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/playlistAdvancedAnalysis/index`
- **导航栏标题**：`歌单高级分析`
- **入参 Query**：
  - `id`（必填）：歌单 ID（`playlistId`）。

### (2) 区域布局与视觉组件
1. **日期范围选择卡片（`.header-section.card`）**：开始日期 `picker` + 「至」+ 结束日期 `picker`。
2. **歌单基本信息卡片（`.playlist-header.card` + `.desc-wrap.card`）**：取区间最新一天快照的封面、名称、创建者、简介。
3. **3 张 ECharts 图表卡片**：
   - 核心数据总览柱状图（`ec-canvas#total-chart`，未登录覆盖 `dataMask`）
   - 数据趋势折线图（`ec-canvas#trend-chart`）
   - 增量趋势图（`ec-canvas#increment-chart`）
4. **可折叠「每日歌曲排名变化」卡片**：按日展示折叠头（日期 + 箭头），展开后列出当日曲目及相对前一日的排名变化徽章（`新增`/`上升 N`/`下降 N`/`保持`/`已移除`）。
5. **公共组件**：`ec-canvas`、`customer-service-modal`（标题 `申请开通VIP`）、`loginTipBar`、`dataMask`、`loginBottomButton`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **日期区间**：默认 `endDate = 昨天`、`startDate = 昨天往前推6天`（共 7 天）、`maxDate = 昨天`。
- **区间校验**：起止跨度严格限制不超过 7 天（`diffInDays > 6` 时 Toast `时间范围不能超过7天` 并阻断）；变更后动态收紧另一端选择边界。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **折叠头点击（`toggleDayList`）**：展开/收起对应日期的歌曲变化列表。
- **歌曲行点击（`gotoSongDetail`）**：跳转 `/pages/searchResultPage/index?query=<song_id>`。

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`。
- **未登录降级**：加载 `mockData.getMockPlaylistAdvanced()`，日期选择器禁用。
- **VIP 强门禁**：非 VIP Toast `该功能需要VIP权限` 且 2 秒后弹出客服弹窗，不发起接口请求。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/playlist/analyze_advanced`（XXTEA + JWT）：
   - 入参：`id`、`start_date`、`end_date`。
   - 返回：按日数组 `[{ data_date, play_list_name, play_list_avatar, play_list_desc, create_user_name, create_user_avatar, play_count, subscribed_count, share_count, comment_count, track_items: [{ id, name, creates: [{ id, name }] }] }]`。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载分析数据...`。
- **空态**：`在选定时间范围内没有找到数据。`。
- **错误提示**：`缺少歌单ID`、`数据加载失败`、`时间范围不能超过7天`。

### (8) 对应最终态截图槽位
- `11-playlist-advanced-analysis.png`（歌单高级分析页）

---

## 12. `pages/songTracePage/index`（单曲溯源）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/songTracePage/index`
- **导航栏标题**：`歌曲溯源`
- **入参 Query**：
  - `report_id`（可选）：若携带则直接 `wx.redirectTo('/pages/songTraceReportDetail/index?report_id=...')`。
  - `song_id`（可选）：预填歌曲 ID。

### (2) 区域布局与视觉组件
1. **报告次数卡片（`.report-status-card.card`）**：仅登录态显示，展示「按选择日期数扣次数」与 `availableReportCount` 剩余次数。
2. **歌曲输入卡片（`.song-query-card.card`）**：支持输入歌曲 ID 或粘贴分享链接，带清除按钮 `×`。
3. **日期范围选择卡片（`.date-selector.card`）**：开始日期 + 结束日期 `picker`（`end="{{maxDate}}"` 昨天），下方摘要卡片展示「本次选择」日期范围与「消耗 {{dateCount}} 次」。
4. **运行入口卡片（`.report-action-card.card`）**：主按钮「运行溯源报告」（核验中/生成中态）；余额不足（`availableReportCount < dateCount`）时显示「申请增加溯源报告次数」按钮。
5. **近 30 天历史报告列表（`.report-history-card.card`）**：展示歌名、日期范围与命中歌单数、状态（`已生成`/`生成中`/`生成失败`）、通知状态（`通知失败`/`通知未发送`）、过期时间，已生成项右侧带「下载JSON」按钮。
6. **当前报告预览区（`songData` 非空时）**：歌曲主卡（含「下载当前报告 JSON」）、数据来源分布（未登录覆盖 `dataMask`）、统计概览（确定的歌单播放量、预估的歌单播放量、所在歌单总日播增量、1~6+ 排名分布）、歌单来源懒加载列表（每页 10 条，含前 3 首歌曲高亮与当前歌曲位置）。
7. **公共组件**：`customer-service-modal`、`loginTipBar`、`dataMask`、`loginBottomButton`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **日期默认值**：`startDate = endDate = maxDate = 昨天`，默认 `dateCount = 1`。
- **日期联动**：开始日期晚于结束日期时自动将结束日期对齐为开始日期，反之亦然；按展开天数实时计算 `dateCount`。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **「运行溯源报告」（`runTraceReport`）**：校验日期 → 校验余额（不足弹客服弹窗）→ 异步解析 `util.parseNetEaseId` 校验纯数字 ID → 确认弹窗 → 请求 `TASK_COMPLETE_TEMPLATE_ID` 订阅授权 → `POST /mini_analysis/u/song_trace_report/create`。
- **历史报告行点击**：跳转 `/pages/songTraceReportDetail/index?report_id=<report_id>`。
- **「下载JSON」**：调用 `api.downloadSongTraceReport(report_id)` 并 `wx.openDocument({ fileType: 'json' })`。
- **歌单来源行点击**：跳转 `/pages/playlistPage/index?id=<playlist_id>`。

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`（但携带 `report_id` 时优先重定向至详情页）。
- **未登录降级**：携带 `song_id` 时加载 `mockData.getMockSongTrace()`。
- **次数扣减门禁**：`availableReportCount < dateCount` 时拦截并引导联系客服充值次数。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/song_trace_report/status`（XXTEA + JWT）：返回 `available_report_count`、`reports: [{ report_id, song_id, song_name, date, dates, playlist_source_count, status, notification_status, error_msg, created_at, expire_time }]`。
2. `POST /mini_analysis/u/song_trace_report/create`（XXTEA + JWT）：入参 `{ song_id, start_date, end_date, dates }`。
3. `GET /mini_analysis/u/song_trace_report/download`（安全下载链接 + JWT）。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载溯源报告...`、`正在生成溯源报告...`、按钮 `核验中` / `生成中`。
- **空态**：`该歌曲在选择日期的稳定歌单中未找到`。
- **错误提示**：`获取溯源报告状态失败`、`溯源报告次数不足，请申请增加次数`、`请输入有效歌曲 ID 或歌曲链接`。

### (8) 对应最终态截图槽位
- `12-song-trace-page.png`（单曲溯源页）

---

## 13. `pages/songTraceReportDetail/index`（溯源报告详情）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/songTraceReportDetail/index`
- **导航栏标题**：`溯源报告详情`
- **入参 Query**：
  - `report_id`（必填）：溯源报告 ID。

### (2) 区域布局与视觉组件
1. **歌曲主卡片（`.song-card.card`）**：歌名、歌手列表、报告日期范围、预估播放量（保留 1 位小数）、按钮「下载 JSON」。
2. **数据来源分布卡片（`.source-list.card`）**：6 项来源（榜单、搜索、算法、主动、歌单、其他，经 `util.wanFormat` 格式化）。
3. **统计概览卡片（`.statistics-card.card`）**：确定的歌单播放量、预估的歌单播放量（保留 1 位小数）、所在歌单总日播增量、1~6+ 排名分布网格。
4. **歌单来源懒加载列表（`scroll-view.playlist-scroll`）**：按 `report_date` 降序、同日按 `daily_increment` 降序排序，每页 10 条；每项展示封面、歌单名、第 N 名徽章、报告日期、创建者与收藏数、标签、前 3 首歌曲（高亮当前歌曲）、日播增量与预测流量。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- 无 Tab/筛选器；兼容单日 `playlist_sources` 与多日 `days[].playlist_sources` 结构，按日期降序 + 日播增量降序合并展示。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **「下载 JSON」（`downloadReport`）**：调用 `api.downloadPublicSongTraceReport(reportId)`（公开下载接口，无需登录），通过 `wx.openDocument({ fileType: 'json' })` 打开。
- **歌单行点击（`navigateToPlaylist`）**：跳转 `/pages/playlistPage/index?id=<playlist_id>`。
- **分享**：`onLoad` 开启 `shareAppMessage`；`onShareAppMessage` 路径 `/pages/songTraceReportDetail/index?report_id=<reportId>`。

### (5) 权限门禁与显隐条件
- **公开分享页**：不校验登录态与手机号绑定，支持微信单聊分享直接打开读取与下载，不消耗报告次数。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/song_trace_report/detail`（XXTEA，公开）：
   - 入参：`report_id`。
   - 返回：`song_info`（含 `song_id, song_name, ars, data`）、`date`、`dates`、`days: [{ date, playlist_sources }]`、`playlist_sources: [{ playlist_id, name, cover_img_url, creator_name, subscribed_count, tags, rank, daily_increment, predicted_traffic, top_three_songs }]`。
2. `GET /mini_analysis/song_trace_report/download`（安全下载链接，公开）。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载溯源报告...`；列表底部 `加载中...` / `已显示全部`。
- **空态 / 错误态**：`缺少报告ID`、`报告不存在或已过期`、`该报告没有命中歌单来源`。

### (8) 对应最终态截图槽位
- `13-song-trace-report-detail.png`（溯源报告详情页）

---

## 14. `pages/playlistExportPage/index`（歌单导出）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/playlistExportPage/index`
- **导航栏标题**：`歌单数据导出`
- **入参 Query**：
  - `playlist_id` / `id` / `query`（均可选）：预填歌单 ID 或链接，经 `util.parseNetEaseId` 解析。

### (2) 区域布局与视觉组件
1. **导出次数状态卡片（`.export-status-card.card`）**：仅登录态显示，展示「按选择日期数扣次数」与 `playlistExportCount` 剩余次数。
2. **歌单输入卡片（`.playlist-query-card.card`）**：输入框（支持歌单 ID 或链接）+ 清除按钮 `×`。
3. **日期范围选择卡片（`.date-selector.card`）**：开始/结束日期 `picker`（`end="{{exportMaxDate}}"` 昨天）。
4. **操作卡片（`.export-action-card.card`）**：主按钮「生成数据导出」（核验中/生成中态）；余额 `< 1` 时显示「申请增加导出次数」按钮。
5. **近 30 天导出记录卡片（`.export-history-card.card`）**：展示歌单名、日期范围与歌曲条数、状态（`已生成`/`生成中`/`生成失败`）、过期时间，已生成项右侧带「下载」按钮。
6. **公共组件**：`customer-service-modal`（标题 `申请增加歌单数据导出次数`）、`loginTipBar`、`loginBottomButton`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **日期默认值**：`exportStartDate = exportEndDate = exportMaxDate = 昨天`；起止联动防倒挂。
- **历史记录过滤**：若当前已指定 `playlistId`，仅过滤展示该歌单的近 30 天导出记录（最多 30 条）；清空输入后展示全部记录。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **「生成数据导出」（`runPlaylistExportReport`）**：校验手机号准入 → 解析歌单 ID → 校验余额与日期数 → 请求 `TASK_COMPLETE_TEMPLATE_ID` 订阅授权 → `POST /mini_analysis/u/playlist_export/create`。
- **导出记录行点击**：跳转 `/pages/playlistExportDetail/index?report_id=<report_id>`。
- **「下载」按钮**：调用 `api.downloadPlaylistExportReport(report_id)` 并打开 JSON 文档。

### (5) 权限门禁与显隐条件
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`。
- **次数门禁**：按选择日期天数扣减 `available_export_count`，不足时引导联系客服。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/playlist_export/status`（XXTEA + JWT）：返回 `available_export_count`、`reports: [{ report_id, playlist_id, name, date, dates, item_count, status, error_msg, created_at, expire_time }]`。
2. `POST /mini_analysis/u/playlist_export/create`（XXTEA + JWT）：入参 `{ playlist_id, start_date, end_date }`。
3. `GET /mini_analysis/u/playlist_export/download`（安全下载链接 + JWT）。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载导出记录...`、按钮 `核验中` / `生成中`。
- **空态**：`暂无导出记录`。
- **错误提示**：`获取歌单数据导出状态失败`。

### (8) 对应最终态截图槽位
- `14-playlist-export-page.png`（歌单导出页）

---

## 15. `pages/playlistExportDetail/index`（歌单导出详情）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/playlistExportDetail/index`
- **导航栏标题**：`歌单数据导出`
- **入参 Query**：
  - `report_id`（必填）：歌单导出报告 ID。

### (2) 区域布局与视觉组件
1. **汇总卡片（`.summary-card.card`）**：可点击歌单名与日期范围 + 3 列汇总（日期数 `date_count`、快照数 `exported_day_count`、歌曲数 `track_item_count`）+「下载」按钮。
2. **按日快照卡片列表（`.day-card.card`）**：
   - 日期头：请求日期、快照日期 `record_date`、歌曲数。
   - 歌单快照信息：封面、名称、创建者、标签。
   - 4 项指标网格（播放、收藏、分享、评论），每项含总量与 `+增量`（均经 `util.wanFormat(..., 1)` 格式化）。
   - 导出歌曲列表：序号、歌名、歌手（`' / '` 拼接）。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- 无 Tab/筛选器；按 `report.days` 顺序展开每日快照与曲目。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **「下载」（`downloadReport`）**：调用 `api.downloadPublicPlaylistExportReport(reportId)`（公开接口），通过 `wx.openDocument({ fileType: 'json' })` 打开。
- **歌单名点击（`navigateToPlaylist`）**：跳转 `/pages/playlistPage/index?id=<playlist_id>`。
- **歌曲行点击（`navigateToSong`）**：跳转 `/pages/searchResultPage/index?query=<song_id>`。
- **分享**：`onShareAppMessage` 路径 `/pages/playlistExportDetail/index?report_id=<reportId>`。

### (5) 权限门禁与显隐条件
- **公开分享页**：不校验登录态与手机号绑定，支持微信单聊分享直接打开查看与下载，不消耗导出次数。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/playlist_export/detail`（XXTEA，公开）：
   - 入参：`report_id`。
   - 返回：`playlist_id`、`playlist_name`、`dates`、`summary: { date_count, exported_day_count, track_item_count }`、`days: [{ date, record_date, snapshot: { playlist_id, play_list_name, play_list_avatar, create_user_name, tags, play_count, subscribed_count, share_count, comment_count }, increment: { play_count_increment, subscribed_increment, share_increment, comment_increment }, track_items: [{ id, index, name, creates: [{ name }] }] }]`。
2. `GET /mini_analysis/playlist_export/download`（安全下载链接，公开）。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`正在加载歌单数据导出...`。
- **错误态**：`缺少报告ID`、`导出不存在或已过期`；打开失败 Toast `文件已下载，当前微信版本不支持直接打开`。

### (8) 对应最终态截图槽位
- `15-playlist-export-detail.png`（歌单导出详情页）

---

## 16. `pages/artistShield/index`（歌手盾首页）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/artistShield/index`
- **导航栏标题**：`歌手盾`（`enablePullDownRefresh: true`）
- **入参 Query**：无（分享路径携带 `from=share`）。

### (2) 区域布局与视觉组件
1. **朋友圈分享提示（`timelineShareTip`）**：场景值 `1154`/`1155` 进入时优先全屏展示，隐藏其余内容。
2. **顶部汇总卡片（`.summary-card`）**：
   - 标题「数据概览」+ 状态徽章（`正常`/`异常`）。
   - 突出指标：「今日总开播」（`filter.wanFormat(totalDailyPlay)`）。
   - 4 项网格：保护歌手数、总歌曲数、上个小时开播量、异常歌曲数。
   - 时间窗口选择器（`picker mode="selector"`，近 24 小时整点列表）。
3. **未订阅提示条（`.subscribe-tip`）**：`!isSubscribed` 时提示「订阅通知后可接收每小时数据报告和异常告警」。
4. **保护歌手列表（`.artist-list`）**：每行展示歌手名、歌曲数、上个小时、今日总、异常数（`>0` 时显示）、状态徽章与右箭头 `›`。
5. **底部悬浮按钮（`.subscribe-button`）**：已订阅显示「订阅管理」，未订阅显示「订阅通知」。
6. **公共组件**：`customerServiceModal`（标题 `申请开通歌手盾服务`）、`timelineShareTip`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **时间窗口选择器（`hourOptions`）**：动态生成最近 24 小时整点（`HH:00`，展示为 `M月D日 HH:00`），默认索引 `0`（当前整点）；切换后重新请求 `getArtistShieldSummaryReport(windowTime)`。
- 支持下拉刷新（`onPullDownRefresh`）同步刷新报告与订阅状态。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **歌手行点击（`navigateToArtist`）**：跳转 `/pages/artistShield/artist?artist_id=<artist_id>&window_time=<windowTime>`。
- **底部按钮（`navigateToSubscribe`）**：跳转 `/pages/artistShield/subscribe`。
- **「重新加载」（`retryLoad`）**：错误态重试拉取。
- **分享**：`onShareAppMessage` 路径 `/pages/artistShield/index?from=share`，支持 `onShareTimeline`。

### (5) 权限门禁与显隐条件
- **朋友圈单页模式**：场景值 `1154`/`1155` 直接显示 `timelineShareTip`，跳过权限校验。
- **页面准入**：`analysisAccess.ensureDataAnalysisAccess`。
- **歌手盾专项权限**：校验 `userInfo.access_list` 中 `artist_shield`（`start_time <= now <= expire_time`）；无权限直接弹出 `customerServiceModal`。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/artist_shield/summary_report`（XXTEA + JWT + `artist_shield`）：
   - 入参：`window_time`（可选，如 `"16:00"`）。
   - 返回：`window_time`、`artist_count`、`total_song_count`、`total_hourly_play`、`total_daily_play`、`abnormal_count`、`is_abnormal`、`artists: [{ artist_id, artist_name, song_count, total_hourly_play, total_daily_play, abnormal_count, is_abnormal }]`。
2. `GET /mini_analysis/u/artist_shield/subscription_status`（XXTEA + JWT + `artist_shield`）：返回 `is_subscribed`、`notify_start_hour`、`notify_end_hour`。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`加载中...`。
- **空态**：`暂无保护歌手数据`。
- **错误态**：`加载报告失败,请稍后重试`（附「重新加载」按钮）。

### (8) 对应最终态截图槽位
- `16-artist-shield-index.png`（歌手盾首页）

---

## 17. `pages/artistShield/artist`（歌手盾单歌手详情）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/artistShield/artist`
- **导航栏标题**：`歌手盾歌手详情`（`enablePullDownRefresh: true`）
- **入参 Query**：
  - `artist_id`（必填）：歌手 ID。
  - `window_time`（可选）：时间窗口（如 `"16:00"`）。

### (2) 区域布局与视觉组件
1. **朋友圈分享提示（`timelineShareTip`）**。
2. **歌手汇总卡片（`.artist-summary-card`）**：
   - 歌手名 + 状态徽章（`正常`/`异常`）+ 报告时间 `🕐 {{reportTime}}`。
   - 粉丝信息行：歌手粉丝（含正负增减 `artistFansDiff`）、用户粉丝（含正负增减 `userFansDiff`）。
   - 突出指标：「今日总开播」+ 3 列网格（歌曲总数、上个小时、异常歌曲）。
3. **筛选栏（`.filter-bar`）**：3 态筛选按钮（`全部`、`正常`、`异常`）。
4. **歌曲列表（`.song-list`）**：通过 WXS `computed.getFilteredSongs(songs, filterType, sortBy)` 实时筛选与排序；每行展示歌名、今日总、上个小时（高亮）、评论数、收藏数、状态徽章及异常评分（`item.is_abnormal` 时显示 `评分: {{item.abnormal_score}}`）。
5. **公共组件**：`customerServiceModal`、`timelineShareTip`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **筛选器（`filterType`）**：默认 `'all'`，可选 `'all'` / `'normal'` / `'abnormal'`。
- **排序（`sortBy`）**：默认 `'play'`（WXS 中按 `hourly_play` 降序排列）。
- 支持下拉刷新（`onPullDownRefresh`）。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **筛选按钮（`filterSongs`）**：切换 `filterType`。
- **「重新加载」（`retryLoad`）**：错误态重试。
- **分享**：`onShareAppMessage` 路径 `/pages/artistShield/artist?artist_id=<artistId>&window_time=<windowTime>&from=share`，支持 `onShareTimeline`。

### (5) 权限门禁与显隐条件
- **朋友圈单页模式**：场景值 `1154`/`1155` 显示 `timelineShareTip`。
- **歌手盾专项权限**：校验 `artist_shield` 有效权限；无权限弹出 `customerServiceModal`。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/artist_shield/artist_report`（XXTEA + JWT + `artist_shield`）：
   - 入参：`artist_id`、`window_time`（可选）。
   - 返回：`artist_name`、`artist_fans`、`artist_fans_diff`、`user_fans`、`user_fans_diff`、`song_count`、`total_hourly_play`、`total_daily_play`、`abnormal_count`、`is_abnormal`、`window_time`、`songs: [{ song_id, song_name, daily_play, hourly_play, comment_count, collect_count, is_abnormal, abnormal_score }]`。
   - 格式化：粉丝数、播放量、评论、收藏均经 `filter.wanFormat` 格式化。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`加载中...`。
- **空态**：`暂无歌曲数据`。
- **错误态**：缺少 `artist_id` 时 Toast `参数错误` 并 1.5 秒后返回上一页；接口失败显示 `加载报告失败,请稍后重试`。

### (8) 对应最终态截图槽位
- `17-artist-shield-artist.png`（歌手盾单歌手详情页）

---

## 18. `pages/artistShield/subscribe`（歌手盾订阅管理）

### (1) 页面路径 / 标题 / 入参 Query
- **路径**：`pages/artistShield/subscribe`
- **导航栏标题**：`订阅管理`
- **入参 Query**：无。

### (2) 区域布局与视觉组件
1. **朋友圈分享提示（`timelineShareTip`）**。
2. **订阅状态卡片（`.subscription-card`）**：
   - 状态徽章（`已订阅`/`未订阅`）+ 订阅能力说明（每小时数据日报、异常流量告警）。
   - **授权次数区（`isSubscribed && checkFlag`）**：
     - 「📊 日报通知授权」（`共享`标签，与收藏日报共用）：可用次数 +「补充授权」按钮。
     - 「⚠️ 告警通知授权」（`独立`标签，仅用于歌手盾异常告警）：可用次数 +「补充授权」按钮。
   - **已授权模板列表（`authorizedTemplates`）**。
   - **主操作按钮**：「订阅通知」/「取消订阅」。
   - **测试功能区（`isSubscribed`）**：双测试按钮「📊 测试发送日报」与「⚠️ 测试发送告警」（提示各消耗 1 次授权）。
3. **通知时间设置卡片（`.time-setting-card`，仅 `isSubscribed` 显示）**：开始时间 `picker`（`0:00`~`23:00`）、结束时间 `picker`（`0:00`~`23:00`）、规则说明（风险告警不受时间限制）、「保存设置」按钮。
4. **功能说明卡片（`.info-card`）**与**注意事项卡片（`.notice-card`）**。
5. **公共组件**：`customerServiceModal`、`timelineShareTip`。

### (3) Tab / 子 Tab / 筛选器 / 日期选择器 / 排序逻辑及默认值
- **通知时间默认值**：`notifyStartHour = 9`（`9:00`）、`notifyEndHour = 23`（`23:00`）；`hours` 为 `0:00`~`23:00` 共 24 项。

### (4) 按钮、弹窗、表单、订阅消息、文件下载与跳转目标
- **双订阅消息模板 ID**：
  - 日报模板（与收藏日报共享）：`EzjsLtsyQKZomO9QW-l0rRaTuAI8Wa4XLwrrB-3TTVE`
  - 告警模板（独立）：`k0-K86qgQD0zEm72EvI73cdydnadQbPCX5xFK8U6CTI`
- **「订阅通知」（`subscribe`）**：同时请求上述 2 个模板授权 → 至少同意 1 个时调用 `POST /mini_analysis/u/artist_shield/subscribe`；部分同意弹窗提示建议全部授权；拒绝时引导 `wx.openSetting({ withSubscriptions: true })`。
- **「补充授权」（`addDailyReportAuth` / `addAlertAuth`）**：分别针对单个模板请求授权并调用 `subscribeArtistShield` 累加次数。
- **「取消订阅」（`unsubscribe`）**：二次确认后调用 `POST /mini_analysis/u/artist_shield/unsubscribe`。
- **「保存设置」（`updateNotifyTime`）**：调用 `POST /mini_analysis/u/artist_shield/update_notify_time`。
- **「测试发送日报」/「测试发送告警」**：分别调用 `POST /mini_analysis/u/artist_shield/send_test_daily_report` 与 `POST /mini_analysis/u/artist_shield/send_test_alert`。

### (5) 权限门禁与显隐条件
- **朋友圈单页模式**：场景值 `1154`/`1155` 显示 `timelineShareTip`。
- **歌手盾专项权限**：校验 `artist_shield` 有效权限；无权限弹出 `customerServiceModal`。

### (6) 对应 `gtt_bk` 真实路由、请求与返回字段
1. `GET /mini_analysis/u/artist_shield/subscription_status`（XXTEA + JWT + `artist_shield`）：返回 `is_subscribed`、`template_ids`、`auth_counts`（Map：`templateId -> count`）、`notify_start_hour`、`notify_end_hour`、`check_flag`。
2. `POST /mini_analysis/u/artist_shield/subscribe`：入参 `{ template_ids, notify_start_hour, notify_end_hour }`。
3. `POST /mini_analysis/u/artist_shield/update_notify_time`：入参 `{ notify_start_hour, notify_end_hour }`。
4. `POST /mini_analysis/u/artist_shield/unsubscribe`。
5. `POST /mini_analysis/u/artist_shield/send_test_daily_report` & `POST /mini_analysis/u/artist_shield/send_test_alert`。

### (7) 空态 / 加载态 / 过期态 / 错误提示
- **加载态**：`加载中...`、`订阅中...`、`添加授权中...`。
- **错误提示**：`请先订阅通知`、`需要授权至少一个通知模板才能订阅`、`订阅失败,请重试`。

### (8) 对应最终态截图槽位
- `18-artist-shield-subscribe.png`（歌手盾订阅管理页）

---

## 19. 18 页最终态截图槽位总索引

| 序号 | 页面路径 | 截图文件名 |
| :--- | :--- | :--- |
| 1 | `pages/index/index` | `01-datacenter-index-rankings.png` / `01-datacenter-index-playlists.png` / `01-datacenter-index-custom-ranks.png` |
| 2 | `pages/analysisProfile/index` | `02-analysis-profile.png` |
| 3 | `pages/promotionPage/index` | `03-promotion-page.png` |
| 4 | `pages/searchResultPage/index` | `04-search-result-page.png` |
| 5 | `pages/searchChartPage/index` | `05-search-chart-page.png` |
| 6 | `pages/playlistPage/index` | `06-playlist-page.png` |
| 7 | `pages/artistSearchPage/index` | `07-artist-search-page.png` |
| 8 | `pages/userSearchPage/index` | `08-user-search-page.png` |
| 9 | `pages/myFavorites/index` | `09-my-favorites.png` |
| 10 | `pages/dailyReport/index` | `10-daily-report.png` |
| 11 | `pages/playlistAdvancedAnalysis/index` | `11-playlist-advanced-analysis.png` |
| 12 | `pages/songTracePage/index` | `12-song-trace-page.png` |
| 13 | `pages/songTraceReportDetail/index` | `13-song-trace-report-detail.png` |
| 14 | `pages/playlistExportPage/index` | `14-playlist-export-page.png` |
| 15 | `pages/playlistExportDetail/index` | `15-playlist-export-detail.png` |
| 16 | `pages/artistShield/index` | `16-artist-shield-index.png` |
| 17 | `pages/artistShield/artist` | `17-artist-shield-artist.png` |
| 18 | `pages/artistShield/subscribe` | `18-artist-shield-subscribe.png` |
