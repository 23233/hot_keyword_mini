# 数据中心 18 页逐元素显示逻辑与 SDUI 2.0 架构全量对比报告

> 本文档逐行扫描原版 `C:\Users\Admin\Desktop\projects\gtt\gtt` 数据中心全部 **18 个页面**的 `.wxml` / `.js` 条件渲染、条件样式、三元文案与动态禁用逻辑，并逐条对照最新 SDUI 2.0 架构（`services/gtt_template.go`、`services/gtt_adapter.go`、`minifront/src/utils/condition.ts`）的 `visible_when`、`conditional_tw`、管道与数据字段。

---

## 0. 条件求值引擎与架构级共性风险总览

1. **条件求值引擎（`minifront/src/utils/condition.ts`）**：
   - 支持 `and` / `or` / `not`、`eq` / `neq` / `exists` / `in` / `gt` / `gte` / `lt` / `lte` / `contains` / `empty` / `length_gt` / `length_lte`。
   - **关键特性**：`{ path: "$data.me.is_vip", neq: true }` 在 `$data.me` 未返回（`undefined`）时 `isLooseEqual(undefined, true)` 为 `false`，`neq` 求值为 `true`——**这意味着在异步数据尚未返回或接口失败期间，所有 `neq: true` 的非 VIP / 未订阅锁屏分支会默认闪现或展示**。
2. **全局共性缺失（跨多页）**：
   - **未登录降级态（`loginTipBar` + `dataMask` + `loginBottomButton` + Mock 数据）**：原版在 `searchResultPage`、`playlistPage`、`artistSearchPage`、`userSearchPage`、`myFavorites`、`playlistAdvancedAnalysis`、`songTracePage`、`playlistExportPage`、`analysisProfile` 均存在完整的未登录模拟数据与遮罩逻辑；SDUI 2.0 模板中全部缺失。
   - **朋友圈单页模式（`timelineShareTip`）**：原版 `artistShield` 3 页在场景值 `1154`/`1155` 优先渲染 `timelineShareTip` 并隐藏正文；SDUI 2.0 模板未实现。
   - **加载态 / 错误态互斥分支**：原版多数页面具备 `isLoading` / `error` / 正常内容 3 态互斥；SDUI 2.0 依赖容器级全局加载，缺少页面级 `error` 卡片与「重新加载」按钮。

---

## 1. 数据中心 18 页逐元素显示逻辑全量对比表

