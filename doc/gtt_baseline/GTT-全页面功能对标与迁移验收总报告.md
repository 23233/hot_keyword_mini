# 歌推推（GTT）全页面功能对标与 SDUI 2.0 迁移验收总报告

> **基线工程（只读）**：`C:\Users\Admin\Desktop\projects\gtt\gtt`（原版小程序 36 页）与 `C:\Users\Admin\Desktop\projects\gtt\gtt_bk`（原版后端）
> **迁移目标工程**：`c:\Users\Admin\Desktop\projects\hot_keyword_mini`（SDUI 2.0 后端 `services/gtt_template.go`、`services/gtt_adapter.go` + 前端 `minifront`）
> **生产接口地址**：`https://wx.a0free.com`
> **专项基线文档**：
> - 数据中心 18 页规格：[01-datacenter-spec.md](01-datacenter-spec.md)
> - 听歌/音游/通用 18 页规格：[02-music-and-common-spec.md](02-music-and-common-spec.md)
> - 原版 19 张最终态截图索引：[00-screenshots-index.md](00-screenshots-index.md)
> - 中立审查与 20 项差异清单：[03-audit-and-gap-report.md](03-audit-and-gap-report.md)

---

## 一、全量 36 页功能对标矩阵

原版 `app.json` 共计 **36 个页面**；SDUI 2.0 架构覆盖 **34 个远端动态页** + **2 个纯本地高频帧动画音游页（保留原生实现）**，合计 **36 / 36 页 100% 闭环覆盖**。

### 1.1 数据中心模块（18 页）

| 序号 | 原版页面路径 | SDUI 2.0 `page_id` | 导航栏标题 | 核心接口 | 对齐状态 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 1 | `pages/index/index` | `analysis_home` | 歌推推数据分析 | `/mini_analysis/rank_list`、`/mini_analysis/playlist/top_increment`、`/mini_analysis/u/custom_playlist_ranks`、`/mini_analysis/u/artist_shield/summary_report`、`/mini/u/info` | 已对齐（已修复 P0-01/P0-02/P1-01/P2-01） |
| 2 | `pages/analysisProfile/index` | `analysis_profile` | 数据服务 | `/mini/u/info`、`/mini_analysis/u/custom_playlist_ranks?include_all=1`、`/mini_analysis/u/song_trace_report/status`、`/mini_analysis/u/playlist_export/status` | 已对齐（已修复 P0-03/P2-02） |
| 3 | `pages/promotionPage/index` | `promotion` | 热歌推广 | `/mini/promotion/config`、`/mini/kf_info` | 已对齐（已修复 P0-04） |
| 4 | `pages/searchResultPage/index` | `search_result` | 歌曲分析结果 | `/mini_analysis/u/analyze_song`、`/mini_analysis/u/favorite/add` | 已对齐（已修复 P0-05） |
| 5 | `pages/searchChartPage/index` | `search_chart` | 歌曲数据走势 | `/mini_analysis/u/song_detail`（含 `start_date`/`end_date`） | 已对齐（已修复 P0-06） |
| 6 | `pages/playlistPage/index` | `playlist_analysis` | 歌单分析 | `/mini_analysis/u/playlist/detail_analyze`、`/mini_analysis/u/playlist/contact`、`/mini_analysis/u/playlist_export/status` | 已对齐（已修复 P0-07） |
| 7 | `pages/artistSearchPage/index` | `artist_search` | 歌手数据分析 | `/mini_analysis/u/artist/songs_data` | 已对齐 |
| 8 | `pages/userSearchPage/index` | `user_search` | 达人歌单分析 | `/mini_analysis/u/user/playlists_data`、`/mini_analysis/u/user/monitor_all_playlists` | 已对齐 |
| 9 | `pages/myFavorites/index` | `my_favorites` | 我的收藏 | `/mini_analysis/u/favorite/list`、`/mini_analysis/u/daily_report/status` | 已对齐（已修复 P1-02） |
| 10 | `pages/dailyReport/index` | `daily_report` | 收藏日报 | `/mini_analysis/u/daily_report/data`、`/mini_analysis/u/daily_report/status`、`/mini_analysis/u/daily_report/send_now` | 已对齐（已修复 P0-08/P2-02） |
| 11 | `pages/playlistAdvancedAnalysis/index` | `playlist_advanced_analysis` | 歌单高级分析 | `/mini_analysis/u/playlist/analyze_advanced`（含 `start_date`/`end_date`） | 已对齐（已修复 P0-09） |
| 12 | `pages/songTracePage/index` | `song_trace` | 歌曲溯源 | `/mini_analysis/u/song_trace_report/status`、`/mini_analysis/u/song_trace_report/create` | 已对齐（已修复 P0-10/P2-02） |
| 13 | `pages/songTraceReportDetail/index` | `song_trace_report_detail` | 追踪报告详情 | `/mini_analysis/song_trace_report/detail`、`/mini_analysis/song_trace_report/download`（公开免登录路由） | 已对齐（已修复 P0-12） |
| 14 | `pages/playlistExportPage/index` | `playlist_export` | 歌单数据导出 | `/mini_analysis/u/playlist_export/status`、`/mini_analysis/u/playlist_export/create` | 已对齐（已修复 P0-11/P2-02） |
| 15 | `pages/playlistExportDetail/index` | `playlist_export_detail` | 导出任务详情 | `/mini_analysis/playlist_export/detail`、`/mini_analysis/playlist_export/download`（公开免登录路由） | 已对齐（已修复 P0-12） |
| 16 | `pages/artistShield/index` | `artist_shield` | 歌手盾监控 | `/mini_analysis/u/artist_shield/summary_report`、`/mini_analysis/u/artist_shield/subscription_status` | 已对齐（已修复 P1-03） |
| 17 | `pages/artistShield/artist` | `artist_shield_artist` | 歌手盾详细报告 | `/mini_analysis/u/artist_shield/artist_report` | 已对齐（已修复 P1-04） |
| 18 | `pages/artistShield/subscribe` | `artist_shield_subscribe` | 告警订阅设置 | `/mini_analysis/u/artist_shield/subscription_status`、`/mini_analysis/u/artist_shield/update_notify_time` | 已对齐（已修复 P0-13） |

