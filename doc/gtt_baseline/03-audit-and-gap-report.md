# 歌推推（GTT）基准独立审查与 SDUI 2.0 逐页对标差异报告

> **审查员**：`neutral-auditor`（中立独立审查员）
> **审查基线**：原版前端 `C:\Users\Admin\Desktop\projects\gtt\gtt`、原版后端 `C:\Users\Admin\Desktop\projects\gtt\gtt_bk`、原版 19 张真机最终态截图（`doc/gtt_baseline/screenshots/orig_*.jpg`）
> **对标目标**：SDUI 2.0 工程 `c:\Users\Admin\Desktop\projects\hot_keyword_mini`（`services/gtt_template.go`、`services/gtt_adapter.go`、`services/upstream_proxy.go`）

---

## 一、第一轮：基准报告与原版截图独立审查结论

**第一轮审查结论：100% PASS**

1. **页面完整性（36 / 36 页）**：
   - 对照原版 `C:\Users\Admin\Desktop\projects\gtt\gtt\app.json`（第 3–38 行，共 36 页）：
     - `01-datacenter-spec.md` 覆盖数据中心全部 **18 页**；
     - `02-music-and-common-spec.md` 覆盖听歌（11 页）+ 音游（3 页）+ 我的/登录/协议（4 页）共 **18 页**；
     - 合计 **36 页**，一页不少。
2. **数据中心 18 页规格准确性**：
   - 已独立抽查核验 `utils/util.js`（`wanFormat`、`parseNetEaseId`、`checkPermission`、`isPlatformOwnedPlaylistName`）、`app.json` 及各页接口路径、权限门禁、格式化规则，与原版前后端源码一致，无关键遗漏或误写。
3. **原版最终态截图逐张肉眼检验（19 / 19 张 PASS）**：
   - 已通过 `read_file` 逐张核验 `orig_01_index_rankings_soaring.jpg` 至 `orig_19_profile_page.jpg` 全部 19 张截图：
     - 均无「正在加载数据...」加载态、无骨架屏、无错页；
     - `orig_04` 为非达人 0 条合法空态，`orig_07` 为无数据纯渐变背景原版态，`orig_10`/`orig_12`/`orig_16` 为非 VIP/未开通权限的真实客服弹窗态，均已在 `00-screenshots-index.md` 如实标注。

---

## 二、第二轮：SDUI 2.0 逐页对标差异清单（Gap Report）

> 说明：以下按严重程度分为 **P0（阻断性错漏/数据模型错位/接口参数或路径错误）**、**P1（核心功能或交互体验缺失）**、**P2（文案/标题/兜底细节差异）**，请 `@sdui-fixer` 逐条闭环修复。

### P0 级差异（必须全部修复）