### 第 1 页：`pages/index/index`（数据分析首页） ↔ `analysis_home`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/index/index` | 搜索类型选项列表（歌曲/歌单/歌手/用户歌单） | `index.js:779-808` 基础 `['歌曲','歌单']`，仅当 `access_list` 含未过期 `artist_data_analysis` / `user_playlist_data_analysis` 时追加 | `analysis_home` / `ah_search_type` | `gtt_template.go:1399-1404` 静态硬编码 4 项（歌曲/歌手/歌单/用户），无权限过滤 | **偏差**：无权限用户仍可在下拉框看到并选择「歌手」「用户」，与原版动态收敛行为不符 |
| `pages/index/index` | 搜索类型选择弹窗 | `index.wxml:18` `wx:if="{{showTypeModal}}"`；选中态 `searchType === item ? 'active' : ''` | `analysis_home` / `ah_search_type` | 改为原生 `picker mode="selector"` | **一致**（交互载体升级，语义等价） |
| `pages/index/index` | 歌手盾入口卡片 | `index.wxml:31` `wx:if="{{hasArtistShield}}"`（`index.js:989-993` 校验 `artist_shield` 在有效期内） | `analysis_home` / `ah_shield_card` | `visible_when: { path: "$data.me.has_artist_shield", eq: true }` | **一致** |
| `pages/index/index` | 歌手盾状态徽章文案与样式 | `index.wxml:41-42` `shield-status--{{shieldStatus}}`；`shieldStatus === 'abnormal' ? '异常' : '正常'` | `analysis_home` / `ah_shield_val` | `{{$data.shield_status.status \| map_label:'abnormal=异常,normal=正常'}}`，背景写死绿色 `bg-[rgba(7,193,96,0.28)]` | **偏差**：异常态缺少红色背景 `conditional_tw`，且未处理 `shieldStatus === ''` 隐藏/降级态 |
| `pages/index/index` | 排行榜日期选择器 | `index.wxml:72` `wx:if="{{activeTab === 'rankings'}}"`；`end="{{currentDate}}"` | `analysis_home` / `ah_rank_date` | `visible_when: rankTabVisible`（`active_tab` 非 `playlists`/`custom_ranks`） | **偏差**：显隐一致，但缺少 `end` 上限约束（10 点前不可选今日） |
| `pages/index/index` | 主 Tab「定制榜」 | `index.wxml:84` `wx:if="{{customRanks.length > 0}}"`；`.tab-wrap` 条件类 `customRanks.length > 0 ? 'tab-wrap--three-tabs' : ''` | `analysis_home` / `ah_tab_custom` | `visible_when: { path: "$data.custom_ranks.ranks", length_gt: 0 }` | **一致** |
| `pages/index/index` | 排行榜列表表头「昨日/整天」 | `index.wxml:103` `预估{{isToday ? "昨日":"整天"}}播放量` | `analysis_home` / `ah_song` | 写死静态文案 `预估昨日播放量` | **偏差**：切换历史日期后仍显示「昨日」 |
| `pages/index/index` | 排行榜「显示全部 ▼ / 收起 ▲」 | `index.wxml:114-116` `wx:if="{{rankingData[activeRankingTab].items.length > 20}}"` + `showAll` 三元文案 | `analysis_home` / `ah_song_rank_list` | 未实现前 20 条折叠与展开/收起按钮 | **缺失**：长榜单直接全量渲染 |
| `pages/index/index` | 流量分布柱状图 vs 非 VIP 锁屏 | `index.wxml:124,131` `trafficDistributionData[activeRankingTab] && isVip` 与 `&& !isVip` 互斥 | `analysis_home` / `ah_traffic_chart_box`, `ah_traffic_lock` | `is_vip eq true` 与 `is_vip neq true` 互斥 | **偏差**：未校验当前榜单是否存在流量数据；接口返回前 `neq: true` 会短暂闪现 VIP 锁 |
| `pages/index/index` | 歌单分类筛选条（达人/非达人） | `index.wxml:143` `wx:if="{{allPlaylistData.length > 0}}"` | `analysis_home` / `ah_pl_filter` | 在 `ah_playlist_section` 内常驻显示 | **一致**（轻微差异：0 条时原版隐藏筛选条） |
| `pages/index/index` | 歌单空态双分支 | `index.wxml:176-177` 全空「暂无歌单数据」与分类空「当前分类暂无歌单数据」 | `analysis_home` / `ah_pl_list` | 统一空态「当前分类暂无歌单数据」 | **一致** |
| `pages/index/index` | 定制榜日期选择器 vs 静态日期 | `index.wxml:208,218` `wx:if="{{activeCustomRank.allow_date_switch && customRankLatestDate}}"` 显 picker，`wx:elif="{{customRankDataDate}}"` 显静态文本 | `analysis_home` / `ah_custom_rank_date` | 无 `visible_when`，无论是否开通 `allow_date_switch` 均显示可点击日期 picker | **偏差（权限绕过风险）**：未按 `allow_date_switch` 隐藏日期选择器，无权限用户点击会触发后端 403 |
| `pages/index/index` | 定制榜「加载更多」按钮 | `index.wxml:258,263,264` 3 态互斥：`customRankHasMore && !isLoadingMoreCustomRank` / `isLoadingMoreCustomRank` / 已展示全部 | `analysis_home` / `ah_custom_rank_more` | 常驻显示「加载更多」按钮，无 `has_more` 隐藏条件 | **偏差**：已加载全部后仍显示「加载更多」按钮 |

---