### 1.2 听歌 / 音游 / 通用模块（18 页）

| 序号 | 模块 | 原版页面路径 | SDUI 2.0 `page_id` / 迁移策略 | 对齐状态 |
| :--- | :--- | :--- | :--- | :--- |
| 19–29 | 听歌（11 页） | `musicHome`、`musicSearch`、`musicTag`、`musicPlayer`、`musicSong`、`musicPlaylist`、`musicWorks`、`musicUpload`、`musicRights`、`musicCredits`、`musicInsights` | 1:1 映射 11 个 SDUI 2.0 页面（`music_home` ~ `music_insights`），含动态换链播放、上传会话、积分流水与权利证明 | 已对齐 |
| 30 | 音游入口 | `pages/gamePage/index` | `game_hub`（含「节拍回声」与「轨道节拍」大视觉入口卡） | 已对齐 |
| 31–32 | 纯本地音游（2 页） | `pages/beatEchoGame/index`、`pages/orbitBeatGame/index` | **P1-05 架构定位**：两页为纯本地高频帧动画音游（60fps Canvas/音频节奏判定），不走远端 SDUI 协议渲染，保留微信小程序原生本地页面实现 | 架构确认 |
| 33–36 | 我的/登录/协议（4 页） | `profilePage`、`login`、`serviceAgreement`、`privacyPolicy` | `profile`、`login`、`service_agreement`、`privacy_policy`（含完整法律正文与账户菜单） | 已对齐 |

---

## 二、20 项对标差异修复闭环记录

针对 [03-audit-and-gap-report.md](03-audit-and-gap-report.md) 提出的 **20 项差异**（P0 级 13 项、P1 级 5 项、P2 级 2 项），已全部闭环处理：