| 编号 | 涉及页面 | 定位（文件:行号） | 差异描述（原版 vs 当前 SDUI 2.0） | 修复要求 |
| :--- | :--- | :--- | :--- | :--- |
| **P0-01** | `analysis_home` | `services/gtt_template.go:1381` | 歌手盾入口卡片数据源拉的是 `/mini_analysis/u/artist_shield/subscription_status`，而原版「正常/异常」状态徽章来自 `GET /mini_analysis/u/artist_shield/summary_report` 的 `is_abnormal` 字段。 | 将 `shield_status` 数据源改为 `/mini_analysis/u/artist_shield/summary_report`（并在 `gtt_adapter.go` 适配 `status: abnormal/normal`）。 |
| **P0-02** | `analysis_home` | `services/gtt_template.go:1596` | 非 VIP 流量分布锁屏卡片的「申请开通 VIP」按钮跳转了 `analysis_profile`，原版是直接弹出客服弹窗。 | 改为调用 `gttOpenVIPModalAction()` 打开本页已挂载的 `gttVIPServiceModal`。 |
| **P0-03** | `analysis_profile` | `services/gtt_template.go:1716-1758` | 与原版 `orig_08_analysis_profile.jpg` 严重不对齐：当前仅拉了 `/mini/u/info`，缺失**7 项服务状态总览卡片**（VIP/歌手盾/歌手数据分析/用户歌单分析/定制歌单榜/溯源报告剩余次数/歌单导出剩余次数）、**我的权限列表**、**我的定制歌单榜**（`GET /mini_analysis/u/custom_playlist_ranks?include_all=1`）、**近 30 天溯源报告**（`GET /mini_analysis/u/song_trace_report/status`）与**近 30 天歌单导出**（`GET /mini_analysis/u/playlist_export/status`）。 | 补齐上述 4 个数据源与完整卡片布局，7 项服务状态每项点击弹客服弹窗，定制榜/溯源/导出列表支持跳转对应详情页。 |
| **P0-04** | `promotion` | `services/gtt_template.go:1762-1780` | 与原版 `orig_15_promotion.jpg` 完全错位：原版为「横向渠道 Tab（抖音/快手/音乐平台/QQ音乐/汽水音乐/酷狗音乐）+ 图文介绍卡 + 联系专属客服二维码与复制微信号」，当前画成了「进行中计划/campaigns 表格」。 | 改为横向渠道 Tab 切换 + 对应 Tab 标题与图文内容展示 + 底部客服二维码与复制微信号（对接 `/mini/promotion/config` 与 `/mini/kf_info` 真实字段）。 |
| **P0-05** | `search_result` | `services/gtt_template.go:1784-1811` | 与原版 `orig_09_search_result_song.jpg` 严重偏离：缺失**6 大数据来源明细卡片（榜单/搜索/算法/主动/歌单/其他）**、缺失收藏按钮、缺失「查看详细图表（跳 `search_chart` 或非 VIP 弹客服）」与「查看歌曲溯源（跳 `song_trace?song_id=...`）」入口。 | 补齐歌曲主卡（含昨日预估播放量 1 位小数 + 收藏按钮）、6 大数据来源明细卡片、高级数据分析入口（VIP 跳 `search_chart`，非 VIP 弹客服）及歌曲溯源入口。 |
| **P0-06** | `search_chart` | `services/gtt_template.go:1815-1837` | 缺少开始/结束日期 `picker`（请求未带 `start_date`/`end_date`）、缺少 5 项统计（总播放/总到账/到账率/平均播放/平均到账率）、缺少**6 大来源分布柱状图**、缺少非 VIP 锁屏与 `gttVIPServiceModal`。 | 补齐默认近 7 日起止日期选择器与重拉逻辑、统计指标卡、折线图 + 6 来源柱状图、非 VIP 锁屏卡片与客服弹窗。 |
| **P0-07** | `playlist_analysis` | `services/gtt_template.go:1841-1867` | 与原版 `orig_11_playlist_analysis.jpg` 差距大：缺少歌单封面、监听状态徽章（`已监听`/`未监听`）、收藏按钮、「获取联系方式」按钮（`POST /mini_analysis/u/playlist/contact`）、歌单简介卡片、较前一日 4 项增量网格（播放/订阅/分享/评论增长）及导出剩余次数展示。 | 补齐上述全部区块与交互，确保与 `GET /mini_analysis/u/playlist/detail_analyze` 真实返回字段 1:1 映射。 |
| **P0-08** | `daily_report` | `services/gtt_template.go:2119-2196` | 数据模型与原版错位：当前画成了「日期 picker + 折线图 + 榜单异动表」，原版 `GET /mini_analysis/u/daily_report/data` 返回的是 `summary`（总收藏数、昨日总增量、歌曲/歌单/歌手/用户 4 类增量）及 `songs / playlists / artists / user_playlists` 4 组收藏明细。 | 重构为原版紫蓝渐变头 + 订阅控制卡（订阅/取消/补充授权/立即发送通知）+ 4 类增量数据概览卡 + 4 组收藏明细列表（含无数据空态兜底文案）。 |
| **P0-09** | `playlist_advanced_analysis` | `services/gtt_template.go:2200-2231` | 请求 `/mini_analysis/u/playlist/analyze_advanced` 缺少 `start_date`/`end_date` 参数；UI 画成了「听众画像饼图 + 7 日留存明细」，与真实接口返回（按日快照 + 曲目排名变化）不符；且未挂载 `gttVIPServiceModal`。 | 补齐 7 天日期选择器与 `start_date`/`end_date` 参数、歌单基础信息、播放/增量趋势图、每日歌曲排名变化列表，以及非 VIP 锁屏与 `gttVIPServiceModal`。 |
| **P0-10** | `song_trace` | `services/gtt_template.go:2235-2279` | 与原版 `orig_13_song_trace.jpg` 对标：缺少顶部**剩余次数卡片（`available_report_count`）**、缺少**结束日期选择器**（提交 `/mini_analysis/u/song_trace_report/create` 未传 `end_date`）、缺少余额不足引导客服按钮。 | 补齐剩余次数卡片、开始+结束双日期选择器（默认昨天）、`start_date`/`end_date` 双参提交及历史报告点击进详情/下载。 |
| **P0-11** | `playlist_export` | `services/gtt_template.go:2306-2348` | 与原版 `orig_14_playlist_export.jpg` 对标：缺少顶部**剩余次数卡片（`available_export_count`）**、缺少 `gttVIPServiceModal` 申请增加次数入口、默认日期应为昨天而非「近7日/今日」。 | 补齐剩余次数卡片、客服弹窗入口、默认昨天日期与近 30 天导出记录列表（点击进详情/下载）。 |
| **P0-12** | `song_trace_report_detail` / `playlist_export_detail` | `services/gtt_template.go:2286,2298,2355,2362` | 两页在原版中均为**公开分享页**（免登录打开与下载），但 SDUI 写了鉴权路径 `/mini_analysis/u/...`。 | 详情与下载路径统一改为公开路由 `/mini_analysis/song_trace_report/detail`、`/mini_analysis/song_trace_report/download` 与 `/mini_analysis/playlist_export/detail`、`/mini_analysis/playlist_export/download`（并在 `gtt_adapter.go` 确保公开路径也被适配）。 |
| **P0-13** | `artist_shield_subscribe` | `services/gtt_template.go:2599,2606-2609` | 调用 `/mini_analysis/u/artist_shield/update_notify_time` 时传参字段写错为 `start_hour` / `end_hour`（原版 `gtt_bk` 要求 `notify_start_hour` / `notify_end_hour`），且默认结束时间写成了 `22`（原版为 `23`）。 | 修正请求体字段为 `notify_start_hour` / `notify_end_hour`，默认结束时间改为 `23`。 |