### 第 2 页：`pages/analysisProfile/index`（我的数据服务） ↔ `analysis_profile`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/analysisProfile/index` | 未登录遮罩与登录按钮 | `index.wxml:24,55,75,108,157,198,232,243` `!isLoggedIn` 时给各卡片加 `with-mask` 类并覆盖 `.global-mock-mask` 及底部「立即登录」按钮 | `analysis_profile` | 无未登录遮罩与登录按钮 | **缺失**：未登录时直接展示默认值「数据分析师 / 未开通 / 0 次」 |
| `pages/analysisProfile/index` | 右上角「专属客服 ›」 | `index.wxml:19` `wx:if="{{isLoggedIn}}"` | `analysis_profile` / `ap_menu` | 移至底部菜单卡「联系专属客服 / 开通 VIP」 | **一致**（布局位置调整） |
| `pages/analysisProfile/index` | VIP 有效判定与起止时间 | `index.js:100-101` `isVipValid = is_vip && vipExpireTime && now < vipExpireTime`；`index.wxml:55,65` 有效显起止时间，否则显「暂无VIP权限」 | `analysis_profile` / `ap_badge`, `ap_meta`, `ap_svc_vip_v` | 仅判断 `$data.me.is_vip`，未在前端二次校验过期时间，且未展示 `vip_start_time` | **偏差**：若后端未实时刷新 `is_vip` 布尔值，已过期 VIP 可能误显有效 |
| `pages/analysisProfile/index` | 权限列表状态（有效/已过期） | `index.wxml:76,80-82,94` 按 `expire_time > now` 显「有效」或「已过期」，空态显「暂无权限」 | `analysis_profile` / `ap_access_tbl` | 仅展示 `name` 与 `expire_time` 两列，无「有效/已过期」状态徽章与 `start_time` | **偏差**：缺少状态区分与开始时间 |
| `pages/analysisProfile/index` | 定制歌单榜状态与进入入口 | `index.wxml:104,120-122,127,138` 展示有效数徽章、4 态状态（有效/未生效/已过期/已停用）、`allow_date_switch` 标签，仅 `item.isValid` 显「进入该定制榜 ›」 | `analysis_profile` / `ap_custom_for`, `ap_custom_row` | 所有定制榜均显示「查看 ›」并跳转 `analysis_home`（未传 `tab=custom_ranks&rank_id`），无 `isValid` 门禁 | **偏差**：已过期/未生效定制榜仍可点击进入首页且无法直达对应榜单 |
| `pages/analysisProfile/index` | 溯源报告 & 歌单导出「下载」按钮 | `index.wxml:175,216` `wx:if="{{item.canDownload}}"`（仅 `status === 'ready'` 显示下载按钮） | `analysis_profile` / `ap_trace_row`, `ap_export_row` | 无独立「下载」按钮，点击整行直接跳转详情页，未拦截 `running`/`failed` 状态 | **偏差**：生成中/失败报告点击后无前置拦截提示 |

---

### 第 3 页：`pages/promotionPage/index`（热歌推广） ↔ `promotion`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/promotionPage/index` | 横向 Tab 选中态 | `index.wxml:14` `activeTab === index ? 'active' : ''`（默认 `0`） | `promotion` / `pr_tab_pill`, `pr_tab_lbl` | `conditional_tw: { path: "$state.promo_tab", eq: "$item.key" }` | **偏差**：首屏 `$state.promo_tab` 为空时，没有任何 Tab 高亮为绿色选中态（缺少默认选中第 1 项条件） |
| `pages/promotionPage/index` | 混排图文内容（text / image） | `index.wxml:26-32` 遍历 `content_items`，`item.type === 'text'` 渲染文本，`item.type === 'image'` 渲染图片 | `promotion` / `pr_detail_card`, `pr_detail_img` | 扁平化为单段 `desc` + 单图 `pr_detail_img`，且 `pr_detail_img` 的 `visible_when` 写死 `{ path: "$data.promo.default_tab.image", neq: "" }` | **偏差（Bug）**：切换 Tab 后图片显隐仍绑定 `default_tab.image` 而非当前选中 Tab 的图片；不支持多图/多段混排 |
| `pages/promotionPage/index` | 客服面板显隐 | `index.wxml:37,39,40` `customerServiceInfo.img \|\| customerServiceInfo.wx` 控制卡片，内部各自分别判空 | `promotion` / `pr_kf_card`, `pr_kf_qr` | 卡片常驻，`pr_kf_qr` 判 `qr_code neq ""`，微信号无值兜底「联系客服获取」 | **一致**（轻微差异：无客服信息时仍展示卡片） |

---