| 编号 | 级别 | 涉及页面 | 修改文件 | 修复摘要 | 状态 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **P0-01** | P0 | `analysis_home` | `services/gtt_template.go`、`services/gtt_adapter.go` | `shield_status` 改拉 `/mini_analysis/u/artist_shield/summary_report`，新增 `adaptGTTArtistShieldSummaryReport` 根据 `is_abnormal` 输出 `status: abnormal/normal` | 已闭环 |
| **P0-02** | P0 | `analysis_home` | `services/gtt_template.go` | 非 VIP 流量分布锁屏卡片「申请开通 VIP」按钮改为 `gttOpenVIPModalAction()` | 已闭环 |
| **P0-03** | P0 | `analysis_profile` | `services/gtt_template.go` | 补齐 `custom_ranks`/`trace_status`/`export_status` 3 个数据源，补齐 7 项服务状态总览卡、权限列表、定制歌单榜、近 30 天溯源报告与歌单导出记录 | 已闭环 |
| **P0-04** | P0 | `promotion` | `services/gtt_template.go`、`services/gtt_adapter.go` | 重构为横向渠道 Tab 切换 + 图文介绍卡 + 底部 `/mini/kf_info` 专属客服二维码与复制微信号 | 已闭环 |
| **P0-05** | P0 | `search_result` | `services/gtt_template.go`、`services/gtt_adapter.go` | 补齐歌曲主卡（昨日预估播放 + 收藏按钮）、6 大数据来源明细卡片（榜单/搜索/算法/主动/歌单/其他）、VIP 跳 `search_chart`/非 VIP 弹客服、歌曲溯源入口 | 已闭环 |
| **P0-06** | P0 | `search_chart` | `services/gtt_template.go`、`services/gtt_adapter.go` | 补齐默认近 7 日起止日期选择器与重拉逻辑、5 项统计（总播放/总到账/到账率/日均播放/日均到账率）、折线图 + 6 大来源柱状图、非 VIP 锁屏与客服弹窗 | 已闭环 |
| **P0-07** | P0 | `playlist_analysis` | `services/gtt_template.go`、`services/gtt_adapter.go` | 补齐歌单封面、监听状态徽章（`已监听`/`未监听`）、收藏按钮、「获取联系方式」按钮、歌单简介卡片、较前一日 4 项增量网格及导出剩余次数展示 | 已闭环 |
| **P0-08** | P0 | `daily_report` | `services/gtt_template.go` | 重构为原版紫蓝渐变头 + 订阅控制卡（订阅/取消/补充授权/立即发送通知）+ 4 类增量概览卡 + 4 组收藏明细列表（songs/playlists/artists/user_playlists） | 已闭环 |
| **P0-09** | P0 | `playlist_advanced_analysis` | `services/gtt_template.go` | 补齐 7 天日期选择器与 `start_date`/`end_date` 参数、播放与日增量趋势图、每日快照列表、非 VIP 锁屏与 `gttVIPServiceModal` | 已闭环 |
| **P0-10** | P0 | `song_trace` | `services/gtt_template.go`、`services/gtt_adapter.go` | 补齐顶部剩余次数卡片（`available_report_count`）、开始+结束双日期选择器（默认昨天）、双参提交与余额不足引导客服按钮 | 已闭环 |
| **P0-11** | P0 | `playlist_export` | `services/gtt_template.go`、`services/gtt_adapter.go` | 补齐顶部剩余次数卡片（`available_export_count`）、`gttVIPServiceModal` 申请增加次数入口、默认昨天日期与近 30 天导出记录 | 已闭环 |
| **P0-12** | P0 | `song_trace_report_detail` / `playlist_export_detail` | `services/gtt_template.go` | 详情与下载路由统一改为公开免登录路径 `/mini_analysis/song_trace_report/detail|download` 与 `/mini_analysis/playlist_export/detail|download` | 已闭环 |
| **P0-13** | P0 | `artist_shield_subscribe` | `services/gtt_template.go`、`services/gtt_template_test.go` | 修正 `/mini_analysis/u/artist_shield/update_notify_time` 请求体字段为 `notify_start_hour`/`notify_end_hour`，默认结束时间改为 `23` | 已闭环 |
| **P1-01** | P1 | `analysis_home` | `services/gtt_template.go`、`services/gtt_adapter.go` | 输出 `unofficial_count`/`official_count` 并在歌单切换条展示「达人 N / 非达人 M」 | 已闭环 |
| **P1-02** | P1 | `my_favorites` | `services/gtt_template.go` | 歌曲行点击改为跳 `search_result`；歌手/用户歌单 Tab 无权限时展示锁提示卡片与客服弹窗入口 | 已闭环 |
| **P1-03** | P1 | `artist_shield` | `services/gtt_template.go`、`services/gtt_adapter.go` | 补齐今日总开播/护航状态/保护歌手/总歌曲数/上个小时/异常歌曲 6 项概览指标 | 已闭环 |
| **P1-04** | P1 | `artist_shield_artist` | `services/gtt_template.go`、`services/gtt_adapter.go` | 补齐今日总开播、歌手粉丝/用户粉丝增减、全部/正常/异常 3 态筛选栏与歌曲明细字段映射 | 已闭环 |
| **P1-05** | P1 | `game_hub` | 本总报告 | 明确标注 `beatEchoGame`、`orbitBeatGame` 2 个高频帧动画音游页保留本地原生实现，不走远端 SDUI | 已确认 |
| **P2-01** | P2 | `analysis_home` | `services/gtt_template.go` | 定制榜元信息卡片兜底由 `'30'`/`'3'`/`'2027-05-30'` 修正为 `'0'`/`'0'`/`'-'` | 已闭环 |
| **P2-02** | P2 | 多页标题 | `services/gtt_template.go` | 统一对齐原版标题：`数据服务`、`收藏日报`、`歌曲溯源`、`歌单数据导出` | 已闭环 |