### P1 级差异（功能与体验对齐）

| 编号 | 涉及页面 | 定位 | 差异描述 | 修复要求 |
| :--- | :--- | :--- | :--- | :--- |
| **P1-01** | `analysis_home` | `services/gtt_template.go:1603` | 歌单分类筛选条仅显示「达人 / 非达人」，原版（`orig_03`）显示「达人 N / 非达人 M」数量统计。 | 在 `gtt_adapter.go` 输出 `unofficial_count` / `official_count` 并在切换条展示数量。 |
| **P1-02** | `my_favorites` | `services/gtt_template.go:2041,2057` | (1) 收藏歌曲行点击跳转了 `search_chart`（非 VIP 会被拦截），原版跳 `search_result`；(2) 「歌手」「用户歌单」Tab 缺少无权限锁图标。 | 歌曲行点击改为跳 `search_result`（传 `song_id`），无权限 Tab 展示锁标识或引导客服弹窗。 |
| **P1-03** | `artist_shield` | `services/gtt_template.go:2370-2410` | 原版（`orig_16`）展示「今日总开播 + 保护歌手/总歌曲数/上个小时/异常歌曲」5 项概览 + 近 24 小时时间窗口选择器，当前仅展示了 2 项 KPI。 | 补齐 5 项概览指标与异常状态徽章。 |
| **P1-04** | `artist_shield_artist` | `services/gtt_template.go:2414-2434` | 原版展示歌手粉丝/用户粉丝增减、今日总开播、全部/正常/异常 3 态筛选栏及歌曲明细（今日总/上个小时/评论/收藏/异常评分）。 | 补齐核心汇总指标、3 态筛选与歌曲明细字段映射。 |
| **P1-05** | `game_hub` | `services/gtt_template.go:1279` | 原版 36 页含 `beatEchoGame`、`orbitBeatGame` 两个纯本地高频帧动画音游页，SDUI 2.0 架构当前共 34 页（未拆出 2 个音游子页）。 | 在总报告中明确标注 2 个纯本地音游页的架构定位与迁移策略（保留原生实现或说明不走远端 SDUI）。 |