### 第 4 页：`pages/searchResultPage/index`（单曲分析结果） ↔ `search_result`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/searchResultPage/index` | 未登录 Mock / 遮罩 | `index.wxml:4,36,79` `wx:if="{{showMockData}}"` 控制 `loginTipBar`、`dataMask`、`loginBottomButton` | `search_result` | 未实现 | **缺失** |
| `pages/searchResultPage/index` | 收藏按钮双态切换 | `index.wxml:15` `isFavorited ? 'favorited.png' : 'favorite.png'`，点击切换 add/remove | `search_result` / `sr_fav_btn` | 静态按钮 `⭐ 收藏`，仅绑定 `favorite/add`，无 `is_favorite` 查询与取消收藏态 | **偏差**：已收藏歌曲仍显示「⭐ 收藏」且无法取消收藏 |
| `pages/searchResultPage/index` | 播放量日期标签（今日/昨日/上次） | `index.wxml:24` `{{dayLabel}}预估播放量`（`index.js:144-154` 动态计算） | `search_result` / `sr_play_lbl` | 静态写死 `昨日预估播放量` | **偏差** |
| `pages/searchResultPage/index` | VIP 详细图表 vs 非 VIP 申请开通 | `index.wxml:43,50` `wx:if="{{isVip}}"` 与 `wx:else` 互斥 | `search_result` / `sr_chart_vip_btn`, `sr_chart_lock_btn` | `is_vip eq true` 与 `is_vip neq true` 互斥 | **一致** |
| `pages/searchResultPage/index` | 歌曲溯源入口 | `index.wxml:60` `wx:if="{{hasTraceAccess}}"`（登录后均为 `true`） | `search_result` / `sr_trace_btn` | 常驻显示 | **一致** |

---

### 第 5 页：`pages/searchChartPage/index`（单曲趋势图表） ↔ `search_chart`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/searchChartPage/index` | 整页 VIP 门禁（含日期选择器） | `index.wxml:7,127` `wx:elif="{{canViewSongDetail}}"` 包裹歌曲卡、日期选择器、统计、图表、趋势；`wx:else` 仅显 VIP 提示卡 | `search_chart` / `sc_vip_content`, `sc_vip_lock` | 日期选择器 `sc_date_row` 放在 VIP 门禁之外，非 VIP 仍可操作日期选择器触发请求；统计+图表由 `is_vip eq true` 控制 | **偏差**：非 VIP 仍暴露日期选择器且可发起 `song_detail` 请求 |
| `pages/searchChartPage/index` | 歌曲趋势明细卡片（健康分/完播率/复播率/解读） | `index.wxml:73,79,109,112` `wx:if="{{trendList.length > 0}}"` 及内部字段判空 | `search_chart` | 未实现 `trendList` 卡片 | **缺失**：缺少每日健康分、完播率、复播率与趋势解读展示 |

---

### 第 6 页：`pages/playlistPage/index`（歌单分析） ↔ `playlist_analysis`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/playlistPage/index` | 监听状态徽章（已监听/未监听） | `index.wxml:21` `wx:if="{{isLoggedIn && !showMockData}}"` + `isMonitored ? 'monitored' : 'not-monitored'` | `playlist_analysis` / `pa_mon_badge` | 常驻显示，`conditional_tw: { path: "$data.pl_stat.is_monitored", neq: true }` 切灰底 | **一致** |
| `pages/playlistPage/index` | 收藏按钮双态 | `index.wxml:13` `isFavorited` 双态切换 add/remove | `playlist_analysis` / `pa_fav_btn` | 仅绑定 `favorite/add`，无已收藏态 | **偏差** |
| `pages/playlistPage/index` | 歌单简介卡片 | `index.wxml:34` `wx:if="{{playlistInfo.play_list_desc}}"` | `playlist_analysis` / `pa_desc_card` | 常驻显示，空值兜底 `暂无简介` | **一致**（轻微差异） |
| `pages/playlistPage/index` | 增量数据卡片（较前一日） | `index.wxml:45` `wx:if="{{hasIncr}}"`（4 项任一 `>0` 才显示） | `playlist_analysis` / `pa_incr_hdr`, `pa_incr` | 常驻显示，无数据时展示 4 个 `0` | **偏差** |
| `pages/playlistPage/index` | 歌单高级分析 VIP 门禁 | `index.wxml:69,73` `wx:if="{{isVip}}"` 显「查看高级分析」，`wx:else` 显「申请开通VIP」弹客服 | `playlist_analysis` / `pa_actions` | 菜单项常驻且直接跳转 `playlist_advanced_analysis`，未在当前页做 VIP 拦截 | **偏差**：依赖目标页 `playlist_advanced_analysis` 二次拦截 |
| `pages/playlistPage/index` | 歌单数据导出入口 | `index.wxml:79` `wx:if="{{isLoggedIn && !showMockData}}"` | `playlist_analysis` / `pa_actions` | 常驻显示 | **一致** |

---