---

## 三、测试、构建与截图对照验证结果

### 3.1 自动化测试与编译构建（100% PASS）

- `go test -count=1 ./...`：**PASS**（全仓库所有包通过，含 `hot_keyword/services` 全部模板与适配器单测）
- `go build ./...`：**PASS**
- `go build -tags pro ./...`：**PASS**
- `minifront` `npm run type-check`：**PASS**
- `minifront` `npm run test:sdui`：**PASS**（65 / 65 用例全部通过）
- `minifront` `TARO_APP_API_BASE=https://wx.a0free.com npm run build:weapp`：**PASS**（15.88s 编译成功）

### 3.2 原版 vs SDUI 2.0 真机截图对照说明

- **原版基线截图**：已完成 19 张最终态真机截图（`doc/gtt_baseline/screenshots/orig_01_*.jpg` ~ `orig_19_*.jpg`），详见 [00-screenshots-index.md](00-screenshots-index.md)，经中立审查员逐张肉眼核验 100% 无加载态/骨架屏废图。
- **SDUI 2.0 实机复验状态**：`@wx-capturer` 已使用微信开发者工具加载最新构建的 `minifront/dist`（连接生产接口 `https://wx.a0free.com`），实测确认当前线上服务器 `https://wx.a0free.com` 仍运行旧版 Go 后端进程与旧版 DB 模板，尚未部署本次本地仓库的新版 `gtt_template.go` 与 `gtt_adapter.go`。待生产服务器完成部署并刷新 DB 模板后，即可执行线上终态截图补采。

---

## 四、全站 36 页逐元素显示逻辑对标与架构承接说明（`VIS-01` ~ `VIS-12`）

基于 [04-visibility-logic-datacenter.md](04-visibility-logic-datacenter.md)（数据中心 18 页）与 [05-visibility-logic-music-common.md](05-visibility-logic-music-common.md)（其余 18 页）的全量逐行显隐逻辑扫描，以及 [03-audit-and-gap-report.md](03-audit-and-gap-report.md) 第四节提炼的 **12 项核心显隐逻辑缺陷（`VIS-01` ~ `VIS-12`）**，已全部一次性闭环处理：