### P2 级差异（文案、标题与兜底值）

| 编号 | 涉及页面 | 定位 | 差异描述 | 修复要求 |
| :--- | :--- | :--- | :--- | :--- |
| **P2-01** | `analysis_home` | `services/gtt_template.go:1678-1683` | 定制榜元信息卡片兜底写死了假数据 `default:'30'`、`default:'3'`、`default:'2027-05-30'`。 | 改为 `0` / `-`，杜绝空态展示假数字。 |
| **P2-02** | 多页标题 | `services/gtt_template.go` | `analysis_profile`（`我的数据服务`→`数据服务`）、`daily_report`（`每日战报`→`收藏日报`）、`song_trace`（`单曲传播追踪`→`歌曲溯源`）、`playlist_export`（`歌单导出`→`歌单数据导出`）标题与原版微差。 | 统一对齐原版导航栏标题。 |

---

## 三、终审验收记录（已复验 PASS）

- [x] P0-01 ~ P0-13 全部闭环修复并通过单元测试与 `go build ./...`、`go build -tags pro ./...`
- [x] P1-01 ~ P1-05 全部闭环修复或确认说明
- [x] P2-01 ~ P2-02 全部闭环修复
- [x] VIS-01 ~ VIS-12 全站 36 页逐元素显示逻辑差异全部闭环修复并经独立源码抽查与 `go test -count=1 ./services/...` 复验 PASS
- [x] 原版 19 张最终态截图 100% 肉眼检验 PASS；SDUI 2.0 实机复验已确认 `minifront/dist` 编译通过，待生产服务器 `https://wx.a0free.com` 部署新版 Go 后端并刷新 DB 模板后补采线上终态对照图
- [x] 总报告 `doc/gtt_baseline/GTT-全页面功能对标与迁移验收总报告.md` 整合完成并核验通过


---

## 四、增量审查：全站 36 页逐元素显示逻辑差异清单（`VIS-01` ~ `VIS-12`）

> **依据**：`04-visibility-logic-datacenter.md`（数据中心 18 页）与 `05-visibility-logic-music-common.md`（其余 18 页），经 `neutral-auditor` 独立核验提炼。请 `@sdui-fixer` 一次性闭环修复以下全部 `VIS-*` 项。