### 第 7 页：`pages/artistSearchPage/index`（歌手搜索/分析） ↔ `artist_search`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/artistSearchPage/index` | `artist_data_analysis` 专项权限门禁 | `index.js:246-261` 无权限时设置 `error='该服务需申请开通后使用'`、不发请求、2s 后弹客服弹窗 | `artist_search` | 未在模板层校验 `$data.me.has_artist_permission`（数据源未拉取 `me`），直接请求 `artist/songs_data` | **缺失**：无权限用户缺少前端锁屏与客服引导，直接依赖接口报错 |
| `pages/artistSearchPage/index` | 收藏按钮双态 | `index.wxml:45-46` `isFavorited ? '★' : '☆'` | `artist_search` | 无收藏按钮 | **缺失** |
| `pages/artistSearchPage/index` | 5 张图表卡片显隐 | `index.wxml:55,74,84,92,100,108` `aggregatedData.length > 0` / `allSongs.length > 0` | `artist_search` / `as_chart_card` | 仅保留 1 张折线图且常驻显示，缺少渠道分析/有效播放率/TOP 歌曲贡献图 | **偏差** |

---

### 第 8 页：`pages/userSearchPage/index`（用户歌单搜索/分析） ↔ `user_search`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/userSearchPage/index` | `user_playlist_data_analysis` 专项权限门禁 | `index.js:259-274` 无权限时不发请求，展示错误并弹客服弹窗 | `user_search` | 未在模板层校验 `has_user_playlist_permission`，直接请求接口 | **缺失** |
| `pages/userSearchPage/index` | 一键监听按钮禁用与加载态 | `index.wxml:77-79` `disabled="{{isMonitoringAll}}" loading="{{isMonitoringAll}}"` + 三元文案 | `user_search` / `us_monitor_btn` | 静态按钮，无 `isMonitoringAll` 禁用态；缺少「刷新状态」按钮 | **偏差** |
| `pages/userSearchPage/index` | 已监听歌单汇总区 vs 未监听歌单区 | `index.wxml:91,151,194` 分别按 `qualified_playlists.length > 0` 与 `low_quality_playlists.length > 0` 独立显隐 | `user_search` / `us_list` | 合并为单一歌单列表，未区分已监听/未监听分组 | **偏差** |
| `pages/userSearchPage/index` | 强制加入稳定库 `+` 按钮 | `index.wxml:213-215` `wx:if="{{userData.enable_add_todo}}"` + `forceAddingPlaylistId === item.playlist_id ? '...' : '+'` | `user_search` | 未实现 `enable_add_todo` 条件按钮 | **缺失** |

---

### 第 9 页：`pages/myFavorites/index`（我的收藏） ↔ `my_favorites`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/myFavorites/index` | 收藏日报卡片显隐 | `index.wxml:6` `wx:if="{{!showMockData}}"` | `my_favorites` / `mf_sub_card` | 常驻显示 | **一致**（登录态下） |
| `pages/myFavorites/index` | 订阅状态徽章 & 详情提示 | `index.wxml:12-19` `isSubscribed` 控制徽章与详情块；`wx:if="{{checkFlag}}"` 控制可用授权行 | `my_favorites` / `mf_sub_badge`, `mf_sub_info` | `is_subscribed eq true` 显详情，`neq true` 切半透明徽章；未单独判断 `checkFlag` | **一致**（轻微差异） |
| `pages/myFavorites/index` | 订阅 / 取消订阅按钮互斥 | `index.wxml:24,27` `wx:if="{{!isSubscribed}}"` 与 `wx:else` | `my_favorites` / `mf_sub_toggle`, `mf_unsub_btn` | `is_subscribed neq true` 与 `eq true` 互斥 | **一致** |
| `pages/myFavorites/index` | 「查看日报」与「订阅」VIP 拦截 | `index.js:263,425` 非 VIP 弹窗提示「收藏日报属于VIP，可联系客服申请开通」 | `my_favorites` / `mf_view_dr`, `mf_sub_toggle` | 未校验 `$data.me.is_vip`，非 VIP 可直接点击跳转或发起订阅请求 | **偏差（权限门禁缺失）** |
| `pages/myFavorites/index` | 歌手 / 用户歌单 Tab 锁图标与拦截 | `index.wxml:42-58` 无权限时 Tab 加 `disabled` 类 + `🔒` 图标，点击直接弹客服不切 Tab | `my_favorites` / `mf_filter`, `mf_artist_lock`, `mf_user_pl_lock` | Tab 栏无 `🔒` 图标，允许切 Tab 后在内容区用 `has_artist_permission` / `has_user_playlist_permission` 互斥展示锁屏卡或列表 | **一致**（交互路径微调，门禁有效） |
| `pages/myFavorites/index` | 4 组收藏列表互斥显隐 | `index.wxml:69,92,113,134` 按 `activeTab` 4 态互斥 | `my_favorites` / `mf_tab_songs`, `mf_tab_playlists`, `mf_tab_artists`, `mf_tab_user_playlists` | `songs` 用 `and(neq playlist, neq artist, neq user_playlist)` 兜底默认态，其余 3 组 `eq` 互斥 | **一致** |