| 编号 | 级别 | 涉及页面 | 修复/承接摘要 | 状态 |
| :--- | :---: | :--- | :--- | :---: |
| **VIS-01** | P0 | `music_home` / `profile` / `analysis_profile` | `gttMiniPlayerBlock`、`pf_avatar`、`ap_avatar` 的 `neq: ""` 统一升级为 `and: [{path, exists: true}, {path, neq: ""}]`，根治 `undefined neq ""` 误显 | 已闭环 |
| **VIS-02** | P0 | `analysis_home` | `ah_custom_rank_date` 增加 `allow_date_switch eq true` 门禁；`ah_custom_rank_more` 增加 `has_more eq true` 门禁 | 已闭环 |
| **VIS-03** | P0 | `artist_shield_artist` | 表格拆分为全部/正常（`filter_eq:status=normal`）/异常（`filter_eq:status=abnormal`）三组互斥显隐视图，3 态筛选完全生效 | 已闭环 |
| **VIS-04** | P0 | `promotion` | 第 1 个渠道 Tab 补齐 `exists: false && $index == 0` 首屏默认高亮；`pr_detail_img` 显隐与当前选中 Tab 的 `promo_tab_image` 实时联动 | 已闭环 |
| **VIS-05** | P0 | `artist_shield_subscribe` | 双模板授权区、测试发送区、通知时间卡均补齐 `is_subscribed eq true` 门禁；「订阅通知」与「取消订阅」互斥显隐；状态徽章补充未订阅灰底 | 已闭环 |
| **VIS-06** | P0 | `search_chart` / `daily_report` | `sc_date_row` 纳入 `is_vip eq true` 门禁内；`dr_send_now_btn` 补齐 `is_subscribed eq true` 门禁 | 已闭环 |
| **VIS-07** | P0 | `login` | 增加协议勾选切换行（`$state.agreed`），未勾选时展示灰底提示按钮，勾选后展示可点击的「授权手机号并绑定」按钮 | 已闭环 |
| **VIS-08** | P1 | `analysis_home` | 歌手盾状态徽章 `ah_shield_val` 补充 `status == abnormal` 红色告警背景 `bg-[#ff3b30]` | 已闭环 |
| **VIS-09** | P1 | `analysis_profile` | 定制榜行点击补传 `tab=custom_ranks&rank_id=$item.rank_id`，状态标签区分有效（绿）与已过期（灰） | 已闭环 |
| **VIS-10** | P1 | `music_home` / `music_playlist` | `mh_hero_card`、`mh_pl_section`、`mh_scenes_section`、`mpl_play_all` 全部补齐对应数组 `length_gt: 0` 显隐条件 | 已闭环 |
| **VIS-11** | P1 | `music_player` | `mp_play_btn`（`isPlaying neq true`）与 `mp_pause_btn`（`isPlaying eq true`）互斥显隐 | 已闭环 |
| **VIS-12** | P2 | 全站架构承接 | (1) 9 个数据中心页的未登录遮罩/Mock 态在 SDUI 2.0 中由全局 `ResponseInterceptors` 拦截 401 统一跳转 `login` 承接；(2) `artistShield` 朋友圈单页模式由微信端 `wx.getLaunchOptionsSync().scene === 1154` 统一提示在完整小程序中打开；(3) 2 个纯本地高频帧动画音游分包（`subgames/beatEcho`、`subgames/orbitBeat`）保留微信小程序原生本地实现，不走远端 SDUI 协议渲染 | 已确认 |

---

## 五、线上迁移部署核对清单

1. **后端发布**：将本次修复后的 `services/gtt_template.go`、`services/gtt_adapter.go` 编译为生产二进制（`go build -tags pro ./...`）并部署至 `https://wx.a0free.com`。
2. **DB 模板刷新**：执行歌推推 34 页 SDUI 模板同步/初始化逻辑，确保线上数据库中的 `analysis_home`、`analysis_profile`、`promotion`、`search_result`、`search_chart`、`playlist_analysis`、`daily_report`、`playlist_advanced_analysis`、`song_trace`、`playlist_export`、`artist_shield*` 等页面已更新至最新版本。
3. **小程序提审**：使用按生产地址 `https://wx.a0free.com` 构建的 `minifront/dist` 上传微信公众平台并提交审核。
4. **线上回归抽检**：部署完成后重点核验 `analysis_profile`（7 项服务状态）、`promotion`（渠道 Tab + 客服二维码）、`search_result`（6 大来源明细）、`daily_report`（4 组收藏明细）、`song_trace`/`playlist_export`（剩余次数与公开详情分享页）及 `artist_shield_subscribe`（通知时间保存）。