| 编号 | 级别 | 涉及页面 | 缺陷描述（含节点/引擎问题） | 修复要求 |
| :--- | :---: | :--- | :--- | :--- |
| **VIS-01** | **P0** | `music_home` / `profile` / `analysis_profile` | `condition.ts` 中 `undefined neq ""` 求值为 `true`，导致 `mh_mini_player`（`$app.player.currentWork.title neq ""`）在未播放时误显，`pf_avatar` / `ap_avatar` 在无头像时渲染空 `<image>` 遮挡占位。 | 将上述 `neq: ""` 改为 `and: [{ path, exists: true }, { path, neq: "" }]`（或在 `gtt_adapter.go` 确保空字符串兜底 + 模板使用 `exists: true`）。 |
| **VIS-02** | **P0** | `analysis_home` | (1) 定制榜日期选择器 `ah_custom_rank_date` 未按 `allow_date_switch eq true` 控制显隐，无权限用户点击触发 403；(2)「加载更多」按钮 `ah_custom_rank_more` 未按 `has_more eq true` 控制显隐，加载完仍常驻。 | `ah_custom_rank_date` 增加 `visible_when: { path: "$data.custom_rank_data.allow_date_switch", eq: true }`；`ah_custom_rank_more` 增加 `visible_when: { path: "$data.custom_rank_data.has_more", eq: true }`。 |
| **VIS-03** | **P0** | `artist_shield_artist` | 3 态筛选器（全部/正常/异常 `asa_filter`）仅更新 `$state.asa_status_filter`，但表格 `asa_tbl` 绑定 `$data.shield_artists.items` 未接 `filter_eq` 过滤，点击筛选完全不生效。 | 在 `gtt_adapter.go` 为每条记录补齐 `status`（`normal`/`abnormal`）字段，并在 `asa_tbl` 按 `$state.asa_status_filter` 分组或使用 `visible_when` 互斥展示（全部 / 正常 / 异常）。 |
| **VIS-04** | **P0** | `promotion` | (1) 首屏 `$state.promo_tab` 为空时无任何 Tab 高亮为绿色选中态；(2) `pr_detail_img` 的 `visible_when` 写死 `$data.promo.default_tab.image`，切换 Tab 后图片显隐不联动。 | 参照 `analysis_home` 首屏默认选中模式为第 1 个 Tab 补充 `exists: false` 默认高亮 `conditional_tw`；图片显隐与当前选中 Tab 联动。 |
| **VIS-05** | **P0** | `artist_shield_subscribe` | 未订阅态（`is_subscribed neq true`）未隐藏双模板授权次数区（`ass_auth_daily`、`ass_auth_alert`）、测试发送区（`ass_test_box`）与通知时间设置卡（`ass_time_card`）；「订阅通知」与「取消订阅」按钮未互斥；状态徽章缺少未订阅灰底。 | 为上述区块补齐 `visible_when: { path: "$data.shield_sub.is_subscribed", eq: true }`；「订阅通知」与「取消订阅」按 `is_subscribed` 互斥显隐；徽章补充 `neq: true` 灰底 `conditional_tw`。 |
| **VIS-06** | **P0** | `search_chart` / `daily_report` | (1) `search_chart` 日期选择器 `sc_date_row` 暴露在 VIP 门禁之外，非 VIP 仍可操作；(2) `daily_report`「立即发送通知」按钮未限制 `is_subscribed eq true`。 | 将 `sc_date_row` 纳入 `is_vip eq true` 门禁内；`dr_send_now_btn` 增加 `visible_when: { path: "$data.dr_sub.is_subscribed", eq: true }`。 |
| **VIS-07** | **P0** | `login` | 缺少协议勾选状态（`$state.agreed`）与未勾选态提示/拦截，存在微信小程序合规审核风险。 | 增加协议勾选切换行（`$state.agreed`），未勾选时显示提示按钮，勾选后显示可点击的「授权手机号并绑定」按钮。 |
| **VIS-08** | **P1** | `analysis_home` | 歌手盾状态徽章 `ah_shield_val` 写死绿色背景 `bg-[rgba(7,193,96,0.28)]`，异常态无红色警示。 | 为 `ah_shield_val` 增加 `conditional_tw: { path: "$data.shield_status.status", eq: "abnormal" }` → 红色告警背景。 |
| **VIS-09** | **P1** | `analysis_profile` | 定制榜行点击未传 `tab=custom_ranks&rank_id=$item.rank_id`，且未区分有效/已过期状态标签样式。 | 跳转参数补齐 `tab: "custom_ranks", rank_id: "$item.rank_id"`，状态标签补充非有效灰底 `conditional_tw`。 |
| **VIS-10** | **P1** | `music_home` / `music_playlist` | `music_home` 的 `mh_hero_card`、`mh_pl_section`、`mh_scenes_hdr` 未判对应数组 `length_gt: 0`；`music_playlist` 的 `mpl_play_all` 未判 `works length_gt: 0`。 | 补齐各区块 `length_gt: 0` 显隐条件，避免空数据时渲染空标题或无效按钮。 |
| **VIS-11** | **P1** | `music_player` | 并排同时展示「播放」与「暂停」两个按钮，缺少 `$app.player.isPlaying` 互斥显隐。 | 播放按钮加 `visible_when: { path: "$app.player.isPlaying", neq: true }`，暂停按钮加 `visible_when: { path: "$app.player.isPlaying", eq: true }`。 |
| **VIS-12** | **P2** | 总报告说明 | 9 个数据中心页的未登录 Mock/遮罩态（SDUI 由全局 `ResponseInterceptors` 统一跳转登录/绑定手机）、`artistShield` 朋友圈单页模式、2 个纯本地音游分包（`subgames/beatEcho`、`subgames/orbitBeat` 100% 原生实现）。 | 在 `GTT-全页面功能对标与迁移验收总报告.md` 中新增「全站 36 页逐元素显示逻辑对标与架构承接说明」章节，完整交代闭环情况。 |