---

### 第 10 页：`pages/dailyReport/index`（每日战报/收藏日报） ↔ `daily_report`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/dailyReport/index` | 「订阅日报」vs「取消订阅」 | `index.wxml:43,50` `!isSubscribed` 与 `isSubscribed` 互斥 | `daily_report` / `dr_sub_btn`, `dr_unsub_btn` | `is_subscribed neq true` 与 `eq true` 互斥 | **一致** |
| `pages/dailyReport/index` | 「立即发送通知」按钮 | `index.wxml:58` `wx:if="{{isSubscribed}}"`（仅已订阅显示）；`index.js:239` `availableAuthCount === 0` 拦截 | `daily_report` / `dr_send_now_btn` | 常驻显示（未限制 `is_subscribed eq true`），且无 `availableAuthCount === 0` 前端拦截 | **偏差**：未订阅或 0 授权用户仍可点击触发接口 |
| `pages/dailyReport/index` | 4 类分类增量统计 & 4 组明细区 | `index.wxml:86,90,94,98,106,131,157,183` 仅当对应数组 `length > 0` 时渲染 | `daily_report` / `dr_songs`, `dr_pl`, `dr_artists_tbl`, `dr_user_pl` | 4 组概览与明细均常驻显示（空时渲染空态占位） | **偏差**（视觉更冗长，无功能风险） |
| `pages/dailyReport/index` | 禁用微信分享 | `index.js:25,35-45` 调用 `wx.hideShareMenu` | `daily_report` | 模板层未声明禁止分享配置 | **偏差** |

---

### 第 11 页：`pages/playlistAdvancedAnalysis/index`（歌单高级分析） ↔ `playlist_advanced_analysis`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/playlistAdvancedAnalysis/index` | VIP 门禁 | `index.js:155-169` 非 VIP 不发请求，Toast 后 2s 弹客服弹窗 | `playlist_advanced_analysis` / `paa_ret_unlocked`, `paa_ret_locked` | `is_vip eq true` 与 `neq true` 互斥 | **一致**（但数据源 `on_load` 仍会发起 `analyze_advanced` 请求） |
| `pages/playlistAdvancedAnalysis/index` | 每日歌曲排名变化折叠面板 | `index.wxml:63,68,74` `dailyTrackChanges.length > 0` + `dayItem.isOpen` 控制展开/收起 + 5 种变化徽章（新增/上升/下降/保持/已移除） | `playlist_advanced_analysis` / `paa_tbl` | 简化为 3 列表格（日期/播放量/日增量），无折叠曲目排名变化 | **偏差** |

---

### 第 12 页：`pages/songTracePage/index`（单曲溯源） ↔ `song_trace`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/songTracePage/index` | 「申请增加溯源报告次数」按钮 | `index.wxml:104` `wx:if="{{availableReportCount < dateCount}}"`（仅余额不足时显示） | `song_trace` / `st_quota_add_btn` | 常驻显示在顶部紫色配额卡片右侧 | **一致**（交互优化，随时可充值） |
| `pages/songTracePage/index` | 历史报告「下载JSON」与通知状态 | `index.wxml:125,129` `wx:if="{{item.notificationStatusText}}"`、`wx:if="{{item.canDownload}}"`（仅 `ready` 显下载） | `song_trace` / `st_hist_row` | 无独立下载按钮与通知失败状态，整行跳转详情页 | **偏差** |
| `pages/songTracePage/index` | 运行中表单禁用与按钮文案 | `index.wxml:29,51,68,97-100` `isLoading \|\| isRunningReport \|\| isResolvingSongId` 禁用输入与日期，按钮三态文案 | `song_trace` / `st_run_btn` | 无运行中动态禁用与三态文案 | **偏差** |

