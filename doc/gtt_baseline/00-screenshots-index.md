# 原版歌推推最终态截图索引

> 采集工具：`wechatide -c Antigravity` CLI（真机/模拟器最终态，均经肉眼复核无加载中/骨架屏废图）
> 原版工程路径：`C:\Users\Admin\Desktop\projects\gtt\gtt`（只读）
> 截图目录：`doc/gtt_baseline/screenshots/`

| 编号 | 截图文件 | 页面路径 | 业务页名 / 状态 | 入参 | 是否真实数据落地 | 无权限 / 空态 / 特殊说明 |
| --- | --- | --- | --- | --- | --- | --- |
| 01 | [orig_01_index_rankings_soaring.jpg](screenshots/orig_01_index_rankings_soaring.jpg) | `pages/index/index` | 数据中心首页 - 排行榜 - 飙升榜 | 无 | 是 | 展示 2026-12-01 飙升榜真实歌曲与预估整天播放量（慢冷 24.0万、LOVE OPTIONS 178.3万等） |
| 02 | [orig_02_index_rankings_new.jpg](screenshots/orig_02_index_rankings_new.jpg) | `pages/index/index` | 数据中心首页 - 排行榜 - 黑胶VIP新歌榜 | 无（点击第2个榜单Tab） | 是 | 展示新歌榜真实数据（九张机 128.7万、浪漫集结体 34.6万等） |
| 03 | [orig_03_index_playlists_unofficial.jpg](screenshots/orig_03_index_playlists_unofficial.jpg) | `pages/index/index` | 数据中心首页 - 歌单 - 达人 | 无（切换歌单Tab） | 是 | 展示达人 12 个真实歌单及昨日播放量增量（扎啤音乐 1.2万、天赐的声音 2856等） |
| 04 | [orig_04_index_playlists_official.jpg](screenshots/orig_04_index_playlists_official.jpg) | `pages/index/index` | 数据中心首页 - 歌单 - 非达人 | 无（点击非达人Tab） | 是（空态） | 非达人数量为 0，展示「当前分类暂无歌单数据」空态 |
| 05 | [orig_05_my_favorites_songs.jpg](screenshots/orig_05_my_favorites_songs.jpg) | `pages/myFavorites/index` | 我的收藏 - 歌曲 | 无 | 是 | 展示收藏日报卡片（已订阅）及真实收藏歌曲列表（在没有答案的日子里、顽疾 Live、Blue Valentine 等） |
| 06 | [orig_06_my_favorites_playlists.jpg](screenshots/orig_06_my_favorites_playlists.jpg) | `pages/myFavorites/index` | 我的收藏 - 歌单 | 无（切换歌单Tab） | 是 | 展示 2 个真实收藏歌单（『100%好听』最受欢迎歌曲精选、华语流行趋势） |
| 07 | [orig_07_daily_report.jpg](screenshots/orig_07_daily_report.jpg) | `pages/dailyReport/index` | 收藏日报 | 无 | 否（空态/无权限） | `isLoading=false` 后 `reportData` 为空，原版无空态兜底文案，呈现纯紫蓝渐变背景 |
| 08 | [orig_08_analysis_profile.jpg](screenshots/orig_08_analysis_profile.jpg) | `pages/analysisProfile/index` | 我的数据服务 | 无 | 是 | 展示听歌用户及各项服务状态：VIP/歌手盾/歌手数据分析/用户歌单分析/定制歌单榜未开通；溯源报告剩余 2 次；歌单数据导出剩余 9 次 |
| 09 | [orig_09_search_result_song.jpg](screenshots/orig_09_search_result_song.jpg) | `pages/searchResultPage/index` | 单曲分析结果 | `query=2157969686` | 是 | 展示「九张机 - 叶炫清」昨日预估播放量 1287103.6、六大来源明细（榜单/搜索/算法/主动/歌单/其他）及底部高级数据分析图表入口 |
| 10 | [orig_10_search_chart.jpg](screenshots/orig_10_search_chart.jpg) | `pages/searchChartPage/index` | 单曲趋势图表（高级数据分析） | `id=2157969686` | 否（无权限弹窗态） | 当前账号非 VIP，自动弹出「申请开通VIP」专属客服二维码弹窗（背景为图表区域） |
| 11 | [orig_11_playlist_analysis.jpg](screenshots/orig_11_playlist_analysis.jpg) | `pages/playlistPage/index` | 歌单详情分析 | `id=18474123381` | 是 | 展示真实歌单「扎啤音乐」（已监听、-小梁刚-、标签、获取联系方式、简介）及增量数据（播放量增长 +12436、订阅数增长 +329） |
| 12 | [orig_12_playlist_advanced.jpg](screenshots/orig_12_playlist_advanced.jpg) | `pages/playlistAdvancedAnalysis/index` | 歌单高级分析 | `id=18474123381` | 否（无权限弹窗态） | 当前账号非 VIP，自动弹出「申请开通VIP」专属客服二维码弹窗（背景可见日期范围 2026-11-25 至 2026-12-01） |
| 13 | [orig_13_song_trace.jpg](screenshots/orig_13_song_trace.jpg) | `pages/songTracePage/index` | 单曲溯源 | 无 | 是 | 展示剩余次数 2、歌曲链接/ID 输入框、日期范围选择器（2026-12-01，消耗 1 次）及「运行溯源报告」按钮 |
| 14 | [orig_14_playlist_export.jpg](screenshots/orig_14_playlist_export.jpg) | `pages/playlistExportPage/index` | 歌单数据导出 | 无 | 是 | 展示剩余次数 9、歌单链接/ID 输入框、日期范围选择器、「生成数据导出」按钮及「近30天导出：暂无导出记录」空态 |
| 15 | [orig_15_promotion.jpg](screenshots/orig_15_promotion.jpg) | `pages/promotionPage/index` | 热歌推广 | 无 | 是 | 展示抖音/快手/音乐平台/QQ音乐/汽水音乐 5 个 Tab，当前展示抖音推广服务介绍与专属客服二维码 |
| 16 | [orig_16_artist_shield.jpg](screenshots/orig_16_artist_shield.jpg) | `pages/artistShield/index` | 歌手盾 | 无 | 否（无权限弹窗态） | 当前账号未开通歌手盾，前景弹出「申请开通歌手盾服务」弹窗，背景为数据概览（0）与「暂无保护歌手数据」空态 |
| 17 | [orig_17_music_home.jpg](screenshots/orig_17_music_home.jpg) | `pages/musicHome/index` | 主 Tab - 听歌 | 无 | 是 | 展示搜索框、今日推荐（晨光漫游）、推荐歌单（开始专注）、场景（专注）及底部迷你播放器 |
| 18 | [orig_18_game_page.jpg](screenshots/orig_18_game_page.jpg) | `pages/gamePage/index` | 主 Tab - 游戏 | 无 | 是 | 展示「节拍回声」与「聚心音符」两款音乐游戏挑战卡片 |
| 19 | [orig_19_profile_page.jpg](screenshots/orig_19_profile_page.jpg) | `pages/profilePage/index` | 主 Tab - 我的 | 无 | 是 | 展示「听歌用户」、数据中心入口、电脑上传入口及「我的播放清单（晨光漫游）」 |