---

### 第 13 页：`pages/songTraceReportDetail/index`（溯源报告详情） ↔ `song_trace_report_detail`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/songTraceReportDetail/index` | 公开免登录访问 | `index.js:42` 调用公开接口 `getPublicSongTraceReportDetail` | `song_trace_report_detail` | 数据源指向公开路径 `/mini_analysis/song_trace_report/detail` | **一致** |
| `pages/songTraceReportDetail/index` | 来源分布/统计概览/歌单前3首高亮 | `index.wxml:22,30,79,103,113,134` 多段条件显隐 + `song.song_id === songData.song_id` 高亮当前歌曲 | `song_trace_report_detail` / `strd_tbl` | 简化为单张 3 列表格（日期/来源/增量播放），缺少来源分布、排名分布统计与歌单前 3 首高亮 | **偏差** |

---

### 第 14 页：`pages/playlistExportPage/index`（歌单导出） ↔ `playlist_export`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/playlistExportPage/index` | 「申请增加导出次数」按钮 | `index.wxml:88` `wx:if="{{playlistExportCount < 1}}"` | `playlist_export` / `pe_quota_add_btn` | 常驻显示在顶部绿色配额卡片右侧 | **一致**（交互优化） |
| `pages/playlistExportPage/index` | 历史记录「下载」按钮 | `index.wxml:116` `wx:if="{{item.canDownload}}"`（仅 `ready` 显示） | `playlist_export` / `pe_hist_row` | 无独立下载按钮，点击整行跳转详情页 | **偏差** |

---

### 第 15 页：`pages/playlistExportDetail/index`（歌单导出详情） ↔ `playlist_export_detail`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/playlistExportDetail/index` | 公开免登录访问与下载 | `index.js:37,103` 公开详情 + 公开下载 | `playlist_export_detail` | 指向公开路径 `/mini_analysis/playlist_export/detail` 与 `/download` | **一致** |
| `pages/playlistExportDetail/index` | 汇总卡片 & 按日快照与导出歌曲列表 | `index.wxml:16,33,42,47` 展示 `summary` 3 项汇总及每日快照/4 项增量/导出歌曲列表 | `playlist_export_detail` / `ped`, `ped_download` | 仅展示标题头 + 下载按钮，缺少 `summary` 与按日快照/歌曲明细渲染 | **缺失** |

---

### 第 16 页：`pages/artistShield/index`（歌手盾首页） ↔ `artist_shield`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/artistShield/index` | `artist_shield` 权限门禁 | `index.js:55-62` 无权限直接弹出 `customerServiceModal` | `artist_shield` | 未在模板层校验 `has_artist_shield`，直接渲染页面 | **缺失** |
| `pages/artistShield/index` | 未订阅提示条 & 底部按钮文案 | `index.wxml:70,112` `wx:if="{{!isSubscribed}}"` 显提示条；按钮 `isSubscribed ? '订阅管理' : '订阅通知'` | `artist_shield` / `ash_menu` | 固定菜单项「配置告警订阅」，无订阅态提示条 | **偏差** |
| `pages/artistShield/index` | 近 24 小时时间窗口选择器 | `index.wxml:59-66` `picker mode="selector"` 切换 `windowTime` | `artist_shield` | 未实现时间窗口选择器 | **缺失** |
| `pages/artistShield/index` | 歌手行异常数 & 异常态徽章 | `index.wxml:95,100` `item.abnormal_count > 0` 显异常数；`item.is_abnormal` 切红/绿徽章 | `artist_shield` / `ash_artist_status` | 固定蓝色文字 `{{$item.status_text \| default:'正常'}} ›`，无红/绿条件样式 | **偏差** |

---

### 第 17 页：`pages/artistShield/artist`（歌手盾单歌手详情） ↔ `artist_shield_artist`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/artistShield/artist` | 3 态筛选器（全部/正常/异常）联动表格 | `artist.wxml:4-27,116-128,139` WXS `computed.getFilteredSongs(songs, filterType, sortBy)` 实时过滤并按 `hourly_play` 降序 | `artist_shield_artist` / `asa_filter`, `asa_tbl` | `asa_filter` 更新 `$state.asa_status_filter`，但 `asa_tbl` 绑定 `{{$data.shield_artists.items}}` **未接入任何 `filter_eq` 管道或重查动作** | **偏差（Bug）**：点击「全部/正常/异常」仅高亮 Chip，列表数据不会过滤 |
| `pages/artistShield/artist` | 粉丝增减正负色 & 0 值隐藏 | `artist.wxml:74,84` `wx:if="{{artistFansDiff !== 0}}"` + 正绿负红 | `artist_shield_artist` / `asa` KPI | 拼接展示 `({{$data.shield_artists.artist_fans_incr \| default:'0'}})`，0 值仍显示 `(0)` 且无正负色 | **偏差** |
| `pages/artistShield/artist` | 异常评分显隐 | `artist.wxml:156` `wx:if="{{item.is_abnormal}}"` 才显示评分 | `artist_shield_artist` / `asa_tbl` | 表格固定列常驻展示 `abnormal_score` | **一致**（表格形态差异） |

---

### 第 18 页：`pages/artistShield/subscribe`（歌手盾订阅管理） ↔ `artist_shield_subscribe`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `pages/artistShield/subscribe` | 订阅状态徽章样式 | `subscribe.wxml:19-21` `status-badge--{{isSubscribed ? 'active' : 'inactive'}}` | `artist_shield_subscribe` / `ass_status_badge` | 固定绿底绿字，无 `is_subscribed neq true` 灰底 `conditional_tw` | **偏差** |
| `pages/artistShield/subscribe` | 双模板授权次数区显隐 | `subscribe.wxml:38` `wx:if="{{isSubscribed && checkFlag}}"`（仅已订阅且开启持续订阅时显示） | `artist_shield_subscribe` / `ass_auth_daily`, `ass_auth_alert` | 无 `visible_when`，未订阅时也常驻显示 | **偏差**：未订阅时点击「补充授权」缺少原版 `请先订阅通知` 拦截 |
| `pages/artistShield/subscribe` | 「订阅通知」vs「取消订阅」互斥 | `subscribe.wxml:97-100` 单按钮三元切换 `isSubscribed ? '取消订阅' : '订阅通知'` | `artist_shield_subscribe` / `ass_sub_both_btn`, `ass_unsub_btn` | 两按钮并排常驻显示，无 `visible_when` 互斥 | **偏差** |
| `pages/artistShield/subscribe` | 测试功能区 & 通知时间设置卡片 | `subscribe.wxml:104,125` 均受 `wx:if="{{isSubscribed}}"` 控制 | `artist_shield_subscribe` / `ass_test_box`, `ass_time_card` | 均无 `visible_when`，未订阅时也常驻显示 | **偏差**：未订阅用户可点击测试发送与保存时间设置 |
| `pages/artistShield/subscribe` | 授权次数颜色（充足/不足） | `subscribe.wxml:50,71` `dailyReportAuthCount > 0 ? 'sufficient' : 'insufficient'` | `artist_shield_subscribe` / `ass_auth_daily_cnt`, `ass_auth_alert_cnt` | 固定绿色/橙色，无 `0` 次不足告警色 | **偏差** |

---

## 2. 重点高危差异摘要（供 `neutral-auditor` 与后续修复优先关注）

1. **权限与门禁类（高危）**：
   - `analysis_home`：`ah_search_type` 未按 `artist_data_analysis` / `user_playlist_data_analysis` 过滤；`ah_custom_rank_date` 未按 `allow_date_switch` 控制显隐。
   - `artist_search` / `user_search` / `artist_shield`：模板层未校验专项权限并弹出客服弹窗。
   - `my_favorites`：「查看日报」「订阅」未校验 VIP；`daily_report`：「立即发送通知」未限制 `is_subscribed eq true`。
2. **交互逻辑 Bug 类（高危）**：
   - `artist_shield_artist`：`asa_filter`（全部/正常/异常）点击后未过滤 `asa_tbl` 数据。
   - `promotion`：`pr_detail_img` 的 `visible_when` 写死 `$data.promo.default_tab.image`；首屏 `$state.promo_tab` 为空时无默认高亮 Tab。
   - `artist_shield_subscribe`：未订阅态未隐藏授权次数区、测试发送区与通知时间设置卡。
3. **未登录降级与状态双态缺失类（中危）**：
   - 9 个数据中心页缺少未登录 Mock/遮罩态；`search_result` / `playlist_analysis` 收藏按钮缺少已收藏态与取消收藏切换。
